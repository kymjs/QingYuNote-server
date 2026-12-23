package api

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kymjs/noteapi/internal/sharerender"
	"github.com/kymjs/noteapi/internal/store"
)

const shareCardImageFetchTimeout = 4 * time.Second

func (s *Server) writeShareCardImage(w http.ResponseWriter, r *http.Request, row *store.NoteShareRow) {
	ctx := r.Context()
	for _, candidate := range s.shareCardImageCandidates(row) {
		data, _, ok := fetchPublicShareImage(ctx, candidate)
		if !ok {
			continue
		}
		writeShareImageBytes(w, r, "image/jpeg", sharerender.WeChatShareThumbJPEG(data))
		return
	}
	writeShareImageBytes(w, r, "image/jpeg", sharerender.IconSharedApp300JPG)
}

func (s *Server) shareCardImageCandidates(row *store.NoteShareRow) []string {
	seen := map[string]struct{}{}
	var out []string
	add := func(raw string) {
		u := wechatShareImageURL(raw)
		if !shareAssetLooksLikeImage(u) {
			return
		}
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	if assets, err := row.Assets(); err == nil {
		for _, a := range assets {
			add(a.URL)
		}
	}
	md := stripNoteStateBlock(row.ContentMD)
	for _, u := range markdownImageURLs(md) {
		add(u)
	}
	return out
}

func markdownImageURLs(md string) []string {
	var out []string
	rest := md
	for {
		u := firstMarkdownImageURL(rest)
		if u == "" {
			return out
		}
		out = append(out, u)
		i := strings.Index(rest, u)
		if i < 0 {
			return out
		}
		rest = rest[i+len(u):]
	}
}

func fetchPublicShareImage(ctx context.Context, raw string) ([]byte, string, bool) {
	if !isPublicHTTPImageURL(raw) {
		return nil, "", false
	}
	reqCtx, cancel := context.WithTimeout(ctx, shareCardImageFetchTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, "", false
	}
	req.Header.Set("User-Agent", "QingyuNoteShareCard/1.0")
	client := &http.Client{
		Timeout: shareCardImageFetchTimeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 4 {
				return http.ErrUseLastResponse
			}
			if !isPublicHTTPImageURL(req.URL.String()) {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", false
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", false
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxShareAssetBytes+1))
	if err != nil || len(data) == 0 || len(data) > maxShareAssetBytes {
		return nil, "", false
	}
	ct, _ := sniffImage(data)
	if ct == "" {
		return nil, "", false
	}
	return data, ct, true
}

func isPublicHTTPImageURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.TrimSpace(u.Hostname())
	if host == "" {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return false
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		// 解析失败时仍允许公网域名，由后续 GET 失败回退。
		return !strings.Contains(host, ":")
	}
	for _, ip := range ips {
		if !isPublicIP(ip) {
			return false
		}
	}
	return true
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() {
		return false
	}
	return true
}

func writeShareImageBytes(w http.ResponseWriter, r *http.Request, contentType string, data []byte) {
	if contentType == "" {
		contentType = "image/jpeg"
	}
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Cache-Control", "public, max-age=300")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodHead {
		w.WriteHeader(http.StatusOK)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
