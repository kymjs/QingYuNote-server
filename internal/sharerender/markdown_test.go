package sharerender

import (
	"strings"
	"testing"
)

func TestMarkdownToHTMLRewritesLegacyShareCDNImages(t *testing.T) {
	html := MarkdownToHTML("![图](https://cdn.kymjs.com:8843/note-share/a.jpg)\n\n![行内](http://cdn.kymjs.com:8843/note-share/b.png) 后文\n")
	if !strings.Contains(html, `src="https://cdn2.kymjs.com/note-share/a.jpg"`) {
		t.Fatalf("block image not rewritten: %s", html)
	}
	if !strings.Contains(html, `src="https://cdn2.kymjs.com/note-share/b.png"`) {
		t.Fatalf("inline image not rewritten: %s", html)
	}
	if strings.Contains(html, "cdn.kymjs.com:8843/note-share") {
		t.Fatalf("legacy share cdn still present: %s", html)
	}
}

func TestMarkdownToHTMLCheckboxes(t *testing.T) {
	html := MarkdownToHTML("[ ] 待办一项\n[-] 已完成\n☐ 方框未选\n")
	if !strings.Contains(html, `type="checkbox" disabled`) {
		t.Fatalf("unchecked checkbox missing: %s", html)
	}
	if !strings.Contains(html, `type="checkbox" checked disabled`) {
		t.Fatalf("checked checkbox missing: %s", html)
	}
	if strings.Contains(html, "[ ]") || strings.Contains(html, "[-]") {
		t.Fatalf("raw markers should be consumed: %s", html)
	}
}

func TestMarkdownToHTMLAlignedBlocks(t *testing.T) {
	src := strings.Join([]string{
		"###### 六级标题",
		"",
		"1. 第一项",
		"2. 第二项",
		"",
		"+ 加号列表",
		"",
		"***",
		"",
		"| A | B |",
		"| --- | --- |",
		"| 1 | 2 |",
		"",
		"**加粗** 和 *斜体*",
		"",
		`<font color="#FF0000">红字</font>`,
		"",
		"行内 $a+b$ 与 \\(c\\)",
		"",
		"$$",
		"E=mc^2",
		"$$",
	}, "\n")
	html := MarkdownToHTML(src)
	wants := []string{
		"<h6>",
		"<ol>",
		"<ul>",
		"<hr/>",
		"<table>",
		"<strong>加粗</strong>",
		"<em>斜体</em>",
		`style="color:#FF0000"`,
		`class="math-inline"`,
		`class="math"`,
		"E=mc^2",
	}
	for _, w := range wants {
		if !strings.Contains(html, w) {
			t.Fatalf("missing %q in:\n%s", w, html)
		}
	}
}
