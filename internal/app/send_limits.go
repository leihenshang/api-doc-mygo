package app

import sendpkg "api-doc-mygo/internal/send"

func maxResponseBytes() int64 { return sendpkg.MaxResponseBytes }
func maxUploadBytes() int64   { return sendpkg.MaxUploadBytes }
