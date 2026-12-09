package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"time"

	"github.com/kymjs/noteapi/internal/minimax"
	"github.com/kymjs/noteapi/internal/sharerender"
	"github.com/kymjs/noteapi/internal/sharewebdav"
)

const (
	shareRenderMaxAttempts = 3
	shareWorkerTick        = 4 * time.Second
)

func (s *Server) startShareWorkers() {
	if s == nil || s.Cfg == nil || !s.Cfg.ShareRenderEnabled {
		log.Printf("share worker disabled")
		return
	}
	go s.loopShareRender()
	go s.loopShareAIReview()
}

func (s *Server) loopShareRender() {
	t := time.NewTicker(shareWorkerTick)
	defer t.Stop()
	for range t.C {
		s.processOneShareRender()
	}
}

func (s *Server) loopShareAIReview() {
	t := time.NewTicker(shareWorkerTick)
	defer t.Stop()
	for range t.C {
		s.processOneShareAIReview()
	}
}

func (s *Server) processOneShareRender() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	now := time.Now().UTC()
	row, err := s.Store.ClaimNoteShareForRender(ctx, now, shareRenderMaxAttempts)
	if err != nil {
		log.Printf("share render claim: %v", err)
		return
	}
	if row == nil {
		return
	}
	if !s.Cfg.ShareWebDAVConfigured() {
		_ = s.Store.MarkNoteShareRenderResult(ctx, row.ID, false, "", "", "share_webdav_not_configured", now)
		if row.RenderAttempts+1 >= shareRenderMaxAttempts {
			_ = s.Store.MarkNoteShareRenderExhausted(ctx, row.ID, "share_webdav_not_configured", now)
		}
		return
	}
	png, err := sharerender.RenderQingyuLightPNG(ctx, sharerender.CardInput{
		Title:           row.Title,
		ContentMD:       row.ContentMD,
		AuthorName:      row.AuthorName,
		AuthorAvatarURL: row.AuthorAvatarURL,
		ChromePath:      s.Cfg.ShareChromePath,
	})
	if err != nil {
		log.Printf("share render id=%d: %v", row.ID, err)
		_ = s.Store.MarkNoteShareRenderResult(ctx, row.ID, false, "", "", err.Error(), now)
		fresh, _ := s.Store.GetNoteShareByID(ctx, row.ID)
		if fresh != nil && fresh.RenderAttempts >= shareRenderMaxAttempts {
			_ = s.Store.MarkNoteShareRenderExhausted(ctx, row.ID, "render_failed", now)
		}
		return
	}
	key := fmt.Sprintf("%d_%s_card_%s.png", row.UserID, sanitizeShareFilePart(row.NoteID), randomHex(8))
	err = sharewebdav.PutObject(ctx, s.Cfg.ShareWebDAVBaseURL, s.Cfg.ShareWebDAVUsername, s.Cfg.ShareWebDAVPassword,
		key, bytes.NewReader(png), "image/png", int64(len(png)))
	if err != nil {
		log.Printf("share upload id=%d: %v", row.ID, err)
		_ = s.Store.MarkNoteShareRenderResult(ctx, row.ID, false, "", "", err.Error(), now)
		return
	}
	url := sharewebdav.PublicURL(s.Cfg.SharePublicBaseURL, key)
	if err := s.Store.MarkNoteShareRenderResult(ctx, row.ID, true, url, key, "", now); err != nil {
		log.Printf("share mark ready id=%d: %v", row.ID, err)
	}
}

func (s *Server) processOneShareAIReview() {
	if !s.Cfg.MiniMaxConfigured() {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	now := time.Now().UTC()
	row, err := s.Store.ClaimNoteShareForAIReview(ctx, now)
	if err != nil {
		log.Printf("share ai claim: %v", err)
		return
	}
	if row == nil {
		return
	}
	img := ""
	if row.CardImageURL.Valid {
		img = row.CardImageURL.String
	}
	verdict, err := minimax.ReviewNoteShare(ctx, s.Cfg.MiniMaxBaseURL, s.Cfg.MiniMaxTokenPlanKey, s.Cfg.MiniMaxModel, img, row.ContentText)
	if err != nil {
		log.Printf("share ai id=%d: %v", row.ID, err)
		// 审核失败保持 pending，稍后重试（updated_at 已推进，队列仍可捞到）。
		return
	}
	if err := s.Store.MarkNoteShareAIResult(ctx, row.ID, verdict.Pass, verdict.Reason, now); err != nil {
		log.Printf("share ai mark id=%d: %v", row.ID, err)
	}
}

func sanitizeShareFilePart(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			out = append(out, r)
		} else {
			out = append(out, '_')
		}
	}
	if len(out) == 0 {
		return "note"
	}
	if len(out) > 64 {
		out = out[:64]
	}
	return string(out)
}

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// KickShareWorkersOnce 供创建分享后立即唤醒（非必须）。
func (s *Server) KickShareWorkersOnce() {
	go s.processOneShareRender()
	go s.processOneShareAIReview()
}
