package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/kymjs/noteapi/internal/store"
)

func sniffAudio(b []byte) (contentType string, ext string) {
	if len(b) >= 12 && string(b[0:4]) == "RIFF" && string(b[8:12]) == "WAVE" {
		return "audio/wav", ".wav"
	}
	if len(b) >= 3 && string(b[0:3]) == "ID3" {
		return "audio/mpeg", ".mp3"
	}
	if len(b) >= 2 && b[0] == 0xFF && (b[1]&0xE0) == 0xE0 {
		return "audio/mpeg", ".mp3"
	}
	if len(b) >= 12 && string(b[4:8]) == "ftyp" {
		return "audio/mp4", ".m4a"
	}
	return "", ""
}

func plazaShareVisible(row *store.NoteShareRow) bool {
	return row != nil && row.ReviewPassed() && row.PlazaRankedAt.Valid
}

func plazaListItem(row store.NoteShareRow) map[string]any {
	thumb := ""
	if assets, err := row.Assets(); err == nil {
		for _, a := range assets {
			if strings.TrimSpace(a.URL) != "" && !strings.Contains(strings.ToLower(a.URL), ".wav") &&
				!strings.Contains(strings.ToLower(a.URL), ".mp3") && !strings.Contains(strings.ToLower(a.URL), ".m4a") {
				thumb = a.URL
				break
			}
		}
	}
	excerpt := clipPlazaExcerpt(row.ContentText)
	if excerpt == "" {
		excerpt = clipPlazaExcerpt(stripMDRough(row.ContentMD))
	}
	ranked := row.SharedAt
	if row.PlazaRankedAt.Valid {
		ranked = row.PlazaRankedAt.Time
	}
	return map[string]any{
		"user_id":           row.UserID,
		"note_id":           row.NoteID,
		"title":             row.Title,
		"excerpt":           excerpt,
		"thumbnail_url":     thumb,
		"author_name":       row.AuthorName,
		"author_avatar_url": row.AuthorAvatarURL,
		"shared_at":         ranked.UTC().Format(time.RFC3339Nano),
		"note_type":         row.NoteType,
		"view_count":        row.ViewCount,
	}
}

func (s *Server) plazaDetailPayload(row *store.NoteShareRow, uid int64, reposted bool) map[string]any {
	assets, _ := row.Assets()
	var payload any
	if strings.TrimSpace(row.PayloadJSON) != "" {
		_ = json.Unmarshal([]byte(row.PayloadJSON), &payload)
	}
	if payload == nil {
		payload = map[string]any{}
	}
	ranked := row.SharedAt
	if row.PlazaRankedAt.Valid {
		ranked = row.PlazaRankedAt.Time
	}
	return map[string]any{
		"user_id":           row.UserID,
		"note_id":           row.NoteID,
		"title":             row.Title,
		"content_md":        row.ContentMD,
		"assets":            assets,
		"author_name":       row.AuthorName,
		"author_avatar_url": row.AuthorAvatarURL,
		"view_count":        row.ViewCount,
		"shared_at":         ranked.UTC().Format(time.RFC3339Nano),
		"note_type":         row.NoteType,
		"payload":           payload,
		"is_author":         row.UserID == uid,
		"reposted":          reposted,
		"repost_count":      row.RepostCount,
		"share_url":         s.sharePageURL(row.UserID, row.NoteID),
	}
}

const plazaListExcerptRunes = 240

func clipPlazaExcerpt(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= plazaListExcerptRunes {
		return s
	}
	return string([]rune(s)[:plazaListExcerptRunes])
}

func (s *Server) startPlazaListCache() {
	if s == nil {
		return
	}
	go s.refreshPlazaListCache()
}

// onNewPlazaShare 有人主动分享时校验一轮会员，并在分享已可上架时刷新广场快照。
func (s *Server) onNewPlazaShare(row *store.NoteShareRow) {
	if s == nil {
		return
	}
	s.runShareMembershipSweep()
	if row != nil && row.Status == store.NoteShareStatusPending {
		return
	}
	s.refreshPlazaListCache()
}

func (s *Server) finishPlazaShareReview(row *store.NoteShareRow) {
	if s == nil || row == nil {
		return
	}
	if _, ok := s.plazaAwaitReview.LoadAndDelete(row.ID); !ok {
		return
	}
	s.refreshPlazaListCache()
}

func (s *Server) refreshPlazaListCache() {
	if s == nil || s.Store == nil {
		return
	}
	s.plazaListRebuild.Lock()
	defer s.plazaListRebuild.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	rows, err := s.Store.ListPlazaShares(ctx, store.PlazaShareLimit)
	if err != nil {
		log.Printf("plaza list cache: %v", err)
		return
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, plazaListItem(row))
	}
	body, err := json.Marshal(map[string]any{"shares": out, "limit": store.PlazaShareLimit})
	if err != nil {
		log.Printf("plaza list cache encode: %v", err)
		return
	}
	s.plazaListMu.Lock()
	s.plazaListJSON = body
	s.plazaListReady = true
	s.plazaListMu.Unlock()
}

func (s *Server) cachedPlazaListJSON() ([]byte, bool) {
	s.plazaListMu.RLock()
	defer s.plazaListMu.RUnlock()
	if !s.plazaListReady || len(s.plazaListJSON) == 0 {
		return nil, false
	}
	return s.plazaListJSON, true
}

func (s *Server) handlePlazaListShares(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if body, ok := s.cachedPlazaListJSON(); ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		_, _ = w.Write([]byte("\n"))
		return
	}
	s.refreshPlazaListCache()
	if body, ok := s.cachedPlazaListJSON(); ok {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
		_, _ = w.Write([]byte("\n"))
		return
	}
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
}

func (s *Server) handlePlazaShareDetail(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	authorID, noteID, ok := parseSharePath(r.PathValue("userId"), r.PathValue("noteId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	ctx := r.Context()
	row, err := s.Store.GetNoteShareByUserNote(ctx, authorID, noteID)
	if errors.Is(err, store.ErrNoteShareNotFound) || !plazaShareVisible(row) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	vc := row.ViewCount
	if _, n, verr := s.Store.TryIncrementShareView(ctx, row.ID, hashShareIP(clientIP(r)), time.Now().UTC()); verr == nil {
		vc = n
		row.ViewCount = vc
	}
	reposted, _ := s.Store.HasNoteShareRepost(ctx, uid, row.ID)
	writeJSON(w, http.StatusOK, s.plazaDetailPayload(row, uid, reposted))
}

func (s *Server) handlePlazaRepostShare(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	if !s.requireActiveMembership(w, r, uid) {
		return
	}
	authorID, noteID, ok := parseSharePath(r.PathValue("userId"), r.PathValue("noteId"))
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if authorID == uid {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "cannot_repost_own"})
		return
	}
	ctx := r.Context()
	row, err := s.Store.GetNoteShareByUserNote(ctx, authorID, noteID)
	if errors.Is(err, store.ErrNoteShareNotFound) || !plazaShareVisible(row) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	already, err := s.Store.HasNoteShareRepost(ctx, uid, row.ID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	if already {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "already_reposted"})
		return
	}
	var req struct {
		CreatedNoteID string `json:"created_note_id"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	_ = json.Unmarshal(body, &req)
	if err := s.Store.InsertNoteShareRepost(ctx, uid, row.ID, req.CreatedNoteID, time.Now().UTC()); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, s.plazaDetailPayload(row, uid, true))
}

func (s *Server) handleListMyShares(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	ids, err := s.Store.ListUserNoteShareIDs(r.Context(), uid)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	if ids == nil {
		ids = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"note_ids": ids})
}

func (s *Server) handleGetMyShare(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	noteID := strings.TrimSpace(r.PathValue("noteId"))
	if noteID == "" || len(noteID) > 64 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_note"})
		return
	}
	row, err := s.Store.GetNoteShareByUserNote(r.Context(), uid, noteID)
	if errors.Is(err, store.ErrNoteShareNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"note_id":      row.NoteID,
		"status":       row.Status,
		"ai_pass":      row.ReviewPassed(),
		"ai_reason":    row.AIReason,
		"share_url":    s.sharePageURL(uid, noteID),
		"allow_repost": row.AllowRepost,
	})
}

func (s *Server) handleUnpublishShare(w http.ResponseWriter, r *http.Request, uid int64) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<16))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	var req struct {
		NoteID string `json:"note_id"`
	}
	if err := json.Unmarshal(body, &req); err != nil || strings.TrimSpace(req.NoteID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if err := s.Store.TakeDownNoteShare(r.Context(), uid, req.NoteID, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrNoteShareNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
