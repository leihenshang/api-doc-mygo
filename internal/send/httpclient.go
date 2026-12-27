package Send

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
)

// ClientOptions is what the shared client needs. It is a plain value of this
// package: the network layer must not know where the settings came from, which
// process channel wrote them, or where the config directory is. The app gathers
// the values and passes them in.
type ClientOptions struct {
	Proxy             string
	InsecureSSL       bool
	ClientCert        string
	ClientKey         string
	NoFollowRedirects bool
	// PersistCookies keeps the jar on disk; CookiesPath is where, and empty
	// means the jar stays in memory only.
	PersistCookies bool
	CookiesPath    string
	// Timeout of a request; zero means the default of 60 seconds.
	Timeout time.Duration
}

// NewHTTPClient builds the shared client for the options the app started with.
// Per-request TLS opt-in still copies this client in Send, so a request can be
// insecure without changing the global client.
func NewHTTPClient(o ClientOptions) (*http.Client, error) {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if o.Proxy != "" {
		u, err := url.Parse(o.Proxy)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("代理地址无效：%w"), err)
		}
		tr.Proxy = http.ProxyURL(u)
	}
	tlsCfg := &tls.Config{}
	if o.InsecureSSL {
		tlsCfg.InsecureSkipVerify = true // #nosec G402 -- explicit user setting
	}
	if o.ClientCert != "" || o.ClientKey != "" {
		if o.ClientCert == "" || o.ClientKey == "" {
			return nil, errors.New(i18n.T("客户端证书和私钥必须同时配置"))
		}
		cert, err := tls.LoadX509KeyPair(o.ClientCert, o.ClientKey)
		if err != nil {
			return nil, fmt.Errorf(i18n.T("加载客户端证书：%w"), err)
		}
		tlsCfg.Certificates = []tls.Certificate{cert}
	}
	if o.InsecureSSL || len(tlsCfg.Certificates) > 0 {
		tr.TLSClientConfig = tlsCfg
	}
	timeout := o.Timeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	client := &http.Client{
		Transport: tr,
		Jar:       NewCookieJar(o.PersistCookies, o.CookiesPath),
		Timeout:   timeout,
	}
	if o.NoFollowRedirects {
		client.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	} else {
		client.CheckRedirect = redirectPolicy(0)
	}
	return client, nil
}

// denyPlaintextDowngrade refuses a redirect that leaves https for a plaintext
// scheme: net/http only strips Authorization when the host changes, so a
// same-host downgrade would resend credentials in clear text.
func denyPlaintextDowngrade(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return errors.New(i18n.T("已阻止降级到明文 HTTP 的重定向"))
	}
	return nil
}

// redirectPolicy is the shared follow rule: refuse plaintext downgrades, cap
// at max redirects when set, and otherwise keep net/http's 10-hop default.
func redirectPolicy(max int) func(*http.Request, []*http.Request) error {
	return func(req *http.Request, via []*http.Request) error {
		if err := denyPlaintextDowngrade(req, via); err != nil {
			return err
		}
		if max > 0 {
			if len(via) >= max {
				return http.ErrUseLastResponse
			}
			return nil
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
}
