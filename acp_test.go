package main

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
	"testing"
	"time"
)

func TestACPClientCallAndStreaming(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	var permissionReply map[string]any
	serverDone := make(chan struct{})

	go func() {
		defer close(serverDone)
		defer s2cW.Close()
		reader := bufio.NewReader(c2sR)
		writeLine := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = s2cW.Write(append(b, '\n'))
		}

		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(line, &msg) != nil {
				continue
			}
			method, _ := msg["method"].(string)
			if method == "" {
				// Reply to our server-initiated request
				permissionReply = msg
				continue
			}
			id := int(msg["id"].(float64))
			switch method {
			case "initialize":
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result":  map[string]any{"protocolVersion": 1},
				})
			case "session/prompt":
				// Emit thought chunk, tool call, permission request, tool update, message chunk
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess-1",
						"update": map[string]any{
							"sessionUpdate": "agent_thought_chunk",
							"content":       map[string]any{"type": "text", "text": "thinking..."},
						},
					},
				})
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess-1",
						"update": map[string]any{
							"sessionUpdate": "tool_call",
							"toolCallId":    "tc-1",
							"title":         "read_file",
							"status":        "in_progress",
						},
					},
				})
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      99,
					"method":  "session/request_permission",
					"params": map[string]any{
						"sessionId": "sess-1",
						"options": []map[string]any{
							{"optionId": "allow-1", "kind": "allow_once", "name": "Allow"},
							{"optionId": "reject-1", "kind": "reject_once", "name": "Reject"},
						},
					},
				})
				// Wait for client's permission response
				permLine, _ := reader.ReadBytes('\n')
				_ = json.Unmarshal(permLine, &permissionReply)

				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess-1",
						"update": map[string]any{
							"sessionUpdate": "tool_call_update",
							"toolCallId":    "tc-1",
							"status":        "completed",
						},
					},
				})
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"method":  "session/update",
					"params": map[string]any{
						"sessionId": "sess-1",
						"update": map[string]any{
							"sessionUpdate": "agent_message_chunk",
							"content":       map[string]any{"type": "text", "text": "Hello!"},
						},
					},
				})
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result":  map[string]any{"stopReason": "end_turn"},
				})
			}
		}
	}()

	client := newACPClient(c2sW, s2cR)

	_, rpcErr, err := client.call("initialize", map[string]any{"protocolVersion": 1}, nil)
	if err != nil || rpcErr != nil {
		t.Fatalf("initialize failed: err=%v rpcErr=%v", err, rpcErr)
	}

	var gotText, gotThinking strings.Builder
	var toolEvents []string
	res, rpcErr, err := client.call("session/prompt", map[string]any{"sessionId": "sess-1"}, func(up acpUpdateParams) {
		switch up.Update.SessionUpdate {
		case "agent_message_chunk":
			gotText.WriteString(up.Update.Content.Text)
		case "agent_thought_chunk":
			gotThinking.WriteString(up.Update.Content.Text)
		case "tool_call", "tool_call_update":
			toolEvents = append(toolEvents, up.Update.SessionUpdate+":"+normalizeACPToolStatus(up.Update.Status))
		}
	})
	client.closeStdin()
	<-serverDone

	if err != nil || rpcErr != nil {
		t.Fatalf("prompt failed: err=%v rpcErr=%v", err, rpcErr)
	}
	if !strings.Contains(string(res), "end_turn") {
		t.Fatalf("unexpected prompt result: %s", string(res))
	}
	if gotText.String() != "Hello!" {
		t.Fatalf("expected 'Hello!', got %q", gotText.String())
	}
	if gotThinking.String() != "thinking..." {
		t.Fatalf("expected 'thinking...', got %q", gotThinking.String())
	}
	if len(toolEvents) != 2 || toolEvents[0] != "tool_call:running" || toolEvents[1] != "tool_call_update:done" {
		t.Fatalf("unexpected tool events: %v", toolEvents)
	}
	// Verify permission request was safely rejected with reject-1 (never auto-approved)
	b, _ := json.Marshal(permissionReply)
	if !strings.Contains(string(b), `"optionId":"reject-1"`) {
		t.Fatalf("expected reject-1 permission response, got: %s", string(b))
	}
}

func TestStripEffortSuffixAndToolStatus(t *testing.T) {
	if got := stripEffortSuffix("gemini-4-neon-high"); got != "gemini-4-neon" {
		t.Fatalf("unexpected base model: %q", got)
	}
	if got := stripEffortSuffix("gpt-oss-120b-medium"); got != "gpt-oss-120b" {
		t.Fatalf("unexpected base model: %q", got)
	}
	if got := stripEffortSuffix("gemini-pro-orchestrator"); got != "gemini-pro-orchestrator" {
		t.Fatalf("unexpected base model: %q", got)
	}
	if got := normalizeACPToolStatus("in_progress"); got != "running" {
		t.Fatalf("unexpected status: %q", got)
	}
	if got := normalizeACPToolStatus("completed"); got != "done" {
		t.Fatalf("unexpected status: %q", got)
	}
	if got := normalizeACPToolStatus("failed"); got != "error" {
		t.Fatalf("unexpected status: %q", got)
	}
}

func TestACPClientInteractivePermissionApproval(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	var permissionReply map[string]any
	serverDone := make(chan struct{})

	go func() {
		defer close(serverDone)
		defer s2cW.Close()
		reader := bufio.NewReader(c2sR)
		writeLine := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = s2cW.Write(append(b, '\n'))
		}
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(line, &msg) != nil {
				continue
			}
			method, _ := msg["method"].(string)
			if method == "" {
				continue
			}
			id := int(msg["id"].(float64))
			if method == "session/prompt" {
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      77,
					"method":  "session/request_permission",
					"params": map[string]any{
						"sessionId": "sess-merge",
						"toolCall": map[string]any{
							"toolCallId": "tc-merge",
							"title":      "Git merge main",
							"kind":       "execute",
							"rawInput": map[string]any{
								"CommandLine": "git merge feat/branch",
								"toolSummary": "Merge branch into main",
							},
						},
						"options": []map[string]any{
							{"optionId": "allow-once", "kind": "allow_once", "name": "Allow once"},
							{"optionId": "reject-once", "kind": "reject_once", "name": "Reject"},
						},
					},
				})
				permLine, _ := reader.ReadBytes('\n')
				_ = json.Unmarshal(permLine, &permissionReply)
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result":  map[string]any{"stopReason": "end_turn"},
				})
			}
		}
	}()

	client := newACPClient(c2sW, s2cR)
	var seenPerm *PendingPermission
	client.onPermission = func(raw json.RawMessage) (string, bool) {
		seenPerm = buildPendingPermission(raw)
		return "allow-once", true
	}

	_, rpcErr, err := client.call("session/prompt", map[string]any{"sessionId": "sess-merge"}, nil)
	if err != nil || rpcErr != nil {
		t.Fatalf("prompt failed: err=%v rpcErr=%v", err, rpcErr)
	}
	client.closeStdin()
	<-serverDone

	if seenPerm == nil || seenPerm.Title != "Git merge main" || seenPerm.Command != "git merge feat/branch" {
		t.Fatalf("unexpected parsed permission: %+v", seenPerm)
	}
	b, _ := json.Marshal(permissionReply)
	if !strings.Contains(string(b), `"optionId":"allow-once"`) {
		t.Fatalf("expected allow-once permission response, got: %s", string(b))
	}
}

func TestACPClientStringRequestIDPermission(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()

	var permissionReply map[string]any
	serverDone := make(chan struct{})

	go func() {
		defer close(serverDone)
		defer s2cW.Close()
		reader := bufio.NewReader(c2sR)
		writeLine := func(v any) {
			b, _ := json.Marshal(v)
			_, _ = s2cW.Write(append(b, '\n'))
		}
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			var msg map[string]any
			if json.Unmarshal(line, &msg) != nil {
				continue
			}
			method, _ := msg["method"].(string)
			if method == "" {
				continue
			}
			id := int(msg["id"].(float64))
			if method == "session/prompt" {
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      "perm-uuid-42",
					"method":  "session/request_permission",
					"params": map[string]any{
						"session_id": "sess-str",
						"tool_call": map[string]any{
							"title":     "gh pr merge",
							"kind":      "execute",
							"raw_input": map[string]any{"command": "gh pr merge 12 --merge"},
						},
						"options": []map[string]any{
							{"option_id": "allow-str", "kind": "allow_once", "name": "Allow once"},
						},
					},
				})
				permLine, _ := reader.ReadBytes('\n')
				_ = json.Unmarshal(permLine, &permissionReply)
				writeLine(map[string]any{
					"jsonrpc": "2.0",
					"id":      id,
					"result":  map[string]any{"stopReason": "end_turn"},
				})
			}
		}
	}()

	client := newACPClient(c2sW, s2cR)
	var seenPerm *PendingPermission
	client.onPermission = func(raw json.RawMessage) (string, bool) {
		seenPerm = buildPendingPermission(raw)
		return "allow-str", true
	}

	_, rpcErr, err := client.call("session/prompt", map[string]any{"sessionId": "sess-str"}, nil)
	if err != nil || rpcErr != nil {
		t.Fatalf("prompt failed: err=%v rpcErr=%v", err, rpcErr)
	}
	client.closeStdin()
	<-serverDone

	if seenPerm == nil || seenPerm.Command != "gh pr merge 12 --merge" {
		t.Fatalf("unexpected parsed permission: %+v", seenPerm)
	}
	if permissionReply["id"] != "perm-uuid-42" {
		t.Fatalf("expected string id echoed back, got: %#v", permissionReply["id"])
	}
}

func TestParseChatIdleTimeout(t *testing.T) {
	if got := parseChatIdleTimeout(""); got != defaultChatIdleTimeout {
		t.Fatalf("empty = %v, want %v", got, defaultChatIdleTimeout)
	}
	if got := parseChatIdleTimeout("0"); got != 0 {
		t.Fatalf("0 = %v, want 0", got)
	}
	if got := parseChatIdleTimeout("-5"); got != 0 {
		t.Fatalf("-5 = %v, want 0", got)
	}
	if got := parseChatIdleTimeout("45"); got != 45*time.Minute {
		t.Fatalf("45 = %v, want 45m", got)
	}
	if got := parseChatIdleTimeout("invalid"); got != defaultChatIdleTimeout {
		t.Fatalf("invalid = %v, want %v", got, defaultChatIdleTimeout)
	}
}

func TestIdleWatchdogResetsOnActivityAndFiresWhenStalled(t *testing.T) {
	t.Run("resets while active", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		w := startIdleWatchdog(120*time.Millisecond, nil, func() {
			fired <- struct{}{}
		})
		defer w.Stop()

		// Touch every 40ms for 240ms (> 2x timeout): must NOT fire.
		for i := 0; i < 6; i++ {
			time.Sleep(40 * time.Millisecond)
			w.Touch()
		}
		if w.TimedOut() {
			t.Fatal("watchdog fired while activity was ongoing")
		}
		select {
		case <-fired:
			t.Fatal("onTimeout called while active")
		default:
		}
	})

	t.Run("pauses while permission pending", func(t *testing.T) {
		paused := true
		fired := make(chan struct{}, 1)
		w := startIdleWatchdog(60*time.Millisecond, func() bool { return paused }, func() {
			fired <- struct{}{}
		})
		defer w.Stop()

		time.Sleep(160 * time.Millisecond)
		if w.TimedOut() {
			t.Fatal("watchdog fired while paused on pending permission")
		}
	})

	t.Run("fires when stalled", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		w := startIdleWatchdog(70*time.Millisecond, nil, func() {
			fired <- struct{}{}
		})
		defer w.Stop()

		select {
		case <-fired:
			if !w.TimedOut() {
				t.Fatal("TimedOut() = false after firing")
			}
		case <-time.After(1 * time.Second):
			t.Fatal("watchdog did not fire when stalled")
		}
	})

	t.Run("zero disables timeout", func(t *testing.T) {
		fired := make(chan struct{}, 1)
		w := startIdleWatchdog(0, nil, func() {
			fired <- struct{}{}
		})
		defer w.Stop()

		time.Sleep(80 * time.Millisecond)
		if w.TimedOut() {
			t.Fatal("watchdog fired when timeout=0")
		}
	})
}
