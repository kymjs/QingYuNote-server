package minimax

import "testing"

func TestParseNoteShareVerdict(t *testing.T) {
	v, err := ParseNoteShareVerdict(`{"pass":true,"reason":""}`)
	if err != nil || !v.Pass {
		t.Fatalf("pass true: %v %#v", err, v)
	}
	v, err = ParseNoteShareVerdict("```json\n{\"pass\":false,\"reason\":\"违规\"}\n```")
	if err != nil || v.Pass || v.Reason != "违规" {
		t.Fatalf("pass false: %v %#v", err, v)
	}
}
