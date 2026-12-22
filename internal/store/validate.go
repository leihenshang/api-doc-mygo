package store

// 写入格式校验：把合并结果写回集合文件之前，先按集合文件契约检查字段。
// 校验不通过就拒绝写盘，避免把非法枚举、控制字符或破坏 YAML 的内容写进集合。

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"api-doc-mygo/internal/i18n"
)

var validHTTPMethods = map[string]bool{
	"GET": true, "POST": true, "PUT": true, "PATCH": true,
	"DELETE": true, "HEAD": true, "OPTIONS": true,
}

var validBodyTypes = map[string]bool{
	"": true, "none": true, "json": true, "text": true, "raw": true, "form": true, "multipart": true,
}

var validAuthTypes = map[string]bool{
	"": true, "none": true, "inherit": true, "basic": true, "bearer": true, "apikey": true,
}

var validAuthIn = map[string]bool{"": true, "header": true, "query": true}

// ValidateRequestFormat checks a request's fields against the collection file
// contract before it is allowed to replace the on-disk file. It does not
// rewrite anything: callers run it before SaveRequest.
func ValidateRequestFormat(r *Request) error {
	if r == nil {
		return errors.New(i18n.T("请求为空，无法保存"))
	}
	// Name may be empty for a draft saved before naming; keep the on-disk
	// writer's own naming behaviour and only reject bad characters when set.
	if strings.TrimSpace(r.Name) != "" {
		if err := ValidEntryName(r.Name); err != nil {
			return err
		}
	}
	if hasControlChars(r.UID) {
		return errors.New(i18n.T("请求 UID 含非法字符"))
	}
	if !utf8.ValidString(r.URL) || !utf8.ValidString(r.BodyRaw) || !utf8.ValidString(r.Docs) {
		return errors.New(i18n.T("请求内容不是合法文本"))
	}
	kind := r.Kind
	if kind == "" {
		kind = "http"
	}
	switch kind {
	case "http", "grpc", "sse", "websocket":
	default:
		return errors.New(i18n.T("请求类型不合法：") + kind)
	}
	if kind != "grpc" {
		if r.Method != "" && !validHTTPMethods[strings.ToUpper(r.Method)] {
			return errors.New(i18n.T("请求方法不合法：") + r.Method)
		}
		if err := checkSingleLine(i18n.T("请求地址"), r.URL); err != nil {
			return err
		}
		if !validBodyTypes[r.BodyType] {
			return errors.New(i18n.T("请求体类型不合法：") + r.BodyType)
		}
		if err := validateKVs(i18n.T("请求头"), r.Headers); err != nil {
			return err
		}
		if err := validateKVs(i18n.T("请求参数"), r.Params); err != nil {
			return err
		}
		if err := validateKVs(i18n.T("表单字段"), r.BodyForm); err != nil {
			return err
		}
		if !validAuthTypes[r.AuthType] {
			return errors.New(i18n.T("认证类型不合法：") + r.AuthType)
		}
		if !validAuthIn[r.AuthIn] {
			return errors.New(i18n.T("认证位置不合法：") + r.AuthIn)
		}
		if r.TimeoutSec < 0 {
			return errors.New(i18n.T("超时时间不能为负数"))
		}
		if r.MaxRedirects < 0 {
			return errors.New(i18n.T("最大重定向次数不能为负数"))
		}
		if strings.EqualFold(r.BodyType, "json") && strings.TrimSpace(r.BodyRaw) != "" &&
			!strings.Contains(r.BodyRaw, "{{") && !json.Valid([]byte(strings.TrimSpace(r.BodyRaw))) {
			return errors.New(i18n.T("请求体不是合法 JSON"))
		}
		if err := checkArtifactText(i18n.T("请求体"), r.BodyRaw); err != nil {
			return err
		}
	}
	if kind == "grpc" && r.GRPC != nil {
		if err := checkSingleLine(i18n.T("gRPC 地址"), r.GRPC.Target); err != nil {
			return err
		}
		if err := checkSingleLine(i18n.T("gRPC 服务"), r.GRPC.Service); err != nil {
			return err
		}
		if err := checkSingleLine(i18n.T("gRPC 方法"), r.GRPC.Method); err != nil {
			return err
		}
		if r.GRPC.Stream != "" && r.GRPC.Stream != "unary" && r.GRPC.Stream != "server" &&
			r.GRPC.Stream != "client" && r.GRPC.Stream != "bidi" {
			return errors.New(i18n.T("gRPC 流类型不合法：") + r.GRPC.Stream)
		}
		if r.GRPC.TLS != nil && r.GRPC.TLS.Mode != "" && r.GRPC.TLS.Mode != "none" && r.GRPC.TLS.Mode != "tls" {
			return errors.New(i18n.T("gRPC TLS 模式不合法：") + r.GRPC.TLS.Mode)
		}
	}
	if err := validateKVs(i18n.T("变量"), r.Vars); err != nil {
		return err
	}
	if err := checkArtifactText(i18n.T("文档"), r.Docs); err != nil {
		return err
	}
	if err := checkSingleLine(i18n.T("概述"), r.Summary); err != nil {
		return err
	}
	return nil
}

// ValidateDocFormat checks a document's frontmatter fields before saving.
func ValidateDocFormat(d *mdDoc) error {
	if d == nil {
		return errors.New(i18n.T("文档为空，无法保存"))
	}
	if err := ValidEntryName(TrimDocExt(d.Name)); err != nil {
		return err
	}
	if hasControlChars(d.UID) {
		return errors.New(i18n.T("文档 UID 含非法字符"))
	}
	if hasControlChars(d.ID) {
		return errors.New(i18n.T("文档编号含非法字符"))
	}
	if d.Seq < 0 {
		return errors.New(i18n.T("文档序号不能为负数"))
	}
	if !utf8.ValidString(d.Content) {
		return errors.New(i18n.T("文档正文不是合法文本"))
	}
	if strings.IndexByte(d.Content, 0) >= 0 {
		return errors.New(i18n.T("文档正文含非法字符"))
	}
	return nil
}

func validateKVs(label string, rows []KV) error {
	for _, k := range rows {
		if err := checkSingleLine(label, k.Name); err != nil {
			return err
		}
		if err := checkSingleLine(label, k.Value); err != nil {
			return err
		}
		if err := checkArtifactText(label, k.Description); err != nil {
			return err
		}
	}
	return nil
}

// checkSingleLine rejects CR/LF/NUL and tabs: these fields are written on one
// YAML scalar line (and header values must never smuggle a second header).
func checkSingleLine(label, s string) error {
	if hasControlChars(s) {
		return fmt.Errorf(i18n.T("%s 含控制字符或非法字符"), label)
	}
	if !utf8.ValidString(s) {
		return fmt.Errorf(i18n.T("%s 不是合法文本"), label)
	}
	return nil
}

// checkArtifactText allows newlines and tabs (body, docs, descriptions) but
// rejects NUL and invalid UTF-8, which YAML/JSON tools cannot round-trip.
func checkArtifactText(label, s string) error {
	if strings.IndexByte(s, 0) >= 0 {
		return fmt.Errorf(i18n.T("%s 含非法字符"), label)
	}
	if !utf8.ValidString(s) {
		return fmt.Errorf(i18n.T("%s 不是合法文本"), label)
	}
	return nil
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r == 0 || r == '\r' || r == '\n' || r == '\t' {
			return true
		}
	}
	return false
}
