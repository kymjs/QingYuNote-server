package sharerender

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	_ "image/png"
	"strings"
)

const (
	wechatThumbSize    = 300
	wechatThumbMaxByte = 32 << 10
)

const (
	legacyShareCDNPrefix = "cdn.kymjs.com:8843/note-share"
	publicShareCDNBase   = "https://cdn2.kymjs.com/note-share"
)

// HTTPSImageURL 微信内页是 https，正文图需要升到 https，避免混合内容被拦截。
// 同时把旧分享 CDN（cdn.kymjs.com:8843/note-share）改写到 cdn2。
func HTTPSImageURL(raw string) string {
	u := strings.TrimSpace(raw)
	if strings.HasPrefix(u, "http://") {
		u = "https://" + strings.TrimPrefix(u, "http://")
	}
	return rewriteLegacyShareCDN(u)
}

func rewriteLegacyShareCDN(u string) string {
	rest, ok := stripShareCDNPrefix(u, "https://"+legacyShareCDNPrefix)
	if !ok {
		rest, ok = stripShareCDNPrefix(u, "http://"+legacyShareCDNPrefix)
	}
	if !ok {
		return u
	}
	return publicShareCDNBase + rest
}

func stripShareCDNPrefix(u, prefix string) (string, bool) {
	if u == prefix {
		return "", true
	}
	if strings.HasPrefix(u, prefix+"/") || strings.HasPrefix(u, prefix+"?") || strings.HasPrefix(u, prefix+"#") {
		return u[len(prefix):], true
	}
	return "", false
}

// WeChatShareThumbJPEG 生成朋友圈可抓取的 300×300 JPEG。
// 微信内分享会在约 1 秒内找第一张边长大于 290 的图，原图过大或非 JPEG 时容易丢图。
func WeChatShareThumbJPEG(src []byte) []byte {
	img, _, err := image.Decode(bytes.NewReader(src))
	if err != nil || img == nil {
		return IconSharedApp300JPG
	}
	thumb := cropSquareThumb(img, wechatThumbSize)
	for _, q := range []int{82, 72, 62, 52} {
		var buf bytes.Buffer
		if err := jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: q}); err != nil {
			continue
		}
		if buf.Len() <= wechatThumbMaxByte || q == 52 {
			return buf.Bytes()
		}
	}
	return IconSharedApp300JPG
}

func cropSquareThumb(src image.Image, size int) *image.RGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	side := w
	if h < side {
		side = h
	}
	if side <= 0 {
		side = 1
	}
	x0 := b.Min.X + (w-side)/2
	y0 := b.Min.Y + (h-side)/2
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := 0; y < size; y++ {
		sy := y0 + y*side/size
		for x := 0; x < size; x++ {
			sx := x0 + x*side/size
			dst.Set(x, y, color.RGBAModel.Convert(src.At(sx, sy)))
		}
	}
	return dst
}
