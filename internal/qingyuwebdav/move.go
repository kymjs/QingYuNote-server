package qingyuwebdav

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"
)

// MoveNotesDir 将 WebDAV 上的笔记目录从 oldNotesDir 搬到 newNotesDir（如 /42/ → /100/）。
// 源目录不存在视为成功；目标已存在则失败，避免覆盖。
func MoveNotesDir(ctx context.Context, baseURL, webdavUser, webdavPass, oldNotesDir, newNotesDir string) error {
	src := joinNotesURL(baseURL, oldNotesDir)
	dst := joinNotesURL(baseURL, newNotesDir)
	if src == "" || dst == "" {
		return errors.New("empty_notes_url")
	}
	if strings.TrimRight(src, "/") == strings.TrimRight(dst, "/") {
		return errors.New("same_notes_url")
	}

	cli := &http.Client{Timeout: 3 * time.Minute}

	srcExists, err := propfindExists(cli, src, webdavUser, webdavPass)
	if err != nil {
		return err
	}
	if !srcExists {
		return nil
	}

	dstExists, err := propfindExists(cli, dst, webdavUser, webdavPass)
	if err != nil {
		return err
	}
	if dstExists {
		return errors.New("destination_exists")
	}

	return doMove(ctx, cli, src, dst, webdavUser, webdavPass)
}

func propfindExists(cli *http.Client, rawURL, user, pass string) (bool, error) {
	req, err := http.NewRequest("PROPFIND", rawURL, strings.NewReader(propfindBody))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Depth", "0")
	req.SetBasicAuth(user, pass)
	resp, err := cli.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return false, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return false, errors.New("propfind_failed")
	}
	return true, nil
}

func doMove(ctx context.Context, cli *http.Client, srcURL, dstURL, user, pass string) error {
	req, err := http.NewRequestWithContext(ctx, "MOVE", srcURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Destination", dstURL)
	req.Header.Set("Overwrite", "F")
	req.SetBasicAuth(user, pass)
	resp, err := cli.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return nil
	}
	return errors.New("move_failed")
}
