package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kymjs/noteapi/internal/sharerender"
	"github.com/kymjs/noteapi/internal/sharewebdav"
	"github.com/kymjs/noteapi/internal/store"
)

const (
	maxShareContentBytes = 512 << 10
	// create-share JSON 含 content_md + payload.raw_md 两份正文，体积极限需覆盖两者及元数据。
	maxShareRequestBodyBytes = maxShareContentBytes*2 + 256<<10
	maxShareAssetBytes       = 5 << 20
	maxShareAssets           = 30
	shareDefaultIconPath     = "/api/v1/public/share-assets/icon_shared_app.jpg"
	shareDefaultIconURL      = "https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg"
)

type createShareWire struct {
	NoteID      string                 `json:"note_id"`
	Title       string                 `json:"title"`
	ContentMD   string                 `json:"content_md"`
	ContentText string                 `json:"content_text"`
	Assets      []store.NoteShareAsset `json:"assets"`
	NoteType    int                    `json:"note_type"`
	Payload     json.RawMessage        `json:"payload"`
	SyncUpdate  bool                   `json:"sync_update"`
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if !s.requireActiveMembership(w, r, uid) {
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxShareRequestBodyBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	if len(body) > maxShareRequestBodyBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
		return
	}
	var req createShareWire
	if err := json.Unmarshal(body, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_json"})
		return
	}
	noteID := strings.TrimSpace(req.NoteID)
	if noteID == "" || len(noteID) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_note"})
		return
	}
	contentMD := req.ContentMD
	if len(contentMD) > maxShareContentBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
		return
	}
	imageAssets := 0
	for _, a := range req.Assets {
		lower := strings.ToLower(a.URL)
		if strings.Contains(lower, ".wav") || strings.Contains(lower, ".mp3") || strings.Contains(lower, ".m4a") {
			continue
		}
		imageAssets++
	}
	if imageAssets > maxShareAssets {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too_many_assets"})
		return
	}
	contentText := stripMDRough(strings.TrimSpace(req.ContentText))
	if contentText == "" {
		contentText = stripMDRough(contentMD)
	}
	assetsJSON, _ := json.Marshal(req.Assets)
	if assetsJSON == nil {
		assetsJSON = []byte("[]")
	}

	ctx := r.Context()
	limit, err := s.Store.GetShareDailyLimit(ctx, uid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	now := time.Now().UTC()
	remaining := 0
	existing, gerr := s.Store.GetNoteShareByUserNote(ctx, uid, noteID)
	if gerr != nil && !errors.Is(gerr, store.ErrNoteShareNotFound) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	hasLiveShare := existing != nil && existing.Status != store.NoteShareStatusTakenDown
	if req.SyncUpdate {
		if !hasLiveShare {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "share_not_found"})
			return
		}
	} else if hasLiveShare {
		// 已存在有效分享：再次分享只覆盖快照，不额外占当日额度。
		used, uerr := s.Store.CountShareQuotaUsedOnDay(ctx, uid, now)
		if uerr != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
			return
		}
		remaining = limit - used
		if remaining < 0 {
			remaining = 0
		}
	} else {
		_, remaining, err = s.Store.TryConsumeShareQuota(ctx, uid, noteID, now, limit)
		if errors.Is(err, store.ErrNoteShareQuota) {
			writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "share_quota_exceeded"})
			return
		}
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
			return
		}
	}

	u, err := s.Store.GetUserByID(ctx, uid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	author := ""
	avatar := ""
	if u.DisplayName.Valid {
		author = strings.TrimSpace(u.DisplayName.String)
	}
	if u.AvatarURL.Valid {
		avatar = strings.TrimSpace(u.AvatarURL.String)
	}

	payloadJSON := strings.TrimSpace(string(req.Payload))
	if payloadJSON == "" || payloadJSON == "null" {
		payloadJSON = "{}"
	}
	if len(payloadJSON) > maxShareContentBytes || len(contentText) > maxShareContentBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "payload_too_large"})
		return
	}
	row, err := s.Store.UpsertNoteShare(ctx, store.UpsertNoteShareInput{
		UserID:          uid,
		NoteID:          noteID,
		Title:           req.Title,
		ContentMD:       contentMD,
		ContentText:     contentText,
		AssetsJSON:      string(assetsJSON),
		AuthorName:      author,
		AuthorAvatarURL: avatar,
		NoteType:        req.NoteType,
		PayloadJSON:     payloadJSON,
		UpdateRank:      !req.SyncUpdate,
		SyncUpdate:      req.SyncUpdate,
		Now:             now,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	if !req.SyncUpdate && row.Status == store.NoteShareStatusPending {
		s.plazaAwaitReview.Store(row.ID, struct{}{})
	}
	if !req.SyncUpdate {
		s.onNewPlazaShare(row)
	}
	if row.Status == store.NoteShareStatusPending {
		s.KickShareWorkersOnce()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"share_url":       s.sharePageURL(uid, noteID),
		"status":          row.Status,
		"remaining_today": remaining,
	})
}

func (s *Server) handleGetShareQuota(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	ctx := r.Context()
	limit, err := s.Store.GetShareDailyLimit(ctx, uid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	used, err := s.Store.CountShareQuotaUsedOnDay(ctx, uid, time.Now().UTC())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	rem := limit - used
	if rem < 0 {
		rem = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"limit":      limit,
		"used_today": used,
		"remaining":  rem,
	})
}

func (s *Server) handlePostShareAsset(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if !s.requireActiveMembership(w, r, uid) {
		return
	}
	if !s.Cfg.ShareWebDAVConfigured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "share_not_configured"})
		return
	}
	if err := r.ParseMultipartForm(maxShareAssetBytes + (1 << 20)); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_multipart"})
		return
	}
	f, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file_required"})
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxShareAssetBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "read_failed"})
		return
	}
	if len(data) == 0 || len(data) > maxShareAssetBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file_too_large"})
		return
	}
	ct, ext := sniffImage(data)
	if ct == "" {
		ct, ext = sniffAudio(data)
	}
	if ct == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_image_type"})
		return
	}
	sum := sha256.Sum256(data)
	key := fmt.Sprintf("%d_asset_%s%s", uid, hex.EncodeToString(sum[:8]), ext)
	ctx := r.Context()
	if err := sharewebdav.PutObject(ctx, s.Cfg.ShareWebDAVBaseURL, s.Cfg.ShareWebDAVUsername, s.Cfg.ShareWebDAVPassword,
		key, bytes.NewReader(data), ct, int64(len(data))); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "asset_upload_failed"})
		return
	}
	url := sharewebdav.PublicURL(s.Cfg.SharePublicBaseURL, key)
	writeJSON(w, http.StatusOK, map[string]any{
		"id":     hex.EncodeToString(sum[:8]),
		"url":    url,
		"sha256": hex.EncodeToString(sum[:]),
	})
}

func (s *Server) sharePageURL(uid int64, noteID string) string {
	base := strings.TrimRight(strings.TrimSpace(s.Cfg.SharePageBaseURL), "/")
	if base == "" {
		base = "https://note.kymjs.com/share"
	}
	return fmt.Sprintf("%s/%d/%s", base, uid, noteID)
}

func (s *Server) handlePublicShareCardImage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, noteID, ok := parseSharePath(r.PathValue("userId"), r.PathValue("noteId"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	row, err := s.Store.GetNoteShareByUserNote(r.Context(), uid, noteID)
	if errors.Is(err, store.ErrNoteShareNotFound) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	switch {
	case row.ReviewPassed(), row.Status == store.NoteShareStatusPending:
		s.writeShareCardImage(w, r, row)
	default:
		http.NotFound(w, r)
	}
}

func (s *Server) handlePublicShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	uid, noteID, ok := parseSharePath(r.PathValue("userId"), r.PathValue("noteId"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	ctx := r.Context()
	row, err := s.Store.GetNoteShareByUserNote(ctx, uid, noteID)
	if errors.Is(err, store.ErrNoteShareNotFound) {
		s.writeShareNotFound(w)
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}

	wantJSON := strings.Contains(r.Header.Get("Accept"), "application/json") || r.URL.Query().Get("format") == "json"
	wantCard := r.URL.Query().Get("card") == "image"
	switch {
	case row.ReviewPassed():
		if wantCard {
			s.writeShareCardImage(w, r, row)
			return
		}
		if wantJSON {
			assets, _ := row.Assets()
			writeJSON(w, http.StatusOK, map[string]any{
				"user_id":           row.UserID,
				"note_id":           row.NoteID,
				"title":             row.Title,
				"content_md":        stripNoteStateBlock(row.ContentMD),
				"assets":            assets,
				"author_name":       row.AuthorName,
				"author_avatar_url": row.AuthorAvatarURL,
				"view_count":        row.ViewCount,
				"allow_repost":      row.AllowRepost,
				"shared_at":         row.SharedAt.UTC().Format(time.RFC3339Nano),
				"schema_version":    row.SchemaVersion,
				"card_image_url":    s.shareWeChatCardURL(row),
			})
			return
		}
		vc := row.ViewCount
		if r.Method != http.MethodHead {
			if _, n, err := s.Store.TryIncrementShareView(ctx, row.ID, hashShareIP(clientIP(r)), time.Now().UTC()); err == nil {
				vc = n
			}
		}
		s.writeShareApprovedHTML(w, row, vc, false)
		return
	case row.Status == store.NoteShareStatusPending:
		if wantCard {
			s.writeShareCardImage(w, r, row)
			return
		}
		if wantJSON {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_ready"})
			return
		}
		vc := row.ViewCount
		if r.Method != http.MethodHead {
			if _, n, err := s.Store.TryIncrementShareView(ctx, row.ID, hashShareIP(clientIP(r)), time.Now().UTC()); err == nil {
				vc = n
			}
		}
		s.writeShareApprovedHTML(w, row, vc, true)
		return
	default:
		s.writeShareNotFound(w)
	}
}

func (s *Server) handlePublicShareDefaultIcon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	w.Header().Set("Content-Length", strconv.Itoa(len(sharerender.IconSharedAppJPG)))
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	_, _ = w.Write(sharerender.IconSharedAppJPG)
}

func parseSharePath(userIDRaw, noteIDRaw string) (int64, string, bool) {
	uid, err := strconv.ParseInt(strings.TrimSpace(userIDRaw), 10, 64)
	noteID := strings.TrimSpace(noteIDRaw)
	if err != nil || uid <= 0 || noteID == "" {
		return 0, "", false
	}
	return uid, noteID, true
}

func hashShareIP(ip string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(ip)))
	return hex.EncodeToString(sum[:])
}

func nullStringValue(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

func (s *Server) writeShareNotFound(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusNotFound)
	_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="zh-Hans"><head><meta charset="utf-8"/><meta name="robots" content="noindex,nofollow"/><meta name="viewport" content="width=device-width,initial-scale=1"/><title>未找到</title></head><body style="font-family:sans-serif;padding:48px;text-align:center;color:#666"><p>分享不存在或已下架</p></body></html>`))
}

func (s *Server) writeShareApprovedHTML(w http.ResponseWriter, row *store.NoteShareRow, viewCount int64, noIndex bool) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if noIndex {
		w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	}
	page := sharerender.BuildPublicSharePageHTML(s.sharePageInput(row, viewCount, noIndex))
	_, _ = w.Write([]byte(page))
}

func (s *Server) sharePageInput(row *store.NoteShareRow, viewCount int64, noIndex bool) sharerender.PublicPageInput {
	return sharerender.PublicPageInput{
		Title:            row.Title,
		ContentMD:        stripNoteStateBlock(row.ContentMD),
		ContentText:      stripMDRough(row.ContentText),
		AuthorName:       row.AuthorName,
		AuthorAvatarURL:  row.AuthorAvatarURL,
		ViewCount:        viewCount,
		ImageURL:         s.shareWeChatCardURL(row),
		FallbackImageURL: s.shareDefaultIconURL(),
		PageURL:          s.sharePageURL(row.UserID, row.NoteID),
		NoIndex:          noIndex,
	}
}

func (s *Server) shareDefaultIconURL() string {
	return shareDefaultIconURL
}

func (s *Server) shareWeChatCardURL(row *store.NoteShareRow) string {
	// 官网 /share 反代是正则 location + proxy_pass URI，查询串会被丢掉。
	// 微信卡片图必须走不依赖 query 的 noteapi 路径，才能真正返回 JPEG。
	base := "https://noteapi.kymjs.com"
	if s != nil && s.Cfg != nil {
		if v := strings.TrimRight(strings.TrimSpace(s.Cfg.PublicBaseURL), "/"); v != "" {
			base = v
		}
	}
	return fmt.Sprintf("%s/api/v1/public/shares/%d/%s/card.jpg", base, row.UserID, row.NoteID)
}

// wechatShareImageURL 微信卡片图必须是可公网访问的 https 地址。
func wechatShareImageURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	return sharerender.HTTPSImageURL(u)
}

func shareAssetLooksLikeImage(url string) bool {
	u := strings.ToLower(strings.TrimSpace(url))
	if u == "" {
		return false
	}
	if strings.Contains(u, ".wav") || strings.Contains(u, ".mp3") || strings.Contains(u, ".m4a") || strings.Contains(u, ".aac") {
		return false
	}
	if strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "data:image/") {
		return true
	}
	return false
}

func firstMarkdownImageURL(md string) string {
	const marker = "]("
	for {
		i := strings.Index(md, "![")
		if i < 0 {
			return ""
		}
		rest := md[i:]
		j := strings.Index(rest, marker)
		if j < 0 {
			return ""
		}
		rest = rest[j+len(marker):]
		k := strings.IndexByte(rest, ')')
		if k < 0 {
			return ""
		}
		u := strings.TrimSpace(rest[:k])
		if shareAssetLooksLikeImage(u) {
			return u
		}
		md = rest[k+1:]
	}
}

func stripNoteStateBlock(md string) string {
	const marker = "<!-- NOTE_STATE"
	if i := strings.LastIndex(md, marker); i >= 0 {
		return strings.TrimRight(md[:i], "\r\n")
	}
	return md
}

func stripMDRough(md string) string {
	s := md
	s = strings.ReplaceAll(s, "```", " ")
	s = strings.ReplaceAll(s, "#", " ")
	s = strings.ReplaceAll(s, "*", " ")
	s = strings.Join(strings.Fields(s), " ")
	if utf8.RuneCountInString(s) > 4000 {
		r := []rune(s)
		s = string(r[:4000])
	}
	return s
}
