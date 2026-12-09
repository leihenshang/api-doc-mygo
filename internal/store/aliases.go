package store

import "api-doc-mygo/internal/model"

type (
	collection      = model.Collection
	folder          = model.Folder
	Request         = model.Request
	result          = model.Result
	KV              = model.KV
	Field           = model.Field
	Assertion       = model.Assertion
	ExtractRule     = model.ExtractRule
	authDefaults    = model.AuthDefaults
	AuthDefaults    = model.AuthDefaults
	mockRule        = model.MockRule
	grpcConfig      = model.GRPCConfig
	grpcTLS         = model.GRPCTLS
	mdDoc           = model.MDDoc
	respDoc         = model.RespDoc
	respParam       = model.RespParam
	responseExample = model.ResponseExample
	environment     = model.Environment
	syncBinding     = model.SyncBinding
	ScopeDefaults   = model.ScopeDefaults
)

func CloneKVs(in []KV) []KV { return append([]KV(nil), in...) }

func NewRequest() *Request { return model.NewRequest() }
