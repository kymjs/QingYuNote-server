package sharerender

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"unicode/utf8"

	_ "embed"
)

//go:embed assets/website_qrcode.png
var websiteQRCodePNG []byte

const (
	cardWidthPx = 720
	slogan      = "轻羽云笔记：记录本身，就是意义"
)

// CardInput 服务端轻羽浅色长图输入。
type CardInput struct {
	Title           string
	ContentMD       string
	AuthorName      string
	AuthorAvatarURL string
	ChromePath      string
}

// RenderQingyuLightPNG 渲染轻羽浅色主题分享长图（依赖本机 Chrome/Chromium）。
func RenderQingyuLightPNG(ctx context.Context, in CardInput) ([]byte, error) {
	htmlDoc := BuildCardHTML(in)
	base := strings.TrimSpace(os.Getenv("SHARE_RENDER_TMPDIR"))
	if base == "" {
		base = "/var/cache/noteapi/share-render"
	}
	if err := os.MkdirAll(base, 0750); err != nil {
		// 回退系统临时目录
		base = os.TempDir()
	}
	dir, err := os.MkdirTemp(base, "qingyu-share-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	htmlPath := filepath.Join(dir, "card.html")
	outPath := filepath.Join(dir, "card.png")
	if err := os.WriteFile(htmlPath, []byte(htmlDoc), 0600); err != nil {
		return nil, err
	}

	chrome := strings.TrimSpace(in.ChromePath)
	if chrome == "" {
		chrome = findChrome()
	}
	if chrome == "" {
		return nil, fmt.Errorf("chrome_not_found")
	}
	if strings.Contains(chrome, "/snap/") {
		return nil, fmt.Errorf("snap_chromium_unsupported: install google-chrome-stable or deb chromium, set SHARE_CHROME_PATH")
	}

	height := estimateHeight(in.ContentMD)
	fileURL := "file://" + filepath.ToSlash(htmlPath)
	if runtime.GOOS == "windows" {
		fileURL = "file:///" + strings.ReplaceAll(filepath.ToSlash(htmlPath), " ", "%20")
	}

	// 先试经典 headless（截图落盘更稳），再试 headless=new。
	headlessFlags := []string{"--headless", "--headless=new"}
	var lastErr error
	for _, headless := range headlessFlags {
		if err := os.Remove(outPath); err != nil && !os.IsNotExist(err) {
			return nil, err
		}
		profileDir := filepath.Join(dir, "chrome-profile-"+strings.ReplaceAll(headless, "=", ""))
		_ = os.RemoveAll(profileDir)
		if err := os.MkdirAll(profileDir, 0700); err != nil {
			return nil, err
		}
		args := []string{
			headless,
			"--disable-gpu",
			"--hide-scrollbars",
			"--no-sandbox",
			"--disable-setuid-sandbox",
			"--disable-dev-shm-usage",
			"--disable-software-rasterizer",
			"--user-data-dir=" + profileDir,
			"--allow-file-access-from-files",
			"--run-all-compositor-stages-before-draw",
			"--virtual-time-budget=8000",
			fmt.Sprintf("--window-size=%d,%d", cardWidthPx, height),
			// 相对路径 + cmd.Dir，避免部分 Chromium 忽略绝对 --screenshot 路径。
			"--screenshot=card.png",
			fileURL,
		}
		cmd := exec.CommandContext(ctx, chrome, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"HOME="+dir,
			"XDG_CONFIG_HOME="+filepath.Join(dir, "xdg-config"),
			"XDG_CACHE_HOME="+filepath.Join(dir, "xdg-cache"),
		)
		out, err := cmd.CombinedOutput()
		msg := truncateRunes(string(out), 600)
		if err != nil {
			lastErr = fmt.Errorf("chrome_screenshot(%s): %w: %s", headless, err, msg)
			continue
		}
		png, readErr := os.ReadFile(outPath)
		if readErr != nil {
			// 少数版本把截图写到 CWD 文件名 screenshot.png
			alt := filepath.Join(dir, "screenshot.png")
			if b, e2 := os.ReadFile(alt); e2 == nil {
				png = b
				readErr = nil
			}
		}
		if readErr != nil {
			entries, _ := os.ReadDir(dir)
			names := make([]string, 0, len(entries))
			for _, e := range entries {
				names = append(names, e.Name())
			}
			lastErr = fmt.Errorf("chrome_screenshot(%s): no_png err=%v out=%s dir=%v", headless, readErr, msg, names)
			continue
		}
		if len(png) < 32 {
			lastErr = fmt.Errorf("chrome_screenshot(%s): empty_screenshot", headless)
			continue
		}
		return png, nil
	}
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, fmt.Errorf("chrome_screenshot_failed")
}

func truncateRunes(s string, n int) string {
	if n <= 0 || len(s) <= n {
		return s
	}
	return s[:n]
}

func estimateHeight(md string) int {
	lines := strings.Count(md, "\n") + 1
	h := 420 + lines*28 + utf8.RuneCountInString(md)/40*20
	if h < 900 {
		h = 900
	}
	if h > 16000 {
		h = 16000
	}
	return h
}

func findChrome() string {
	for _, k := range []string{"SHARE_CHROME_PATH", "CHROME_PATH", "GOOGLE_CHROME_SHIM"} {
		if v := strings.TrimSpace(os.Getenv(k)); v != "" {
			if _, err := os.Stat(v); err == nil {
				return v
			}
		}
	}
	var candidates []string
	switch runtime.GOOS {
	case "windows":
		candidates = []string{
			`C:\Program Files\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files (x86)\Google\Chrome\Application\chrome.exe`,
			`C:\Program Files\Microsoft\Edge\Application\msedge.exe`,
		}
	case "darwin":
		candidates = []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
		}
	default:
		candidates = []string{
			"/usr/bin/google-chrome-stable",
			"/usr/bin/google-chrome",
			"/usr/bin/chromium",
			"/usr/bin/chromium-browser",
			"google-chrome-stable",
			"google-chrome",
			"chromium",
			"chromium-browser",
		}
	}
	for _, c := range candidates {
		var p string
		if strings.Contains(c, string(os.PathSeparator)) || strings.HasPrefix(c, "/") {
			if _, err := os.Stat(c); err == nil {
				p = c
			}
		} else if found, err := exec.LookPath(c); err == nil {
			p = found
		}
		if p == "" || strings.Contains(p, "/snap/") {
			continue
		}
		return p
	}
	return ""
}

// BuildCardHTML 生成轻羽浅色卡片 HTML（含官网二维码）。
func BuildCardHTML(in CardInput) string {
	qr := "data:image/png;base64," + base64.StdEncoding.EncodeToString(websiteQRCodePNG)
	title := html.EscapeString(strings.TrimSpace(in.Title))
	if title == "" {
		title = "无标题"
	}
	author := html.EscapeString(strings.TrimSpace(in.AuthorName))
	if author == "" {
		author = "轻羽云笔记用户"
	}
	avatar := strings.TrimSpace(in.AuthorAvatarURL)
	avatarHTML := `<div class="avatar placeholder"></div>`
	if avatar != "" && (strings.HasPrefix(avatar, "http://") || strings.HasPrefix(avatar, "https://") || strings.HasPrefix(avatar, "data:")) {
		avatarHTML = fmt.Sprintf(`<img class="avatar" src="%s" alt=""/>`, html.EscapeString(avatar))
	}
	body := markdownToHTML(in.ContentMD)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-Hans">
<head>
<meta charset="utf-8"/>
<meta name="viewport" content="width=device-width, initial-scale=1"/>
<script src="https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.min.js"></script>
<style>
  html,body{margin:0;padding:0;background:#FAF6EE;}
  body{width:%dpx;font-family:"Noto Sans CJK SC","Noto Sans SC","Source Han Sans SC","WenQuanYi Micro Hei","PingFang SC","Microsoft YaHei",sans-serif;color:#333;}
  .card{box-sizing:border-box;padding:28px 24px 20px;background:linear-gradient(135deg,#FAF6EE,#D8E4CC);min-height:100vh;}
  .frame{border:1px solid rgba(170,170,170,0.33);padding:3px;}
  .frame-inner{border:1px solid rgba(170,170,170,0.33);padding:20px 18px 16px;background:rgba(255,255,255,0.35);}
  .head{display:flex;align-items:center;gap:12px;margin-bottom:16px;}
  .avatar{width:44px;height:44px;border-radius:22px;object-fit:cover;background:#eee;}
  .avatar.placeholder{background:#ddd;}
  .author{font-size:14px;color:#888;}
  h1{font-size:26px;line-height:1.35;margin:0 0 14px;font-weight:700;color:#333;}
  .md{font-size:16px;line-height:1.7;color:#333;word-break:break-word;}
  .md h1,.md h2,.md h3{margin:1em 0 0.4em;line-height:1.3;}
  .md p{margin:0.55em 0;}
  .md pre,.md code{background:#F0F0EC;border-radius:6px;}
  .md pre{padding:12px;overflow:auto;font-size:13px;}
  .md code{padding:1px 4px;font-family:ui-monospace,Consolas,monospace;}
  .md pre code{padding:0;background:transparent;}
  .md blockquote{margin:0.6em 0;padding-left:12px;border-left:3px solid rgba(170,170,170,0.5);color:#666;}
  .md img{max-width:100%%;border-radius:8px;display:block;margin:10px 0;}
  .md hr{border:none;border-top:1px solid rgba(170,170,170,0.33);margin:16px 0;}
  .md .mermaid{background:#fff;border-radius:8px;padding:8px;margin:12px 0;}
  .footer{display:flex;align-items:center;gap:12px;margin-top:22px;padding-top:14px;border-top:1px solid rgba(170,170,170,0.33);}
  .footer .slogan{flex:1;font-size:12px;color:#888;line-height:1.4;}
  .footer img.qr{width:72px;height:72px;flex:none;}
</style>
</head>
<body>
<div class="card"><div class="frame"><div class="frame-inner">
  <div class="head">%s<div class="author">%s</div></div>
  <h1>%s</h1>
  <div class="md">%s</div>
  <div class="footer">
    <img class="qr" src="%s" alt="qr"/>
    <div class="slogan">%s</div>
  </div>
</div></div></div>
<script>
  try { mermaid.initialize({ startOnLoad: true, theme: "neutral" }); } catch (e) {}
</script>
</body></html>`, cardWidthPx, avatarHTML, author, title, body, qr, html.EscapeString(slogan))
}

var (
	reFence   = regexp.MustCompile("(?s)```([a-zA-Z0-9_-]*)\\n(.*?)```")
	reInline  = regexp.MustCompile("`([^`]+)`")
	reImage   = regexp.MustCompile(`!\[([^\]]*)\]\(([^)]+)\)`)
	reLink    = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reHeading = regexp.MustCompile(`(?m)^(#{1,3})\s+(.+)$`)
	reHR      = regexp.MustCompile(`(?m)^---\s*$`)
	reUL      = regexp.MustCompile(`(?m)^[-*]\s+(.+)$`)
	reQuote   = regexp.MustCompile(`(?m)^>\s?(.*)$`)
)

func markdownToHTML(md string) string {
	md = strings.ReplaceAll(md, "\r\n", "\n")
	fences := []string{}
	md = reFence.ReplaceAllStringFunc(md, func(m string) string {
		sub := reFence.FindStringSubmatch(m)
		if len(sub) < 3 {
			return m
		}
		lang := strings.ToLower(strings.TrimSpace(sub[1]))
		code := sub[2]
		var block string
		if lang == "mermaid" || lang == "mindmap" || lang == "flowchart" || lang == "graph" {
			block = `<div class="mermaid">` + html.EscapeString(strings.TrimSpace(code)) + `</div>`
		} else {
			block = `<pre><code>` + html.EscapeString(code) + `</code></pre>`
		}
		fences = append(fences, block)
		return fmt.Sprintf("\n@@FENCE%d@@\n", len(fences)-1)
	})
	var b strings.Builder
	for _, line := range strings.Split(md, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if strings.HasPrefix(trim, "@@FENCE") && strings.HasSuffix(trim, "@@") {
			b.WriteString(trim)
			b.WriteByte('\n')
			continue
		}
		if reHR.MatchString(line) {
			b.WriteString("<hr/>\n")
			continue
		}
		if m := reHeading.FindStringSubmatch(line); len(m) == 3 {
			level := len(m[1])
			fmt.Fprintf(&b, "<h%d>%s</h%d>\n", level, inlineFormat(m[2]), level)
			continue
		}
		if m := reUL.FindStringSubmatch(line); len(m) == 2 {
			fmt.Fprintf(&b, "<p>• %s</p>\n", inlineFormat(m[1]))
			continue
		}
		if m := reQuote.FindStringSubmatch(line); len(m) == 2 {
			fmt.Fprintf(&b, "<blockquote>%s</blockquote>\n", inlineFormat(m[1]))
			continue
		}
		fmt.Fprintf(&b, "<p>%s</p>\n", inlineFormat(line))
	}
	out := b.String()
	for i, block := range fences {
		out = strings.ReplaceAll(out, fmt.Sprintf("@@FENCE%d@@", i), block)
	}
	return out
}

func inlineFormat(s string) string {
	s = reImage.ReplaceAllStringFunc(s, func(m string) string {
		sub := reImage.FindStringSubmatch(m)
		if len(sub) < 3 {
			return html.EscapeString(m)
		}
		src := strings.TrimSpace(sub[2])
		if !(strings.HasPrefix(src, "http://") || strings.HasPrefix(src, "https://") || strings.HasPrefix(src, "data:")) {
			return html.EscapeString(m)
		}
		return fmt.Sprintf(`<img src="%s" alt="%s"/>`, html.EscapeString(src), html.EscapeString(sub[1]))
	})
	s = reLink.ReplaceAllStringFunc(s, func(m string) string {
		sub := reLink.FindStringSubmatch(m)
		if len(sub) < 3 {
			return html.EscapeString(m)
		}
		return fmt.Sprintf(`<a href="%s">%s</a>`, html.EscapeString(sub[2]), html.EscapeString(sub[1]))
	})
	s = reInline.ReplaceAllStringFunc(s, func(m string) string {
		sub := reInline.FindStringSubmatch(m)
		if len(sub) < 2 {
			return html.EscapeString(m)
		}
		return `<code>` + html.EscapeString(sub[1]) + `</code>`
	})
	if !strings.Contains(s, "<") {
		return html.EscapeString(s)
	}
	return s
}
