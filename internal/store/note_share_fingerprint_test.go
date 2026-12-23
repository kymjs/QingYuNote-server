package store

import "testing"

func TestShareReviewFingerprintIgnoresAssetHostChange(t *testing.T) {
	title := "标题"
	text := "正文不变"
	md1 := "![cover](https://cdn.example.com/1_asset_aaa.jpg)\n\n正文不变"
	md2 := "![cover](https://cdn.other.com/1_asset_aaa.jpg)\n\n正文不变"
	assets1 := `[{"id":"aaa","url":"https://cdn.example.com/1_asset_aaa.jpg"}]`
	assets2 := `[{"id":"aaa","url":"https://cdn.other.com/1_asset_aaa.jpg"}]`
	payload1 := `{"raw_md":"![cover](https://cdn.example.com/1_asset_aaa.jpg)"}`
	payload2 := `{"raw_md":"![cover](https://cdn.other.com/1_asset_aaa.jpg)"}`

	a := shareReviewFingerprint(title, md1, text, assets1, 1, payload1)
	b := shareReviewFingerprint(title, md2, text, assets2, 1, payload2)
	if a != b {
		t.Fatalf("same asset filename should keep fingerprint: %s vs %s", a, b)
	}
}

func TestShareReviewFingerprintChangesWhenTextChanges(t *testing.T) {
	assets := `[{"id":"aaa","url":"https://cdn.example.com/a.jpg"}]`
	a := shareReviewFingerprint("标题", "旧正文", "旧正文", assets, 1, `{}`)
	b := shareReviewFingerprint("标题", "新正文", "新正文", assets, 1, `{}`)
	if a == b {
		t.Fatal("edited content must change fingerprint")
	}
}

func TestShareReviewFingerprintChangesWhenAssetFileChanges(t *testing.T) {
	a := shareReviewFingerprint("标题", "![x](https://cdn.example.com/1_asset_aaa.jpg)", "正文", `[{"id":"0","url":"https://cdn.example.com/1_asset_aaa.jpg"}]`, 1, `{}`)
	b := shareReviewFingerprint("标题", "![x](https://cdn.example.com/1_asset_bbb.jpg)", "正文", `[{"id":"0","url":"https://cdn.example.com/1_asset_bbb.jpg"}]`, 1, `{}`)
	if a == b {
		t.Fatal("replaced image must change fingerprint")
	}
}
