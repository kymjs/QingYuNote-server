package sharerender

import (
	"strings"
	"testing"
)

func TestBuildCardHTMLContainsQingyuLightAndQR(t *testing.T) {
	html := BuildCardHTML(CardInput{
		Title:     "测试标题",
		ContentMD: "# Hello\n\n正文 `code`\n\n```mermaid\ngraph TD; A-->B\n```\n",
		AuthorName: "作者",
	})
	for _, want := range []string{
		"测试标题",
		"作者",
		"FAF6EE",
		"D8E4CC",
		"data:image/png;base64,",
		"mermaid",
		slogan,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in html", want)
		}
	}
}
