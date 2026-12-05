package app

import sendpkg "api-doc-mygo/internal/send"

var (
	applyAuth           = sendpkg.ApplyAuth
	buildStreamRequest  = sendpkg.BuildStreamRequest
	builtinVar          = sendpkg.BuiltinVar
	compareNumbers      = sendpkg.CompareNumbers
	containsAssertion   = sendpkg.ContainsAssertion
	cookieKey           = sendpkg.CookieKey
	cookiesPath         = sendpkg.CookiesPath
	copyDomainMatch     = sendpkg.CopyDomainMatch
	evalAssertion       = sendpkg.EvalAssertion
	evaluateAssertions  = sendpkg.EvaluateAssertions
	formatURL           = sendpkg.FormatURL
	hasURLScheme        = sendpkg.HasURLScheme
	headersFromResponse = sendpkg.HeadersFromResponse
	jsonAssertion       = sendpkg.JsonAssertion
	kvsFromMap          = sendpkg.KvsFromMap
	looksBinaryBody     = sendpkg.LooksBinaryBody
	newCookieJar        = sendpkg.NewCookieJar
	newHTTPClient       = sendpkg.NewHTTPClient
	parseSSE            = sendpkg.ParseSSE
	parseVarExpression  = sendpkg.ParseVarExpression
	readResponseBody    = sendpkg.ReadResponseBody
	requestVar          = sendpkg.RequestVar
	resolve             = sendpkg.Resolve
	resolveKVs          = sendpkg.ResolveKVs
	resolveValue        = sendpkg.ResolveValue
	send                = sendpkg.Send
	sendSSE             = sendpkg.SendSSE
	sendWebSocket       = sendpkg.SendWebSocket
	sendWithStream      = sendpkg.SendWithStream
	setMaxResponseMiB   = sendpkg.SetMaxResponseMiB
	tlsVersionName      = sendpkg.TlsVersionName
)

type cookieJar = sendpkg.CookieJar

var varPattern = sendpkg.VarPattern
