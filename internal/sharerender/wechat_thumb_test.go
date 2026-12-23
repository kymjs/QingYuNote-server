package sharerender

import (
	"bytes"
	"image"
	"image/jpeg"
	"testing"
)

func TestWeChatShareThumbJPEGIs300AndSmall(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	var raw bytes.Buffer
	if err := jpeg.Encode(&raw, src, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	got := WeChatShareThumbJPEG(raw.Bytes())
	img, err := jpeg.Decode(bytes.NewReader(got))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 300 || img.Bounds().Dy() != 300 {
		t.Fatalf("size=%v", img.Bounds())
	}
	if len(got) > wechatThumbMaxByte {
		t.Fatalf("thumb too large: %d", len(got))
	}
}

func TestHTTPSImageURLUpgradesHTTP(t *testing.T) {
	got := HTTPSImageURL("http://cdn.example.com/a.jpg")
	if got != "https://cdn.example.com/a.jpg" {
		t.Fatalf("got %s", got)
	}
}

func TestHTTPSImageURLRewritesLegacyShareCDN(t *testing.T) {
	cases := []struct {
		in, want string
	}{
		{"https://cdn.kymjs.com:8843/note-share/a.jpg", "https://cdn2.kymjs.com/note-share/a.jpg"},
		{"http://cdn.kymjs.com:8843/note-share/a.jpg", "https://cdn2.kymjs.com/note-share/a.jpg"},
		{"https://cdn.kymjs.com:8843/note-share", "https://cdn2.kymjs.com/note-share"},
		{"https://cdn.kymjs.com:8843/note-share/dir/b.png?x=1", "https://cdn2.kymjs.com/note-share/dir/b.png?x=1"},
		{"https://cdn.kymjs.com:8843/note/android.json", "https://cdn.kymjs.com:8843/note/android.json"},
		{"https://cdn.example.com/note-share/a.jpg", "https://cdn.example.com/note-share/a.jpg"},
	}
	for _, c := range cases {
		if got := HTTPSImageURL(c.in); got != c.want {
			t.Fatalf("HTTPSImageURL(%q)=%q want %q", c.in, got, c.want)
		}
	}
}
