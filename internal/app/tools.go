package app

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Activity bar entries: collection tree, local toolbox, and the sync sidebar.
const (
	activityCollection = 0
	activityTools      = 1
	activitySync       = 2
)

// Tool ids are the stable keys of the sidebar list; labels are translated.
const (
	toolJSON      = "json"
	toolURL       = "url"
	toolBase64    = "base64"
	toolTimestamp = "timestamp"
	toolUUID      = "uuid"
	toolHash      = "hash"
	toolRandom    = "random"
)

func toolIDs() []string {
	return []string{toolJSON, toolURL, toolBase64, toolTimestamp, toolUUID, toolHash, toolRandom}
}

func toolLabel(id string) string {
	switch id {
	case toolJSON:
		return T("JSON 格式化")
	case toolURL:
		return T("URL 编解码")
	case toolBase64:
		return T("Base64")
	case toolTimestamp:
		return T("时间戳")
	case toolUUID:
		return T("UUID")
	case toolHash:
		return T("SHA-256")
	case toolRandom:
		return T("随机生成")
	default:
		return T("工具")
	}
}

func toolHint(id string) string {
	switch id {
	case toolJSON:
		return T("格式化、压缩、校验 JSON；空输入时只做校验。")
	case toolURL:
		return T("对 URL 参数值做百分号编码或解码。")
	case toolBase64:
		return T("文本与 Base64 互转，支持无填充的输入。")
	case toolTimestamp:
		return T("Unix 秒 / 毫秒与 RFC3339 时间互转。")
	case toolUUID:
		return T("生成随机的 UUID v4，不联网。")
	case toolHash:
		return T("计算文本的 SHA-256 摘要（小写十六进制）。")
	case toolRandom:
		return T("按类型和长度生成随机字符串或数字，不联网。")
	default:
		return ""
	}
}

func minifyJSON(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New(T("JSON 为空"))
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(trimmed)); err != nil {
		return "", errors.New(T("JSON 无效：") + err.Error())
	}
	return buf.String(), nil
}

func validateJSON(src string) error {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return errors.New(T("JSON 为空"))
	}
	if !json.Valid([]byte(trimmed)) {
		return errors.New(T("JSON 无效"))
	}
	return nil
}

func encodeURL(src string) string { return url.QueryEscape(src) }

func decodeURL(src string) (string, error) {
	out, err := url.QueryUnescape(src)
	if err != nil {
		return "", errors.New(T("URL 解码失败：") + err.Error())
	}
	return out, nil
}

func encodeBase64(src string) string {
	return base64.StdEncoding.EncodeToString([]byte(src))
}

func decodeBase64(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	out, err := base64.StdEncoding.DecodeString(trimmed)
	if err != nil {
		out, err = base64.RawStdEncoding.DecodeString(trimmed)
	}
	if err != nil {
		return "", errors.New(T("Base64 解码失败：") + err.Error())
	}
	return string(out), nil
}

// convertTimestamp accepts Unix seconds, Unix milliseconds, or RFC3339, and
// prints both forms so a copied value is unambiguous.
func convertTimestamp(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	if trimmed == "" {
		return "", errors.New(T("时间不能为空"))
	}
	var t time.Time
	if n, err := strconv.ParseInt(trimmed, 10, 64); err == nil {
		if len(strings.TrimPrefix(trimmed, "-")) >= 13 {
			t = time.UnixMilli(n)
		} else {
			t = time.Unix(n, 0)
		}
	} else {
		parsed, err := time.Parse(time.RFC3339, trimmed)
		if err != nil {
			return "", errors.New(T("时间格式无效：支持 Unix 秒/毫秒或 RFC3339"))
		}
		t = parsed
	}
	return fmt.Sprintf("%s\nUnix 秒：%d\nUnix 毫秒：%d", t.Format(time.RFC3339), t.Unix(), t.UnixMilli()), nil
}

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", errors.New(T("UUID 生成失败：") + err.Error())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func sha256Hex(src string) string {
	sum := sha256.Sum256([]byte(src))
	return hex.EncodeToString(sum[:])
}
