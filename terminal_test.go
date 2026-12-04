package main

import (
	"bufio"
	"bytes"
	"context"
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

func TestTerminalSurvivesClientDisconnectAndResumes(t *testing.T) {
	tmpRoot := t.TempDir()
	ws := filepath.Join(tmpRoot, "resume-app")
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
		Command:   `printf "WAIT_TOKEN\n"; IFS= read -r tok; printf "TOKEN_OK:%s\n" "$tok"`,
	})

	// 1. Client 1 starts command and disconnects as soon as prompt appears (simulates iOS app switch).
	reqCtx1, cancel1 := context.WithCancel(context.Background())
	defer cancel1()

	pr1, pw1 := io.Pipe()
	rw1 := &pipeResponseWriter{header: make(http.Header), pw: pw1}
	req1 := httptest.NewRequest(http.MethodPost, "/api/terminal/run", bytes.NewReader(runBody)).WithContext(reqCtx1)

	runDone1 := make(chan struct{})
	go func() {
		defer close(runDone1)
		defer pw1.Close()
		handleTerminalRun(rw1, req1)
	}()

	var runID string
	var offset int
	var seen1 strings.Builder
	scanner1 := bufio.NewScanner(pr1)
	var ev1 string
	for scanner1.Scan() {
		line := scanner1.Text()
		if strings.HasPrefix(line, "event:") {
			ev1 = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if ev1 == "init" {
				var p struct {
					RunID string `json:"runId"`
				}
				_ = json.Unmarshal([]byte(raw), &p)
				runID = p.RunID
			} else if ev1 == "output" {
				var p struct {
					Chunk  string `json:"chunk"`
					Offset int    `json:"offset"`
				}
				_ = json.Unmarshal([]byte(raw), &p)
				seen1.WriteString(p.Chunk)
				offset = p.Offset
				if runID != "" && strings.Contains(seen1.String(), "WAIT_TOKEN") {
					cancel1()
					break
				}
			}
		}
	}
	_ = pr1.Close()

	select {
	case <-runDone1:
	case <-time.After(3 * time.Second):
		t.Fatal("first SSE handler did not exit after client disconnect")
	}

	if runID == "" {
		t.Fatal("expected runID before disconnect")
	}

	// 2. Verify process is STILL active via /api/terminal/active.
	actRec := httptest.NewRecorder()
	actReq := httptest.NewRequest(http.MethodGet, "/api/terminal/active?runId="+runID, nil)
	handleTerminalActive(actRec, actReq)
	if actRec.Code != http.StatusOK {
		t.Fatalf("active status = %d, want 200", actRec.Code)
	}
	var activeResp struct {
		Active bool `json:"active"`
		Found  bool `json:"found"`
	}
	if err := json.Unmarshal(actRec.Body.Bytes(), &activeResp); err != nil {
		t.Fatalf("decode active resp: %v", err)
	}
	if !activeResp.Found || !activeResp.Active {
		t.Fatalf("expected active=true after disconnect, got %+v", activeResp)
	}

	// 3. Client 2 resumes SSE stream from saved offset and pastes token via /api/terminal/input.
	pr2, pw2 := io.Pipe()
	rw2 := &pipeResponseWriter{header: make(http.Header), pw: pw2}
	req2 := httptest.NewRequest(http.MethodGet, "/api/terminal/stream?runId="+runID+"&offset=0", nil)
	go func() {
		defer pw2.Close()
		handleTerminalStream(rw2, req2)
	}()

	inBody, _ := json.Marshal(TerminalInputRequest{
		RunID: runID,
		Input: "pasted-code-99",
	})
	inRec := httptest.NewRecorder()
	inReq := httptest.NewRequest(http.MethodPost, "/api/terminal/input", bytes.NewReader(inBody))
	handleTerminalInput(inRec, inReq)
	if inRec.Code != http.StatusOK {
		t.Fatalf("resumed input status = %d, want 200 (body=%s)", inRec.Code, inRec.Body.String())
	}

	var seen2 strings.Builder
	gotDone := false
	exitCode := -1
	scanner2 := bufio.NewScanner(pr2)
	var ev2 string
	for scanner2.Scan() {
		line := scanner2.Text()
		if strings.HasPrefix(line, "event:") {
			ev2 = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			raw := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if ev2 == "output" {
				var p struct {
					Chunk string `json:"chunk"`
				}
				_ = json.Unmarshal([]byte(raw), &p)
				seen2.WriteString(p.Chunk)
			} else if ev2 == "done" {
				var p struct {
					ExitCode int `json:"exitCode"`
				}
				_ = json.Unmarshal([]byte(raw), &p)
				exitCode = p.ExitCode
				gotDone = true
				break
			}
		}
	}

	if !gotDone || exitCode != 0 {
		t.Fatalf("expected clean done after resume (gotDone=%v, exitCode=%d, offset=%d, out=%q)", gotDone, exitCode, offset, seen2.String())
	}
	if !strings.Contains(seen2.String(), "TOKEN_OK:pasted-code-99") {
		t.Fatalf("expected TOKEN_OK:pasted-code-99 in resumed output, got %q", seen2.String())
	}
}
