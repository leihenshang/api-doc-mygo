package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
)

// maxStdioLineBytes caps one stdio JSON-RPC line. Larger than HTTP since a
// standalone process has no HTTP server in front of it.
const maxStdioLineBytes = 16 << 20

// ServeStdio runs the JSON-RPC loop over a reader/writer pair, one message per
// line. It is what a standalone `mcpserver` process uses: same server, same
// tool handlers, no HTTP listener and no browser-origin concerns.
func (s *Server) ServeStdio(r io.Reader, w io.Writer) error {
	sc := bufio.NewScanner(r)
	// Tool arguments can carry a document body or a base64 image; the default
	// 64 KB scanner limit is far too small for either.
	sc.Buffer(make([]byte, 0, 64*1024), maxStdioLineBytes)
	enc := json.NewEncoder(w)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 {
			continue
		}
		if len(line) > 0 && line[0] == '[' {
			// See handleMCP: a batch is an array and would otherwise be
			// reported as a parse error.
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32600, Message: "batch requests are not supported"}})
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal(line, &req); err != nil {
			_ = enc.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "parse error"}})
			continue
		}
		// Notifications carry no id and get no reply.
		if req.ID == nil {
			if req.Method != "" {
				_, _ = s.call(req)
			}
			continue
		}
		result, rerr := s.call(req)
		resp := rpcResponse{JSONRPC: "2.0", ID: req.ID}
		if rerr != nil {
			resp.Error = rerr
		} else {
			resp.Result = result
		}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

// supportedProtocols are the MCP revisions whose request shapes this server
// implements. A client asking for anything else gets the most recent one here.
var supportedProtocols = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
}

func supportedProtocol(v string) bool { return supportedProtocols[v] }
