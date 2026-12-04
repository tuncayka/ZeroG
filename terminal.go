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
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

const (
	terminalMaxTimeout = 5 * time.Minute
	terminalReadBuf    = 4096
)

type TerminalRunRequest struct {
	Workspace string `json:"workspace"`
	Command   string `json:"command"`
}

type TerminalStopRequest struct {
	RunID string `json:"runId"`
}

type activeTerminal struct {
	cmd    *exec.Cmd
	doneCh chan struct{}
}

var (
	terminalsMu     sync.Mutex
	activeTerminals = make(map[string]*activeTerminal)
)

func registerTerminal(runID string, entry *activeTerminal) {
	terminalsMu.Lock()
	activeTerminals[runID] = entry
	terminalsMu.Unlock()
}

func unregisterTerminal(runID string) {
	terminalsMu.Lock()
	delete(activeTerminals, runID)
	terminalsMu.Unlock()
}

func killTerminalProcessGroup(entry *activeTerminal) bool {
	if entry == nil || entry.cmd == nil || entry.cmd.Process == nil {
		return false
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

	// Negative PID targets the entire process group created via Setpgid: true.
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
	terminalsMu.Lock()
	entry, ok := activeTerminals[runID]
	terminalsMu.Unlock()
	if !ok {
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

	var writeMu sync.Mutex
	streamClosed := false
	sendSSE := func(event string, payload any) {
		writeMu.Lock()
		defer writeMu.Unlock()
		if streamClosed {
			return
		}
		b, err := json.Marshal(payload)
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		flusher.Flush()
	}
	defer func() {
		writeMu.Lock()
		streamClosed = true
		writeMu.Unlock()
	}()

	runID := randomID()
	sendSSE("init", map[string]string{
		"runId":     runID,
		"workspace": ws,
		"command":   command,
	})

	ctx, cancel := context.WithTimeout(r.Context(), terminalMaxTimeout)
	defer cancel()

	cmd := exec.Command("/bin/zsh", "-lc", command)
	cmd.Dir = ws
	cmd.Env = os.Environ()
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		sendSSE("error", map[string]string{"message": fmt.Sprintf("Failed to open stdout pipe: %v", err)})
		sendSSE("done", map[string]any{"runId": runID, "exitCode": -1})
		return
	}
	stderrPipe, err := cmd.StderrPipe()
	if err != nil {
		sendSSE("error", map[string]string{"message": fmt.Sprintf("Failed to open stderr pipe: %v", err)})
		sendSSE("done", map[string]any{"runId": runID, "exitCode": -1})
		return
	}

	if err := cmd.Start(); err != nil {
		sendSSE("error", map[string]string{"message": fmt.Sprintf("Failed to start command: %v", err)})
		sendSSE("done", map[string]any{"runId": runID, "exitCode": -1})
		return
	}

	entry := &activeTerminal{
		cmd:    cmd,
		doneCh: make(chan struct{}),
	}
	registerTerminal(runID, entry)
	defer func() {
		unregisterTerminal(runID)
	}()

	go func() {
		select {
		case <-ctx.Done():
			killTerminalProcessGroup(entry)
		case <-entry.doneCh:
		}
	}()

	var wg sync.WaitGroup
	wg.Add(2)
	emitChunk := func(chunk string) {
		sendSSE("output", map[string]string{"chunk": chunk})
	}
	go func() {
		defer wg.Done()
		streamTerminalPipe(stdoutPipe, emitChunk)
	}()
	go func() {
		defer wg.Done()
		streamTerminalPipe(stderrPipe, emitChunk)
	}()

	wg.Wait()
	waitErr := cmd.Wait()
	close(entry.doneCh)

	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		sendSSE("error", map[string]string{"message": "Command timed out after 5 minutes"})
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

	sendSSE("done", map[string]any{
		"runId":    runID,
		"exitCode": exitCode,
	})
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
