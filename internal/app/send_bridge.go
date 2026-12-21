package app

import (
	"path/filepath"

	"api-doc-mygo/internal/channel"
	sendpkg "api-doc-mygo/internal/send"
	"api-doc-mygo/internal/settings"
)

var (
	buildStreamRequest  = sendpkg.BuildStreamRequest
	builtinVar          = sendpkg.BuiltinVar
	compareNumbers      = sendpkg.CompareNumbers
	containsAssertion   = sendpkg.ContainsAssertion
	cookieKey           = sendpkg.CookieKey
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
	resolveWithGlobals  = sendpkg.ResolveWith
	resolveWithScopes   = sendpkg.ResolveWithScopes
	resolveKVs          = sendpkg.ResolveKVs
	resolveKVsWith      = sendpkg.ResolveKVsWith
	resolveKVsScopes    = sendpkg.ResolveKVsWithScopes
	resolveValue        = sendpkg.ResolveValue
	send                = sendpkg.Send
	sendSSE             = sendpkg.SendSSE
	sendWebSocket       = sendpkg.SendWebSocket
	sendWithStream      = sendpkg.SendWithStream
	setMaxResponseMiB   = sendpkg.SetMaxResponseMiB
	tlsVersionName      = sendpkg.TlsVersionName
)

type cookieJar = sendpkg.CookieJar

// cookiesPath is where the jar persists cookies: this build's directory under
// the user's config dir. Working it out here keeps the network layer free of the
// process channel.
func cookiesPath() string {
	dir, err := channel.ConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, channel.AppDir(), "cookies.json")
}

// clientOptions gathers what the shared client needs from settings, so send
// takes plain values instead of the settings struct.
func clientOptions(p settings.Settings) sendpkg.ClientOptions {
	return sendpkg.ClientOptions{
		Proxy:             p.Proxy,
		InsecureSSL:       p.InsecureSSL,
		ClientCert:        p.ClientCert,
		ClientKey:         p.ClientKey,
		NoFollowRedirects: p.NoFollowRedirects,
		PersistCookies:    !p.NoCookiePersist,
		CookiesPath:       cookiesPath(),
	}
}

var varPattern = sendpkg.VarPattern
