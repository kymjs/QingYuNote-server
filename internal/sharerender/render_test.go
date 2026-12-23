package sharerender

import (
	"strings"
	"testing"
)

func TestBuildCardHTMLContainsQingyuLightAndQR(t *testing.T) {
	html := BuildCardHTML(CardInput{
		Title:      "测试标题",
		ContentMD:  "# Hello\n\n正文 `code`\n\n```mermaid\ngraph TD; A-->B\n```\n",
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

func TestBuildPublicSharePageHTMLRewritesLegacyShareCDNImages(t *testing.T) {
	html := BuildPublicSharePageHTML(PublicPageInput{
		Title:     "配图",
		ContentMD: "![封面](https://cdn.kymjs.com:8843/note-share/cover.jpg)\n",
		PageURL:   "https://note.kymjs.com/share/1/abc",
	})
	if !strings.Contains(html, `src="https://cdn2.kymjs.com/note-share/cover.jpg"`) {
		t.Fatalf("legacy share image not rewritten: %s", html)
	}
	if strings.Contains(html, "cdn.kymjs.com:8843/note-share") {
		t.Fatalf("legacy share cdn still present in public html")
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
		`<img src="https://cdn.example.com/note.jpg" alt="" width="300" height="300"`,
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
	for _, want := range []string{
		`id="share-footer"`,
		`class="dl-btn"`,
		`class="desk-dl"`,
		`class="desk-dl-btn"`,
		publicShareDownloadLabel,
		publicShareMobileDownloadLabel,
		publicShareOfficialURL,
		"https://appgallery.huawei.com/app/detail?id=com.kymjs.note",
		"https://apps.apple.com/cn/app/paste-limitless-clipboard/id6764479359",
		"https://cdn.kymjs.com:8843/note/android.json",
		"https://sj.qq.com/appdetail/com.kymjs.note",
		"market://details?id=com.kymjs.note",
		"https://detail-browser.vivo.com.cn/v115/index.html?appId=4615351&resource=301&source=2",
		"data:image/png;base64,",
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in public html", want)
		}
	}
	if strings.Count(html, "data:image/png;base64,") < 2 {
		t.Fatal("expected footer QR and desktop corner QR")
	}
	if strings.Contains(html, "width:1px;height:1px") {
		t.Fatal("wechat thumb must stay >=300px, not 1px")
	}
	if !strings.Contains(html, `width="300" height="300"`) {
		t.Fatal("expected wechat thumb to declare 300x300")
	}
	if !strings.Contains(html, `<div aria-hidden="true" style="display:none"><img src=`) {
		t.Fatal("wechat thumb should be wrapped in display:none, img itself stays visible")
	}
	if strings.Contains(html, "left:-9999px") {
		t.Fatal("wechat thumb must not be placed offscreen")
	}
	if !strings.Contains(html, `id="share-dl-btn" href="https://note.kymjs.com">点击下载</a>`) {
		t.Fatal("expected mobile download button text 点击下载")
	}
	if !strings.Contains(html, `class="desk-dl-btn" href="https://note.kymjs.com">下载轻羽云笔记</a>`) {
		t.Fatal("expected desktop download button text 下载轻羽云笔记")
	}
}

func TestBuildPendingSharePageHTMLIncludesOG(t *testing.T) {
	html := BuildPendingSharePageHTML(PublicPageInput{
		Title:            "待审标题",
		ContentMD:        "审核前也能立刻看到正文",
		ContentText:      "审核前也能被微信抓到前三十个字左右的纯文本描述内容",
		ImageURL:         "https://noteapi.kymjs.com/api/v1/public/shares/2/xyz/card.jpg",
		FallbackImageURL: "https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg",
		PageURL:          "https://note.kymjs.com/share/2/xyz",
	})
	for _, want := range []string{
		`property="og:title" content="待审标题"`,
		`property="og:image" content="https://noteapi.kymjs.com/api/v1/public/shares/2/xyz/card.jpg"`,
		`<img src="https://noteapi.kymjs.com/api/v1/public/shares/2/xyz/card.jpg"`,
		`onerror="this.onerror=null;this.src='https://cdn2.kymjs.com/qiniu/icons/icon_shared_app.jpg';"`,
		"审核前也能被微信抓到前三十个字左右的纯文本",
		"待审标题",
		"审核前也能立刻看到正文",
		`content="noindex,nofollow"`,
	} {
		if !strings.Contains(html, want) {
			t.Fatalf("missing %q in pending html", want)
		}
	}
	if strings.Contains(html, "内容审核中") {
		t.Fatal("pending page should render note content immediately")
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
	if len(IconSharedApp300JPG) < 1000 {
		t.Fatalf("expected embedded icon_shared_app_300.jpg, got %d bytes", len(IconSharedApp300JPG))
	}
}

func TestPublicSharePageSkipsMermaidWhenUnused(t *testing.T) {
	html := BuildPublicSharePageHTML(PublicPageInput{
		Title:     "无图笔记",
		ContentMD: "只有文字",
		ImageURL:  "https://cdn.example.com/card.jpg",
	})
	if strings.Contains(html, "mermaid.min.js") {
		t.Fatal("plain notes should not block first paint on mermaid")
	}
}
