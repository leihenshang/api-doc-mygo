package app

// MCP 工具错误的构造器。
//
// 工具失败时要同时给出三样东西：给人看的中文、给客户端判断的稳定错误码、
// 以及被 redact 过的路径。前两样以前混在一句中文里，客户端只能 substring 匹配
// 「分组不存在」，换个措辞就失效。这里把码固定下来，文案继续走 i18n。

import (
	"errors"
	"fmt"

	"api-doc-mygo/internal/mcp"
	"api-doc-mygo/internal/store"
)

// errNotFound reports an object the caller named but which does not exist.
func errNotFound(msg string) error {
	return &mcp.ToolError{Code: mcp.CodeNotFound, Message: msg}
}

// errAmbiguous reports a name that matches more than one object. The message
// carries the candidates so the caller can pick one.
func errAmbiguous(format string, args ...any) error {
	return &mcp.ToolError{Code: mcp.CodeAmbiguous, Message: fmt.Sprintf(format, args...)}
}

// errMissingArg reports an empty required argument.
func errMissingArg(msg string) error {
	return &mcp.ToolError{Code: mcp.CodeMissingArg, Message: msg}
}

// errInvalidArg reports an argument with a wrong value or shape.
func errInvalidArg(format string, args ...any) error {
	return &mcp.ToolError{Code: mcp.CodeInvalidArg, Message: fmt.Sprintf(format, args...)}
}

// errReadOnly reports a write the switches forbid.
func errReadOnly(format string, args ...any) error {
	return &mcp.ToolError{Code: mcp.CodeReadOnly, Message: fmt.Sprintf(format, args...)}
}

// errConflict reports a write that collided with existing state. It is distinct
// from invalid-arg: the arguments were fine, the collection was not.
func errConflict(format string, args ...any) error {
	return &mcp.ToolError{Code: mcp.CodeConflict, Message: fmt.Sprintf(format, args...)}
}

// mapSaveErr turns the store's "another program modified the file" error into a
// CONFLICT tool error carrying the current version, so a client can re-read and
// retry without parsing Chinese text. Every other error passes through.
func mapSaveErr(err error) error {
	var ext *store.ExternalModifiedError
	if errors.As(err, &ext) {
		return errConflict(T("文件已被其他程序修改：当前版本 %s，请重新读取后再改"), ext.CurrentVersion)
	}
	return err
}
