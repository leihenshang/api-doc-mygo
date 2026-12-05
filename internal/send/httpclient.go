package Send

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"

	"api-doc-mygo/internal/i18n"
	"api-doc-mygo/internal/settings"
)

// NewHTTPClient builds the shared client for the settings the app started
// with. Per-request TLS opt-in still copies this client in Send, so a request
// can be insecure without changing the global client.
func NewHTTPClient(prefs settings.Settings) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if prefs.Proxy != "" {
		u, err := url.Parse(prefs.Proxy)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("代理地址无效：%w"), err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	tlsCfg := &tls.Config{}
	if prefs.InsecureSSL {
		tlsCfg.InsecureSkipVerify = true // #nosec G402 -- explicit user setting
	}
	if prefs.ClientCert != "" || prefs.ClientKey != "" {
		if prefs.ClientCert == "" || prefs.ClientKey == "" {
			return nil, errors.New(i18n.T("客户端证书和私钥必须同时配置"))
		}
		cert, err := tls.LoadX509KeyPair(prefs.ClientCert, prefs.ClientKey)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("加载客户端证书：%w"), err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}
	if prefs.InsecureSSL || len(tlsCfg.Certificates) > 0 {
		tr.TLSClientConfig = tlsCfg
	}
	jar := NewCookieJar(!prefs.NoCookiePersist)
	client := &http.Client{Transport: tr, Jar: jar, Timeout: 60 * time.Second}
	if prefs.NoFollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}
	return client, nil
}
