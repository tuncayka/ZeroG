package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

type idleWatchdog struct {
	touchCh  chan struct{}
	stopCh   chan struct{}
	timedOut atomic.Bool
	stopOnce sync.Once
}

func startIdleWatchdog(timeout time.Duration, isPaused func() bool, onTimeout func()) *idleWatchdog {
	w := &idleWatchdog{
		touchCh: make(chan struct{}, 1),
		stopCh:  make(chan struct{}),
	}
	if timeout <= 0 {
		return w
	}
	go func() {
		timer := time.NewTimer(timeout)
		defer timer.Stop()
		for {
			select {
			case <-w.touchCh:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
				timer.Reset(timeout)
			case <-timer.C:
				if isPaused != nil && isPaused() {
					timer.Reset(timeout)
					continue
				}
				w.timedOut.Store(true)
				if onTimeout != nil {
					onTimeout()
				}
				return
			case <-w.stopCh:
				return
			}
		}
	}()
	return w
}

func (w *idleWatchdog) Touch() {
	if w == nil {
		return
	}
	select {
	case w.touchCh <- struct{}{}:
	default:
	}
}

func (w *idleWatchdog) Stop() {
	if w == nil {
		return
	}
	w.stopOnce.Do(func() {
		close(w.stopCh)
	})
}

func (w *idleWatchdog) TimedOut() bool {
	if w == nil {
		return false
	}
	return w.timedOut.Load()
}

func formatIdleTimeoutMessage(timeout time.Duration) string {
	if timeout >= time.Minute {
		mins := int(timeout / time.Minute)
		return fmt.Sprintf("Request timed out after %d minutes of inactivity.", mins)
	}
	return "Request timed out due to inactivity."
}

const (
	acpAppDataDesktop = "antigravity"
	acpAppDataCLI     = "antigravity-cli"
)

type acpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type acpMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *acpRPCError    `json:"error,omitempty"`
}

func hasNonNullID(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

func rawIDEqualsInt(raw json.RawMessage, target int) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	var n int
	if err := json.Unmarshal(trimmed, &n); err == nil {
		return n == target
	}
	return false
}

type acpConfigOption struct {
	ID           string `json:"id"`
	Category     string `json:"category"`
	CurrentValue string `json:"currentValue"`
	Options      []struct {
		Value string `json:"value"`
		Name  string `json:"name"`
	} `json:"options"`
}

type acpSessionResult struct {
	SessionID string `json:"sessionId"`
	Models    *struct {
		CurrentModelID  string `json:"currentModelId"`
		AvailableModels []struct {
			ModelID string `json:"modelId"`
			Name    string `json:"name"`
		} `json:"availableModels"`
	} `json:"models"`
	Modes *struct {
		CurrentModeID  string `json:"currentModeId"`
		AvailableModes []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"availableModes"`
	} `json:"modes"`
	ConfigOptions []acpConfigOption `json:"configOptions"`
}

type acpUpdateParams struct {
	SessionID string `json:"sessionId"`
	Update    struct {
		SessionUpdate string `json:"sessionUpdate"`
		Title         string `json:"title"`
		ToolCallID    string `json:"toolCallId"`
		Kind          string `json:"kind"`
		Status        string `json:"status"`
		Content       *struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	} `json:"update"`
}

type acpToolCallInfo struct {
	ToolCallID  string          `json:"toolCallId"`
	ToolCallID2 string          `json:"tool_call_id"`
	Title       string          `json:"title"`
	Kind        string          `json:"kind"`
	RawInput    json.RawMessage `json:"rawInput"`
	RawInput2   json.RawMessage `json:"raw_input"`
	Content     json.RawMessage `json:"content"`
}

type acpPermissionOptionRaw struct {
	OptionID  string `json:"optionId"`
	OptionID2 string `json:"option_id"`
	Kind      string `json:"kind"`
	Name      string `json:"name"`
}

type acpPermissionParams struct {
	SessionID   string                   `json:"sessionId"`
	SessionID2  string                   `json:"session_id"`
	ToolCall    *acpToolCallInfo         `json:"toolCall"`
	ToolCall2   *acpToolCallInfo         `json:"tool_call"`
	Title       string                   `json:"title"`
	Description string                   `json:"description"`
	Message     string                   `json:"message"`
	Options     []acpPermissionOptionRaw `json:"options"`
}

type acpPromptResult struct {
	StopReason string `json:"stopReason"`
}

type acpClient struct {
	stdinMu      sync.Mutex
	stdin        io.WriteCloser
	reader       *bufio.Reader
	nextID       int
	closed       bool
	onPermission func(rawParams json.RawMessage) (optionID string, selected bool)
}

func newACPClient(stdin io.WriteCloser, stdout io.Reader) *acpClient {
	return &acpClient{
		stdin:  stdin,
		reader: bufio.NewReaderSize(stdout, 256*1024),
		nextID: 1,
	}
}

func (c *acpClient) writeMessage(msg any) error {
	payload, err := json.Marshal(msg)
	if err != nil {
		return err
	}
	payload = append(payload, '\n')

	c.stdinMu.Lock()
	defer c.stdinMu.Unlock()
	if c.closed || c.stdin == nil {
		return io.ErrClosedPipe
	}
	_, err = c.stdin.Write(payload)
	return err
}

func (c *acpClient) notify(method string, params any) error {
	return c.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	})
}

func (c *acpClient) closeStdin() {
	c.stdinMu.Lock()
	if !c.closed && c.stdin != nil {
		c.closed = true
		_ = c.stdin.Close()
	}
	c.stdinMu.Unlock()
}

func buildPendingPermission(rawParams json.RawMessage) *PendingPermission {
	var perm acpPermissionParams
	_ = json.Unmarshal(rawParams, &perm)

	title := strings.TrimSpace(perm.Title)
	kind := ""
	command := ""
	detail := strings.TrimSpace(perm.Description)
	if detail == "" {
		detail = strings.TrimSpace(perm.Message)
	}

	tc := perm.ToolCall
	if tc == nil {
		tc = perm.ToolCall2
	}
	if tc != nil {
		if t := strings.TrimSpace(tc.Title); t != "" {
			title = t
		}
		kind = strings.TrimSpace(tc.Kind)
		rawIn := tc.RawInput
		if len(rawIn) == 0 {
			rawIn = tc.RawInput2
		}
		if len(rawIn) > 0 {
			var inputMap map[string]any
			if err := json.Unmarshal(rawIn, &inputMap); err == nil {
				for _, k := range []string{"CommandLine", "commandLine", "command", "cmd"} {
					if v, ok := inputMap[k].(string); ok && strings.TrimSpace(v) != "" {
						command = strings.TrimSpace(v)
						break
					}
				}
				if detail == "" {
					for _, k := range []string{"toolSummary", "summary", "reason", "Path", "path", "file_path", "url", "Url"} {
						if v, ok := inputMap[k].(string); ok && strings.TrimSpace(v) != "" {
							detail = strings.TrimSpace(v)
							break
						}
					}
				}
				if command == "" && detail == "" {
					if pretty, err := json.Marshal(inputMap); err == nil {
						s := strings.TrimSpace(string(pretty))
						if s != "" && s != "{}" {
							if len(s) > 360 {
								s = s[:360] + "…"
							}
							detail = s
						}
					}
				}
			}
		}
	}

	if title == "" {
		if command != "" {
			title = "Command execution permission"
		} else {
			title = "Permission required"
		}
	}

	options := make([]PermissionOption, 0, len(perm.Options))
	for _, opt := range perm.Options {
		optID := strings.TrimSpace(opt.OptionID)
		if optID == "" {
			optID = strings.TrimSpace(opt.OptionID2)
		}
		if optID == "" {
			continue
		}
		name := strings.TrimSpace(opt.Name)
		if name == "" {
			name = opt.Kind
		}
		options = append(options, PermissionOption{
			OptionID: optID,
			Kind:     strings.TrimSpace(opt.Kind),
			Name:     name,
		})
	}

	return &PendingPermission{
		RequestID: randomID(),
		Title:     title,
		Command:   command,
		Detail:    detail,
		Kind:      kind,
		Options:   options,
		CreatedAt: time.Now().UTC().Format(time.RFC3339),
	}
}

func handleChatJobPermission(w http.ResponseWriter, r *http.Request, jobID string) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	var req struct {
		RequestID string `json:"requestId"`
		OptionID  string `json:"optionId"`
	}
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}

	jobsMu.Lock()
	entry, ok := chatJobs[jobID]
	if !ok || entry.job.PendingPermission == nil || entry.pendingPermCh == nil {
		jobsMu.Unlock()
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "No active permission request found"})
		return
	}
	if req.RequestID != "" && entry.pendingPermID != "" && req.RequestID != entry.pendingPermID {
		jobsMu.Unlock()
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Permission request has been updated"})
		return
	}
	ch := entry.pendingPermCh
	entry.pendingPermCh = nil
	entry.pendingPermID = ""
	entry.job.PendingPermission = nil
	entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	jobsMu.Unlock()

	select {
	case ch <- strings.TrimSpace(req.OptionID):
	default:
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (c *acpClient) handleServerRequest(msg acpMessage) {
	if !hasNonNullID(msg.ID) {
		return
	}
	log.Printf("[acp] server request method=%q id=%s", msg.Method, string(bytes.TrimSpace(msg.ID)))
	if msg.Method == "session/request_permission" {
		var outcome map[string]any
		if c.onPermission != nil {
			optID, selected := c.onPermission(msg.Params)
			if selected && optID != "" {
				outcome = map[string]any{
					"outcome":  "selected",
					"optionId": optID,
				}
			} else {
				outcome = map[string]any{
					"outcome": "cancelled",
				}
			}
		} else {
			var perm acpPermissionParams
			_ = json.Unmarshal(msg.Params, &perm)
			rejectID := ""
			for _, opt := range perm.Options {
				if opt.Kind == "reject_once" {
					rejectID = strings.TrimSpace(opt.OptionID)
					if rejectID == "" {
						rejectID = strings.TrimSpace(opt.OptionID2)
					}
					break
				}
			}
			if rejectID != "" {
				outcome = map[string]any{
					"outcome":  "selected",
					"optionId": rejectID,
				}
			} else {
				outcome = map[string]any{
					"outcome": "cancelled",
				}
			}
		}
		_ = c.writeMessage(map[string]any{
			"jsonrpc": "2.0",
			"id":      msg.ID,
			"result": map[string]any{
				"outcome": outcome,
			},
		})
		return
	}

	_ = c.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"id":      msg.ID,
		"error": map[string]any{
			"code":    -32601,
			"message": "Method not supported by ZeroG client",
		},
	})
}

func (c *acpClient) call(method string, params any, onUpdate func(acpUpdateParams)) (json.RawMessage, *acpRPCError, error) {
	id := c.nextID
	c.nextID++

	if err := c.writeMessage(map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}); err != nil {
		return nil, nil, err
	}

	for {
		line, readErr := c.reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var msg acpMessage
			if err := json.Unmarshal(trimmed, &msg); err != nil {
				preview := string(trimmed)
				if len(preview) > 240 {
					preview = preview[:240] + "..."
				}
				log.Printf("[acp] json unmarshal error: %v line=%s", err, preview)
			} else {
				// Response to our pending request
				if rawIDEqualsInt(msg.ID, id) && (len(msg.Result) > 0 || msg.Error != nil) {
					return msg.Result, msg.Error, nil
				}
				// Server-initiated request (has both method and id)
				if msg.Method != "" && hasNonNullID(msg.ID) {
					c.handleServerRequest(msg)
				} else if msg.Method == "session/update" && onUpdate != nil {
					var up acpUpdateParams
					if err := json.Unmarshal(msg.Params, &up); err == nil {
						onUpdate(up)
					}
				}
			}
		}
		if readErr != nil {
			return nil, nil, readErr
		}
	}
}

func desktopConversationExists(id string) bool {
	if !isValidConversationID(id) {
		return false
	}
	candidates := []string{
		filepath.Join(antigravityDir, "conversations", id+".db"),
		filepath.Join(antigravityDir, "conversations", id+".pb"),
		filepath.Join(antigravityDir, "brain", id),
	}
	for _, p := range candidates {
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	esc := escapeSQLString(id)
	dbPath := filepath.Join(antigravityDir, "conversation_summaries.db")
	rows, err := querySQLiteJSON[struct {
		ID string `json:"conversation_id"`
	}](dbPath, fmt.Sprintf("SELECT conversation_id FROM conversation_summaries WHERE conversation_id = '%s' LIMIT 1;", esc))
	return err == nil && len(rows) > 0
}

func resolveACPTarget(convID string) (appDataDir string, resumeID string) {
	if convID == "" || !isValidConversationID(convID) {
		return acpAppDataDesktop, ""
	}
	if desktopConversationExists(convID) {
		return acpAppDataDesktop, convID
	}
	if cliConversationDBExists(convID) {
		return acpAppDataCLI, convID
	}
	return acpAppDataDesktop, ""
}

func resolveChatCwd(requestedWorkspace, convID string) string {
	if validWs, ok := validateGitWorkspace(requestedWorkspace); ok {
		return validWs
	}
	if convID != "" && isValidConversationID(convID) {
		if meta := getConversationMeta(convID); meta != nil {
			for _, candidate := range meta.Workspaces {
				if validWs, ok := validateGitWorkspace(candidate); ok {
					return validWs
				}
			}
		}
	}
	if realApps, err := filepath.EvalSymlinks(projectsAppsDir); err == nil {
		return filepath.Clean(realApps)
	}
	if abs, err := filepath.Abs(projectsAppsDir); err == nil {
		return filepath.Clean(abs)
	}
	return projectsAppsDir
}

func stripEffortSuffix(modelID string) string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	for _, suffix := range []string{"-xhigh", "-high", "-medium", "-low", "-max"} {
		if strings.HasSuffix(lower, suffix) {
			return strings.TrimSpace(modelID)[:len(strings.TrimSpace(modelID))-len(suffix)]
		}
	}
	return strings.TrimSpace(modelID)
}

func normalizeACPToolStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "", "pending", "in_progress", "running", "started":
		return "running"
	case "completed", "complete", "done", "succeeded", "success":
		return "done"
	case "failed", "error":
		return "error"
	case "cancelled", "canceled", "stopped":
		return "stopped"
	default:
		return strings.ToLower(strings.TrimSpace(status))
	}
}

func applyACPSessionConfig(client *acpClient, sid string, sess *acpSessionResult, model, mode, effort string) {
	// 1. Mode: default to "auto" in headless ZeroG so workspace edits/safe commands work without hanging
	targetMode := strings.TrimSpace(mode)
	if targetMode == "" {
		targetMode = "auto"
	}
	if targetMode != "" && (sess == nil || sess.Modes == nil || sess.Modes.CurrentModeID != targetMode) {
		_, rpcErr, err := client.call("session/set_mode", map[string]any{
			"sessionId": sid,
			"modeId":    targetMode,
		}, nil)
		if err != nil || rpcErr != nil {
			_, _, _ = client.call("session/set_config_option", map[string]any{
				"sessionId": sid,
				"configId":  "mode",
				"value":     targetMode,
			}, nil)
		}
	}

	// 2. Model
	model = strings.TrimSpace(model)
	modelApplied := false
	if model != "" {
		inAvailable := false
		if sess != nil && sess.Models != nil {
			for _, m := range sess.Models.AvailableModels {
				if m.ModelID == model {
					inAvailable = true
					break
				}
			}
		}
		if inAvailable || sess == nil || sess.Models == nil {
			_, rpcErr, err := client.call("session/set_model", map[string]any{
				"sessionId": sid,
				"modelId":   model,
			}, nil)
			if err == nil && rpcErr == nil {
				modelApplied = true
			}
		}
		if !modelApplied {
			base := stripEffortSuffix(model)
			candidates := []string{model}
			if base != "" && base != model {
				candidates = append(candidates, base)
			}
			for _, val := range candidates {
				_, rpcErr, err := client.call("session/set_config_option", map[string]any{
					"sessionId": sid,
					"configId":  "model",
					"value":     val,
				}, nil)
				if err == nil && rpcErr == nil {
					modelApplied = true
					break
				}
			}
		}
	}

	// 3. Effort / thought_level
	effort = strings.ToLower(strings.TrimSpace(effort))
	if effort != "" && allowedEfforts[effort] {
		// Check whether thought_level config option supports this value (if advertised)
		effortSupported := true
		if sess != nil && len(sess.ConfigOptions) > 0 {
			for _, opt := range sess.ConfigOptions {
				if opt.ID == "thought_level" || opt.Category == "thought_level" {
					effortSupported = false
					for _, choice := range opt.Options {
						if strings.EqualFold(choice.Value, effort) {
							effortSupported = true
							break
						}
					}
					break
				}
			}
		}
		if effortSupported {
			// Skip redundant call if set_model already applied the exact same suffix
			if !modelApplied || parseEffortFromModelID(model) != effort {
				_, _, _ = client.call("session/set_config_option", map[string]any{
					"sessionId": sid,
					"configId":  "thought_level",
					"value":     effort,
				}, nil)
			}
		}
	}
}

const maxStderrCaptureBytes = 64 * 1024

type cappedSyncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func newCappedSyncBuffer(maxBytes int) *cappedSyncBuffer {
	return &cappedSyncBuffer{max: maxBytes}
}

func (b *cappedSyncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 {
		return len(p), nil
	}
	remaining := b.max - b.buf.Len()
	if remaining > 0 {
		if len(p) > remaining {
			b.buf.Write(p[:remaining])
		} else {
			b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedSyncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func runACPChatJob(
	entry *chatJobEntry,
	jobCtx context.Context,
	cancel context.CancelFunc,
	cmd *exec.Cmd,
	client *acpClient,
	stderrBuf *cappedSyncBuffer,
	cwd string,
	resumeID string,
	prompt string,
	model string,
	mode string,
	effort string,
) {
	defer cancel()
	defer client.closeStdin()

	doneCh := make(chan struct{})
	defer close(doneCh)

	// Wire interactive permission approval from ZeroG mobile UI
	client.onPermission = func(rawParams json.RawMessage) (string, bool) {
		perm := buildPendingPermission(rawParams)
		respCh := make(chan string, 1)

		jobsMu.Lock()
		if entry.stoppedBy {
			jobsMu.Unlock()
			return "", false
		}
		entry.job.PendingPermission = perm
		entry.pendingPermCh = respCh
		entry.pendingPermID = perm.RequestID
		entry.job.ActiveTool = "Waiting for approval: " + perm.Title
		entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		cid := entry.job.ConversationID
		jobsMu.Unlock()

		pushBody := perm.Title
		if perm.Command != "" {
			pushBody = perm.Title + " — " + perm.Command
		}
		go sendPushToAll("ZeroG — Permission Required", formatPushPreview(pushBody, false), cid)

		select {
		case optID, ok := <-respCh:
			jobsMu.Lock()
			if entry.pendingPermID == perm.RequestID {
				entry.pendingPermCh = nil
				entry.pendingPermID = ""
				entry.job.PendingPermission = nil
			}
			entry.job.ActiveTool = ""
			entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			jobsMu.Unlock()
			if !ok || optID == "" {
				return "", false
			}
			return optID, true
		case <-jobCtx.Done():
			jobsMu.Lock()
			if entry.pendingPermID == perm.RequestID {
				entry.pendingPermCh = nil
				entry.pendingPermID = ""
				entry.job.PendingPermission = nil
			}
			jobsMu.Unlock()
			return "", false
		}
	}

	idleTimeout := getChatIdleTimeout()
	watchdog := startIdleWatchdog(idleTimeout, func() bool {
		jobsMu.Lock()
		waiting := entry.job.PendingPermission != nil
		jobsMu.Unlock()
		return waiting
	}, cancel)
	defer watchdog.Stop()

	// Terminate child cleanly on idle timeout or explicit stop/shutdown
	go func() {
		select {
		case <-jobCtx.Done():
			jobsMu.Lock()
			sid := entry.acpSessionID
			jobsMu.Unlock()
			if sid != "" {
				_ = client.notify("session/cancel", map[string]any{"sessionId": sid})
			}
			client.closeStdin()
			killCmdCleanly(cmd)
		case <-doneCh:
		}
	}()

	pushNotified := false
	notifyPush := func(text string, isErr bool) {
		if pushNotified {
			return
		}
		pushNotified = true
		preview := formatPushPreview(text, isErr)
		jobsMu.Lock()
		cid := entry.job.ConversationID
		jobsMu.Unlock()
		go sendPushToAll("ZeroG", preview, cid)
	}

	failJob := func(errMsg string) {
		errMsg = strings.TrimSpace(errMsg)
		if errMsg == "" {
			errMsg = "ACP request failed"
		}
		now := time.Now().UTC()
		nowStr := now.Format(time.RFC3339)

		jobsMu.Lock()
		if entry.stoppedBy {
			entry.job.Status = "stopped"
			entry.job.ActiveTool = ""
			if entry.job.DoneAt == "" {
				entry.job.DoneAt = nowStr
				entry.doneTime = now
			}
			entry.job.UpdatedAt = nowStr
			jobsMu.Unlock()
			return
		}
		entry.job.Status = "error"
		entry.job.Error = errMsg
		entry.job.ActiveTool = ""
		entry.job.PendingPermission = nil
		entry.pendingPermCh = nil
		entry.pendingPermID = ""
		entry.job.UpdatedAt = nowStr
		entry.job.DoneAt = nowStr
		entry.doneTime = now
		jobModel := entry.job.Model
		jobsMu.Unlock()

		recordRateLimitIfMatched(jobModel, errMsg)
		notifyPush(errMsg, true)
	}

	waitExit := func() {
		client.closeStdin()
		exited := make(chan error, 1)
		go func() {
			exited <- cmd.Wait()
		}()
		select {
		case <-exited:
		case <-time.After(4 * time.Second):
			killCmdCleanly(cmd)
			select {
			case <-exited:
			case <-time.After(3 * time.Second):
			}
		}
	}
	defer waitExit()

	recordSessionID := func(sid string) {
		sid = strings.TrimSpace(sid)
		if sid == "" {
			return
		}
		jobsMu.Lock()
		entry.acpSessionID = sid
		entry.job.ConversationID = sid
		registerJobKeyLocked(entry, sid)
		entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		jobsMu.Unlock()
	}

	// 1. ACP Initialize handshake
	_, rpcErr, err := client.call("initialize", map[string]any{
		"protocolVersion":    1,
		"clientCapabilities": map[string]any{},
		"clientInfo": map[string]any{
			"name":    "zerog",
			"version": "1.0",
		},
	}, nil)
	if err != nil {
		if watchdog.TimedOut() {
			failJob(formatIdleTimeoutMessage(idleTimeout))
			return
		}
		stderrStr := strings.TrimSpace(stripANSI(stderrBuf.String()))
		if stderrStr != "" {
			failJob(stderrStr)
		} else {
			failJob(fmt.Sprintf("ACP initialize failed: %v", err))
		}
		return
	}
	if rpcErr != nil {
		failJob(rpcErr.Message)
		return
	}
	watchdog.Touch()

	// 2. Resume existing session or create a new session in shared appDataDir
	var sessRes acpSessionResult
	var rawSess json.RawMessage
	effectivePrompt := prompt

	if resumeID != "" {
		rawSess, rpcErr, err = client.call("session/resume", map[string]any{
			"sessionId":  resumeID,
			"cwd":        cwd,
			"mcpServers": []any{},
		}, nil)
		if err != nil {
			failJob(fmt.Sprintf("ACP session/resume failed: %v", err))
			return
		}
		if rpcErr != nil {
			// Fallback 1: try session/load (ignoring history replay notifications)
			rawSess, rpcErr, err = client.call("session/load", map[string]any{
				"sessionId":  resumeID,
				"cwd":        cwd,
				"mcpServers": []any{},
			}, nil)
			if err != nil {
				failJob(fmt.Sprintf("ACP session/load failed: %v", err))
				return
			}
		}
		if rpcErr != nil {
			// Fallback 2: start a new session in desktop appDataDir with context summary
			if ctxPrefix := buildDesktopContextPrefix(resumeID); ctxPrefix != "" {
				effectivePrompt = ctxPrefix + prompt
			}
			rawSess, rpcErr, err = client.call("session/new", map[string]any{
				"cwd":        cwd,
				"mcpServers": []any{},
			}, nil)
			if err != nil {
				failJob(fmt.Sprintf("ACP session/new fallback failed: %v", err))
				return
			}
			if rpcErr != nil {
				failJob(rpcErr.Message)
				return
			}
		}
	} else {
		rawSess, rpcErr, err = client.call("session/new", map[string]any{
			"cwd":        cwd,
			"mcpServers": []any{},
		}, nil)
		if err != nil {
			failJob(fmt.Sprintf("ACP session/new failed: %v", err))
			return
		}
		if rpcErr != nil {
			failJob(rpcErr.Message)
			return
		}
	}

	_ = json.Unmarshal(rawSess, &sessRes)
	sid := strings.TrimSpace(sessRes.SessionID)
	if sid == "" {
		sid = resumeID
	}
	if sid == "" {
		failJob("Failed to obtain ACP session ID")
		return
	}
	recordSessionID(sid)

	// 3. Apply Mode, Model, Effort
	applyACPSessionConfig(client, sid, &sessRes, model, mode, effort)

	// 4. Stream prompt turn
	var fullText strings.Builder
	var fullThinking strings.Builder
	toolNames := make(map[string]string)
	watchdog.Touch()

	onUpdate := func(up acpUpdateParams) {
		watchdog.Touch()
		u := up.Update
		switch u.SessionUpdate {
		case "agent_message_chunk":
			if u.Content != nil && u.Content.Text != "" {
				fullText.WriteString(u.Content.Text)
				jobsMu.Lock()
				entry.job.Text = fullText.String()
				entry.job.ActiveTool = ""
				entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				jobsMu.Unlock()
			}

		case "agent_thought_chunk":
			if u.Content != nil && u.Content.Text != "" {
				fullThinking.WriteString(u.Content.Text)
				jobsMu.Lock()
				entry.job.Thinking = fullThinking.String()
				entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
				jobsMu.Unlock()
			}

		case "tool_call", "tool_call_update":
			name := strings.TrimSpace(u.Title)
			if name == "" && u.ToolCallID != "" {
				name = toolNames[u.ToolCallID]
			}
			if name == "" {
				name = strings.TrimSpace(u.Kind)
			}
			if name == "" {
				name = "tool"
			}
			if u.ToolCallID != "" && name != "" {
				toolNames[u.ToolCallID] = name
			}
			status := normalizeACPToolStatus(u.Status)
			jobsMu.Lock()
			recordToolEventLocked(entry, name, status)
			jobsMu.Unlock()
		}
	}

	rawPromptRes, rpcErr, err := client.call("session/prompt", map[string]any{
		"sessionId": sid,
		"prompt": []map[string]any{
			{
				"type": "text",
				"text": effectivePrompt,
			},
		},
	}, onUpdate)

	if err != nil {
		if watchdog.TimedOut() {
			failJob(formatIdleTimeoutMessage(idleTimeout))
			return
		}
		jobsMu.Lock()
		stopped := entry.stoppedBy
		jobsMu.Unlock()
		if stopped {
			return
		}
		stderrStr := strings.TrimSpace(stripANSI(stderrBuf.String()))
		if stderrStr != "" {
			failJob(stderrStr)
		} else {
			failJob(fmt.Sprintf("ACP prompt stream interrupted: %v", err))
		}
		return
	}

	if rpcErr != nil {
		failJob(rpcErr.Message)
		return
	}

	var promptRes acpPromptResult
	_ = json.Unmarshal(rawPromptRes, &promptRes)

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	finalText := fullText.String()

	jobsMu.Lock()
	if entry.stoppedBy || strings.EqualFold(promptRes.StopReason, "cancelled") {
		entry.job.Status = "stopped"
		entry.job.ActiveTool = ""
		if entry.job.DoneAt == "" {
			entry.job.DoneAt = nowStr
			entry.doneTime = now
		}
		entry.job.UpdatedAt = nowStr
		jobsMu.Unlock()
		return
	}
	entry.job.Text = finalText
	entry.job.Status = "done"
	entry.job.ActiveTool = ""
	entry.job.PendingPermission = nil
	entry.pendingPermCh = nil
	entry.pendingPermID = ""
	entry.job.UpdatedAt = nowStr
	entry.job.DoneAt = nowStr
	entry.doneTime = now
	jobsMu.Unlock()

	notifyPush(finalText, false)
}
