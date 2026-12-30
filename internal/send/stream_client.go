package Send

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"api-doc-mygo/internal/i18n"
	"golang.org/x/net/websocket"
)

// StreamEvent is one SSE event or WebSocket frame shown in the stream view.
type StreamEvent struct {
	At   time.Time
	Name string
	Data string
}

func BuildStreamRequest(ctx context.Context, r *Request, env *environment) (*http.Request, error) {
	// Resolve every text the stream will carry — URL, query params, body,
	// default and own headers, auth — so a placeholder in a stream request
	// behaves exactly as it does for plain HTTP.
	rawURL, missing := ResolveForRequest(r.URL, r, env, r.Vars)
	missing = append(missing, missingFromRequestTexts(r, env, r.Vars)...)
	if len(missing) > 0 {
		return nil, fmt.Errorf(i18n.T("缺少变量：%s"), strings.Join(dedupeNames(missing), ", "))
	}
	if strings.TrimSpace(rawURL) == "" {
		return nil, errors.New(i18n.T("地址不能为空"))
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return nil, err
	}
	// Same rule as the plain HTTP send: the editor keeps the address bar and
	// the parameter table in sync, so a row whose name and value are already in
	// the URL is skipped. Appending blindly sent ?tag=a&tag=a, while the HTTP
	// path sent ?tag=a — the two disagreed for the same request.
	existing := queryPairsOf(u.RawQuery)
	for _, p := range ResolveKVsForRequest(mergeParams(r.DefaultParams, r.Params), r, env, r.Vars) {
		if p.Enabled && p.Name != "" && !hasQueryPair(existing, p.Name, p.Value) {
			q := u.Query()
			q.Add(p.Name, p.Value)
			u.RawQuery = q.Encode()
			existing = append(existing, [2]string{p.Name, p.Value})
		}
	}
	var body io.Reader
	if r.BodyRaw != "" {
		resolved, _ := ResolveForRequest(r.BodyRaw, r, env, r.Vars)
		body = strings.NewReader(resolved)
	}
	method := strings.ToUpper(strings.TrimSpace(r.Method))
	if method == "" {
		method = http.MethodGet
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), body)
	if err != nil {
		return nil, err
	}
	for _, h := range ResolveKVsForRequest(r.DefaultHeaders, r, env, r.Vars) {
		if h.Name != "" {
			req.Header.Set(h.Name, h.Value)
		}
	}
	for _, h := range ResolveKVsForRequest(r.Headers, r, env, r.Vars) {
		if h.Enabled && h.Name != "" {
			req.Header.Set(h.Name, h.Value)
		}
	}
	if _, err := ApplyAuth(req, r, env, r.Vars); err != nil {
		return nil, err
	}
	return req, nil
}

func SendSSE(ctx context.Context, r *Request, env *environment, client *http.Client, onEvent func(StreamEvent)) *result {
	res := &result{URL: r.URL, Method: "SSE", At: time.Now()}
	// The derived context lets the byte cap stop the read: cancelling it closes
	// the response body, while the caller's ctx stays untouched for the
	// "user stopped it" check at the end.
	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()
	req, err := BuildStreamRequest(streamCtx, r, env)
	if err != nil {
		res.Err = err
		return res
	}
	// Respect an Accept the user set (same pattern as Cache-Control below);
	// only default it when absent.
	if req.Header.Get("Accept") == "" {
		req.Header.Set("Accept", "text/event-stream")
	}
	if req.Header.Get("Cache-Control") == "" {
		req.Header.Set("Cache-Control", "no-cache")
	}
	if client == nil {
		client = http.DefaultClient
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		res.Err = err
		return res
	}
	defer resp.Body.Close()
	res.Status, res.StatusText = resp.StatusCode, http.StatusText(resp.StatusCode)
	res.ContentType = resp.Header.Get("Content-Type")
	res.Headers = HeadersFromResponse(resp)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		res.Body = string(b)
		res.Size = len(b)
		res.Duration = time.Since(start)
		return res
	}
	var body strings.Builder
	limit := MaxResponseBytes
	truncated := false
	err = ParseSSE(streamCtx, resp.Body, func(ev StreamEvent) {
		if ev.At.IsZero() {
			ev.At = time.Now()
		}
		if limit > 0 && int64(body.Len()) >= limit {
			truncated = true
			cancelStream()
			return
		}
		if onEvent != nil {
			onEvent(ev)
		}
		if limit <= 0 {
			body.WriteString(ev.Data)
			body.WriteByte('\n')
			return
		}
		remain := limit - int64(body.Len())
		text := ev.Data
		if int64(len(text)+1) > remain {
			truncated = true
			if int64(len(text)) > remain {
				text = string(trimToRuneBoundary([]byte(text[:remain])))
			}
			body.WriteString(text)
			cancelStream()
			return
		}
		body.WriteString(text)
		body.WriteByte('\n')
	})
	res.Duration = time.Since(start)
	res.Body = body.String()
	res.Size = len(res.Body)
	res.Truncated = truncated
	if err != nil && ctx.Err() == nil && !truncated {
		res.Err = err
	}
	return res
}

func ParseSSE(ctx context.Context, body io.Reader, onEvent func(StreamEvent)) error {
	sc := bufio.NewScanner(body)
	// 4 MiB was too tight for a big data: line, and the error that came out was
	// the scanner's English "token too long" with no hint what had happened.
	// The limit is now 16 MiB, and an over-long line is reported in words.
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	event, id := "", ""
	var data []string
	dispatch := func() {
		if len(data) == 0 && event == "" {
			return
		}
		at := time.Now()
		name := event
		if name == "" {
			name = "message"
		}
		if id != "" {
			name += " #" + id
		}
		onEvent(StreamEvent{At: at, Name: name, Data: strings.Join(data, "\n")})
		event = ""
		data = nil
	}
	for sc.Scan() {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		line := sc.Text()
		if line == "" {
			dispatch()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			// No id reset here. It cleared an id read earlier in the same
			// event, so the name depended on field order: "id:1 then event:x"
			// gave "x" while the reverse gave "x #1". RFC keeps the id across
			// events too, so only :id updates it.
			event = value
		case "id":
			id = value
		case "data":
			data = append(data, value)
		}
	}
	dispatch()
	if err := sc.Err(); err != nil {
		if strings.Contains(err.Error(), "token too long") {
			return errors.New(i18n.T("SSE 单行超过 16MB 上限，已中止"))
		}
		return err
	}
	return nil
}

func SendWebSocket(ctx context.Context, r *Request, env *environment, onEvent func(StreamEvent)) *result {
	res := &result{URL: r.URL, Method: "WS", At: time.Now()}
	rawURL, missing := ResolveForRequest(r.URL, r, env, r.Vars)
	missing = append(missing, missingFromRequestTexts(r, env, r.Vars)...)
	if r.BodyRaw != "" {
		if _, miss := ResolveForRequest(r.BodyRaw, r, env, r.Vars); len(miss) > 0 {
			missing = append(missing, miss...)
		}
	}
	if len(missing) > 0 {
		res.Err = fmt.Errorf(i18n.T("缺少变量：%s"), strings.Join(dedupeNames(missing), ", "))
		return res
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		res.Err = err
		return res
	}
	// Same query-parameter appending as BuildStreamRequest so the URL and the
	// parameter table agree on the wire for websocket connections too.
	existing := queryPairsOf(u.RawQuery)
	for _, p := range ResolveKVsForRequest(mergeParams(r.DefaultParams, r.Params), r, env, r.Vars) {
		if p.Enabled && p.Name != "" && !hasQueryPair(existing, p.Name, p.Value) {
			q := u.Query()
			q.Add(p.Name, p.Value)
			u.RawQuery = q.Encode()
			existing = append(existing, [2]string{p.Name, p.Value})
		}
	}
	switch u.Scheme {
	case "http":
		u.Scheme = "ws"
	case "https":
		u.Scheme = "wss"
	}
	cfg, err := websocket.NewConfig(u.String(), "http://"+u.Host)
	if err != nil {
		res.Err = err
		return res
	}
	// A WSS endpoint with a self-signed certificate needs the same explicit
	// opt-in as HTTPS: the request carries InsecureSSL, the websocket config
	// otherwise uses the system roots.
	if u.Scheme == "wss" && r.InsecureSSL != nil && *r.InsecureSSL {
		cfg.TlsConfig = &tls.Config{InsecureSkipVerify: true} // #nosec G402 -- explicit user opt-in
	}
	for _, h := range ResolveKVsForRequest(r.DefaultHeaders, r, env, r.Vars) {
		if h.Name != "" {
			cfg.Header.Set(h.Name, h.Value)
		}
	}
	for _, h := range ResolveKVsForRequest(r.Headers, r, env, r.Vars) {
		if h.Enabled && h.Name != "" {
			cfg.Header.Set(h.Name, h.Value)
		}
	}
	// Auth uses the same resolver path as SSE/HTTP: ApplyAuth works on an
	// http.Request, so build a stub for the handshake URL and copy the headers
	// (and any apikey-in-query the auth adds) onto the websocket request.
	authReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		res.Err = err
		return res
	}
	if _, err := ApplyAuth(authReq, r, env, r.Vars); err != nil {
		res.Err = err
		return res
	}
	for name := range authReq.Header {
		cfg.Header.Set(name, authReq.Header.Get(name))
	}
	if authReq.URL.RawQuery != u.RawQuery {
		u.RawQuery = authReq.URL.RawQuery
		cfg.Location, err = url.Parse(u.String())
		if err != nil {
			res.Err = err
			return res
		}
	}
	start := time.Now()
	conn, err := websocket.DialConfig(cfg)
	if err != nil {
		res.Err = err
		return res
	}
	defer conn.Close()
	go func() {
		<-ctx.Done()
		_ = conn.Close()
	}()
	res.Status = http.StatusSwitchingProtocols
	res.StatusText = "Switching Protocols"
	res.Code = "WS"
	if msg := strings.TrimSpace(r.BodyRaw); msg != "" {
		resolved, _ := ResolveForRequest(msg, r, env, r.Vars)
		if _, err := conn.Write([]byte(resolved)); err != nil {
			res.Err = err
			return res
		}
		ev := StreamEvent{At: time.Now(), Name: "sent", Data: resolved}
		if onEvent != nil {
			onEvent(ev)
		}
	}
	var body strings.Builder
	limit := MaxResponseBytes
	truncated := false
	for {
		if limit > 0 && int64(body.Len()) >= limit {
			truncated = true
			break
		}
		conn.SetReadDeadline(time.Now().Add(time.Second))
		var buf []byte
		err := websocket.Message.Receive(conn, &buf)
		if err != nil {
			if ctx.Err() != nil {
				break
			}
			if ne, ok := err.(interface{ Timeout() bool }); ok && ne.Timeout() {
				continue
			}
			if err == io.EOF {
				break
			}
			res.Err = err
			break
		}
		data := buf
		if limit > 0 && int64(body.Len()+len(data)) > limit {
			remain := int(limit) - body.Len()
			if remain < 0 {
				remain = 0
			}
			data = trimToRuneBoundary(data[:remain])
			truncated = true
		}
		ev := StreamEvent{At: time.Now(), Name: "message", Data: string(buf)}
		if onEvent != nil {
			onEvent(ev)
		}
		// Builder, not +=: a string is immutable, so appending reallocated the
		// whole body on every frame — O(n²) for a chatty socket.
		body.Write(data)
		if truncated {
			break
		}
	}
	res.Body = body.String()
	res.Size = len(res.Body)
	res.Truncated = truncated
	res.Duration = time.Since(start)
	return res
}

func HeadersFromResponse(resp *http.Response) []KV {
	out := make([]KV, 0, len(resp.Header))
	for name, values := range resp.Header {
		out = append(out, KV{Name: name, Value: strings.Join(values, ", "), Enabled: true})
	}
	return out
}
