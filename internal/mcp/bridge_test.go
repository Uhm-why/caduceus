package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Uhm-why/caduceus/internal/auth"
	"github.com/Uhm-why/caduceus/internal/config"
	"github.com/Uhm-why/caduceus/internal/mailbox"
	"github.com/Uhm-why/caduceus/internal/peer"
)

func TestBridge_Initialize(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b := NewBridge(nil, nil)

	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"initialize\",\"params\":{}}\n")
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	var resp StdioResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v, raw: %s", err, out.String())
	}

	if resp.JSONRPC != "2.0" {
		t.Errorf("expected jsonrpc 2.0, got %q", resp.JSONRPC)
	}
	if resp.ID != float64(1) {
		t.Errorf("expected ID 1, got %v", resp.ID)
	}

	resMap, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("expected Result to be map[string]any, got %T", resp.Result)
	}

	if resMap["protocolVersion"] != "2024-11-05" {
		t.Errorf("expected protocolVersion '2024-11-05', got %v", resMap["protocolVersion"])
	}

	serverInfo, ok := resMap["serverInfo"].(map[string]any)
	if !ok {
		t.Fatalf("expected serverInfo map, got %T", resMap["serverInfo"])
	}
	if serverInfo["name"] != "caduceus" {
		t.Errorf("expected server name 'caduceus', got %v", serverInfo["name"])
	}
}

func TestBridge_ToolsList(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b := NewBridge(nil, nil)

	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":2,\"method\":\"tools/list\"}\n")
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	var resp StdioResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.ID != float64(2) {
		t.Errorf("expected ID 2, got %v", resp.ID)
	}

	resMap, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("expected result map, got %T", resp.Result)
	}

	rawTools, ok := resMap["tools"].([]any)
	if !ok {
		t.Fatalf("expected tools array, got %T", resMap["tools"])
	}

	expectedTools := map[string]bool{
		"agent_peer_send":          false,
		"agent_peer_status":        false,
		"agent_peer_inbox":         false,
		"agent_peer_capabilities":  false,
		"agent_peer_consult":       false,
		"agent_peer_review":        false,
		"agent_peer_reply":         false,
		"agent_peer_delegate":      false,
		"agent_peer_task_status":   false,
		"agent_peer_task_cancel":   false,
		"agent_peer_task_complete": false,
		"agent_peer_task_progress": false,
		"agent_auth_verify":        false,
	}

	for _, rt := range rawTools {
		toolMap, ok := rt.(map[string]any)
		if !ok {
			continue
		}
		name, _ := toolMap["name"].(string)
		if _, exists := expectedTools[name]; exists {
			expectedTools[name] = true
		}
	}

	for name, found := range expectedTools {
		if !found {
			t.Errorf("expected tool %q not found in tools/list response", name)
		}
	}
}

func TestBridge_MethodNotFound(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b := NewBridge(nil, nil)

	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"id\":42,\"method\":\"nonexistent/method\"}\n")
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	var resp StdioResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.ID != float64(42) {
		t.Errorf("expected ID 42, got %v", resp.ID)
	}

	errMap, ok := resp.Error.(map[string]any)
	if !ok {
		t.Fatalf("expected Error map, got %T", resp.Error)
	}

	if errMap["code"] != float64(-32601) {
		t.Errorf("expected error code -32601, got %v", errMap["code"])
	}
}

func TestBridge_Notifications(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b := NewBridge(nil, nil)

	// JSON-RPC notifications (no id) must not receive any response
	in := strings.NewReader("{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n")
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	if out.Len() != 0 {
		t.Errorf("expected no output for notification, got: %s", out.String())
	}
}

func TestBridge_MalformedInput(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	b := NewBridge(nil, nil)

	// Malformed JSON followed by valid request
	in := strings.NewReader("not a valid json line\n{\"jsonrpc\":\"2.0\",\"id\":99,\"method\":\"initialize\",\"params\":{}}\n")
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	var resp StdioResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	if resp.ID != float64(99) {
		t.Errorf("expected valid response for ID 99 after skipping malformed line, got %v", resp.ID)
	}
}

func TestBridge_AuthVerify(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	tmpDir := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.MailboxPath = filepath.Join(tmpDir, "mailbox")
	mb, err := mailbox.New(cfg.MailboxPath)
	if err != nil {
		t.Fatalf("failed to create mailbox: %v", err)
	}

	session := peer.NewSession(cfg, mb)
	authMgr := auth.NewAuthManager(auth.NewDefaultPolicy(), 5*time.Minute)
	session.SetAuthManager(authMgr)

	pending, err := authMgr.CreatePending("task-auth-001", "peer-san", "test-action", time.Minute)
	if err != nil {
		t.Fatalf("failed to create pending auth: %v", err)
	}

	b := NewBridge(session, nil)

	// Call with valid token
	reqLine := fmt.Sprintf("{\"jsonrpc\":\"2.0\",\"id\":10,\"method\":\"tools/call\",\"params\":{\"name\":\"agent_auth_verify\",\"arguments\":{\"task_id\":\"task-auth-001\",\"token\":%q}}}\n", pending.Token)
	in := strings.NewReader(reqLine)
	var out bytes.Buffer

	if err := b.ServeStream(ctx, in, &out); err != nil {
		t.Fatalf("ServeStream failed: %v", err)
	}

	var resp StdioResponse
	if err := json.Unmarshal(out.Bytes(), &resp); err != nil {
		t.Fatalf("failed to unmarshal response: %v", err)
	}

	resMap, ok := resp.Result.(map[string]any)
	if !ok {
		t.Fatalf("expected result map, got %T", resp.Result)
	}
	if resMap["isError"] == true {
		t.Fatalf("expected successful auth verify, got isError=true")
	}

	p, ok := authMgr.Get("task-auth-001")
	if !ok || p.State != auth.AuthStateApproved {
		t.Fatalf("expected AuthStateApproved after verify, got %v", p.State)
	}
}
