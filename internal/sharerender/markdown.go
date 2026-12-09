package sharerender

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// 与 Flutter/Harmony MarkdownUtils 对齐的网页 Markdown→HTML（公开分享页）。

var (
	reFenceMD       = regexp.MustCompile("(?s)```([a-zA-Z0-9_-]*)\\n(.*?)```")
	reHeadingMD     = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reULMD          = regexp.MustCompile(`^[-*+]\s+(.*)$`)
	reOLMD          = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)
	reQuoteMD       = regexp.MustCompile(`^>\s?(.*)$`)
	reDividerMD     = regexp.MustCompile(`^(-{3,}|_{3,}|\*{3,})$`)
	reImageLineMD   = regexp.MustCompile(`^!\[([^\]]*)\]\(([^)]+)\)$`)
	reCheckboxOpen  = regexp.MustCompile(`^\[ \]\s?(.*)$`)
	reCheckboxDone  = regexp.MustCompile(`^\[-\]\s?(.*)$`)
	reCheckboxBox   = regexp.MustCompile(`^☐\s?(.*)$`)
	reTableSepMD    = regexp.MustCompile(`^\|?[\s|:-]+\|[\s|:-]*$`)
	reFontColorMD   = regexp.MustCompile(`(?is)<font([^>]*)>(.*?)</font>`)
	reBoldMD        = regexp.MustCompile(`(\*\*|__)(.+?)(\*\*|__)`)
	reItalicMD      = regexp.MustCompile(`(\*|_)([^*_\n]+?)(\*|_)`)
	reInlineCodeMD  = regexp.MustCompile("`([^`]+)`")
	reImageInlineMD = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)
	reLinkMD        = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reMathInlinePar = regexp.MustCompile(`\\\((.+?)\\\)`)
	reMathInlineDol = regexp.MustCompile(`\$([^\$\n]+?)\$`)
)

func markdownToHTML(md string) string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	md = strings.ReplaceAll(md, "\r", "\n")

	fences := []string{}
	md = reFenceMD.ReplaceAllStringFunc(md, func(m string) string {
		sub := reFenceMD.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		lang := strings.ToLower(strings.TrimSpace(sub[1]))
		code := sub[2]
		var block string
		if lang == "mermaid" || lang == "mindmap" || lang == "flowchart" || lang == "graph" {
			block = `<div class="mermaid">` + html.EscapeString(strings.TrimSpace(code)) + `</div>`
		} else {
			langClass := ""
			if lang != "" {
				langClass = ` class="language-` + html.EscapeString(lang) + `"`
			}
			block = `<pre><code` + langClass + `>` + html.EscapeString(code) + `</code></pre>`
		}
		fences = append(fences, block)
		return fmt.Sprintf("\n@@FENCE%d@@\n", len(fences)-1)
	})

	lines := strings.Split(md, "\n")
	var b strings.Builder
	i := 0
	for i < len(lines) {
		line := lines[i]
		trim := strings.TrimSpace(line)
		if trim == "" {
			i++
			continue
		}
		if strings.HasPrefix(trim, "@@FENCE") && strings.HasSuffix(trim, "@@") {
			b.WriteString(trim)
			b.WriteByte('\n')
			i++
			continue
		}

		// 块级数学 $$...$$ / \[...\]
		if strings.HasPrefix(trim, "$$") {
			if strings.HasSuffix(trim, "$$") && len(trim) > 4 {
				latex := strings.TrimSpace(trim[2 : len(trim)-2])
				fmt.Fprintf(&b, `<pre class="math">%s</pre>`+"\n", html.EscapeString(latex))
				i++
				continue
			}
			var math []string
			if trim != "$$" {
				math = append(math, strings.TrimSpace(trim[2:]))
			}
			i++
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if strings.HasSuffix(t, "$$") {
					inner := strings.TrimSpace(strings.TrimSuffix(t, "$$"))
					if inner != "" {
						math = append(math, inner)
					}
					i++
					break
				}
				math = append(math, lines[i])
				i++
			}
			fmt.Fprintf(&b, `<pre class="math">%s</pre>`+"\n", html.EscapeString(strings.TrimSpace(strings.Join(math, "\n"))))
			continue
		}
		if strings.HasPrefix(trim, `\[`) && strings.HasSuffix(trim, `\]`) && len(trim) > 4 {
			latex := strings.TrimSpace(trim[2 : len(trim)-2])
			fmt.Fprintf(&b, `<pre class="math">%s</pre>`+"\n", html.EscapeString(latex))
			i++
			continue
		}

		if reDividerMD.MatchString(trim) {
			b.WriteString("<hr/>\n")
			i++
			continue
		}
		if m := reImageLineMD.FindStringSubmatch(trim); len(m) == 3 {
			src := strings.TrimSpace(m[2])
			if strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:") {
				fmt.Fprintf(&b, `<p class="img"><img src="%s" alt="%s"/></p>`+"\n", html.EscapeString(src), html.EscapeString(m[1]))
			} else {
				fmt.Fprintf(&b, "<p>%s</p>\n", inlineFormat(trim))
			}
			i++
			continue
		}
		if m := reHeadingMD.FindStringSubmatch(trim); len(m) == 3 {
			level := len(m[1])
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, inlineFormat(m[2]), level)
			i++
			continue
		}

		// 连续引用
		if reQuoteMD.MatchString(trim) {
			var qs []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				qm := reQuoteMD.FindStringSubmatch(t)
				if len(qm) != 2 {
					break
				}
				qs = append(qs, inlineFormat(qm[1]))
				i++
			}
			fmt.Fprintf(&b, "<blockquote>%s</blockquote>\n", strings.Join(qs, "<br/>"))
			continue
		}

		// 连续勾选框
		if isCheckboxLine(trim) {
			b.WriteString(`<ul class="task-list">` + "\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !isCheckboxLine(t) {
					break
				}
				checked, text := parseCheckbox(t)
				box := `<input type="checkbox" disabled/>`
				if checked {
					box = `<input type="checkbox" checked disabled/>`
				}
				fmt.Fprintf(&b, `<li class="task"><label>%s %s</label></li>`+"\n", box, inlineFormat(text))
				i++
			}
			b.WriteString("</ul>\n")
			continue
		}

		// 表格
		if isTableRow(trim) {
			tableLines := []string{trim}
			j := i + 1
			for j < len(lines) {
				nt := strings.TrimSpace(lines[j])
				if nt == "" || !isTableRow(nt) {
					break
				}
				tableLines = append(tableLines, nt)
				j++
			}
			i = j
			b.WriteString(renderTable(tableLines))
			continue
		}

		// 无序/有序列表（连续）
		if reULMD.MatchString(trim) {
			b.WriteString("<ul>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				m := reULMD.FindStringSubmatch(t)
				if len(m) != 2 {
					break
				}
				fmt.Fprintf(&b, "<li>%s</li>\n", inlineFormat(m[1]))
				i++
			}
			b.WriteString("</ul>\n")
			continue
		}
		if reOLMD.MatchString(trim) {
			b.WriteString("<ol>\n")
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				m := reOLMD.FindStringSubmatch(t)
				if len(m) != 3 {
					break
				}
				fmt.Fprintf(&b, "<li>%s</li>\n", inlineFormat(m[2]))
				i++
			}
			b.WriteString("</ol>\n")
			continue
		}

		fmt.Fprintf(&b, "<p>%s</p>\n", inlineFormat(line))
		i++
	}

	out := b.String()
	for idx, block := range fences {
		out = strings.ReplaceAll(out, fmt.Sprintf("@@FENCE%d@@", idx), block)
	}
	return out
}

func isCheckboxLine(trim string) bool {
	return reCheckboxDone.MatchString(trim) || reCheckboxOpen.MatchString(trim) || reCheckboxBox.MatchString(trim)
}

func parseCheckbox(trim string) (checked bool, text string) {
	if m := reCheckboxDone.FindStringSubmatch(trim); len(m) == 2 {
		return true, m[1]
	}
	if m := reCheckboxOpen.FindStringSubmatch(trim); len(m) == 2 {
		return false, m[1]
	}
	if m := reCheckboxBox.FindStringSubmatch(trim); len(m) == 2 {
		return false, m[1]
	}
	return false, trim
}

func isTableRow(trim string) bool {
	return strings.Contains(trim, "|") && regexp.MustCompile(`^\|?.+\|`).MatchString(trim)
}

func parseTableCells(row string) []string {
	line := strings.TrimSpace(row)
	if strings.HasPrefix(line, "|") {
		line = line[1:]
	}
	if strings.HasSuffix(line, "|") {
		line = line[:len(line)-1]
	}
	parts := strings.Split(line, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func renderTable(tableLines []string) string {
	if len(tableLines) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(`<div class="table-wrap"><table>`)
	bodyStart := 0
	if len(tableLines) >= 2 && reTableSepMD.MatchString(tableLines[1]) {
		b.WriteString("<thead><tr>")
		for _, c := range parseTableCells(tableLines[0]) {
			fmt.Fprintf(&b, "<th>%s</th>", inlineFormat(c))
		}
		b.WriteString("</tr></thead>")
		bodyStart = 2
	}
	b.WriteString("<tbody>")
	for i := bodyStart; i < len(tableLines); i++ {
		if reTableSepMD.MatchString(tableLines[i]) {
			continue
		}
		b.WriteString("<tr>")
		for _, c := range parseTableCells(tableLines[i]) {
			fmt.Fprintf(&b, "<td>%s</td>", inlineFormat(c))
		}
		b.WriteString("</tr>")
	}
	b.WriteString("</tbody></table></div>\n")
	return b.String()
}

// inlineFormat 对齐客户端 parseInlines：图、链、代码、加粗、斜体、font color、行内公式。
func inlineFormat(s string) string {
	// 先抽不会与 escape 冲突的结构为占位，再 escape 文本，再回填。
	type piece struct{ html string }
	var parts []piece
	put := func(h string) string {
		parts = append(parts, piece{html: h})
		return fmt.Sprintf("@@INLINE%d@@", len(parts)-1)
	}

	// images
	s = reImageInlineMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reImageInlineMD.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		src := strings.TrimSpace(sub[2])
		if !(strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:")) {
			return m
		}
		return put(fmt.Sprintf(`<img src="%s" alt="%s"/>`, html.EscapeString(src), html.EscapeString(sub[1])))
	})
	// links
	s = reLinkMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLinkMD.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		href := strings.TrimSpace(sub[2])
		if strings.HasPrefix(strings.ToLower(href), "javascript:") {
			return html.EscapeString(sub[1])
		}
		return put(fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(href), html.EscapeString(sub[1])))
	})
	// font color（客户端编辑器可写）
	s = reFontColorMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reFontColorMD.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		attrs := sub[1]
		inner := sub[2]
		color := ""
		if cm := regexp.MustCompile(`(?i)color\s*=\s*["']?(#[A-Fa-f0-9]{3,8}|[A-Fa-f0-9]{3,8})["']?`).FindStringSubmatch(attrs); len(cm) == 2 {
			color = cm[1]
			if !strings.HasPrefix(color, "#") {
				color = "#" + color
			}
		}
		if color == "" {
			return put(html.EscapeString(inner))
		}
		return put(fmt.Sprintf(`<span style="color:%s">%s</span>`, html.EscapeString(color), html.EscapeString(inner)))
	})
	// inline code
	s = reInlineCodeMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reInlineCodeMD.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return put(`<code>` + html.EscapeString(sub[1]) + `</code>`)
	})
	// math \(...\) / $...$
	s = reMathInlinePar.ReplaceAllStringFunc(s, func(m string) string {
		sub := reMathInlinePar.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return put(`<code class="math-inline">` + html.EscapeString(strings.TrimSpace(sub[1])) + `</code>`)
	})
	s = reMathInlineDol.ReplaceAllStringFunc(s, func(m string) string {
		sub := reMathInlineDol.FindStringSubmatch(m)
		if len(sub) < 2 {
			return m
		}
		return put(`<code class="math-inline">` + html.EscapeString(strings.TrimSpace(sub[1])) + `</code>`)
	})
	// bold before italic
	s = reBoldMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reBoldMD.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		return put(`<strong>` + html.EscapeString(sub[2]) + `</strong>`)
	})
	s = reItalicMD.ReplaceAllStringFunc(s, func(m string) string {
		sub := reItalicMD.FindStringSubmatch(m)
		if len(sub) < 4 {
			return m
		}
		// 避免把占位符里的 _ 误伤：占位已是 @@INLINEn@@
		if strings.Contains(sub[2], "@@INLINE") {
			return m
		}
		return put(`<em>` + html.EscapeString(sub[2]) + `</em>`)
	})

	// escape remaining, restore placeholders
	out := html.EscapeString(s)
	for i, p := range parts {
		out = strings.ReplaceAll(out, html.EscapeString(fmt.Sprintf("@@INLINE%d@@", i)), p.html)
		out = strings.ReplaceAll(out, fmt.Sprintf("@@INLINE%d@@", i), p.html)
	}
	return out
}
