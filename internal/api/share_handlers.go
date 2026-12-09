package api

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kymjs/noteapi/internal/sharewebdav"
	"github.com/kymjs/noteapi/internal/store"
)

const (
	maxShareContentBytes = 512 << 10
	maxShareAssetBytes   = 5 << 20
	maxShareAssets       = 30
)

type createShareWire struct {
	NoteID      string               `json:"note_id"`
	Title       string               `json:"title"`
	ContentMD   string               `json:"content_md"`
	ContentText string               `json:"content_text"`
	Assets      []store.NoteShareAsset `json:"assets"`
}

func (s *Server) handleCreateShare(w http.ResponseWriter, r *http.Request, uid int64) {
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
	body, err := io.ReadAll(io.LimitReader(r.Body, maxShareContentBytes+64<<10))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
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
	if len(req.Assets) > maxShareAssets {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "too_many_assets"})
		return
	}
	contentText := strings.TrimSpace(req.ContentText)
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
	_, remaining, err := s.Store.TryConsumeShareQuota(ctx, uid, noteID, now, limit)
	if errors.Is(err, store.ErrNoteShareQuota) {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "share_quota_exceeded"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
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

	row, err := s.Store.UpsertNoteShare(ctx, store.UpsertNoteShareInput{
		UserID:          uid,
		NoteID:          noteID,
		Title:           req.Title,
		ContentMD:       contentMD,
		ContentText:     contentText,
		AssetsJSON:      string(assetsJSON),
		AuthorName:      author,
		AuthorAvatarURL: avatar,
		Now:             now,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	s.KickShareWorkersOnce()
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
		"limit":     limit,
		"used_today": used,
		"remaining": rem,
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

func (s *Server) handlePublicShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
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
	switch row.Status {
	case store.NoteShareStatusApproved:
		if wantJSON {
			assets, _ := row.Assets()
			writeJSON(w, http.StatusOK, map[string]any{
				"user_id":           row.UserID,
				"note_id":           row.NoteID,
				"title":             row.Title,
				"content_md":        row.ContentMD,
				"assets":            assets,
				"author_name":       row.AuthorName,
				"author_avatar_url": row.AuthorAvatarURL,
				"view_count":        row.ViewCount,
				"allow_repost":      row.AllowRepost,
				"shared_at":         row.SharedAt.UTC().Format(time.RFC3339Nano),
				"schema_version":    row.SchemaVersion,
				"card_image_url":    nullStringValue(row.CardImageURL),
			})
			return
		}
		vc := row.ViewCount
		if _, n, err := s.Store.TryIncrementShareView(ctx, row.ID, hashShareIP(clientIP(r)), time.Now().UTC()); err == nil {
			vc = n
		}
		img := nullStringValue(row.CardImageURL)
		s.writeShareApprovedHTML(w, row, img, vc)
		return
	case store.NoteShareStatusPending:
		if wantJSON {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_ready"})
			return
		}
		s.writeSharePendingHTML(w)
		return
	default:
		s.writeShareNotFound(w)
	}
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

func (s *Server) writeSharePendingHTML(w http.ResponseWriter) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(`<!DOCTYPE html><html lang="zh-Hans"><head><meta charset="utf-8"/><meta name="robots" content="noindex,nofollow"/><meta name="viewport" content="width=device-width,initial-scale=1"/><title>审核中</title></head><body style="font-family:sans-serif;padding:48px;text-align:center;color:#666;background:#FAF6EE"><h1 style="font-size:20px;color:#333">内容审核中</h1><p>通过后将在此展示笔记分享</p></body></html>`))
}

func (s *Server) writeShareApprovedHTML(w http.ResponseWriter, row *store.NoteShareRow, img string, viewCount int64) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	name := html.EscapeString(row.AuthorName)
	title := html.EscapeString(row.Title)
	avatar := html.EscapeString(row.AuthorAvatarURL)
	imgEsc := html.EscapeString(img)
	avatarTag := ""
	if row.AuthorAvatarURL != "" {
		avatarTag = fmt.Sprintf(`<img src="%s" alt="" width="40" height="40" style="border-radius:20px;object-fit:cover"/>`, avatar)
	}
	imgTag := ""
	if img != "" {
		imgTag = fmt.Sprintf(`<img src="%s" alt="%s" style="max-width:100%%;height:auto;border-radius:8px;display:block;margin:16px auto"/>`, imgEsc, title)
	}
	body := fmt.Sprintf(`<!DOCTYPE html><html lang="zh-Hans"><head><meta charset="utf-8"/><meta name="viewport" content="width=device-width,initial-scale=1"/><title>%s · 轻羽云笔记</title>
<style>body{margin:0;font-family:"PingFang SC","Microsoft YaHei",sans-serif;background:#FAF6EE;color:#333}
.wrap{max-width:760px;margin:0 auto;padding:24px 16px 48px}
.meta{display:flex;align-items:center;gap:12px;margin-bottom:8px}
.meta .name{font-size:15px;color:#555}
.views{font-size:13px;color:#888;margin:4px 0 12px}
h1{font-size:22px;margin:0 0 8px}</style></head>
<body><div class="wrap">
<div class="meta">%s<div class="name">%s</div></div>
<div class="views">阅读 %d 次</div>
<h1>%s</h1>
%s
</div></body></html>`, title, avatarTag, name, viewCount, title, imgTag)
	_, _ = w.Write([]byte(body))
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
