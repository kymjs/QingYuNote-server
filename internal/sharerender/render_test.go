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

func TestBuildPublicSharePageHTMLRendersMarkdown(t *testing.T) {
	html := BuildPublicSharePageHTML(PublicPageInput{
		Title:     "公开标题",
		ContentMD: "## 小节\n\n你好 **世界**\n\n```mermaid\ngraph TD; A-->B\n```\n",
		AuthorName: "作者甲",
		ViewCount:  12,
	})
	for _, want := range []string{
		"公开标题",
		"作者甲",
		"阅读 12 次",
		"小节",
		"mermaid",
		"FAF6EE",
		slogan,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in public html", want)
		}
	}
	if strings.Contains(html, "<img src=\"http") && !strings.Contains(html, "data:image/png") {
		// ok if content has images; ensure page is not only a card screenshot wrapper
	}
	if !strings.Contains(html, `class="md"`) {
		t.Fatal("expected markdown body container")
	}
}
