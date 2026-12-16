package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	terminalMaxTimeout     = 5 * time.Minute
	terminalReadBuf        = 4096
	terminalSessionTTL     = 15 * time.Minute
	terminalMaxOutputBytes = 512 * 1024
)

type TerminalRunRequest struct {
	Workspace string `json:"workspace"`
	Command   string `json:"command"`
}

type TerminalStopRequest struct {
	RunID string `json:"runId"`
}

type TerminalInputRequest struct {
	RunID   string `json:"runId"`
	Input   string `json:"input"`
	Newline *bool  `json:"newline,omitempty"`
}

type activeTerminal struct {
	runID     string
	workspace string
	command   string
	cmd       *exec.Cmd
	stdin     io.WriteCloser
	cancel    context.CancelFunc
	isPTY     bool
	startedAt time.Time
	doneCh    chan struct{}

	stdinMu sync.Mutex

	mu         sync.Mutex
	output     []byte
	baseOffset int
	done       bool
	exitCode   int
	errMsg     string
	doneAt     time.Time
	notifyCh   chan struct{}
}

func (t *activeTerminal) broadcastLocked() {
	if t.notifyCh != nil {
		close(t.notifyCh)
	}
	t.notifyCh = make(chan struct{})
}

func (t *activeTerminal) appendOutput(chunk string) {
	if chunk == "" {
		return
	}
	t.mu.Lock()
	t.output = append(t.output, chunk...)
	if len(t.output) > terminalMaxOutputBytes {
		excess := len(t.output) - terminalMaxOutputBytes
		t.output = append([]byte(nil), t.output[excess:]...)
		t.baseOffset += excess
	}
	t.broadcastLocked()
	t.mu.Unlock()
}

func (t *activeTerminal) markDone(exitCode int, errMsg string) {
	t.mu.Lock()
	t.done = true
	t.exitCode = exitCode
	t.errMsg = errMsg
	t.doneAt = time.Now()
	t.broadcastLocked()
	t.mu.Unlock()
	close(t.doneCh)
}

func (t *activeTerminal) snapshot() map[string]any {
	t.mu.Lock()
	defer t.mu.Unlock()
	return map[string]any{
		"active":    !t.done,
		"runId":     t.runID,
		"workspace": t.workspace,
		"command":   t.command,
		"pty":       t.isPTY,
		"done":      t.done,
		"exitCode":  t.exitCode,
		"error":     t.errMsg,
		"outputLen": t.baseOffset + len(t.output),
	}
}

var (
	terminalsMu     sync.Mutex
	activeTerminals = make(map[string]*activeTerminal)
)

func pruneFinishedTerminalsLocked() {
	now := time.Now()
	for id, entry := range activeTerminals {
		entry.mu.Lock()
		expired := entry.done && !entry.doneAt.IsZero() && now.Sub(entry.doneAt) > terminalSessionTTL
		entry.mu.Unlock()
		if expired {
			delete(activeTerminals, id)
		}
	}
}

func registerTerminal(runID string, entry *activeTerminal) {
	terminalsMu.Lock()
	pruneFinishedTerminalsLocked()
	activeTerminals[runID] = entry
	terminalsMu.Unlock()
}

func getTerminal(runID string) *activeTerminal {
	terminalsMu.Lock()
	pruneFinishedTerminalsLocked()
	entry := activeTerminals[runID]
	terminalsMu.Unlock()
	return entry
}

func findActiveTerminalForWorkspace(workspace string) *activeTerminal {
	terminalsMu.Lock()
	pruneFinishedTerminalsLocked()
	var latest *activeTerminal
	for _, entry := range activeTerminals {
		if workspace != "" && entry.workspace != workspace {
			continue
		}
		entry.mu.Lock()
		isRunning := !entry.done
		entry.mu.Unlock()
		if !isRunning {
			continue
		}
		if latest == nil || entry.startedAt.After(latest.startedAt) {
			latest = entry
		}
	}
	terminalsMu.Unlock()
	return latest
}

func getTerminalShell() string {
	candidates := []string{
		strings.TrimSpace(os.Getenv("SHELL")),
		"/bin/zsh",
		"/bin/bash",
		"/bin/sh",
	}
	for _, sh := range candidates {
		if sh == "" {
			continue
		}
		if info, err := os.Stat(sh); err == nil && !info.IsDir() {
			return sh
		}
	}
	return "/bin/sh"
}

func writeTerminalInput(runID, input string, appendNewline bool) error {
	entry := getTerminal(runID)
	if entry == nil {
		return errors.New("terminal session not found or already finished")
	}

	select {
	case <-entry.doneCh:
		return errors.New("terminal session already finished")
	default:
	}

	entry.stdinMu.Lock()
	defer entry.stdinMu.Unlock()

	if entry.stdin == nil {
		return errors.New("terminal input unavailable")
	}

	payload := input
	if appendNewline {
		if entry.isPTY {
			payload += "\r"
		} else {
			payload += "\n"
		}
	}

	if payload == "" {
		return nil
	}

	_, err := io.WriteString(entry.stdin, payload)
	return err
}

func killTerminalProcessGroup(entry *activeTerminal) bool {
	if entry == nil || entry.cmd == nil || entry.cmd.Process == nil {
		return false
	}
	if entry.cancel != nil {
		entry.cancel()
	}
	select {
	case <-entry.doneCh:
		return false
	default:
	}

	pid := entry.cmd.Process.Pid
	if pid <= 0 {
		return false
	}

	// Negative PID targets the entire process group created via Setsid or Setpgid.
	if err := syscall.Kill(-pid, syscall.SIGTERM); err != nil {
		if err2 := entry.cmd.Process.Signal(syscall.SIGTERM); err2 != nil {
			return false
		}
	}

	go func() {
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		select {
		case <-entry.doneCh:
			return
		case <-timer.C:
			_ = syscall.Kill(-pid, syscall.SIGKILL)
		}
	}()

	return true
}

func stopTerminal(runID string) bool {
	entry := getTerminal(runID)
	if entry == nil {
		return false
	}
	return killTerminalProcessGroup(entry)
}

func stopAllTerminals() {
	terminalsMu.Lock()
	list := make([]*activeTerminal, 0, len(activeTerminals))
	for _, entry := range activeTerminals {
		list = append(list, entry)
	}
	activeTerminals = make(map[string]*activeTerminal)
	terminalsMu.Unlock()

	for _, entry := range list {
		killTerminalProcessGroup(entry)
	}
}

func streamTerminalPipe(r io.Reader, emit func(chunk string)) {
	buf := make([]byte, terminalReadBuf)
	var carry []byte

	for {
		n, err := r.Read(buf)
		if n > 0 {
			data := buf[:n]
			if len(carry) > 0 {
				combined := make([]byte, len(carry)+len(data))
				copy(combined, carry)
				copy(combined[len(carry):], data)
				data = combined
				carry = nil
			}

			// Preserve up to 3 trailing incomplete UTF-8 bytes for the next read.
			if err == nil {
				validEnd := len(data)
				for i := 1; i <= 3 && i <= len(data); i++ {
					b := data[len(data)-i]
					if utf8.RuneStart(b) {
						if !utf8.FullRune(data[len(data)-i:]) {
							validEnd = len(data) - i
						}
						break
					}
				}
				if validEnd < len(data) {
					carry = append([]byte(nil), data[validEnd:]...)
					data = data[:validEnd]
				}
			}

			if len(data) > 0 {
				emit(string(data))
			}
		}

		if err != nil {
			if len(carry) > 0 {
				emit(string(carry))
				carry = nil
			}
			return
		}
	}
}

func ensureTermEnv(base []string) []string {
	hasTerm := false
	for _, kv := range base {
		if strings.HasPrefix(kv, "TERM=") {
			hasTerm = true
			break
		}
	}
	if hasTerm {
		return base
	}
	out := make([]string, 0, len(base)+1)
	out = append(out, base...)
	out = append(out, "TERM=xterm-256color")
	return out
}

func streamTerminalSession(w http.ResponseWriter, r *http.Request, entry *activeTerminal, startOffset int) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Streaming unsupported"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	sendSSE := func(event string, payload any) bool {
		b, err := json.Marshal(payload)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	offset := startOffset
	if offset < 0 {
		offset = 0
	}

	if !sendSSE("init", map[string]any{
		"runId":     entry.runID,
		"workspace": entry.workspace,
		"command":   entry.command,
		"pty":       entry.isPTY,
		"offset":    offset,
	}) {
		return
	}

	keepalive := time.NewTicker(20 * time.Second)
	defer keepalive.Stop()

	for {
		entry.mu.Lock()
		if offset < entry.baseOffset {
			offset = entry.baseOffset
		}
		relStart := offset - entry.baseOffset
		var chunk string
		if relStart < len(entry.output) {
			chunk = string(entry.output[relStart:])
			offset = entry.baseOffset + len(entry.output)
		}
		done := entry.done
		exitCode := entry.exitCode
		errMsg := entry.errMsg
		waitCh := entry.notifyCh
		entry.mu.Unlock()

		if chunk != "" {
			if !sendSSE("output", map[string]any{
				"chunk":  chunk,
				"offset": offset,
			}) {
				return
			}
		}

		if done {
			if errMsg != "" {
				_ = sendSSE("error", map[string]string{"message": errMsg})
			}
			_ = sendSSE("done", map[string]any{
				"runId":    entry.runID,
				"exitCode": exitCode,
				"offset":   offset,
			})
			return
		}

		select {
		case <-waitCh:
		case <-keepalive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-r.Context().Done():
			// Client disconnected (e.g. mobile app switched to background); keep process alive!
			return
		}
	}
}

func startTerminalSession(ws, command string) (*activeTerminal, error) {
	runID := randomID()
	ctx, cancel := context.WithTimeout(context.Background(), terminalMaxTimeout)

	cmd := exec.Command(getTerminalShell(), "-lc", command)
	cmd.Dir = ws
	cmd.Env = ensureTermEnv(os.Environ())

	var (
		stdinWriter io.WriteCloser
		stdoutPipe  io.ReadCloser
		stderrPipe  io.ReadCloser
		ptyMaster   *os.File
		ptySlave    *os.File
		isPTY       bool
	)

	if master, slave, err := openPTY(); err == nil {
		ptyMaster = master
		ptySlave = slave
		isPTY = true
		cmd.Stdin = slave
		cmd.Stdout = slave
		cmd.Stderr = slave
		cmd.SysProcAttr = &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
			Ctty:    0,
		}
		stdinWriter = master
	} else {
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		stdinPipe, err := cmd.StdinPipe()
		if err != nil {
			cancel()
			return nil, fmt.Errorf("failed to open stdin pipe: %w", err)
		}
		stdoutPipe, err = cmd.StdoutPipe()
		if err != nil {
			_ = stdinPipe.Close()
			cancel()
			return nil, fmt.Errorf("failed to open stdout pipe: %w", err)
		}
		stderrPipe, err = cmd.StderrPipe()
		if err != nil {
			_ = stdoutPipe.Close()
			_ = stdinPipe.Close()
			cancel()
			return nil, fmt.Errorf("failed to open stderr pipe: %w", err)
		}
		stdinWriter = stdinPipe
	}

	if err := cmd.Start(); err != nil {
		if ptySlave != nil {
			_ = ptySlave.Close()
		}
		if ptyMaster != nil {
			_ = ptyMaster.Close()
		} else {
			if stdinWriter != nil {
				_ = stdinWriter.Close()
			}
			if stdoutPipe != nil {
				_ = stdoutPipe.Close()
			}
			if stderrPipe != nil {
				_ = stderrPipe.Close()
			}
		}
		cancel()
		return nil, fmt.Errorf("failed to start command: %w", err)
	}

	// Close the slave side in the parent so reading master observes EOF/EIO when the child exits.
	if ptySlave != nil {
		_ = ptySlave.Close()
	}

	entry := &activeTerminal{
		runID:     runID,
		workspace: ws,
		command:   command,
		cmd:       cmd,
		stdin:     stdinWriter,
		cancel:    cancel,
		isPTY:     isPTY,
		startedAt: time.Now(),
		doneCh:    make(chan struct{}),
		notifyCh:  make(chan struct{}),
	}
	registerTerminal(runID, entry)

	go func() {
		defer cancel()
		defer func() {
			entry.stdinMu.Lock()
			if entry.stdin != nil {
				_ = entry.stdin.Close()
				entry.stdin = nil
			}
			entry.stdinMu.Unlock()
		}()

		go func() {
			select {
			case <-ctx.Done():
				killTerminalProcessGroup(entry)
			case <-entry.doneCh:
			}
		}()

		var wg sync.WaitGroup
		if isPTY {
			wg.Add(1)
			go func() {
				defer wg.Done()
				streamTerminalPipe(ptyMaster, entry.appendOutput)
			}()
		} else {
			wg.Add(2)
			go func() {
				defer wg.Done()
				streamTerminalPipe(stdoutPipe, entry.appendOutput)
			}()
			go func() {
				defer wg.Done()
				streamTerminalPipe(stderrPipe, entry.appendOutput)
			}()
		}

		wg.Wait()
		waitErr := cmd.Wait()

		errMsg := ""
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			errMsg = "Command timed out after 5 minutes"
		}

		exitCode := 0
		if waitErr != nil {
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				exitCode = -1
			}
		}

		entry.markDone(exitCode, errMsg)
	}()

	return entry, nil
}

func handleTerminalRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var req TerminalRunRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}

	ws, ok := validateGitWorkspace(req.Workspace)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	command := strings.TrimSpace(req.Command)
	if command == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "command is required"})
		return
	}

	entry, err := startTerminalSession(ws, command)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	streamTerminalSession(w, r, entry, 0)
}

func handleTerminalStream(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	runID := strings.TrimSpace(r.URL.Query().Get("runId"))
	if runID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}

	entry := getTerminal(runID)
	if entry == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Terminal session not found"})
		return
	}

	offset := 0
	if rawOffset := strings.TrimSpace(r.URL.Query().Get("offset")); rawOffset != "" {
		if parsed, err := strconv.Atoi(rawOffset); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	streamTerminalSession(w, r, entry, offset)
}

func handleTerminalActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	runID := strings.TrimSpace(r.URL.Query().Get("runId"))
	if runID != "" {
		entry := getTerminal(runID)
		if entry == nil {
			writeJSON(w, http.StatusOK, map[string]any{"active": false, "found": false})
			return
		}
		snap := entry.snapshot()
		snap["found"] = true
		writeJSON(w, http.StatusOK, snap)
		return
	}

	wsParam := strings.TrimSpace(r.URL.Query().Get("workspace"))
	ws := ""
	if wsParam != "" {
		validated, ok := validateGitWorkspace(wsParam)
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
			return
		}
		ws = validated
	}

	entry := findActiveTerminalForWorkspace(ws)
	if entry == nil {
		writeJSON(w, http.StatusOK, map[string]any{"active": false, "found": false})
		return
	}
	snap := entry.snapshot()
	snap["found"] = true
	writeJSON(w, http.StatusOK, snap)
}

func handleTerminalInput(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 64*1024)
	var req TerminalInputRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}

	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}

	appendNewline := true
	if req.Newline != nil {
		appendNewline = *req.Newline
	}

	if err := writeTerminalInput(runID, req.Input, appendNewline); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handleTerminalStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)
	var req TerminalStopRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}

	runID := strings.TrimSpace(req.RunID)
	if runID == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "runId is required"})
		return
	}

	stopped := stopTerminal(runID)
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"stopped": stopped,
	})
}
