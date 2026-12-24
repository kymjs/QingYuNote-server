package store

import (
	"database/sql"
	"testing"
)

func TestRuneEditDistanceCountsChineseChars(t *testing.T) {
	if got := runeEditDistance("今日分享正文", "今日分享正文!"); got != 1 {
		t.Fatalf("append one rune: got %d", got)
	}
	if got := runeEditDistance("abcdefghij", "abcdefghij01234567890"); got <= ShareReviewReuseMaxRunes {
		t.Fatalf("large change should exceed reuse limit, got %d", got)
	}
	if got := runeEditDistance("同一段正文内容", "同一段正文内容改了十字以内"); got > ShareReviewReuseMaxRunes {
		t.Fatalf("ten-or-fewer change should stay within limit, got %d", got)
	}
}

func TestShareReviewCanReuseSmallEdit(t *testing.T) {
	existing := &NoteShareRow{
		Title:       "标题",
		ContentMD:   "这是已经审核过的正文",
		ContentText: "这是已经审核过的正文",
		AssetsJSON:  `[{"id":"aaa","url":"https://cdn.example.com/1_asset_aaa.jpg"}]`,
		NoteType:    1,
		Status:      NoteShareStatusApproved,
		AIPass:      sql.NullBool{Bool: true, Valid: true},
	}
	if !shareReviewCanReuse(existing, "标题", "这是已经审核过的正文。", "这是已经审核过的正文。", existing.AssetsJSON, 1) {
		t.Fatal("one-character edit on reviewed share should reuse")
	}
	if shareReviewCanReuse(existing, "标题", "这是已经审核过的正文，后面又补了一整句明显超过十字的改动", "这是已经审核过的正文，后面又补了一整句明显超过十字的改动", existing.AssetsJSON, 1) {
		t.Fatal("large edit must go back to MiniMax")
	}
	if shareReviewCanReuse(existing, "标题", existing.ContentMD, existing.ContentText, `[{"id":"bbb","url":"https://cdn.example.com/1_asset_bbb.jpg"}]`, 1) {
		t.Fatal("asset replacement must not reuse")
	}
	existing.Status = NoteShareStatusPending
	if shareReviewCanReuse(existing, "标题", existing.ContentMD, existing.ContentText, existing.AssetsJSON, 1) {
		t.Fatal("pending share has no previous verdict to reuse")
	}
}

func TestNoteShareReviewPassedForReused(t *testing.T) {
	row := &NoteShareRow{Status: NoteShareStatusReused, AIPass: sql.NullBool{Bool: true, Valid: true}}
	if !row.ReviewPassed() {
		t.Fatal("reused + ai_pass should stay public")
	}
	row.AIPass = sql.NullBool{Bool: false, Valid: true}
	if row.ReviewPassed() {
		t.Fatal("reused + reject should stay hidden")
	}
}

func TestShareReviewContentDeltaIgnoresAssetHost(t *testing.T) {
	oldMD := "![cover](https://cdn.example.com/1_asset_aaa.jpg)\n正文"
	newMD := "![cover](https://cdn.other.com/1_asset_aaa.jpg)\n正文"
	if got := shareReviewContentDelta("标题", oldMD, "正文", "标题", newMD, "正文"); got != 0 {
		t.Fatalf("cdn host rewrite should not count as content change, got %d", got)
	}
}
