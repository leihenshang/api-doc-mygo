package app

import "api-doc-mygo/internal/model"

// Domain aliases keep the UI code's historical unexported names while the
// values themselves live in internal/model, usable without the app package.
type (
	Request          = model.Request
	result           = model.Result
	Collection       = model.Collection
	Folder           = model.Folder
	KV               = model.KV
	Field            = model.Field
	Assertion        = model.Assertion
	AssertionOutcome = model.AssertionOutcome
	ExtractRule      = model.ExtractRule
	authDefaults     = model.AuthDefaults
	AuthDefaults     = model.AuthDefaults
	ScopeDefaults    = model.ScopeDefaults
	mockRule         = model.MockRule
	grpcTLS          = model.GRPCTLS
	grpcConfig       = model.GRPCConfig
	folder           = model.Folder
	collection       = model.Collection
	mdDoc            = model.MDDoc
	respDoc          = model.RespDoc
	respParam        = model.RespParam
	responseExample  = model.ResponseExample
	environment      = model.Environment
)

func formatBytes(n int) string { return model.FormatBytes(n) }
