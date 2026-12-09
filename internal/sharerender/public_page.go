package sharerender

import (
	"encoding/base64"
	"fmt"
	"html"
	"strings"
)

// PublicPageInput 公开分享页（Markdown HTML 直出）。
type PublicPageInput struct {
	Title           string
	ContentMD       string
	AuthorName      string
	AuthorAvatarURL string
	ViewCount       int64
}

// MarkdownToHTML 导出 Markdown→HTML（安全 escape + mermaid/code fence）。
func MarkdownToHTML(md string) string {
	return markdownToHTML(md)
}

// BuildPublicSharePageHTML 轻羽浅色阅读壳 + Markdown 正文（响应式，非截图卡片）。
func BuildPublicSharePageHTML(in PublicPageInput) string {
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
<title>%s · 轻羽云笔记</title>
<script src="https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.min.js"></script>
<style>
  html,body{margin:0;padding:0;background:#FAF6EE;}
  body{font-family:"PingFang SC","Microsoft YaHei","Noto Sans SC",sans-serif;color:#333;}
  .wrap{max-width:760px;margin:0 auto;padding:20px 14px 48px;box-sizing:border-box;}
  .card{box-sizing:border-box;padding:22px 18px 16px;background:linear-gradient(135deg,#FAF6EE,#D8E4CC);border-radius:12px;}
  .frame{border:1px solid rgba(170,170,170,0.33);padding:3px;border-radius:10px;}
  .frame-inner{border:1px solid rgba(170,170,170,0.33);padding:18px 16px 14px;background:rgba(255,255,255,0.45);border-radius:8px;}
  .head{display:flex;align-items:center;gap:12px;margin-bottom:8px;}
  .avatar{width:40px;height:40px;border-radius:20px;object-fit:cover;background:#eee;flex:none;}
  .avatar.placeholder{background:#ddd;}
  .author{font-size:14px;color:#888;}
  .views{font-size:13px;color:#888;margin:0 0 12px;}
  h1.title{font-size:24px;line-height:1.35;margin:0 0 14px;font-weight:700;color:#333;}
  .md{font-size:16px;line-height:1.75;color:#333;word-break:break-word;}
  .md h1,.md h2,.md h3,.md h4,.md h5,.md h6{margin:1em 0 0.4em;line-height:1.3;}
  .md h1{font-size:1.55em}.md h2{font-size:1.35em}.md h3{font-size:1.2em}
  .md h4{font-size:1.1em}.md h5,.md h6{font-size:1em}
  .md p{margin:0.55em 0;}
  .md ul,.md ol{margin:0.45em 0;padding-left:1.4em}
  .md li{margin:0.2em 0;}
  .md ul.task-list{list-style:none;padding-left:0;}
  .md .task{margin:0.35em 0;}
  .md .task label{display:flex;align-items:flex-start;gap:8px;cursor:default;}
  .md .task input[type=checkbox]{margin-top:0.35em;flex:none;accent-color:#4A7C59;}
  .md pre,.md code{background:#F0F0EC;border-radius:6px;}
  .md pre{padding:12px;overflow:auto;font-size:13px;}
  .md pre.math{white-space:pre-wrap;font-family:ui-monospace,Consolas,monospace;}
  .md code{padding:1px 4px;font-family:ui-monospace,Consolas,monospace;}
  .md code.math-inline{background:#EEF3EA;}
  .md pre code{padding:0;background:transparent;}
  .md blockquote{margin:0.6em 0;padding-left:12px;border-left:3px solid rgba(170,170,170,0.5);color:#666;}
  .md img{max-width:100%%;height:auto;border-radius:8px;display:block;margin:10px 0;}
  .md hr{border:none;border-top:1px solid rgba(170,170,170,0.33);margin:16px 0;}
  .md .mermaid{background:#fff;border-radius:8px;padding:8px;margin:12px 0;}
  .md a{color:#2F6FED;text-decoration:none;}
  .md .table-wrap{overflow:auto;margin:12px 0;}
  .md table{border-collapse:collapse;width:100%%;font-size:14px;}
  .md th,.md td{border:1px solid rgba(170,170,170,0.45);padding:8px 10px;text-align:left;}
  .md th{background:rgba(255,255,255,0.55);}
  .footer{display:flex;align-items:center;gap:12px;margin-top:22px;padding-top:14px;border-top:1px solid rgba(170,170,170,0.33);}
  .footer .slogan{flex:1;font-size:12px;color:#888;line-height:1.4;}
  .footer img.qr{width:72px;height:72px;flex:none;}
</style>
</head>
<body>
<div class="wrap"><div class="card"><div class="frame"><div class="frame-inner">
  <div class="head">%s<div class="author">%s</div></div>
  <div class="views">阅读 %d 次</div>
  <h1 class="title">%s</h1>
  <div class="md">%s</div>
  <div class="footer">
    <img class="qr" src="%s" alt="qr"/>
    <div class="slogan">%s</div>
  </div>
</div></div></div></div>
<script>
  try { mermaid.initialize({ startOnLoad: true, theme: "neutral" }); } catch (e) {}
</script>
</body></html>`, title, avatarHTML, author, in.ViewCount, title, body, qr, html.EscapeString(slogan))
}
