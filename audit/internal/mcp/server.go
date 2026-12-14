// Package mcp serves vxaudit to AI agents as a Model Context Protocol server over stdio.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
)

const (
	latestProtocol = "2025-06-18"
	maxLine        = 16 << 20

	codeParse          = -32700
	codeInvalidRequest = -32600
	codeMethod         = -32601
	codeParams         = -32602
)

var supportedProtocols = []string{latestProtocol, "2025-03-26", "2024-11-05"}

var stdin io.Reader = os.Stdin

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// Main serves the protocol on standard input and output until input ends and returns the exit code.
func Main(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		fmt.Fprintln(stderr, "vxaudit mcp: takes no arguments")
		return 2
	}
	if err := serve(stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "vxaudit mcp: %v\n", err)
		return 2
	}
	return 0
}

func serve(in io.Reader, out io.Writer) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 0, 64<<10), maxLine)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		if len(sc.Bytes()) == 0 {
			continue
		}
		if resp := handleLine(sc.Bytes()); resp != nil {
			if err := enc.Encode(resp); err != nil {
				return fmt.Errorf("write response: %w", err)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return fmt.Errorf("read request: %w", err)
	}
	return nil
}

func handleLine(line []byte) *response {
	var req request
	if err := json.Unmarshal(line, &req); err != nil {
		return failure(json.RawMessage("null"), codeParse, "parse error")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return failure(idOrNull(req.ID), codeInvalidRequest, "invalid request")
	}
	if len(req.ID) == 0 {
		return nil
	}
	result, rerr := dispatch(req)
	if rerr != nil {
		return &response{JSONRPC: "2.0", ID: req.ID, Error: rerr}
	}
	return &response{JSONRPC: "2.0", ID: req.ID, Result: result}
}

func idOrNull(id json.RawMessage) json.RawMessage {
	if len(id) == 0 {
		return json.RawMessage("null")
	}
	return id
}

func failure(id json.RawMessage, code int, msg string) *response {
	return &response{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

func dispatch(req request) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		return initialize(req.Params)
	case "ping":
		return struct{}{}, nil
	case "tools/list":
		return map[string]any{"tools": tools()}, nil
	case "tools/call":
		return callTool(req.Params)
	}
	return nil, &rpcError{Code: codeMethod, Message: "method not found: " + req.Method}
}

func initialize(params json.RawMessage) (any, *rpcError) {
	var p struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	if len(params) > 0 {
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{Code: codeParams, Message: "invalid params"}
		}
	}
	return map[string]any{
		"protocolVersion": negotiate(p.ProtocolVersion),
		"capabilities":    map[string]any{"tools": map[string]any{}},
		"serverInfo":      map[string]any{"name": "vxaudit", "version": version()},
	}, nil
}

func negotiate(asked string) string {
	for _, v := range supportedProtocols {
		if v == asked {
			return v
		}
	}
	return latestProtocol
}
