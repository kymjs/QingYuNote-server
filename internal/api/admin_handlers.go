package api

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kymjs/noteapi/internal/auth"
	"github.com/kymjs/noteapi/internal/qingyuwebdav"
	"github.com/kymjs/noteapi/internal/redemption"
	"github.com/kymjs/noteapi/internal/store"
	"github.com/kymjs/noteapi/internal/subscription"
)

type adminLoginReq struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type adminLoginResp struct {
	AccessToken string `json:"access_token"`
	ExpiresIn   int64  `json:"expires_in"`
}

func (s *Server) handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.AdminConfigured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "admin_not_configured"})
		return
	}
	ip := clientIP(r)
	ctx := r.Context()
	banned, err := s.Store.IsAdminIPBanned(ctx, ip)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	if banned {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "ip_banned"})
		return
	}
	var req adminLoginReq
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	user := strings.TrimSpace(req.Username)
	pass := strings.TrimSpace(req.Password)
	if user == "" || pass == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	if user != s.Cfg.AdminUsername || pass != s.Cfg.AdminPassword {
		justBanned, errFail := s.Store.RecordAdminLoginFailure(ctx, ip)
		if errFail != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
			return
		}
		if justBanned {
			log.Printf("admin login: IP %s permanently banned after %d consecutive failures", ip, store.AdminLoginMaxConsecutiveFailures)
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "ip_banned"})
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_credentials"})
		return
	}
	if err := s.Store.ResetAdminLoginFailures(ctx, ip); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	ttl := 24 * time.Hour
	tok, err := auth.SignAdminToken(s.Cfg.JWTSecret, ttl)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "token_failed"})
		return
	}
	writeJSON(w, http.StatusOK, adminLoginResp{
		AccessToken: tok,
		ExpiresIn:   int64(ttl.Seconds()),
	})
}

func (s *Server) adminAuth(next func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		raw = strings.TrimSpace(raw)
		if raw == "" || !auth.IsAdminToken(raw, s.Cfg.JWTSecret) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized"})
			return
		}
		next(w, r)
	}
}

type adminRechargeRecordWire struct {
	Time       string  `json:"time"`
	Channel    string  `json:"channel,omitempty"`
	AmountYuan float64 `json:"amount_yuan,omitempty"`
	GrantLabel string  `json:"grant_label,omitempty"`
}

type adminDeviceUsageWire struct {
	Platform   string `json:"platform"`
	AppVersion string `json:"app_version,omitempty"`
	LastTime   string `json:"last_time"`
}

type adminWebDAVCloudWire struct {
	Username string `json:"username"`
	Password string `json:"password"`
	BaseURL  string `json:"base_url"`
	NotesDir string `json:"notes_dir"`
}

type adminCloudServiceWire struct {
	Type   string                `json:"type"` // qingyu | webdav | none
	WebDAV *adminWebDAVCloudWire `json:"webdav,omitempty"`
}

type adminUserWire struct {
	ID                   int64                     `json:"id"`
	RegisterSource       string                    `json:"register_source"`
	Phone                *string                   `json:"phone"`
	Nickname             *string                   `json:"nickname"`
	AvatarURL            *string                   `json:"avatar_url"`
	QingyuActive         bool                      `json:"qingyu_active"`
	QingyuExpiresAt      string                    `json:"qingyu_expires_at,omitempty"`
	QingyuIsLifetime     bool                      `json:"qingyu_is_lifetime"`
	CloudService         adminCloudServiceWire     `json:"cloud_service"`
	TotalRechargeYuan    float64                   `json:"total_recharge_yuan"`
	RechargeRecords      []adminRechargeRecordWire `json:"recharge_records"`
	DeviceUsage          []adminDeviceUsageWire    `json:"device_usage"`
	InviteCount          int64                     `json:"invite_count"`
	ShareDailyLimit      int                       `json:"share_daily_limit"`
	ShareRemainingToday  int                       `json:"share_remaining_today"`
}

// 同一事务内创建用户与首条 OAuth identity 时 created_at 应几乎相同；手机号注册后再绑定第三方则 identity 更晚，仍视为验证码注册。
const adminRegisterSourceOAuthSyncWindow = 2 * time.Second

func adminRegisterSource(userCreated time.Time, prov sql.NullString, identAt sql.NullTime) string {
	if !prov.Valid || !identAt.Valid {
		return "sms"
	}
	delta := identAt.Time.Sub(userCreated)
	if delta > adminRegisterSourceOAuthSyncWindow || delta < -adminRegisterSourceOAuthSyncWindow {
		return "sms"
	}
	switch strings.ToLower(strings.TrimSpace(prov.String)) {
	case "huawei":
		return "huawei"
	case "apple":
		return "apple"
	case "wechat":
		return "wechat"
	default:
		return "sms"
	}
}

func mergeAdminMembershipHistory(
	recs []store.AdminRechargeRecordRow,
	grants []store.AdminMembershipGrantRow,
	loc *time.Location,
) []adminRechargeRecordWire {
	type item struct {
		at   time.Time
		wire adminRechargeRecordWire
	}
	items := make([]item, 0, len(recs)+len(grants))
	for _, r := range recs {
		items = append(items, item{
			at: r.CreatedAt,
			wire: adminRechargeRecordWire{
				Time:       r.CreatedAt.In(loc).Format("2006-01-02 15:04:05"),
				Channel:    r.Channel,
				AmountYuan: float64(r.AmountFen) / 100.0,
			},
		})
	}
	for _, g := range grants {
		items = append(items, item{
			at: g.CreatedAt,
			wire: adminRechargeRecordWire{
				Time:       g.CreatedAt.In(loc).Format("2006-01-02 15:04:05"),
				GrantLabel: store.FormatMembershipGrantLabel(g.Source, g.GrantDays, g.GrantMonths),
			},
		})
	}
	sort.Slice(items, func(i, j int) bool {
		return items[i].at.After(items[j].at)
	})
	out := make([]adminRechargeRecordWire, len(items))
	for i, it := range items {
		out[i] = it.wire
	}
	return out
}

func (s *Server) handleAdminListUsers(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	sortBy := strings.TrimSpace(r.URL.Query().Get("sort"))
	order := strings.TrimSpace(r.URL.Query().Get("order"))
	list, err := s.Store.ListAdminUsers(ctx, store.AdminUsersListParams{
		Page:  page,
		Sort:  sortBy,
		Order: order,
	})
	if err != nil {
		if strings.Contains(err.Error(), "invalid sort") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_sort"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	rows := list.Rows
	userIDs := make([]int64, len(rows))
	for i, row := range rows {
		userIDs[i] = row.ID
	}
	recByUser, err := s.Store.ListAdminUserRechargeRecords(ctx, userIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	grantByUser, err := s.Store.ListAdminMembershipGrantRecords(ctx, userIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	devByUser, err := s.Store.ListAdminUserDevices(ctx, userIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	syncByUser, err := s.Store.ListUserSyncSettingsByUserIDs(ctx, userIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	inviteByUser, err := s.Store.CountReferralsByInviters(ctx, userIDs)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.UTC
	}
	now := time.Now().UTC()
	shareLimits, shareUsed, err := s.Store.ListShareDailyLimitsAndUsed(ctx, userIDs, now)
	if err != nil {
		// 未跑 019 迁移时降级，避免整页不可用。
		shareLimits, shareUsed = map[int64]int{}, map[int64]int{}
	}
	out := make([]adminUserWire, 0, len(rows))
	for _, row := range rows {
		var sub *store.SubscriptionRow
		if row.ExpiresAt.Valid || row.IsLifetime {
			sub = &store.SubscriptionRow{
				UserID:     row.ID,
				ExpiresAt:  row.ExpiresAt,
				IsLifetime: row.IsLifetime,
			}
		}
		state, expYmd, life := subscription.RowToAPIState(sub, now)
		qingyuOK := state == "active" || state == "lifetime"
		recs := recByUser[row.ID]
		grants := grantByUser[row.ID]
		wireRecs := mergeAdminMembershipHistory(recs, grants, loc)
		devs := devByUser[row.ID]
		wireDevs := make([]adminDeviceUsageWire, 0, len(devs))
		for _, d := range devs {
			wireDevs = append(wireDevs, adminDeviceUsageWire{
				Platform:   d.Platform,
				AppVersion: d.AppVersion,
				LastTime:   d.LastActiveAt.In(loc).Format("2006-01-02 15:04:05"),
			})
		}
		limit := shareLimits[row.ID]
		if limit <= 0 {
			limit = store.DefaultShareDailyLimit
		}
		used := shareUsed[row.ID]
		rem := limit - used
		if rem < 0 {
			rem = 0
		}
		wire := adminUserWire{
			ID:                  row.ID,
			RegisterSource:      adminRegisterSource(row.CreatedAt, row.FirstIdentityProv, row.FirstIdentityAt),
			Phone:               strPtrOrNil(row.Phone),
			Nickname:            strPtrOrNil(row.DisplayName),
			AvatarURL:           strPtrOrNil(row.AvatarURL),
			QingyuActive:        qingyuOK,
			QingyuExpiresAt:     expYmd,
			QingyuIsLifetime:    life,
			CloudService:        adminCloudServiceFromRow(qingyuOK, syncByUser[row.ID]),
			TotalRechargeYuan:   float64(row.TotalRechargeFen) / 100.0,
			RechargeRecords:     wireRecs,
			DeviceUsage:         wireDevs,
			InviteCount:         inviteByUser[row.ID],
			ShareDailyLimit:     limit,
			ShareRemainingToday: rem,
		}
		out = append(out, wire)
	}
	activeToday, err := s.Store.CountAdminUsersActiveToday(ctx, now)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"users":        out,
		"total":        list.Total,
		"active_today": activeToday,
		"page":         normalizeAdminUsersPage(page),
		"page_size":    store.AdminUsersPageSize,
	})
}

func adminCloudServiceFromRow(qingyuSubscriptionOK bool, sync store.UserSyncSettingsRow) adminCloudServiceWire {
	if !sync.Enabled {
		return adminCloudServiceWire{Type: "none"}
	}
	switch strings.TrimSpace(sync.SyncProvider) {
	case "qingyu_cloud":
		if qingyuSubscriptionOK {
			return adminCloudServiceWire{Type: "qingyu"}
		}
		return adminCloudServiceWire{Type: "none"}
	case "webdav":
		baseURL := ""
		if sync.BaseURL.Valid {
			baseURL = strings.TrimSpace(sync.BaseURL.String)
		}
		if baseURL == "" {
			return adminCloudServiceWire{Type: "none"}
		}
		username := ""
		if sync.Username.Valid {
			username = sync.Username.String
		}
		password := ""
		if sync.Password.Valid {
			password = sync.Password.String
		}
		notesDir := ""
		if sync.NotesDir.Valid {
			notesDir = sync.NotesDir.String
		}
		return adminCloudServiceWire{
			Type: "webdav",
			WebDAV: &adminWebDAVCloudWire{
				Username: username,
				Password: password,
				BaseURL:  baseURL,
				NotesDir: notesDir,
			},
		}
	default:
		return adminCloudServiceWire{Type: "none"}
	}
}

func normalizeAdminUsersPage(page int) int {
	if page < 1 {
		return 1
	}
	return page
}

type adminCreateRedemptionReq struct {
	PlanID string `json:"plan_id"`
	Count  int    `json:"count"`
}

type adminRedemptionCodeWire struct {
	Code string `json:"code"`
}

type adminCreateRedemptionResp struct {
	PlanID string                    `json:"plan_id"`
	Codes  []adminRedemptionCodeWire `json:"codes"`
}

func validRedemptionPlan(p string) bool {
	switch strings.TrimSpace(p) {
	case "monthly", "half_year", "yearly", "lifetime_vip":
		return true
	default:
		return false
	}
}

func newRandomRedemptionCode() (plain, hash string, err error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	plain = "QY-" + strings.ToUpper(hex.EncodeToString(b))
	h := redemption.HashNormalized(redemption.NormalizeCode(plain))
	return plain, h, nil
}

func planTitleCN(plan string) string {
	switch plan {
	case "monthly":
		return "月卡"
	case "half_year":
		return "半年卡"
	case "yearly":
		return "年卡"
	case "lifetime_vip":
		return "终身 VIP"
	default:
		return plan
	}
}

func feishuRedemptionBody(plan, code string) string {
	return fmt.Sprintf("【轻羽云兑换码】\n类型：%s\n兑换码：%s\n打开APP->点击头像->兑换码，输入兑换使用",
		planTitleCN(plan), code)
}

type feishuTextPayload struct {
	MsgType string `json:"msg_type"`
	Content struct {
		Text string `json:"text"`
	} `json:"content"`
}

func postFeishuText(webhookURL, text string) error {
	var p feishuTextPayload
	p.MsgType = "text"
	p.Content.Text = text
	body, err := json.Marshal(p)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("http %d", resp.StatusCode)
	}
	return nil
}

func (s *Server) handleAdminCreateRedemptionCodes(w http.ResponseWriter, r *http.Request) {
	if !s.Cfg.RedemptionIssueConfigured() {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "redemption_issue_not_configured"})
		return
	}
	var req adminCreateRedemptionReq
	if err := readJSON(r, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	plan := strings.TrimSpace(req.PlanID)
	if !validRedemptionPlan(plan) || req.Count < 1 || req.Count > 100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	ctx := r.Context()
	webhook := strings.TrimSpace(s.Cfg.FeishuRedemptionWebhook)
	codes := make([]adminRedemptionCodeWire, 0, req.Count)
	for i := 0; i < req.Count; i++ {
		plain, hash, errGen := newRandomRedemptionCode()
		if errGen != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "code_gen_failed"})
			return
		}
		if err := s.Store.InsertRedemptionCode(ctx, plan, hash); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
			return
		}
		codes = append(codes, adminRedemptionCodeWire{Code: plain})
		if webhook != "" {
			if err := postFeishuText(webhook, feishuRedemptionBody(plan, plain)); err != nil {
				log.Printf("warning: feishu webhook failed for code ending …%s: %v", plain[len(plain)-4:], err)
			}
		}
	}
	writeJSON(w, http.StatusOK, adminCreateRedemptionResp{PlanID: plan, Codes: codes})
}

const adminDefaultPasswordHash = "$2a$10$URwavndXJnkQhbmoRw4u7eEGeg2l9FuuDQDfSwfPeafvmB7kQ5uD6"

func (s *Server) handleAdminCreateUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64  `json:"user_id"`
		Phone  string `json:"phone"`
	}
	if err := readJSON(r, &req); err != nil || req.UserID <= 0 || strings.TrimSpace(req.Phone) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if len(phone) != 11 || phone[0] != '1' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_phone"})
		return
	}
	ctx := r.Context()
	err := s.Store.AdminCreateUser(ctx, req.UserID, phone, adminDefaultPasswordHash)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrUserIDExists):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "user_id_exists"})
		case errors.Is(err, store.ErrPhoneAlreadyRegistered):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "phone_already_registered"})
		default:
			if err.Error() == "invalid_phone" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_phone"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		}
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminSetUserPhone(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64  `json:"user_id"`
		Phone  string `json:"phone"`
	}
	if err := readJSON(r, &req); err != nil || req.UserID <= 0 || strings.TrimSpace(req.Phone) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	phone := strings.TrimSpace(req.Phone)
	if len(phone) != 11 || phone[0] != '1' {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_phone"})
		return
	}
	ctx := r.Context()
	if err := s.Store.SetUserPhone(ctx, req.UserID, phone); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminResetUserPassword(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if err := readJSON(r, &req); err != nil || req.UserID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	ctx := r.Context()
	if err := s.Store.ResetUserPassword(ctx, req.UserID, adminDefaultPasswordHash); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminDeleteUser(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID int64 `json:"user_id"`
	}
	if err := readJSON(r, &req); err != nil || req.UserID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	ctx := r.Context()
	if err := s.Store.DeleteUser(ctx, req.UserID); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdminChangeUserID(w http.ResponseWriter, r *http.Request) {
	var req struct {
		UserID    int64 `json:"user_id"`
		NewUserID int64 `json:"new_user_id"`
	}
	if err := readJSON(r, &req); err != nil || req.UserID <= 0 || req.NewUserID <= 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
		return
	}
	if req.UserID == req.NewUserID {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "same_user_id"})
		return
	}

	ctx := r.Context()
	oldDir := store.QingyuNotesDirForAuthenticatedUser(req.UserID)
	newDir := store.QingyuNotesDirForAuthenticatedUser(req.NewUserID)
	moved := false
	if s.Cfg.QingyuWebDAVConfigured() {
		err := qingyuwebdav.MoveNotesDir(ctx, s.Cfg.QingyuWebDAVBaseURL, s.Cfg.QingyuWebDAVUsername, s.Cfg.QingyuWebDAVPassword, oldDir, newDir)
		if err != nil {
			log.Printf("admin change-id webdav move failed old=%d new=%d: %v", req.UserID, req.NewUserID, err)
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": "qingyu_folder_move_failed"})
			return
		}
		moved = true
	}

	err := s.Store.ChangeUserID(ctx, req.UserID, req.NewUserID)
	if err != nil {
		if moved {
			if rbErr := qingyuwebdav.MoveNotesDir(ctx, s.Cfg.QingyuWebDAVBaseURL, s.Cfg.QingyuWebDAVUsername, s.Cfg.QingyuWebDAVPassword, newDir, oldDir); rbErr != nil {
				log.Printf("admin change-id webdav rollback failed old=%d new=%d: %v", req.UserID, req.NewUserID, rbErr)
			}
		}
		switch {
		case errors.Is(err, store.ErrSameUserID):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "same_user_id"})
		case errors.Is(err, store.ErrUserNotFound):
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_not_found"})
		case errors.Is(err, store.ErrUserIDExists):
			writeJSON(w, http.StatusConflict, map[string]string{"error": "user_id_exists"})
		default:
			if err.Error() == "invalid_user_id" {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_body"})
				return
			}
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "db_failed"})
		}
		return
	}

	s.qingyuGuard.invalidate(req.UserID)
	s.qingyuGuard.invalidate(req.NewUserID)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}
