package api

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/kymjs/noteapi/internal/sharerender"
	"github.com/kymjs/noteapi/internal/store"
)

func TestShareCardImageCandidatesPrefersAssetsThenMarkdown(t *testing.T) {
	s := &Server{}
	row := &store.NoteShareRow{
		AssetsJSON: `[{"id":"1","url":"http://cdn.example.com/a.png"},{"id":"2","url":"https://cdn.example.com/b.mp3"}]`,
		ContentMD:  "前文\n\n![图](https://cdn.example.com/c.jpg)\n",
	}
	got := s.shareCardImageCandidates(row)
	if len(got) != 2 {
		t.Fatalf("candidates=%v", got)
	}
	if got[0] != "https://cdn.example.com/a.png" {
		t.Fatalf("first=%s", got[0])
	}
	if got[1] != "https://cdn.example.com/c.jpg" {
		t.Fatalf("second=%s", got[1])
	}
}

func TestShareCardImageCandidatesRewritesLegacyShareCDN(t *testing.T) {
	s := &Server{}
	row := &store.NoteShareRow{
		AssetsJSON: `[{"id":"1","url":"https://cdn.kymjs.com:8843/note-share/a.png"}]`,
		ContentMD:  "![图](http://cdn.kymjs.com:8843/note-share/b.jpg)\n",
	}
	got := s.shareCardImageCandidates(row)
	if len(got) != 2 {
		t.Fatalf("candidates=%v", got)
	}
	if got[0] != "https://cdn2.kymjs.com/note-share/a.png" {
		t.Fatalf("first=%s", got[0])
	}
	if got[1] != "https://cdn2.kymjs.com/note-share/b.jpg" {
		t.Fatalf("second=%s", got[1])
	}
}

func TestWriteShareCardImageFallsBackWhenNoDisplayableImage(t *testing.T) {
	s := &Server{}
	row := &store.NoteShareRow{
		AssetsJSON: `[{"id":"1","url":"http://127.0.0.1/private.png"}]`,
		ContentMD:  "没有可用配图",
	}
	req := httptest.NewRequest(http.MethodGet, "/share/1/n?card=image", nil)
	rr := httptest.NewRecorder()
	s.writeShareCardImage(rr, req, row)
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if rr.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatalf("content-type=%s", rr.Header().Get("Content-Type"))
	}
	if rr.Body.Len() != len(sharerender.IconSharedApp300JPG) {
		t.Fatalf("fallback bytes=%d want %d", rr.Body.Len(), len(sharerender.IconSharedApp300JPG))
	}
}

func TestIsPublicIPRejectsLoopbackAndPrivate(t *testing.T) {
	if isPublicIP(net.ParseIP("127.0.0.1")) {
		t.Fatal("loopback should be rejected")
	}
	if isPublicIP(net.ParseIP("10.0.0.8")) {
		t.Fatal("private should be rejected")
	}
	if isPublicIP(net.ParseIP("192.168.1.2")) {
		t.Fatal("private should be rejected")
	}
	if !isPublicIP(net.ParseIP("1.1.1.1")) {
		t.Fatal("public ip should pass")
	}
}

func TestFetchPublicShareImageRejectsLocalURL(t *testing.T) {
	if _, _, ok := fetchPublicShareImage(t.Context(), "http://127.0.0.1/a.png"); ok {
		t.Fatal("local url should not be fetched")
	}
}

func TestShareWeChatCardURLUsesNoteAPIPath(t *testing.T) {
	s := &Server{}
	got := s.shareWeChatCardURL(&store.NoteShareRow{UserID: 6, NoteID: "abc"})
	want := "https://noteapi.kymjs.com/api/v1/public/shares/6/abc/card.jpg"
	if got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
