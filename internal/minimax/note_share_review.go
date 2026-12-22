package minimax

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const noteShareReviewSystemPrompt = `你是笔记公开分享内容审核员，必须严格按照中华人民共和国法律法规及互联网信息内容管理要求审核即将公开展示的笔记正文与配图。只输出一个 JSON 对象，不要 markdown，不要其它文字。
字段：
pass: 布尔，内容是否允许公开展示
reason: 中文，不通过时的简短原因；通过可为空字符串

审核原则：
1. 正文与配图一并审核，任一违规必须 pass=false。
2. 直接表述、隐晦暗示、谐音、拆字、缩写、符号替换、隐喻暗语，均按违规处理。
3. 对是否违规存疑时，从严判定为不通过。
4. 普通生活记录、学习笔记、工作备忘、技术文档，且不含下列违规内容时，应 pass=true。

下列内容一律 pass=false：
一、涉政违规：反对宪法确定的基本原则；危害国家安全、泄露国家秘密、颠覆国家政权、破坏国家统一、分裂国家；损害国家荣誉和利益；攻击、诋毁、丑化党和国家及领导人；歪曲、否定党史国史军史；煽动民族仇恨、民族歧视、破坏民族团结；破坏国家宗教政策、宣扬邪教和封建迷信；散布政治谣言，扰乱社会秩序、破坏社会稳定；其他涉政敏感、不宜公开展示的内容。
二、涉黄低俗：淫秽、色情、裸露、性暗示、性交易、招嫖卖淫、低俗擦边、宣扬不健康婚恋观等。
三、辱骂攻击：辱骂、诅咒、人身攻击、侮辱诽谤、歧视嘲讽他人或群体。
四、违法信息：教唆或展示违法犯罪；暴恐、血腥暴力；赌博、诈骗；毒品及违禁品；非法买卖枪支弹药、管制器具；侵害未成年人；非法披露公民隐私；明显侵权盗版导流；其他法律、行政法规禁止公开传播的信息。`

// NoteShareVerdict 笔记分享审核结果。
type NoteShareVerdict struct {
	Pass   bool   `json:"pass"`
	Reason string `json:"reason"`
}

// ReviewNoteShare 审核公开分享：正文必审；可选附带图片 URL（正文内嵌图）。
func ReviewNoteShare(ctx context.Context, baseURL, apiKey, model, plainText string, imageURLs []string) (NoteShareVerdict, error) {
	var zero NoteShareVerdict
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	key := strings.TrimSpace(apiKey)
	model = strings.TrimSpace(model)
	if base == "" || key == "" || model == "" {
		return zero, fmt.Errorf("minimax_not_configured")
	}
	text := strings.TrimSpace(plainText)
	if utf8.RuneCountInString(text) > 6000 {
		r := []rune(text)
		text = string(r[:6000])
	}
	if text == "" && len(imageURLs) == 0 {
		return zero, fmt.Errorf("empty_content")
	}
	hint := "请审核这篇即将公开展示的笔记分享正文"
	if text != "" {
		hint += "：\n" + text
	} else {
		hint += "（仅图片）。"
	}
	parts := []contentPart{{Type: "text", Text: hint}}
	for _, u := range imageURLs {
		u = strings.TrimSpace(u)
		if u == "" {
			continue
		}
		if !(strings.HasPrefix(u, "http://") || strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "data:")) {
			continue
		}
		parts = append(parts, contentPart{Type: "image_url", ImageURL: &imageURL{URL: u}})
		if len(parts) >= 5 { // 1 text + 最多 4 图
			break
		}
	}
	body := chatRequest{
		Model: model,
		Messages: []chatMessage{
			{Role: "system", Content: noteShareReviewSystemPrompt},
			{Role: "user", Content: parts},
		},
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return zero, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return zero, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	cli := &http.Client{Timeout: 90 * time.Second}
	resp, err := cli.Do(req)
	if err != nil {
		return zero, err
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return zero, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return zero, fmt.Errorf("minimax_http_%d: %s", resp.StatusCode, strings.TrimSpace(string(respBody)))
	}
	var parsed chatResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return zero, err
	}
	if len(parsed.Choices) == 0 {
		return zero, fmt.Errorf("minimax_empty_choices")
	}
	outText, err := contentToText(parsed.Choices[0].Message.Content)
	if err != nil {
		return zero, err
	}
	return ParseNoteShareVerdict(outText)
}

// ParseNoteShareVerdict 解析模型 JSON。
func ParseNoteShareVerdict(text string) (NoteShareVerdict, error) {
	var zero NoteShareVerdict
	raw, err := extractLastJSONObject(text)
	if err != nil {
		return zero, err
	}
	v := NoteShareVerdict{
		Pass:   boolVal(raw["pass"]),
		Reason: strings.TrimSpace(fmt.Sprint(raw["reason"])),
	}
	if v.Reason == "<nil>" {
		v.Reason = ""
	}
	return v, nil
}

// extractLastJSONObject 从模型输出中取最后一个可解析 JSON 对象。
// MiniMax 常在 <think> 里写出示例 {"pass":true}，贪婪匹配会把示例和正文拼在一起导致解析失败。
func extractLastJSONObject(text string) (map[string]any, error) {
	s := strings.TrimSpace(text)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	var last map[string]any
	found := false
	for i := 0; i < len(s); i++ {
		if s[i] != '{' {
			continue
		}
		dec := json.NewDecoder(strings.NewReader(s[i:]))
		var raw map[string]any
		if err := dec.Decode(&raw); err != nil {
			continue
		}
		last = raw
		found = true
	}
	if !found {
		return nil, fmt.Errorf("no_json")
	}
	return last, nil
}
