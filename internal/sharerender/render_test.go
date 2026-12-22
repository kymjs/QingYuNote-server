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
		Title:       "公开标题",
		ContentMD:   "## 小节\n\n你好 **世界**\n\n```mermaid\ngraph TD; A-->B\n```\n",
		ContentText: "你好 世界 这是一段用于微信卡片的描述正文超过三十个字",
		AuthorName:  "作者甲",
		ViewCount:   12,
		ImageURL:    "https://cdn.example.com/note.jpg",
		PageURL:     "https://note.kymjs.com/share/1/abc",
	})
	for _, want := range []string{
		"公开标题",
		"作者甲",
		"阅读 12 次",
		"小节",
		"mermaid",
		"FAF6EE",
		slogan,
		`property="og:title" content="公开标题"`,
		`property="og:image" content="https://cdn.example.com/note.jpg"`,
		`property="og:image:secure_url" content="https://cdn.example.com/note.jpg"`,
		`property="og:url" content="https://note.kymjs.com/share/1/abc"`,
		`<img src="https://cdn.example.com/note.jpg"`,
		"你好 世界 这是一段用于微信卡片的描述正文",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in public html", want)
		}
	}
	if !strings.Contains(html, `class="md"`) {
		t.Fatal("expected markdown body container")
	}
	if !strings.Contains(html, `.wrap{max-width:none;width:100%;margin:0;padding:0;}`) {
		t.Fatal("expected mobile wrap to drop margin and padding")
	}
	if !strings.Contains(html, `.card{width:100%;min-height:100vh;min-height:100dvh;border-radius:0;}`) {
		t.Fatal("expected mobile card to fill the screen")
	}
}

func TestBuildPendingSharePageHTMLIncludesOG(t *testing.T) {
	html := BuildPendingSharePageHTML(PublicPageInput{
		Title:       "待审标题",
		ContentText: "审核前也能被微信抓到前三十个字左右的纯文本描述内容",
		ImageURL:    "https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg",
		PageURL:     "https://note.kymjs.com/share/2/xyz",
	})
	for _, want := range []string{
		`property="og:title" content="待审标题"`,
		`property="og:image" content="https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg"`,
		`<img src="https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg"`,
		"审核前也能被微信抓到前三十个字左右的纯文本",
		"内容审核中",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in pending html", want)
		}
	}
}

func TestOGDescriptionTrimsTo30Runes(t *testing.T) {
	got := OGDescription("一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十", 30)
	if got != "一二三四五六七八九十一二三四五六七八九十一二三四五六七八九十" {
		t.Fatalf("got %q", got)
	}
	got = OGDescription("短文", 30)
	if got != "短文" {
		t.Fatalf("got %q", got)
	}
}

func TestIconSharedAppEmbedded(t *testing.T) {
	if len(IconSharedAppJPG) < 1000 {
		t.Fatalf("expected embedded icon_shared_app.jpg, got %d bytes", len(IconSharedAppJPG))
	}
}

