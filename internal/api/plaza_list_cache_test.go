package api

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestClipPlazaExcerpt(t *testing.T) {
	if got := clipPlazaExcerpt("  hello  "); got != "hello" {
		t.Fatalf("trim: %q", got)
	}
	long := strings.Repeat("笔", plazaListExcerptRunes+12)
	got := clipPlazaExcerpt(long)
	if utf8.RuneCountInString(got) != plazaListExcerptRunes {
		t.Fatalf("rune count=%d", utf8.RuneCountInString(got))
	}
}
