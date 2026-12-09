package sharewebdav

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
)

// PutStatusError WebDAV 非 2xx。
type PutStatusError struct {
	StatusCode int
	TargetURL  string
	Body       string
}

func (e *PutStatusError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("put_status_%d: %s", e.StatusCode, strings.TrimSpace(e.Body))
}

// PutObject 上传到 baseURL/relPath；relPath 允许一层子路径，禁止 ..。
func PutObject(ctx context.Context, baseURL, user, pass, relPath string, body io.Reader, contentType string, size int64) error {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	if base == "" || rel == "" {
		return errors.New("empty_path")
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return errors.New("bad_rel_path")
		}
	}
	baseU, err := url.Parse(base)
	if err != nil || baseU.Scheme == "" || baseU.Host == "" {
		return fmt.Errorf("parse_base: %w", err)
	}
	u := baseU.JoinPath(strings.Split(rel, "/")...)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, u.String(), body)
	if err != nil {
		return err
	}
	if ct := strings.TrimSpace(contentType); ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	if size >= 0 {
		req.ContentLength = size
	}
	req.SetBasicAuth(strings.TrimSpace(user), pass)
	resp, err := (&http.Client{Timeout: 3 * time.Minute}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	return &PutStatusError{StatusCode: resp.StatusCode, TargetURL: u.Path, Body: string(b)}
}

// PublicURL 拼接公网 URL。
func PublicURL(publicBase, relPath string) string {
	base := strings.TrimRight(strings.TrimSpace(publicBase), "/")
	rel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/"), "/")
	return base + "/" + path.Clean(rel)
}
