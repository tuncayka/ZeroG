package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type pipeResponseWriter struct {
	header http.Header
	code   int
	pw     *io.PipeWriter
}

func (w *pipeResponseWriter) Header() http.Header { return w.header }
func (w *pipeResponseWriter) WriteHeader(statusCode int) {
	if w.code == 0 {
		w.code = statusCode
	}
}
func (w *pipeResponseWriter) Write(p []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.pw.Write(p)
}
func (w *pipeResponseWriter) Flush() {}

func TestTerminalInteractiveInput(t *testing.T) {
	tmpRoot := t.TempDir()
	ws := filepath.Join(tmpRoot, "demo-app")
	if err := os.MkdirAll(ws, 0o755); err != nil {
		t.Fatalf("mkdir workspace: %v", err)
	}

	origProjectsAppsDir := projectsAppsDir
	projectsAppsDir = tmpRoot
	t.Cleanup(func() {
		projectsAppsDir = origProjectsAppsDir
	})

	runBody, _ := json.Marshal(TerminalRunRequest{
		Workspace: ws,
		Command:   `printf "READY\n"; IFS= read -r answer; printf "GOT:%s\n" "$answer"`,
	})

	pr, pw := io.Pipe()
	rw := &pipeResponseWriter{
		header: make(http.Header),
		pw:     pw,
	}
	req := httptest.NewRequest(http.MethodPost, "/api/terminal/run", bytes.NewReader(runBody))

	go func() {
		defer pw.Close()
		handleTerminalRun(rw, req)
	}()

	type sseMsg struct {
		event string
		data  string
	}
	msgCh := make(chan sseMsg, 64)
	go func() {
		defer close(msgCh)
		scanner := bufio.NewScanner(pr)
		var ev string
		var dataLines []string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if len(dataLines) > 0 {
					msgCh <- sseMsg{event: ev, data: strings.Join(dataLines, "\n")}
					ev = ""
					dataLines = nil
				}
				continue
			}
			if strings.HasPrefix(line, "event:") {
				ev = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
			}
		}
	}()

	var runID string
	var usedPTY bool
	var output strings.Builder
	sentInput := false
	gotDone := false
	exitCode := -1

	timeout := time.After(8 * time.Second)
	for !gotDone {
		select {
		case <-timeout:
			t.Fatalf("timed out waiting for interactive terminal; output=%q", output.String())
		case msg, ok := <-msgCh:
			if !ok {
				t.Fatalf("SSE stream closed before done; output=%q", output.String())
			}
			switch msg.event {
			case "init":
				var p struct {
					RunID string `json:"runId"`
					PTY   bool   `json:"pty"`
				}
				if err := json.Unmarshal([]byte(msg.data), &p); err == nil {
					runID = p.RunID
					usedPTY = p.PTY
				}
			case "output":
				var p struct {
					Chunk string `json:"chunk"`
				}
				if err := json.Unmarshal([]byte(msg.data), &p); err == nil {
					output.WriteString(p.Chunk)
				}
				if !sentInput && runID != "" && strings.Contains(output.String(), "READY") {
					sentInput = true
					inBody, _ := json.Marshal(TerminalInputRequest{
						RunID: runID,
						Input: "hello-zerog",
					})
					inRec := httptest.NewRecorder()
					inReq := httptest.NewRequest(http.MethodPost, "/api/terminal/input", bytes.NewReader(inBody))
					handleTerminalInput(inRec, inReq)
					if inRec.Code != http.StatusOK {
						t.Fatalf("input status = %d, want 200 (body=%s)", inRec.Code, inRec.Body.String())
					}
				}
			case "done":
				var p struct {
					ExitCode int `json:"exitCode"`
				}
				if err := json.Unmarshal([]byte(msg.data), &p); err == nil {
					exitCode = p.ExitCode
				}
				gotDone = true
			}
		}
	}

	t.Logf("terminal interactive test completed (pty=%v, exitCode=%d)", usedPTY, exitCode)

	if !sentInput {
		t.Fatalf("never saw READY prompt to send input; output=%q", output.String())
	}
	if exitCode != 0 {
		t.Fatalf("exitCode = %d, want 0; output=%q", exitCode, output.String())
	}
	if !strings.Contains(output.String(), "GOT:hello-zerog") {
		t.Fatalf("expected GOT:hello-zerog in output, got %q", output.String())
	}

	// Sending input after completion must return 409 Conflict.
	afterBody, _ := json.Marshal(TerminalInputRequest{
		RunID: runID,
		Input: "late",
	})
	afterRec := httptest.NewRecorder()
	afterReq := httptest.NewRequest(http.MethodPost, "/api/terminal/input", bytes.NewReader(afterBody))
	handleTerminalInput(afterRec, afterReq)
	if afterRec.Code != http.StatusConflict {
		t.Fatalf("after-done input status = %d, want 409", afterRec.Code)
	}
}
