package sharerender

import (
	"encoding/base64"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"
)

// PublicPageInput 公开分享页（Markdown HTML 直出）。
type PublicPageInput struct {
	Title            string
	ContentMD        string
	ContentText      string
	AuthorName       string
	AuthorAvatarURL  string
	ViewCount        int64
	ImageURL         string
	FallbackImageURL string
	PageURL          string
	NoIndex          bool
}

// OGDescription 去掉 Markdown 后取前 n 个字符，供微信等链接卡片使用。
func OGDescription(plain string, n int) string {
	if n <= 0 {
		n = 30
	}
	s := strings.Join(strings.Fields(strings.TrimSpace(plain)), " ")
	if s == "" {
		return "轻羽云笔记分享"
	}
	r := []rune(s)
	if utf8.RuneCountInString(s) > n {
		s = string(r[:n])
	}
	return s
}

// MarkdownToHTML 导出 Markdown→HTML（安全 escape + mermaid/code fence）。
func MarkdownToHTML(md string) string {
	return markdownToHTML(md)
}

func shareOGMeta(title, description, imageURL, pageURL string) string {
	t := html.EscapeString(strings.TrimSpace(title))
	if t == "" {
		t = "无标题"
	}
	d := html.EscapeString(OGDescription(description, 30))
	img := html.EscapeString(strings.TrimSpace(imageURL))
	url := html.EscapeString(strings.TrimSpace(pageURL))
	var b strings.Builder
	b.WriteString(fmt.Sprintf(`<meta property="og:type" content="article"/>` + "\n"))
	b.WriteString(fmt.Sprintf(`<meta property="og:title" content="%s"/>`+"\n", t))
	b.WriteString(fmt.Sprintf(`<meta property="og:description" content="%s"/>`+"\n", d))
	b.WriteString(fmt.Sprintf(`<meta name="description" content="%s"/>`+"\n", d))
	if img != "" {
		b.WriteString(fmt.Sprintf(`<meta property="og:image" content="%s"/>`+"\n", img))
		b.WriteString(fmt.Sprintf(`<meta property="og:image:secure_url" content="%s"/>`+"\n", img))
		b.WriteString(fmt.Sprintf(`<meta property="og:image:type" content="image/jpeg"/>` + "\n"))
		b.WriteString(fmt.Sprintf(`<meta itemprop="image" content="%s"/>`+"\n", img))
		b.WriteString(fmt.Sprintf(`<meta name="twitter:card" content="summary_large_image"/>` + "\n"))
		b.WriteString(fmt.Sprintf(`<meta name="twitter:image" content="%s"/>`+"\n", img))
	}
	if url != "" {
		b.WriteString(fmt.Sprintf(`<meta property="og:url" content="%s"/>`+"\n", url))
	}
	b.WriteString(fmt.Sprintf(`<meta name="twitter:title" content="%s"/>`+"\n", t))
	b.WriteString(fmt.Sprintf(`<meta name="twitter:description" content="%s"/>`+"\n", d))
	return b.String()
}

const publicShareOfficialURL = "https://note.kymjs.com"
const publicShareDownloadLabel = "下载轻羽云笔记"
const publicShareMobileDownloadLabel = "点击下载"

const publicSharePageCSS = `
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
  .md img{max-width:100%;height:auto;border-radius:8px;display:block;margin:10px 0;}
  .md hr{border:none;border-top:1px solid rgba(170,170,170,0.33);margin:16px 0;}
  .md .mermaid{background:#fff;border-radius:8px;padding:8px;margin:12px 0;}
  .md a{color:#2F6FED;text-decoration:none;}
  .md .table-wrap{overflow:auto;margin:12px 0;}
  .md table{border-collapse:collapse;width:100%;font-size:14px;}
  .md th,.md td{border:1px solid rgba(170,170,170,0.45);padding:8px 10px;text-align:left;}
  .md th{background:rgba(255,255,255,0.55);}
  .footer{display:flex;align-items:center;gap:12px;margin-top:22px;padding-top:14px;border-top:1px solid rgba(170,170,170,0.33);}
  .footer .slogan{flex:1;font-size:12px;color:#888;line-height:1.4;}
  .footer img.qr{width:72px;height:72px;flex:none;}
  .footer .dl-btn,.desk-dl .desk-dl-btn{
    display:inline-flex;align-items:center;justify-content:center;
    box-sizing:border-box;min-height:36px;padding:8px 12px;
    border-radius:8px;background:#4A7C59;color:#fff;font-size:13px;
    line-height:1.3;text-decoration:none;text-align:center;white-space:nowrap;
  }
  .footer .dl-btn{display:none;flex:none;}
  .desk-dl{
    display:none;position:fixed;top:28px;right:28px;z-index:20;
    width:136px;flex-direction:column;align-items:center;gap:10px;
    padding:12px 10px 10px;background:rgba(255,255,255,0.78);
    border:1px solid rgba(170,170,170,0.33);border-radius:12px;
    box-shadow:0 8px 24px rgba(40,80,40,0.08);
  }
  .desk-dl img.qr{width:112px;height:112px;display:block;}
  .desk-dl .desk-dl-btn{width:100%;font-size:12px;padding:8px 6px;white-space:normal;}
  @media (min-width:1100px){
    html:not(.is-phone) .desk-dl{display:flex;}
  }
  @media (max-width:768px){
    html,body{background:linear-gradient(135deg,#FAF6EE,#D8E4CC);}
    .wrap{max-width:none;width:100%;margin:0;padding:0;}
    .card{width:100%;min-height:100vh;min-height:100dvh;border-radius:0;}
    html:not(.is-pc) .footer img.qr{display:none;}
    html:not(.is-pc) .footer .dl-btn{display:inline-flex;}
    html:not(.is-pc) .footer{cursor:pointer;}
    .desk-dl{display:none !important;}
  }
  html.is-phone .footer img.qr{display:none;}
  html.is-phone .footer .dl-btn{display:inline-flex;}
  html.is-phone .footer{cursor:pointer;}
  html.is-phone .desk-dl{display:none !important;}
  html.is-pc .footer .dl-btn{display:none;}
  html.is-pc .footer img.qr{display:block;}
`

const publicShareDownloadScript = `<script>
(function () {
  var OFFICIAL_URL = 'https://note.kymjs.com';
  var APPSTORE_URL = 'https://apps.apple.com/cn/app/paste-limitless-clipboard/id6764479359';
  var HARMONY_URL = 'https://appgallery.huawei.com/app/detail?id=com.kymjs.note';
  var ANDROID_JSON_URL = 'https://cdn.kymjs.com:8843/note/android.json';
  var ANDROID_CDN_PREFIX = 'https://cdn.kymjs.com:8843/note/qingyu_note-v';
  var ANDROID_FALLBACK_URL = 'https://cdn.kymjs.com:8843/note/qingyu_note-v1.1.14.apk';
  var ANDROID_VIVO_URL = 'https://detail-browser.vivo.com.cn/v115/index.html?appId=4615351&resource=301&source=2';
  var ANDROID_MARKET_URL = 'market://details?id=com.kymjs.note';
  var ANDROID_WECHAT_URL = 'https://sj.qq.com/appdetail/com.kymjs.note';
  var cachedCdnUrl = null;
  var cdnUrlPromise = null;

  function getUaString() {
    var n = window.navigator || {};
    return [n.userAgent, n.appVersion, n.vendor].filter(Boolean).join(' ');
  }

  function isWeChatBrowser() {
    var ua = getUaString().toLowerCase();
    if (ua.indexOf('micromessenger') !== -1) return true;
    if (ua.indexOf('wechat') !== -1) return true;
    if (ua.indexOf('wxwork') !== -1) return true;
    if (typeof window.WeixinJSBridge !== 'undefined') return true;
    if (window.__wxjs_environment) return true;
    return false;
  }

  function isPhoneClient() {
    var ua = getUaString();
    if (/iPhone|iPod|iPad|Android|HarmonyOS|OpenHarmony|ArkWeb/i.test(ua)) return true;
    if (/Macintosh/i.test(ua) && (navigator.maxTouchPoints || 0) > 1) return true;
    return !!(window.matchMedia && window.matchMedia('(max-width: 768px)').matches);
  }

  function applyClientClass() {
    var root = document.documentElement;
    if (isPhoneClient()) {
      root.classList.add('is-phone');
      root.classList.remove('is-pc');
    } else {
      root.classList.add('is-pc');
      root.classList.remove('is-phone');
    }
  }

  function buildCdnUrlFromRelease(latestRelease) {
    if (!latestRelease || typeof latestRelease !== 'string') return null;
    var version = latestRelease.replace(/^v/i, '').trim();
    if (!version) return null;
    return ANDROID_CDN_PREFIX + version + '.apk';
  }

  function fetchLatestCdnUrl() {
    if (cachedCdnUrl) return Promise.resolve(cachedCdnUrl);
    if (cdnUrlPromise) return cdnUrlPromise;
    cdnUrlPromise = fetch(ANDROID_JSON_URL, { cache: 'no-cache' })
      .then(function (res) {
        if (!res.ok) throw new Error('android.json http ' + res.status);
        return res.json();
      })
      .then(function (data) {
        var url = buildCdnUrlFromRelease(data && data.latestRelease);
        if (!url) throw new Error('android.json missing latestRelease');
        cachedCdnUrl = url;
        return cachedCdnUrl;
      })
      .catch(function () {
        cachedCdnUrl = ANDROID_FALLBACK_URL;
        return cachedCdnUrl;
      });
    return cdnUrlPromise;
  }

  function resolveAndroidDownloadUrl(cdnUrl) {
    var ua = getUaString();
    var uaLower = ua.toLowerCase();
    var isAndroid = uaLower.indexOf('android') !== -1;
    var isVivo = uaLower.indexOf('vivo') !== -1;
    if (isWeChatBrowser()) return ANDROID_WECHAT_URL;
    if (isVivo) return ANDROID_VIVO_URL;
    if (isAndroid) return ANDROID_MARKET_URL;
    return cdnUrl || ANDROID_FALLBACK_URL;
  }

  function goMobileDownload() {
    var uaLower = getUaString().toLowerCase();
    if (/harmonyos|openharmony|arkweb/.test(uaLower)) {
      window.location.href = HARMONY_URL;
      return;
    }
    if (uaLower.indexOf('android') !== -1) {
      fetchLatestCdnUrl().then(function (cdnUrl) {
        window.location.href = resolveAndroidDownloadUrl(cdnUrl);
      });
      return;
    }
    if (/iphone|ipad|ipod|macintosh|mac os x/.test(uaLower)) {
      window.location.href = APPSTORE_URL;
      return;
    }
    window.location.href = OFFICIAL_URL;
  }

  applyClientClass();
  if (window.matchMedia) {
    var mq = window.matchMedia('(max-width: 768px)');
    if (mq.addEventListener) mq.addEventListener('change', applyClientClass);
    else if (mq.addListener) mq.addListener(applyClientClass);
  }
  window.addEventListener('resize', applyClientClass);

  if (/android/i.test(getUaString())) {
    fetchLatestCdnUrl();
    document.addEventListener('WeixinJSBridgeReady', fetchLatestCdnUrl, false);
  }

  var footer = document.getElementById('share-footer');
  if (footer) {
    footer.addEventListener('click', function (e) {
      if (!isPhoneClient()) return;
      e.preventDefault();
      goMobileDownload();
    });
  }
})();
</script>`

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
	descSrc := strings.TrimSpace(in.ContentText)
	if descSrc == "" {
		descSrc = in.ContentMD
	}
	ogImage := shareCardImageURL(in)
	og := shareOGMeta(in.Title, descSrc, ogImage, in.PageURL)
	thumb := wechatThumbImg(ogImage, in.FallbackImageURL)
	body := markdownToHTML(in.ContentMD)
	robots := ""
	if in.NoIndex {
		robots = `<meta name="robots" content="noindex,nofollow"/>` + "\n"
	}
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-Hans">
<head>
<meta charset="utf-8"/>
%s<meta name="viewport" content="width=device-width, initial-scale=1"/>
<title>%s · 轻羽云笔记</title>
%s<style>%s</style>
</head>
<body>
%s
<aside class="desk-dl" aria-label="下载轻羽云笔记">
  <img class="qr" src="%s" alt="轻羽云笔记官网二维码"/>
  <a class="desk-dl-btn" href="%s">%s</a>
</aside>
<div class="wrap"><div class="card"><div class="frame"><div class="frame-inner">
  <div class="head">%s<div class="author">%s</div></div>
  <div class="views">阅读 %d 次</div>
  <h1 class="title">%s</h1>
  <div class="md">%s</div>
  <div class="footer" id="share-footer">
    <img class="qr" src="%s" alt="qr"/>
    <a class="dl-btn" id="share-dl-btn" href="%s">%s</a>
    <div class="slogan">%s</div>
  </div>
</div></div></div></div>
%s
%s
</body></html>`, robots, title, og, publicSharePageCSS, thumb, qr, publicShareOfficialURL, publicShareDownloadLabel, avatarHTML, author, in.ViewCount, title, body, qr, publicShareOfficialURL, publicShareMobileDownloadLabel, html.EscapeString(slogan), mermaidBootScript(in.ContentMD), publicShareDownloadScript)
}

func shareCardImageURL(in PublicPageInput) string {
	img := strings.TrimSpace(in.ImageURL)
	if img != "" {
		return img
	}
	return strings.TrimSpace(in.FallbackImageURL)
}

func wechatThumbImg(imageURL, fallbackURL string) string {
	img := html.EscapeString(strings.TrimSpace(imageURL))
	fallback := html.EscapeString(strings.TrimSpace(fallbackURL))
	if img == "" {
		img = fallback
	}
	if img == "" {
		return ""
	}
	onerror := ""
	if fallback != "" && fallback != img {
		onerror = fmt.Sprintf(` onerror="this.onerror=null;this.src='%s';"`, fallback)
	}
	// 微信内分享抓取页面第一张 ≥300×300 的图；不能 display:none，也不能把 img 缩成 1px。
	return fmt.Sprintf(`<img src="%s" alt="" width="300" height="300" style="position:absolute;left:-9999px;top:0;width:300px;height:300px;"%s/>`, img, onerror)
}

func mermaidBootScript(md string) string {
	if !contentNeedsMermaid(md) {
		return ""
	}
	return `<script src="https://cdn.jsdelivr.net/npm/mermaid@10/dist/mermaid.min.js" defer></script>
<script>
  function bootMermaid() {
    try { mermaid.initialize({ startOnLoad: true, theme: "neutral" }); } catch (e) {}
  }
  if (window.mermaid) { bootMermaid(); }
  else { window.addEventListener('load', bootMermaid); }
</script>`
}

func contentNeedsMermaid(md string) bool {
	lower := strings.ToLower(md)
	return strings.Contains(lower, "```mermaid") ||
		strings.Contains(lower, "```mindmap") ||
		strings.Contains(lower, "```flowchart") ||
		strings.Contains(lower, "```graph")
}

// BuildPendingSharePageHTML 审核未完成时仍直出标题和正文，避免打开分享页空等。
func BuildPendingSharePageHTML(in PublicPageInput) string {
	in.NoIndex = true
	return BuildPublicSharePageHTML(in)
}
