package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxUntrackedReadBytes = 64 * 1024
	maxDiffOutputBytes    = 150 * 1024
)

type GitFileStatus struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Code   string `json:"code"`
}

func validateGitWorkspace(raw string) (string, bool) {
	ws := strings.TrimSpace(raw)
	if ws == "" {
		return "", false
	}

	appsRoot, err := filepath.EvalSymlinks(projectsAppsDir)
	if err != nil {
		appsRoot, err = filepath.Abs(projectsAppsDir)
		if err != nil {
			return "", false
		}
	}
	appsRoot = filepath.Clean(appsRoot)

	realWs, err := filepath.EvalSymlinks(ws)
	if err != nil {
		return "", false
	}
	realWs = filepath.Clean(realWs)

	sep := string(os.PathSeparator)
	if realWs != appsRoot && !strings.HasPrefix(realWs, appsRoot+sep) {
		return "", false
	}

	info, err := os.Stat(realWs)
	if err != nil || !info.IsDir() {
		return "", false
	}
	return realWs, true
}

func runGit(ctx context.Context, dir string, args ...string) ([]byte, error) {
	fullArgs := append([]string{"-c", "core.quotepath=false"}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C.UTF-8", "GIT_TERMINAL_PROMPT=0")
	return cmd.Output()
}

func mapGitStatusCode(code string) string {
	if code == "??" {
		return "untracked"
	}
	if strings.ContainsRune(code, 'R') {
		return "renamed"
	}
	if strings.ContainsRune(code, 'D') {
		return "deleted"
	}
	if strings.ContainsRune(code, 'A') {
		return "added"
	}
	return "modified"
}

func handleGitStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	ws, ok := validateGitWorkspace(r.URL.Query().Get("workspace"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	out, err := runGit(ctx, ws, "rev-parse", "--is-inside-work-tree")
	if err != nil || strings.TrimSpace(string(out)) != "true" {
		writeJSON(w, http.StatusOK, map[string]any{
			"isGitRepo": false,
			"branch":    "",
			"files":     []GitFileStatus{},
		})
		return
	}

	branchOut, _ := runGit(ctx, ws, "branch", "--show-current")
	branch := strings.TrimSpace(string(branchOut))
	if branch == "" {
		if shaOut, err := runGit(ctx, ws, "rev-parse", "--short", "HEAD"); err == nil {
			branch = strings.TrimSpace(string(shaOut))
		}
	}

	statusOut, err := runGit(ctx, ws, "status", "--porcelain=v1", "-uall")
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read git status"})
		return
	}

	files := make([]GitFileStatus, 0)
	rawLines := strings.Split(string(statusOut), "\n")
	for _, line := range rawLines {
		line = strings.TrimRight(line, "\r")
		if len(line) < 4 || line[2] != ' ' {
			continue
		}
		code := line[0:2]
		pathPart := line[3:]
		if strings.ContainsRune(code, 'R') || strings.ContainsRune(code, 'C') {
			if idx := strings.Index(pathPart, " -> "); idx >= 0 {
				pathPart = pathPart[idx+4:]
			}
		}
		files = append(files, GitFileStatus{
			Path:   pathPart,
			Status: mapGitStatusCode(code),
			Code:   code,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"isGitRepo": true,
		"branch":    branch,
		"files":     files,
	})
}

func isValidGitRelFile(file string) bool {
	if file == "" || strings.HasPrefix(file, "-") {
		return false
	}
	if strings.Contains(file, "\x00") || strings.Contains(file, "..") {
		return false
	}
	if filepath.IsAbs(file) || strings.HasPrefix(file, "/") || strings.HasPrefix(file, "\\") {
		return false
	}
	return true
}

func truncateUTF8(s string, maxBytes int) (string, bool) {
	if len(s) <= maxBytes {
		return s, false
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func formatUntrackedFileDiff(ws, relFile string) (string, bool, error) {
	target := filepath.Clean(filepath.Join(ws, relFile))
	sep := string(os.PathSeparator)
	if !strings.HasPrefix(target, ws+sep) {
		return "", false, fmt.Errorf("invalid path")
	}
	if realTarget, err := filepath.EvalSymlinks(target); err == nil {
		realTarget = filepath.Clean(realTarget)
		if !strings.HasPrefix(realTarget, ws+sep) {
			return "", false, fmt.Errorf("symlink escapes workspace")
		}
		target = realTarget
	}

	f, err := os.Open(target)
	if err != nil {
		return "", false, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	if info.IsDir() {
		return "", false, fmt.Errorf("path is a directory")
	}

	data, err := io.ReadAll(io.LimitReader(f, maxUntrackedReadBytes+1))
	if err != nil {
		return "", false, err
	}

	truncated := false
	if len(data) > maxUntrackedReadBytes {
		data = data[:maxUntrackedReadBytes]
		truncated = true
	}

	// Binary check: NUL byte in first 8KB
	sample := data
	if len(sample) > 8000 {
		sample = sample[:8000]
	}
	if bytes.IndexByte(sample, 0) >= 0 {
		diff := fmt.Sprintf("--- /dev/null\n+++ b/%s\nBinary file (untracked, %d bytes)\n", relFile, info.Size())
		return diff, false, nil
	}

	text := string(data)
	if len(text) == 0 {
		return fmt.Sprintf("--- /dev/null\n+++ b/%s\n", relFile), truncated, nil
	}

	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}

	var b strings.Builder
	fmt.Fprintf(&b, "--- /dev/null\n+++ b/%s\n@@ -0,0 +1,%d @@\n", relFile, len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}

	out, capTrunc := truncateUTF8(b.String(), maxDiffOutputBytes)
	return out, truncated || capTrunc, nil
}

func handleGitDiff(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	ws, ok := validateGitWorkspace(r.URL.Query().Get("workspace"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	relFile := strings.TrimSpace(r.URL.Query().Get("file"))
	if !isValidGitRelFile(relFile) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid file path"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	// Check if file is untracked
	isUntracked := false
	if statusOut, err := runGit(ctx, ws, "status", "--porcelain=v1", "--", relFile); err == nil {
		for _, line := range strings.Split(string(statusOut), "\n") {
			if strings.HasPrefix(line, "?? ") {
				isUntracked = true
				break
			}
		}
	}

	if isUntracked {
		diff, truncated, err := formatUntrackedFileDiff(ws, relFile)
		if err != nil {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Failed to read untracked file"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"diff":      diff,
			"truncated": truncated,
		})
		return
	}

	diffBytes, err := runGit(ctx, ws, "diff", "HEAD", "--", relFile)
	if err != nil {
		// Fallback for repos without HEAD (initial commit)
		diffBytes, err = runGit(ctx, ws, "diff", "--", relFile)
		if err == nil && len(diffBytes) == 0 {
			if cachedBytes, cErr := runGit(ctx, ws, "diff", "--cached", "--", relFile); cErr == nil {
				diffBytes = cachedBytes
			}
		}
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to compute git diff"})
		return
	}

	diffStr, truncated := truncateUTF8(string(diffBytes), maxDiffOutputBytes)
	writeJSON(w, http.StatusOK, map[string]any{
		"diff":      diffStr,
		"truncated": truncated,
	})
}
