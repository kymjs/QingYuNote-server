package api

import (
	"errors"
	"testing"

	"github.com/kymjs/noteapi/internal/store"
)

func TestShareReviewRejectFeishuBody(t *testing.T) {
	got := shareReviewRejectFeishuBody("调用minimax失败", 12, "标题A", "https://note.kymjs.com/share/12/n1")
	want := "【轻羽分享审核不通过】\n原因：调用minimax失败\n用户id：12\n标题：标题A\n分享链接：https://note.kymjs.com/share/12/n1"
	if got != want {
		t.Fatalf("body=%q want=%q", got, want)
	}
}

func TestShareReviewModelRejectReason(t *testing.T) {
	if got := shareReviewModelRejectReason("  "); got != shareRejectReasonEmptyModel {
		t.Fatalf("empty reason=%q", got)
	}
	if got := shareReviewModelRejectReason("涉政"); got != "涉政" {
		t.Fatalf("model reason=%q", got)
	}
}

func TestShareReviewRejectReasonFromCall(t *testing.T) {
	if got := shareReviewRejectReasonFromCall(errors.New("empty_content")); got != shareRejectReasonEmptyContent {
		t.Fatalf("empty_content=%q", got)
	}
	if got := shareReviewRejectReasonFromCall(errors.New("minimax_not_configured")); got != shareRejectReasonMiniMaxNotConfigured {
		t.Fatalf("not configured=%q", got)
	}
	if got := shareReviewRejectReasonFromCall(errors.New("minimax_http_500: boom")); got != shareRejectReasonMiniMaxFailed {
		t.Fatalf("http=%q", got)
	}
}

func TestShareReviewContentEmptyAndImages(t *testing.T) {
	if !shareReviewContentEmpty("  ", nil) {
		t.Fatal("blank text and no images should be empty")
	}
	if shareReviewContentEmpty("正文", nil) {
		t.Fatal("text should not be empty")
	}
	if shareReviewContentEmpty("", []string{"https://cdn.example/a.jpg"}) {
		t.Fatal("image-only should not be empty")
	}
	row := &store.NoteShareRow{AssetsJSON: `[{"url":"https://cdn.example/a.mp3"},{"url":"https://cdn.example/a.jpg"}]`}
	imgs := shareReviewImageURLs(row)
	if len(imgs) != 1 || imgs[0] != "https://cdn.example/a.jpg" {
		t.Fatalf("imgs=%v", imgs)
	}
}
