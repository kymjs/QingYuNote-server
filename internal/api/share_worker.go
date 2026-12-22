package api

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/kymjs/noteapi/internal/minimax"
)

const shareWorkerTick = 4 * time.Second

func (s *Server) startShareWorkers() {
	if s == nil || s.Cfg == nil {
		return
	}
	// 公开页改为 Markdown HTML 直出，不再跑 Chrome 长图 worker。
	go s.loopShareAIReview()
	go s.loopShareMembershipSweep()
}

func (s *Server) loopShareMembershipSweep() {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for range t.C {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		if _, err := s.Store.TakeDownSharesForExpiredMembers(ctx, time.Now().UTC()); err != nil {
			log.Printf("share membership sweep: %v", err)
		} else {
			s.refreshPlazaListCache()
		}
		cancel()
	}
}

func (s *Server) loopShareAIReview() {
	t := time.NewTicker(shareWorkerTick)
	defer t.Stop()
	for range t.C {
		s.processOneShareAIReview()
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
	var imgs []string
	if assets, aerr := row.Assets(); aerr == nil {
		for _, a := range assets {
			u := strings.TrimSpace(a.URL)
			if !shareAssetLooksLikeImage(u) {
				continue
			}
			imgs = append(imgs, u)
		}
	}
	verdict, err := minimax.ReviewNoteShare(ctx, s.Cfg.MiniMaxBaseURL, s.Cfg.MiniMaxTokenPlanKey, s.Cfg.MiniMaxModel, row.ContentText, imgs)
	if err != nil {
		log.Printf("share ai id=%d: %v", row.ID, err)
		return
	}
	if err := s.Store.MarkNoteShareAIResult(ctx, row.ID, verdict.Pass, verdict.Reason, now); err != nil {
		log.Printf("share ai mark id=%d: %v", row.ID, err)
		return
	}
	s.kickPlazaListCache()
}

// KickShareWorkersOnce 创建分享后立即尝试审核。
func (s *Server) KickShareWorkersOnce() {
	go s.processOneShareAIReview()
}
