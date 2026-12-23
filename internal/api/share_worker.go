package api

import (
	"context"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/kymjs/noteapi/internal/minimax"
	"github.com/kymjs/noteapi/internal/store"
)

const shareWorkerTick = 4 * time.Second

const (
	shareRejectReasonMiniMaxFailed        = "调用minimax失败"
	shareRejectReasonMiniMaxNotConfigured = "MiniMax 未配置"
	shareRejectReasonEmptyContent         = "送审正文和图片都空"
	shareRejectReasonMarkFailed           = "审核结论写库失败"
	shareRejectReasonStartupPending       = "启动时把已有 pending 改成不通过"
	shareRejectReasonEmptyModel           = "模型判定不通过但 reason 为空"
)

func (s *Server) startShareWorkers() {
	if s == nil || s.Cfg == nil {
		return
	}
	s.rejectPendingSharesOnStartup()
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

func (s *Server) rejectPendingSharesOnStartup() {
	if s == nil || s.Store == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	rows, err := s.Store.ListPendingNoteShares(ctx)
	if err != nil {
		log.Printf("share ai startup list pending: %v", err)
		return
	}
	if len(rows) == 0 {
		return
	}
	now := time.Now().UTC()
	if _, err := s.Store.RejectPendingNoteShares(ctx, shareRejectReasonStartupPending, now); err != nil {
		log.Printf("share ai startup reject pending: %v", err)
		return
	}
	for i := range rows {
		s.notifyShareReviewRejected(&rows[i], shareRejectReasonStartupPending)
	}
	s.kickPlazaListCache()
}

func shareReviewImageURLs(row *store.NoteShareRow) []string {
	if row == nil {
		return nil
	}
	assets, err := row.Assets()
	if err != nil {
		return nil
	}
	var imgs []string
	for _, a := range assets {
		u := strings.TrimSpace(a.URL)
		if !shareAssetLooksLikeImage(u) {
			continue
		}
		imgs = append(imgs, u)
	}
	return imgs
}

func shareReviewContentEmpty(plainText string, imageURLs []string) bool {
	return strings.TrimSpace(plainText) == "" && len(imageURLs) == 0
}

func shareReviewRejectReasonFromCall(err error) string {
	if err == nil {
		return shareRejectReasonMiniMaxFailed
	}
	switch strings.TrimSpace(err.Error()) {
	case "empty_content":
		return shareRejectReasonEmptyContent
	case "minimax_not_configured":
		return shareRejectReasonMiniMaxNotConfigured
	default:
		return shareRejectReasonMiniMaxFailed
	}
}

func shareReviewModelRejectReason(reason string) string {
	reason = strings.TrimSpace(reason)
	if reason == "" {
		return shareRejectReasonEmptyModel
	}
	return reason
}

func shareReviewRejectFeishuBody(reason string, userID int64, title, shareURL string) string {
	return fmt.Sprintf("【轻羽分享审核不通过】\n原因：%s\n用户id：%d\n标题：%s\n分享链接：%s",
		strings.TrimSpace(reason), userID, title, shareURL)
}

func (s *Server) notifyShareReviewRejected(row *store.NoteShareRow, reason string) {
	if s == nil || s.Cfg == nil || row == nil {
		return
	}
	webhook := strings.TrimSpace(s.Cfg.FeishuRedemptionWebhook)
	if webhook == "" {
		log.Printf("share review reject notify skipped (empty FEISHU_REDEMPTION_WEBHOOK_URL) id=%d", row.ID)
		return
	}
	text := shareReviewRejectFeishuBody(reason, row.UserID, row.Title, s.sharePageURL(row.UserID, row.NoteID))
	if err := postFeishuText(webhook, text); err != nil {
		log.Printf("warning: share review feishu webhook failed id=%d: %v", row.ID, err)
	}
}

func (s *Server) markShareReviewRejected(row *store.NoteShareRow, reason string) {
	if s == nil || s.Store == nil || row == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	now := time.Now().UTC()
	if err := s.Store.MarkNoteShareAIResult(ctx, row.ID, false, reason, now); err != nil {
		log.Printf("share ai mark reject id=%d: %v", row.ID, err)
		return
	}
	s.notifyShareReviewRejected(row, reason)
	s.kickPlazaListCache()
}

func (s *Server) processOneShareAIReview() {
	if s == nil || s.Cfg == nil || s.Store == nil {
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
	imgs := shareReviewImageURLs(row)
	if !s.Cfg.MiniMaxConfigured() {
		s.markShareReviewRejected(row, shareRejectReasonMiniMaxNotConfigured)
		return
	}
	if shareReviewContentEmpty(row.ContentText, imgs) {
		s.markShareReviewRejected(row, shareRejectReasonEmptyContent)
		return
	}
	verdict, err := minimax.ReviewNoteShare(ctx, s.Cfg.MiniMaxBaseURL, s.Cfg.MiniMaxTokenPlanKey, s.Cfg.MiniMaxModel, row.ContentText, imgs)
	if err != nil {
		log.Printf("share ai id=%d: %v", row.ID, err)
		s.markShareReviewRejected(row, shareReviewRejectReasonFromCall(err))
		return
	}
	reason := verdict.Reason
	if !verdict.Pass {
		reason = shareReviewModelRejectReason(verdict.Reason)
	}
	markCtx, markCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer markCancel()
	if err := s.Store.MarkNoteShareAIResult(markCtx, row.ID, verdict.Pass, reason, now); err != nil {
		log.Printf("share ai mark id=%d: %v", row.ID, err)
		s.markShareReviewRejected(row, shareRejectReasonMarkFailed)
		return
	}
	if !verdict.Pass {
		s.notifyShareReviewRejected(row, reason)
	}
	s.kickPlazaListCache()
}

// KickShareWorkersOnce 创建分享后立即尝试审核。
func (s *Server) KickShareWorkersOnce() {
	go s.processOneShareAIReview()
}
