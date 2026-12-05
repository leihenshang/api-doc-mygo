package Send

// 共享 client 的构建：代理、客户端证书、TLS 开关的失败路径。
// 这几项配错时程序会在启动阶段就不可用，比发请求时才炸更值得先测。

import (
	"strings"
	"testing"

	"api-doc-mygo/internal/settings"
)

func TestNewHTTPClientOK(t *testing.T) {
	c, err := NewHTTPClient(settings.Settings{})
	if err != nil {
		t.Fatalf("默认配置应能构建：%v", err)
	}
	if c == nil || c.Timeout <= 0 {
		t.Errorf("client 或超时未设置：%+v", c)
	}
}

func TestNewHTTPClientBadProxy(t *testing.T) {
	_, err := NewHTTPClient(settings.Settings{Proxy: "http://[::1"})
	if err == nil || !strings.Contains(err.Error(), "代理") {
		t.Fatalf("非法代理应报错，实际 %v", err)
	}
}

func TestNewHTTPClientCertNeedsKey(t *testing.T) {
	_, err := NewHTTPClient(settings.Settings{ClientCert: "/tmp/cert.pem"})
	if err == nil || !strings.Contains(err.Error(), "私钥") {
		t.Fatalf("只给证书应报错，实际 %v", err)
	}
	_, err = NewHTTPClient(settings.Settings{ClientKey: "/tmp/key.pem"})
	if err == nil || !strings.Contains(err.Error(), "私钥") {
		t.Fatalf("只给私钥应报错，实际 %v", err)
	}
	// 路径不存在时要说是「加载」失败，而不是静默跳过。
	_, err = NewHTTPClient(settings.Settings{ClientCert: "/nonexistent/cert.pem", ClientKey: "/nonexistent/key.pem"})
	if err == nil || !strings.Contains(err.Error(), "加载") {
		t.Fatalf("证书不存在应报加载失败，实际 %v", err)
	}
}
