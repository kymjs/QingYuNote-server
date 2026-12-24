package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

const (
	NoteShareStatusPending   = "pending"
	NoteShareStatusApproved  = "approved"
	NoteShareStatusRejected  = "rejected"
	NoteShareStatusTakenDown = "taken_down"
	// NoteShareStatusReused 表示正文变动不超过阈值，跳过 MiniMax，沿用上一轮审核结论。
	NoteShareStatusReused = "reused"

	// ShareReviewReuseMaxRunes 已审分享再次提交时，允许跳过复审的最大字符变动。
	ShareReviewReuseMaxRunes = 10

	NoteShareRenderQueued    = "queued"
	NoteShareRenderRendering = "rendering"
	NoteShareRenderReady     = "ready"
	NoteShareRenderFailed    = "failed"

	DefaultShareDailyLimit = 10
)

var (
	ErrNoteShareNotFound = errors.New("note_share_not_found")
	ErrNoteShareQuota    = errors.New("share_quota_exceeded")
)

// NoteShareAsset 快照内嵌图。
type NoteShareAsset struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	SHA256 string `json:"sha256,omitempty"`
	Width  int    `json:"w,omitempty"`
	Height int    `json:"h,omitempty"`
}

// NoteShareRow 网页分享快照行。
type NoteShareRow struct {
	ID              int64
	UserID          int64
	NoteID          string
	Title           string
	ContentMD       string
	ContentText     string
	AssetsJSON      string
	CardImageURL    sql.NullString
	CardImageKey    sql.NullString
	AuthorName      string
	AuthorAvatarURL string
	Status          string
	RenderStatus    string
	RenderAttempts  int
	AIPass          sql.NullBool
	AIReason        string
	AIReviewedAt    sql.NullTime
	ViewCount       int64
	AllowRepost     bool
	SchemaVersion   int
	RenderTheme     string
	SharedAt        time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
	NoteType        int
	PayloadJSON     string
	PlazaRankedAt   sql.NullTime
	RepostCount     int64
}

func (r NoteShareRow) Assets() ([]NoteShareAsset, error) {
	raw := strings.TrimSpace(r.AssetsJSON)
	if raw == "" || raw == "null" {
		return nil, nil
	}
	var out []NoteShareAsset
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// UpsertNoteShareInput 创建或覆盖分享快照（不重置 view_count）。
type UpsertNoteShareInput struct {
	UserID          int64
	NoteID          string
	Title           string
	ContentMD       string
	ContentText     string
	AssetsJSON      string
	AuthorName      string
	AuthorAvatarURL string
	NoteType        int
	PayloadJSON     string
	UpdateRank      bool
	// SyncUpdate 为 true 时表示云同步覆盖快照：审核相关正文未变则保留原审核结论。
	SyncUpdate bool
	Now        time.Time
}

// UpsertNoteShare 覆盖同一 user_id+note_id；默认重置为 pending/queued，保留 view_count。
// SyncUpdate 且审核指纹未变时，保留原 status / AI 结论，避免广场详情在复审窗口被当成下架。
// 已审核且正文变动不超过 ShareReviewReuseMaxRunes、附件未变时，写入 reused 并沿用上一轮结论。
func (s *Store) UpsertNoteShare(ctx context.Context, in UpsertNoteShareInput) (*NoteShareRow, error) {
	noteID := strings.TrimSpace(in.NoteID)
	if in.UserID <= 0 || noteID == "" {
		return nil, fmt.Errorf("invalid_share_identity")
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now().UTC()
	}
	assets := strings.TrimSpace(in.AssetsJSON)
	if assets == "" {
		assets = "[]"
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = "无标题"
	}
	author := strings.TrimSpace(in.AuthorName)
	if author == "" {
		author = "轻羽云笔记用户"
	}
	noteType := in.NoteType
	if noteType <= 0 {
		noteType = 1
	}
	payload := strings.TrimSpace(in.PayloadJSON)
	if payload == "" {
		payload = "{}"
	}
	existing, gerr := s.GetNoteShareByUserNote(ctx, in.UserID, noteID)
	if gerr != nil && !errors.Is(gerr, ErrNoteShareNotFound) {
		return nil, gerr
	}
	if in.SyncUpdate && existing != nil && existing.Status != NoteShareStatusTakenDown &&
		shareReviewFingerprint(existing.Title, existing.ContentMD, existing.ContentText, existing.AssetsJSON, existing.NoteType, existing.PayloadJSON) ==
			shareReviewFingerprint(title, in.ContentMD, in.ContentText, assets, noteType, payload) &&
		existing.PreviouslyReviewed() {
		_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET title = ?, content_md = ?, content_text = ?, assets_json = ?,
    author_name = ?, author_avatar_url = ?, note_type = ?, payload_json = ?, updated_at = ?
WHERE user_id = ? AND note_id = ?`,
			title, in.ContentMD, in.ContentText, assets,
			author, strings.TrimSpace(in.AuthorAvatarURL), noteType, payload, now,
			in.UserID, noteID)
		if err != nil {
			return nil, err
		}
		return s.GetNoteShareByUserNote(ctx, in.UserID, noteID)
	}
	if shareReviewCanReuse(existing, title, in.ContentMD, in.ContentText, assets, noteType) {
		passInt := 0
		if existing.ReviewPassed() {
			passInt = 1
		}
		reviewedAt := existing.AIReviewedAt
		if !reviewedAt.Valid {
			reviewedAt = sql.NullTime{Time: now, Valid: true}
		}
		if in.UpdateRank {
			_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET title = ?, content_md = ?, content_text = ?, assets_json = ?,
    author_name = ?, author_avatar_url = ?, note_type = ?, payload_json = ?,
    status = ?, ai_pass = ?, ai_reason = ?, ai_reviewed_at = ?,
    shared_at = ?, plaza_ranked_at = ?, updated_at = ?
WHERE user_id = ? AND note_id = ?`,
				title, in.ContentMD, in.ContentText, assets,
				author, strings.TrimSpace(in.AuthorAvatarURL), noteType, payload,
				NoteShareStatusReused, passInt, existing.AIReason, reviewedAt.Time,
				now, now, now,
				in.UserID, noteID)
			if err != nil {
				return nil, err
			}
		} else {
			_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET title = ?, content_md = ?, content_text = ?, assets_json = ?,
    author_name = ?, author_avatar_url = ?, note_type = ?, payload_json = ?,
    status = ?, ai_pass = ?, ai_reason = ?, ai_reviewed_at = ?, updated_at = ?
WHERE user_id = ? AND note_id = ?`,
				title, in.ContentMD, in.ContentText, assets,
				author, strings.TrimSpace(in.AuthorAvatarURL), noteType, payload,
				NoteShareStatusReused, passInt, existing.AIReason, reviewedAt.Time, now,
				in.UserID, noteID)
			if err != nil {
				return nil, err
			}
		}
		return s.GetNoteShareByUserNote(ctx, in.UserID, noteID)
	}
	var plaza any
	if in.UpdateRank {
		plaza = now
	}
	q := `
INSERT INTO note_shares (
  user_id, note_id, title, content_md, content_text, assets_json,
  author_name, author_avatar_url, status, render_status, render_attempts,
  ai_pass, ai_reason, ai_reviewed_at, view_count, allow_repost, schema_version, render_theme,
  shared_at, created_at, updated_at, card_image_url, card_image_key,
  note_type, payload_json, plaza_ranked_at, repost_count
) VALUES (
  ?, ?, ?, ?, ?, ?,
  ?, ?, ?, ?, 0,
  NULL, '', NULL, 0, 1, 1, 'qingyu_light',
  ?, ?, ?, NULL, NULL,
  ?, ?, ?, 0
)
ON DUPLICATE KEY UPDATE
  title = VALUES(title),
  content_md = VALUES(content_md),
  content_text = VALUES(content_text),
  assets_json = VALUES(assets_json),
  author_name = VALUES(author_name),
  author_avatar_url = VALUES(author_avatar_url),
  status = VALUES(status),
  render_status = VALUES(render_status),
  render_attempts = 0,
  ai_pass = NULL,
  ai_reason = '',
  ai_reviewed_at = NULL,
  card_image_url = NULL,
  card_image_key = NULL,
  allow_repost = 1,
  schema_version = 1,
  render_theme = 'qingyu_light',
  note_type = VALUES(note_type),
  payload_json = VALUES(payload_json),
  shared_at = IF(VALUES(plaza_ranked_at) IS NULL, shared_at, VALUES(shared_at)),
  plaza_ranked_at = IF(VALUES(plaza_ranked_at) IS NULL, plaza_ranked_at, VALUES(plaza_ranked_at)),
  updated_at = VALUES(updated_at)`
	_, err := s.DB.ExecContext(ctx, q,
		in.UserID, noteID, title, in.ContentMD, in.ContentText, assets,
		author, strings.TrimSpace(in.AuthorAvatarURL),
		NoteShareStatusPending, NoteShareRenderReady, // 公开页 Markdown 直出，无需截图出图
		now, now, now,
		noteType, payload, plaza,
	)
	if err != nil {
		return nil, err
	}
	return s.GetNoteShareByUserNote(ctx, in.UserID, noteID)
}

func noteShareSelectCols() string {
	return `id, user_id, note_id, title, content_md, content_text, assets_json,
		card_image_url, card_image_key, author_name, author_avatar_url,
		status, render_status, render_attempts, ai_pass, ai_reason, ai_reviewed_at,
		view_count, allow_repost, schema_version, render_theme,
		shared_at, created_at, updated_at,
		IFNULL(note_type, 1), IFNULL(payload_json, '{}'), plaza_ranked_at, IFNULL(repost_count, 0)`
}

func scanNoteShare(scanner interface {
	Scan(dest ...any) error
}) (*NoteShareRow, error) {
	var r NoteShareRow
	var allow int
	err := scanner.Scan(
		&r.ID, &r.UserID, &r.NoteID, &r.Title, &r.ContentMD, &r.ContentText, &r.AssetsJSON,
		&r.CardImageURL, &r.CardImageKey, &r.AuthorName, &r.AuthorAvatarURL,
		&r.Status, &r.RenderStatus, &r.RenderAttempts, &r.AIPass, &r.AIReason, &r.AIReviewedAt,
		&r.ViewCount, &allow, &r.SchemaVersion, &r.RenderTheme,
		&r.SharedAt, &r.CreatedAt, &r.UpdatedAt,
		&r.NoteType, &r.PayloadJSON, &r.PlazaRankedAt, &r.RepostCount,
	)
	if err != nil {
		return nil, err
	}
	r.AllowRepost = allow != 0
	return &r, nil
}

// PreviouslyReviewed 表示该分享已经有过审核结论，可供小改动复用。
func (r *NoteShareRow) PreviouslyReviewed() bool {
	if r == nil {
		return false
	}
	switch r.Status {
	case NoteShareStatusApproved, NoteShareStatusRejected, NoteShareStatusReused:
		return true
	default:
		return false
	}
}

// ReviewPassed 对外可见：已通过，或复用且上一轮通过。
func (r *NoteShareRow) ReviewPassed() bool {
	if r == nil {
		return false
	}
	if r.Status == NoteShareStatusApproved {
		return true
	}
	return r.Status == NoteShareStatusReused && r.AIPass.Valid && r.AIPass.Bool
}

func noteSharePublicPassSQL() string {
	return `(status = '` + NoteShareStatusApproved + `' OR (status = '` + NoteShareStatusReused + `' AND ai_pass = 1))`
}

func (s *Store) GetNoteShareByUserNote(ctx context.Context, userID int64, noteID string) (*NoteShareRow, error) {
	q := `SELECT ` + noteShareSelectCols() + ` FROM note_shares WHERE user_id = ? AND note_id = ? LIMIT 1`
	row := s.DB.QueryRowContext(ctx, q, userID, strings.TrimSpace(noteID))
	r, err := scanNoteShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoteShareNotFound
	}
	return r, err
}

func (s *Store) GetNoteShareByID(ctx context.Context, id int64) (*NoteShareRow, error) {
	q := `SELECT ` + noteShareSelectCols() + ` FROM note_shares WHERE id = ? LIMIT 1`
	row := s.DB.QueryRowContext(ctx, q, id)
	r, err := scanNoteShare(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoteShareNotFound
	}
	return r, err
}

// ClaimNoteShareForRender 抢占一条待渲染任务。
func (s *Store) ClaimNoteShareForRender(ctx context.Context, now time.Time, maxAttempts int) (*NoteShareRow, error) {
	if maxAttempts <= 0 {
		maxAttempts = 3
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	q := `SELECT id FROM note_shares
		WHERE render_status IN (?, ?) AND render_attempts < ? AND status = ?
		ORDER BY updated_at ASC LIMIT 1 FOR UPDATE`
	var id int64
	err = tx.QueryRowContext(ctx, q, NoteShareRenderQueued, NoteShareRenderFailed, maxAttempts, NoteShareStatusPending).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
UPDATE note_shares
SET render_status = ?, render_attempts = render_attempts + 1, updated_at = ?
WHERE id = ?`, NoteShareRenderRendering, now, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetNoteShareByID(ctx, id)
}

// ClaimNoteShareForAIReview 抢占一条待审任务（Markdown 直出后不再依赖长图）。
func (s *Store) ClaimNoteShareForAIReview(ctx context.Context, now time.Time) (*NoteShareRow, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	q := `SELECT id FROM note_shares
		WHERE status = ? AND ai_reviewed_at IS NULL
		ORDER BY updated_at ASC LIMIT 1 FOR UPDATE`
	var id int64
	err = tx.QueryRowContext(ctx, q, NoteShareStatusPending).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	// 先写 updated_at 避免多 worker 抢同一行；正式结论在 MarkNoteShareAIResult。
	_, err = tx.ExecContext(ctx, `UPDATE note_shares SET updated_at = ? WHERE id = ?`, now, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetNoteShareByID(ctx, id)
}

func (s *Store) MarkNoteShareRenderResult(ctx context.Context, id int64, ready bool, imageURL, imageKey, failReason string, now time.Time) error {
	if ready {
		_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET render_status = ?, card_image_url = ?, card_image_key = ?, updated_at = ?
WHERE id = ?`, NoteShareRenderReady, imageURL, imageKey, now, id)
		return err
	}
	reason := strings.TrimSpace(failReason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET render_status = ?, ai_reason = ?, updated_at = ?
WHERE id = ?`, NoteShareRenderFailed, reason, now, id)
	return err
}

func (s *Store) MarkNoteShareRenderExhausted(ctx context.Context, id int64, reason string, now time.Time) error {
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET status = ?, render_status = ?, ai_pass = 0, ai_reason = ?, ai_reviewed_at = ?, updated_at = ?
WHERE id = ?`, NoteShareStatusRejected, NoteShareRenderFailed, reason, now, now, id)
	return err
}

func (s *Store) MarkNoteShareAIResult(ctx context.Context, id int64, pass bool, reason string, now time.Time) error {
	status := NoteShareStatusApproved
	if !pass {
		status = NoteShareStatusRejected
	}
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	passInt := 0
	if pass {
		passInt = 1
	}
	_, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET status = ?, ai_pass = ?, ai_reason = ?, ai_reviewed_at = ?, updated_at = ?
WHERE id = ?`, status, passInt, reason, now, now, id)
	return err
}

// ListPendingNoteShares 返回仍处于 pending 的分享，供启动时统一拒审。
func (s *Store) ListPendingNoteShares(ctx context.Context) ([]NoteShareRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+noteShareSelectCols()+` FROM note_shares WHERE status = ? ORDER BY id ASC`, NoteShareStatusPending)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NoteShareRow
	for rows.Next() {
		r, scanErr := scanNoteShare(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		out = append(out, *r)
	}
	return out, rows.Err()
}

// RejectPendingNoteShares 将全部 pending 分享标为审核不通过。
func (s *Store) RejectPendingNoteShares(ctx context.Context, reason string, now time.Time) (int64, error) {
	reason = strings.TrimSpace(reason)
	if len(reason) > 500 {
		reason = reason[:500]
	}
	res, err := s.DB.ExecContext(ctx, `
UPDATE note_shares
SET status = ?, ai_pass = 0, ai_reason = ?, ai_reviewed_at = ?, updated_at = ?
WHERE status = ?`, NoteShareStatusRejected, reason, now, now, NoteShareStatusPending)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) TakeDownNoteShare(ctx context.Context, userID int64, noteID string, now time.Time) error {
	res, err := s.DB.ExecContext(ctx, `
UPDATE note_shares SET status = ?, updated_at = ?
WHERE user_id = ? AND note_id = ?`, NoteShareStatusTakenDown, now, userID, strings.TrimSpace(noteID))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoteShareNotFound
	}
	return nil
}

// SetNoteShareReview 人工审核：pass=true → approved；pass=false → rejected。
func (s *Store) SetNoteShareReview(ctx context.Context, userID int64, noteID string, pass bool, now time.Time) error {
	status := NoteShareStatusRejected
	if pass {
		status = NoteShareStatusApproved
	}
	res, err := s.DB.ExecContext(ctx, `
UPDATE note_shares SET status = ?, updated_at = ?
WHERE user_id = ? AND note_id = ?`, status, now, userID, strings.TrimSpace(noteID))
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrNoteShareNotFound
	}
	return nil
}

// TryConsumeShareQuota 同日同笔记已占额则返回 already=true 且不报错；否则在未超限时插入占额行。
func (s *Store) TryConsumeShareQuota(ctx context.Context, userID int64, noteID string, day time.Time, limit int) (already bool, remaining int, err error) {
	if limit <= 0 {
		limit = DefaultShareDailyLimit
	}
	noteID = strings.TrimSpace(noteID)
	loc, locErr := time.LoadLocation("Asia/Shanghai")
	if locErr != nil {
		loc = time.UTC
	}
	local := day.In(loc)
	dayStr := local.Format("2006-01-02")
	now := time.Now().UTC()

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	var exists int
	err = tx.QueryRowContext(ctx, `
SELECT COUNT(*) FROM note_share_quota_days WHERE user_id = ? AND day = ? AND note_id = ?`,
		userID, dayStr, noteID).Scan(&exists)
	if err != nil {
		return false, 0, err
	}
	var used int
	err = tx.QueryRowContext(ctx, `
SELECT COUNT(*) FROM note_share_quota_days WHERE user_id = ? AND day = ?`, userID, dayStr).Scan(&used)
	if err != nil {
		return false, 0, err
	}
	if exists > 0 {
		if err := tx.Commit(); err != nil {
			return false, 0, err
		}
		rem := limit - used
		if rem < 0 {
			rem = 0
		}
		return true, rem, nil
	}
	if used >= limit {
		return false, 0, ErrNoteShareQuota
	}
	_, err = tx.ExecContext(ctx, `
INSERT INTO note_share_quota_days (user_id, day, note_id, created_at) VALUES (?, ?, ?, ?)`,
		userID, dayStr, noteID, now)
	if err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	rem := limit - used - 1
	if rem < 0 {
		rem = 0
	}
	return false, rem, nil
}

func (s *Store) GetShareDailyLimit(ctx context.Context, userID int64) (int, error) {
	var lim sql.NullInt64
	err := s.DB.QueryRowContext(ctx, `SELECT share_daily_limit FROM users WHERE id = ?`, userID).Scan(&lim)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrUserNotFound
	}
	if err != nil {
		return 0, err
	}
	if !lim.Valid || lim.Int64 <= 0 {
		return DefaultShareDailyLimit, nil
	}
	return int(lim.Int64), nil
}

func (s *Store) SetShareDailyLimit(ctx context.Context, userID int64, limit int) error {
	if limit < 0 {
		limit = 0
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE users SET share_daily_limit = ?, updated_at = ? WHERE id = ?`,
		limit, time.Now().UTC(), userID)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return ErrUserNotFound
	}
	return nil
}

func (s *Store) CountShareQuotaUsedOnDay(ctx context.Context, userID int64, day time.Time) (int, error) {
	loc, err := time.LoadLocation("Asia/Shanghai")
	if err != nil {
		loc = time.UTC
	}
	dayStr := day.In(loc).Format("2006-01-02")
	var n int
	err = s.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM note_share_quota_days WHERE user_id = ? AND day = ?`, userID, dayStr).Scan(&n)
	return n, err
}

// ListShareDailyLimitsAndUsed 批量取可分享数与当日已用篇数。
func (s *Store) ListShareDailyLimitsAndUsed(ctx context.Context, userIDs []int64, day time.Time) (limits map[int64]int, used map[int64]int, err error) {
	limits = map[int64]int{}
	used = map[int64]int{}
	if len(userIDs) == 0 {
		return limits, used, nil
	}
	loc, locErr := time.LoadLocation("Asia/Shanghai")
	if locErr != nil {
		loc = time.UTC
	}
	dayStr := day.In(loc).Format("2006-01-02")

	uniq := uniqueInt64(userIDs)
	ph, args := int64Placeholders(uniq)
	rows, err := s.DB.QueryContext(ctx, `SELECT id, share_daily_limit FROM users WHERE id IN (`+ph+`)`, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var lim int
		if err := rows.Scan(&id, &lim); err != nil {
			return nil, nil, err
		}
		if lim <= 0 {
			lim = DefaultShareDailyLimit
		}
		limits[id] = lim
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	q2 := `SELECT user_id, COUNT(*) FROM note_share_quota_days WHERE day = ? AND user_id IN (` + ph + `) GROUP BY user_id`
	args2 := append([]any{dayStr}, args...)
	rows2, err := s.DB.QueryContext(ctx, q2, args2...)
	if err != nil {
		return nil, nil, err
	}
	defer rows2.Close()
	for rows2.Next() {
		var id int64
		var n int
		if err := rows2.Scan(&id, &n); err != nil {
			return nil, nil, err
		}
		used[id] = n
	}
	return limits, used, rows2.Err()
}

func uniqueInt64(ids []int64) []int64 {
	seen := map[int64]struct{}{}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func int64Placeholders(ids []int64) (string, []any) {
	ph := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	return strings.Join(ph, ","), args
}

// TryIncrementShareView 同 share+ip 在同一分钟窗仅计 1 次；仅当 status=approved 时应由调用方调用。
func (s *Store) TryIncrementShareView(ctx context.Context, shareID int64, ipHash string, now time.Time) (counted bool, viewCount int64, err error) {
	ipHash = strings.TrimSpace(ipHash)
	if shareID <= 0 || ipHash == "" {
		return false, 0, fmt.Errorf("invalid_view_args")
	}
	loc, locErr := time.LoadLocation("Asia/Shanghai")
	if locErr != nil {
		loc = time.UTC
	}
	local := now.In(loc)
	window := time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), local.Minute(), 0, 0, loc).UTC()

	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, 0, err
	}
	defer func() { _ = tx.Rollback() }()

	_, err = tx.ExecContext(ctx, `
INSERT INTO note_share_view_hits (share_id, ip_hash, window_start, created_at)
VALUES (?, ?, ?, ?)`, shareID, ipHash, window, now.UTC())
	if err != nil {
		if isMySQLDuplicate(err) {
			var vc int64
			_ = tx.QueryRowContext(ctx, `SELECT view_count FROM note_shares WHERE id = ?`, shareID).Scan(&vc)
			_ = tx.Rollback()
			return false, vc, nil
		}
		return false, 0, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE note_shares SET view_count = view_count + 1, updated_at = ? WHERE id = ?`, now.UTC(), shareID)
	if err != nil {
		return false, 0, err
	}
	var vc int64
	if err := tx.QueryRowContext(ctx, `SELECT view_count FROM note_shares WHERE id = ?`, shareID).Scan(&vc); err != nil {
		return false, 0, err
	}
	if err := tx.Commit(); err != nil {
		return false, 0, err
	}
	return true, vc, nil
}

func isMySQLDuplicate(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate") || strings.Contains(msg, "1062")
}

// AdminNoteShareListParams 管理后台分享列表。
type AdminNoteShareListParams struct {
	Page     int
	PageSize int
	Query    string
	UserID   int64
	NoteID   string
	Status   string
	From     *time.Time
	To       *time.Time
}

type AdminNoteShareListResult struct {
	Rows  []NoteShareRow
	Total int64
}

const AdminNoteSharesPageSize = 50

func (s *Store) ListAdminNoteShares(ctx context.Context, p AdminNoteShareListParams) (AdminNoteShareListResult, error) {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize <= 0 || p.PageSize > 100 {
		p.PageSize = AdminNoteSharesPageSize
	}
	where := []string{"1=1"}
	args := []any{}
	if p.UserID > 0 {
		where = append(where, "user_id = ?")
		args = append(args, p.UserID)
	}
	if nid := strings.TrimSpace(p.NoteID); nid != "" {
		where = append(where, "note_id = ?")
		args = append(args, nid)
	}
	if st := strings.TrimSpace(p.Status); st != "" {
		if st == "not_approved" {
			where = append(where, "NOT "+noteSharePublicPassSQL())
		} else if st == NoteShareStatusApproved {
			where = append(where, noteSharePublicPassSQL())
		} else {
			where = append(where, "status = ?")
			args = append(args, st)
		}
	}
	if p.From != nil {
		where = append(where, "shared_at >= ?")
		args = append(args, p.From.UTC())
	}
	if p.To != nil {
		where = append(where, "shared_at < ?")
		args = append(args, p.To.UTC())
	}
	if q := strings.TrimSpace(p.Query); q != "" {
		like := "%" + q + "%"
		where = append(where, "(title LIKE ? OR content_text LIKE ? OR note_id LIKE ? OR CAST(user_id AS CHAR) LIKE ?)")
		args = append(args, like, like, like, like)
	}
	wsql := strings.Join(where, " AND ")
	var total int64
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM note_shares WHERE `+wsql, args...).Scan(&total); err != nil {
		return AdminNoteShareListResult{}, err
	}
	offset := (p.Page - 1) * p.PageSize
	q := `SELECT ` + noteShareSelectCols() + ` FROM note_shares WHERE ` + wsql + ` ORDER BY shared_at DESC LIMIT ? OFFSET ?`
	args2 := append(append([]any{}, args...), p.PageSize, offset)
	rows, err := s.DB.QueryContext(ctx, q, args2...)
	if err != nil {
		return AdminNoteShareListResult{}, err
	}
	defer rows.Close()
	var out []NoteShareRow
	for rows.Next() {
		r, err := scanNoteShare(rows)
		if err != nil {
			return AdminNoteShareListResult{}, err
		}
		out = append(out, *r)
	}
	return AdminNoteShareListResult{Rows: out, Total: total}, rows.Err()
}

const PlazaShareLimit = 100

// PlazaShareListExcerptChars 广场列表摘要截取长度，避免把 MEDIUMTEXT 正文整列拉出。
const PlazaShareListExcerptChars = 800

// ListPlazaShares 当前上架且已进入广场排序的最近 100 条（列表字段，不含正文/payload）。
func (s *Store) ListPlazaShares(ctx context.Context, limit int) ([]NoteShareRow, error) {
	if limit <= 0 || limit > PlazaShareLimit {
		limit = PlazaShareLimit
	}
	q := `SELECT user_id, note_id, title, LEFT(IFNULL(content_text, ''), ?), IFNULL(assets_json, '[]'),
		author_name, author_avatar_url, shared_at, plaza_ranked_at,
		IFNULL(note_type, 1), IFNULL(view_count, 0)
FROM note_shares
WHERE ` + noteSharePublicPassSQL() + ` AND plaza_ranked_at IS NOT NULL
ORDER BY plaza_ranked_at DESC LIMIT ?`
	rows, err := s.DB.QueryContext(ctx, q, PlazaShareListExcerptChars, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []NoteShareRow
	for rows.Next() {
		var r NoteShareRow
		if err := rows.Scan(
			&r.UserID, &r.NoteID, &r.Title, &r.ContentText, &r.AssetsJSON,
			&r.AuthorName, &r.AuthorAvatarURL, &r.SharedAt, &r.PlazaRankedAt,
			&r.NoteType, &r.ViewCount,
		); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) ListUserNoteShareIDs(ctx context.Context, userID int64) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `
SELECT note_id FROM note_shares
WHERE user_id = ? AND status <> ? AND plaza_ranked_at IS NOT NULL`, userID, NoteShareStatusTakenDown)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

func (s *Store) TakeDownSharesForExpiredMembers(ctx context.Context, now time.Time) (int64, error) {
	res, err := s.DB.ExecContext(ctx, `
UPDATE note_shares ns
LEFT JOIN subscriptions sub ON sub.user_id = ns.user_id
SET ns.status = ?, ns.updated_at = ?
WHERE ns.status <> ?
  AND (
    sub.user_id IS NULL
    OR (sub.is_lifetime = 0 AND (sub.expires_at IS NULL OR DATE(sub.expires_at) < DATE(?)))
  )`, NoteShareStatusTakenDown, now.UTC(), NoteShareStatusTakenDown, now.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *Store) HasNoteShareRepost(ctx context.Context, userID, shareID int64) (bool, error) {
	var n int
	err := s.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM note_share_reposts WHERE user_id = ? AND share_id = ?`, userID, shareID).Scan(&n)
	return n > 0, err
}

func (s *Store) InsertNoteShareRepost(ctx context.Context, userID, shareID int64, createdNoteID string, now time.Time) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	_, err = tx.ExecContext(ctx, `
INSERT INTO note_share_reposts (user_id, share_id, created_note_id, created_at)
VALUES (?, ?, ?, ?)`, userID, shareID, strings.TrimSpace(createdNoteID), now.UTC())
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
UPDATE note_shares SET repost_count = repost_count + 1, updated_at = ? WHERE id = ?`, now.UTC(), shareID); err != nil {
		return err
	}
	return tx.Commit()
}

type AdminShareStats struct {
	TotalShares  int64
	PlazaListed  int64
	TotalReposts int64
}

func (s *Store) GetAdminShareStats(ctx context.Context) (AdminShareStats, error) {
	var st AdminShareStats
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM note_shares`).Scan(&st.TotalShares); err != nil {
		return st, err
	}
	if err := s.DB.QueryRowContext(ctx, `
SELECT COUNT(*) FROM (
  SELECT id FROM note_shares
  WHERE `+noteSharePublicPassSQL()+` AND plaza_ranked_at IS NOT NULL
  ORDER BY plaza_ranked_at DESC LIMIT 100
) t`).Scan(&st.PlazaListed); err != nil {
		return st, err
	}
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM note_share_reposts`).Scan(&st.TotalReposts); err != nil {
		return st, err
	}
	return st, nil
}

var shareReviewURLPattern = regexp.MustCompile(`https?://[^\s"'\\]+`)

func shareReviewURLIdentity(rawURL string) string {
	u := strings.TrimSpace(rawURL)
	u = strings.TrimRight(u, ".,);]")
	if i := strings.Index(u, "?"); i >= 0 {
		u = u[:i]
	}
	if i := strings.LastIndex(u, "/"); i >= 0 && i+1 < len(u) {
		return u[i+1:]
	}
	return u
}

func normalizeShareReviewText(raw string) string {
	return shareReviewURLPattern.ReplaceAllStringFunc(strings.TrimSpace(raw), shareReviewURLIdentity)
}

func normalizeShareReviewAssets(raw string) string {
	assets, err := (NoteShareRow{AssetsJSON: raw}).Assets()
	if err != nil || len(assets) == 0 {
		return normalizeShareReviewText(raw)
	}
	parts := make([]string, 0, len(assets))
	for _, a := range assets {
		id := strings.TrimSpace(a.ID)
		sha := strings.TrimSpace(a.SHA256)
		kind := "file"
		lower := strings.ToLower(a.URL)
		if strings.Contains(lower, ".wav") || strings.Contains(lower, ".mp3") || strings.Contains(lower, ".m4a") {
			kind = "audio"
		} else if strings.TrimSpace(a.URL) != "" {
			kind = "image"
		}
		parts = append(parts, kind+"|"+id+"|"+sha+"|"+shareReviewURLIdentity(a.URL))
	}
	return strings.Join(parts, ",")
}

// shareReviewFingerprint 用于判断同步覆盖是否改动了需重新审核的正文/附件。
// 附件按内容哈希落盘，同步重传后文件名不变；指纹保留文件名、忽略 CDN 域名差异。
func shareReviewFingerprint(title, contentMD, contentText, assetsJSON string, noteType int, payloadJSON string) string {
	sum := sha256.Sum256([]byte(strings.Join([]string{
		strings.TrimSpace(title),
		normalizeShareReviewText(contentMD),
		strings.TrimSpace(contentText),
		normalizeShareReviewAssets(assetsJSON),
		fmt.Sprintf("%d", noteType),
		normalizeShareReviewText(payloadJSON),
	}, "\n")))
	return hex.EncodeToString(sum[:])
}

func shareReviewCanReuse(existing *NoteShareRow, title, contentMD, contentText, assetsJSON string, noteType int) bool {
	if existing == nil || !existing.PreviouslyReviewed() {
		return false
	}
	if existing.NoteType != noteType {
		return false
	}
	if normalizeShareReviewAssets(existing.AssetsJSON) != normalizeShareReviewAssets(assetsJSON) {
		return false
	}
	return shareReviewContentDelta(existing.Title, existing.ContentMD, existing.ContentText, title, contentMD, contentText) <= ShareReviewReuseMaxRunes
}

func shareReviewContentDelta(oldTitle, oldMD, oldText, newTitle, newMD, newText string) int {
	oldBody := strings.TrimSpace(oldTitle) + "\n" + normalizeShareReviewText(oldMD)
	newBody := strings.TrimSpace(newTitle) + "\n" + normalizeShareReviewText(newMD)
	bodyDelta := runeEditDistance(oldBody, newBody)
	textDelta := runeEditDistance(strings.TrimSpace(oldText), strings.TrimSpace(newText))
	if textDelta > bodyDelta {
		return textDelta
	}
	return bodyDelta
}

func runeEditDistance(a, b string) int {
	ar := []rune(a)
	br := []rune(b)
	n, m := len(ar), len(br)
	if n == 0 {
		return m
	}
	if m == 0 {
		return n
	}
	if absInt(n-m) > ShareReviewReuseMaxRunes && (n > ShareReviewReuseMaxRunes || m > ShareReviewReuseMaxRunes) {
		// 长度差已经超过阈值时，编辑距离至少是长度差；长文本直接返回超限值即可。
		if d := absInt(n - m); d > ShareReviewReuseMaxRunes {
			return d
		}
	}
	maxBand := ShareReviewReuseMaxRunes
	inf := maxBand + 1
	prev := make([]int, m+1)
	cur := make([]int, m+1)
	for j := 0; j <= m; j++ {
		if j <= maxBand {
			prev[j] = j
		} else {
			prev[j] = inf
		}
	}
	for i := 1; i <= n; i++ {
		cur[0] = i
		if i > maxBand {
			cur[0] = inf
		}
		rowMin := cur[0]
		jStart := i - maxBand
		if jStart < 1 {
			jStart = 1
		}
		jEnd := i + maxBand
		if jEnd > m {
			jEnd = m
		}
		for j := 1; j < jStart; j++ {
			cur[j] = inf
		}
		for j := jStart; j <= jEnd; j++ {
			cost := 1
			if ar[i-1] == br[j-1] {
				cost = 0
			}
			del := prev[j] + 1
			ins := cur[j-1] + 1
			sub := prev[j-1] + cost
			best := del
			if ins < best {
				best = ins
			}
			if sub < best {
				best = sub
			}
			if best > inf {
				best = inf
			}
			cur[j] = best
			if best < rowMin {
				rowMin = best
			}
		}
		for j := jEnd + 1; j <= m; j++ {
			cur[j] = inf
		}
		if rowMin > maxBand {
			return inf
		}
		prev, cur = cur, prev
	}
	if prev[m] > maxBand {
		return inf
	}
	return prev[m]
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
