package app

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"api-doc-mygo/internal/grpcx"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/metadata"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"
)

func writePEM(t *testing.T, path, typ string, der []byte) {
	t.Helper()
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: typ, Bytes: der}), 0o600); err != nil {
		t.Fatal(err)
	}
}

func makeCert(t *testing.T, ca *x509.Certificate, caKey *ecdsa.PrivateKey, dir, name string, server bool) (certPath, keyPath string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	serial, _ := rand.Int(rand.Reader, big.NewInt(1<<62))
	tpl := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: name},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		KeyUsage:    x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	if server {
		tpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tpl.IPAddresses = []net.IP{net.ParseIP("127.0.0.1")}
		tpl.DNSNames = []string{"localhost"}
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, ca, &key.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	certPath = filepath.Join(dir, name+".crt")
	keyPath = filepath.Join(dir, name+".key")
	writePEM(t, certPath, "CERTIFICATE", der)
	keyDER, _ := x509.MarshalECPrivateKey(key)
	writePEM(t, keyPath, "EC PRIVATE KEY", keyDER)
	return
}

func TestGRPCMTLSGzipMetadataAndVariables(t *testing.T) {
	c := newImportCollection(t)
	if err := os.WriteFile(filepath.Join(c.Dir, "echo.proto"), []byte(grpcTestProto), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	caKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	caTpl := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "test-ca"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTpl, caTpl, &caKey.PublicKey, caKey)
	if err != nil {
		t.Fatal(err)
	}
	ca, _ := x509.ParseCertificate(caDER)
	caPath := filepath.Join(dir, "ca.crt")
	writePEM(t, caPath, "CERTIFICATE", caDER)
	serverCert, serverKey := makeCert(t, ca, caKey, dir, "server", true)
	clientCert, clientKey := makeCert(t, ca, caKey, dir, "client", false)
	serverTLS, err := tls.LoadX509KeyPair(serverCert, serverKey)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AppendCertsFromPEM(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}))
	l, _ := grpcx.Load(context.Background(), filepath.Join(c.Dir, "echo.proto"), nil)
	say, _ := l.Method("Echo/Say")
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer(grpc.Creds(credentials.NewTLS(&tls.Config{
		Certificates: []tls.Certificate{serverTLS},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
	})))
	desc := grpc.ServiceDesc{
		ServiceName: "echo.Echo", HandlerType: (*grpcTestService)(nil),
		Methods: []grpc.MethodDesc{{
			MethodName: "Say",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				md, _ := metadata.FromIncomingContext(ctx)
				if len(md.Get("x-token")) != 1 || md.Get("x-token")[0] != "abc" {
					return nil, context.Canceled
				}
				in := dynamicpb.NewMessage(say.Input())
				if err := dec(in); err != nil {
					return nil, err
				}
				out := dynamicpb.NewMessage(say.Output())
				out.Set(say.Output().Fields().ByName("text"), protoreflect.ValueOfString("ok:"+in.Get(say.Input().Fields().ByName("text")).String()))
				return out, nil
			},
		}},
	}
	srv.RegisterService(&desc, struct{}{})
	go func() { _ = srv.Serve(lis) }()
	defer srv.Stop()

	a := newApp([]*collection{c})
	a.prefs.TimeoutSec = 3
	r := &Request{Kind: "grpc", Root: c.Dir, TimeoutSec: 3, Vars: []KV{{Name: "msg", Value: "hi", Enabled: true}}, GRPC: &grpcConfig{
		Target: lis.Addr().String(), Service: "echo.Echo", Method: "Say", Proto: "echo.proto",
		Message: `{"text":"{{msg}}"}`, Compress: "gzip",
		Metadata: []KV{{Name: "x-token", Value: "abc", Enabled: true}},
		TLS:      &grpcTLS{Mode: "tls", CA: caPath, Cert: clientCert, Key: clientKey},
	}}
	res := a.sendGRPC(context.Background(), r, nil, nil, false)
	if res.Err != nil || res.Code != "OK" || res.Body == "" {
		t.Fatalf("mTLS gRPC = %+v", res)
	}
}
