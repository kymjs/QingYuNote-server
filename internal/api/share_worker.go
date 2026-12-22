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

func shareSweepLocation() *time.Location {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		return time.FixedZone("CST", 8*3600)
	}
	return loc
}

// nextShareMembershipSweepAt 下一自然日（Asia/Shanghai）00:05，会员按日过期，一天扫一次即可。
func nextShareMembershipSweepAt(now time.Time) time.Time {
	loc := shareSweepLocation()
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), local.Day()+1, 0, 5, 0, 0, loc)
}

func (s *Server) runShareMembershipSweep() {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	if _, err := s.Store.TakeDownSharesForExpiredMembers(ctx, time.Now().UTC()); err != nil {
		log.Printf("share membership sweep: %v", err)
		return
	}
	s.refreshPlazaListCache()
}

func (s *Server) loopShareMembershipSweep() {
	s.runShareMembershipSweep()
	for {
		wait := time.Until(nextShareMembershipSweepAt(time.Now()))
		if wait < time.Second {
			wait = time.Second
		}
		timer := time.NewTimer(wait)
		<-timer.C
		s.runShareMembershipSweep()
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
