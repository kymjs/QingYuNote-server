package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kymjs/noteapi/internal/store"
)

func (s *Server) handleAdminListShares(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	userID, _ := strconv.ParseInt(strings.TrimSpace(q.Get("user_id")), 10, 64)
	var fromPtr, toPtr *time.Time
	if raw := strings.TrimSpace(q.Get("from")); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			fromPtr = &t
		} else if t, err := time.Parse("2006-01-02", raw); err == nil {
			fromPtr = &t
		}
	}
	if raw := strings.TrimSpace(q.Get("to")); raw != "" {
		if t, err := time.Parse(time.RFC3339, raw); err == nil {
			toPtr = &t
		} else if t, err := time.Parse("2006-01-02", raw); err == nil {
			end := t.Add(24 * time.Hour)
			toPtr = &end
		}
	}
	list, err := s.Store.ListAdminNoteShares(r.Context(), store.AdminNoteShareListParams{
		Page:   page,
		Query:  strings.TrimSpace(q.Get("q")),
		UserID: userID,
		NoteID: strings.TrimSpace(q.Get("note_id")),
		Status: strings.TrimSpace(q.Get("status")),
		From:   fromPtr,
		To:     toPtr,
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	loc, _ := time.LoadLocation("Asia/Shanghai")
	if loc == nil {
		loc = time.UTC
	}
	out := make([]map[string]any, 0, len(list.Rows))
	for _, row := range list.Rows {
		aiStatus := "pending"
		if row.Status == store.NoteShareStatusTakenDown {
			aiStatus = "taken_down"
		} else if row.ReviewPassed() {
			aiStatus = "approved"
		} else if row.Status == store.NoteShareStatusReused || row.Status == store.NoteShareStatusRejected {
			aiStatus = "rejected"
		} else if row.AIPass.Valid {
			if row.AIPass.Bool {
				aiStatus = "approved"
			} else {
				aiStatus = "rejected"
			}
		}
		assets, _ := row.Assets()
		out = append(out, map[string]any{
			"user_id":           row.UserID,
			"note_id":           row.NoteID,
			"shared_at":         row.SharedAt.In(loc).Format("2006-01-02 15:04:05"),
			"status":            row.Status,
			"ai_status":         aiStatus,
			"ai_pass":           row.AIPass.Valid && row.AIPass.Bool,
			"ai_reason":         row.AIReason,
			"title":             row.Title,
			"content_text":      row.ContentText,
			"content_md":        row.ContentMD,
			"assets":            assets,
			"view_count":        row.ViewCount,
			"card_image_url":    nullStringValue(row.CardImageURL),
			"author_name":       row.AuthorName,
			"author_avatar_url": row.AuthorAvatarURL,
		})
	}
	stats, statsErr := s.Store.GetAdminShareStats(r.Context())
	if statsErr != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"shares":    out,
		"total":     list.Total,
		"page":      pageOrOne(page),
		"page_size": store.AdminNoteSharesPageSize,
		"stats": map[string]any{
			"total_shares":  stats.TotalShares,
			"plaza_listed":  stats.PlazaListed,
			"total_reposts": stats.TotalReposts,
		},
	})
}

func pageOrOne(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

func (s *Server) handleAdminTakeDownShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	var req struct {
		UserID int64  `json:"user_id"`
		NoteID string `json:"note_id"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserID <= 0 || strings.TrimSpace(req.NoteID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if err := s.Store.TakeDownNoteShare(r.Context(), req.UserID, req.NoteID, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrNoteShareNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	s.refreshPlazaListCache()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminReviewShare(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	var req struct {
		UserID int64  `json:"user_id"`
		NoteID string `json:"note_id"`
		Pass   bool   `json:"pass"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserID <= 0 || strings.TrimSpace(req.NoteID) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if err := s.Store.SetNoteShareReview(r.Context(), req.UserID, req.NoteID, req.Pass, time.Now().UTC()); err != nil {
		if errors.Is(err, store.ErrNoteShareNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	s.refreshPlazaListCache()
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminPatchShareLimit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPatch && r.Method != http.MethodPost {
		http.Error(w, `{"error":"method_not_allowed"}`, http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	var req struct {
		UserID          int64 `json:"user_id"`
		ShareDailyLimit int   `json:"share_daily_limit"`
	}
	if err := json.Unmarshal(body, &req); err != nil || req.UserID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if req.ShareDailyLimit < 0 {
		req.ShareDailyLimit = 0
	}
	if err := s.Store.SetShareDailyLimit(r.Context(), req.UserID, req.ShareDailyLimit); err != nil {
		if errors.Is(err, store.ErrUserNotFound) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "user_not_found"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	used, _ := s.Store.CountShareQuotaUsedOnDay(r.Context(), req.UserID, time.Now().UTC())
	rem := req.ShareDailyLimit - used
	if rem < 0 {
		rem = 0
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                    true,
		"share_daily_limit":     req.ShareDailyLimit,
		"share_remaining_today": rem,
	})
}
