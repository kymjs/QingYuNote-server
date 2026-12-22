package minimax

import (
	"strings"
	"testing"
)

func TestNoteShareReviewSystemPromptCoversRequiredCategories(t *testing.T) {
	required := []string{
		"涉政违规",
		"涉黄低俗",
		"辱骂攻击",
		"违法信息",
		"存疑时，从严判定为不通过",
		"谐音",
	}
	for _, want := range required {
		if !strings.Contains(noteShareReviewSystemPrompt, want) {
			t.Fatalf("prompt missing %q", want)
		}
	}
}

func TestParseNoteShareVerdict(t *testing.T) {
	v, err := ParseNoteShareVerdict(`{"pass":true,"reason":""}`)
	if err != nil || !v.Pass {
		t.Fatalf("pass true: %v %#v", err, v)
	}
	v, err = ParseNoteShareVerdict("```json\n{\"pass\":false,\"reason\":\"违规\"}\n```")
	if err != nil || v.Pass || v.Reason != "违规" {
		t.Fatalf("pass false: %v %#v", err, v)
	}
	v, err = ParseNoteShareVerdict("<think>Need output {\"pass\":true,\"reason\":\"\"}.</think>\n{\"pass\":true,\"reason\":\"\"}")
	if err != nil || !v.Pass {
		t.Fatalf("think example json: %v %#v", err, v)
	}
}
