package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type ModelInfo struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type ChatAttachment struct {
	Path     string `json:"path"`
	Name     string `json:"name"`
	MimeType string `json:"mimeType"`
}

type ChatRequest struct {
	Prompt         string           `json:"prompt"`
	ConversationID string           `json:"conversationId"`
	Workspace      string           `json:"workspace"`
	Model          string           `json:"model"`
	Mode           string           `json:"mode"`
	Effort         string           `json:"effort"`
	Attachments    []ChatAttachment `json:"attachments"`
}

type ToolEvent struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

type PermissionOption struct {
	OptionID string `json:"optionId"`
	Kind     string `json:"kind"`
	Name     string `json:"name"`
}

type PendingPermission struct {
	RequestID string             `json:"requestId"`
	Title     string             `json:"title"`
	Command   string             `json:"command,omitempty"`
	Detail    string             `json:"detail,omitempty"`
	Kind      string             `json:"kind,omitempty"`
	Options   []PermissionOption `json:"options"`
	CreatedAt string             `json:"createdAt"`
}

type ChatJob struct {
	ID                string             `json:"jobId"`
	ConversationID    string             `json:"conversationId"`
	DesktopSourceID   string             `json:"desktopSourceId,omitempty"`
	Status            string             `json:"status"` // "running", "done", "error", "stopped"
	Text              string             `json:"text"`
	Thinking          string             `json:"thinking"`
	Tools             []ToolEvent        `json:"tools"`
	ActiveTool        string             `json:"activeTool"`
	PendingPermission *PendingPermission `json:"pendingPermission,omitempty"`
	Error             string             `json:"error,omitempty"`
	Model             string             `json:"model,omitempty"`
	Effort            string             `json:"effort,omitempty"`
	StartedAt         string             `json:"startedAt"`
	UpdatedAt         string             `json:"updatedAt"`
	DoneAt            string             `json:"doneAt,omitempty"`
}

type chatJobEntry struct {
	job           ChatJob
	cmd           *exec.Cmd
	cancel        context.CancelFunc
	acpClient     *acpClient
	acpSessionID  string
	pendingPermCh chan string
	pendingPermID string
	doneTime      time.Time
	stoppedBy     bool
	keys          []string
}

const (
	chatJobTTL     = 30 * time.Minute
	chatJobTimeout = 15 * time.Minute
	activeJobGrace = 30 * time.Second
)

var (
	modelsMu      sync.Mutex
	modelsCache   []ModelInfo
	modelsExpires time.Time

	jobsMu         sync.Mutex
	chatJobs       = make(map[string]*chatJobEntry)
	chatJobsByConv = make(map[string]*chatJobEntry)
	jobPrunerOnce  sync.Once

	chatLinksMu sync.Mutex

	ansiEscapeRe = regexp.MustCompile(`\x1b\[[0-9;?]*[a-zA-Z]`)
	modelIDRe    = regexp.MustCompile(`^[a-zA-Z0-9._:-]+$`)
	modelLineRe  = regexp.MustCompile(`^([a-zA-Z0-9._:-]+)\s{2,}(.+)$`)

	allowedModes = map[string]bool{
		"accept-edits": true,
		"auto":         true,
		"plan":         true,
	}

	allowedEfforts = map[string]bool{
		"low":    true,
		"medium": true,
		"high":   true,
		"xhigh":  true,
		"max":    true,
	}
)

func isAgyAvailable() bool {
	info, err := os.Stat(agyBin)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0111 != 0
}

func stripANSI(s string) string {
	s = ansiEscapeRe.ReplaceAllString(s, "")
	lines := strings.Split(s, "\n")
	for i, line := range lines {
		if idx := strings.LastIndex(line, "\r"); idx >= 0 {
			lines[i] = line[idx+1:]
		}
	}
	return strings.Join(lines, "\n")
}

func getModels() ([]ModelInfo, error) {
	modelsMu.Lock()
	if modelsCache != nil && time.Now().Before(modelsExpires) {
		out := make([]ModelInfo, len(modelsCache))
		copy(out, modelsCache)
		modelsMu.Unlock()
		return out, nil
	}
	modelsMu.Unlock()

	var outBytes []byte
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		cmd := exec.CommandContext(ctx, agyBin, "models")
		cmd.Env = append(os.Environ(), "NO_COLOR=1")
		outBytes, err = cmd.Output()
		cancel()
		if err == nil && len(bytes.TrimSpace(outBytes)) > 0 {
			break
		}
		if attempt == 0 {
			time.Sleep(400 * time.Millisecond)
		}
	}
	if err != nil {
		modelsMu.Lock()
		if len(modelsCache) > 0 {
			out := make([]ModelInfo, len(modelsCache))
			copy(out, modelsCache)
			modelsMu.Unlock()
			return out, nil
		}
		modelsMu.Unlock()
		return nil, fmt.Errorf("failed to list models: %w", err)
	}

	cleaned := stripANSI(string(outBytes))
	models := make([]ModelInfo, 0, 32)
	for _, rawLine := range strings.Split(cleaned, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" || strings.Contains(line, "Fetching available models") {
			continue
		}
		if m := modelLineRe.FindStringSubmatch(line); len(m) == 3 {
			models = append(models, ModelInfo{
				ID:    strings.TrimSpace(m[1]),
				Label: strings.TrimSpace(m[2]),
			})
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && modelIDRe.MatchString(fields[0]) {
			models = append(models, ModelInfo{
				ID:    fields[0],
				Label: strings.Join(fields[1:], " "),
			})
		}
	}

	modelsMu.Lock()
	modelsCache = models
	modelsExpires = time.Now().Add(10 * time.Minute)
	modelsMu.Unlock()

	return models, nil
}

func parseEffortFromModelID(modelID string) string {
	lower := strings.ToLower(strings.TrimSpace(modelID))
	switch {
	case strings.HasSuffix(lower, "-xhigh"):
		return "xhigh"
	case strings.HasSuffix(lower, "-high"):
		return "high"
	case strings.HasSuffix(lower, "-medium"):
		return "medium"
	case strings.HasSuffix(lower, "-low"):
		return "low"
	case strings.HasSuffix(lower, "-max"):
		return "max"
	default:
		return ""
	}
}

func readSettingsDefaultModelAndEffort() (string, string) {
	paths := []string{
		filepath.Join(antigravityCLI, "settings.json"),
		filepath.Join(filepath.Dir(antigravityDir), "settings.json"),
	}
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var raw map[string]any
		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}
		var m, e string
		for _, k := range []string{"model", "defaultModel", "default_model", "selectedModel"} {
			if v, ok := raw[k].(string); ok && strings.TrimSpace(v) != "" {
				m = strings.TrimSpace(v)
				break
			}
		}
		for _, k := range []string{"effort", "defaultEffort", "default_effort", "reasoningEffort"} {
			if v, ok := raw[k].(string); ok && strings.TrimSpace(v) != "" {
				cand := strings.ToLower(strings.TrimSpace(v))
				if allowedEfforts[cand] {
					e = cand
					break
				}
			}
		}
		if m != "" || e != "" {
			return m, e
		}
	}
	return "", ""
}

func inferRecentCLIModel(modelExists map[string]bool) string {
	brainRoot := filepath.Join(antigravityCLI, "brain")
	entries, err := os.ReadDir(brainRoot)
	if err != nil {
		return ""
	}
	type dirMod struct {
		name  string
		mtime int64
	}
	dirs := make([]dirMod, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		dirs = append(dirs, dirMod{name: entry.Name(), mtime: info.ModTime().UnixNano()})
	}
	sort.Slice(dirs, func(i, j int) bool {
		return dirs[i].mtime > dirs[j].mtime
	})

	maxCheck := 5
	if len(dirs) < maxCheck {
		maxCheck = len(dirs)
	}
	for i := 0; i < maxCheck; i++ {
		tPath := filepath.Join(brainRoot, dirs[i].name, ".system_generated", "logs", "transcript.jsonl")
		f, err := os.Open(tPath)
		if err != nil {
			continue
		}
		reader := bufio.NewReaderSize(f, 64*1024)
		for lineNum := 0; lineNum < 40; lineNum++ {
			line, readErr := reader.ReadBytes('\n')
			trimmed := bytes.TrimSpace(line)
			if len(trimmed) > 0 && bytes.Contains(trimmed, []byte(`"model"`)) {
				var step struct {
					Model string `json:"model"`
				}
				if json.Unmarshal(trimmed, &step) == nil {
					m := strings.TrimSpace(step.Model)
					if m != "" && (len(modelExists) == 0 || modelExists[m]) {
						_ = f.Close()
						return m
					}
				}
			}
			if readErr != nil {
				break
			}
		}
		_ = f.Close()
	}
	return ""
}

func detectDefaultModelAndEffort(models []ModelInfo) (string, string) {
	modelExists := make(map[string]bool, len(models))
	for _, m := range models {
		modelExists[m.ID] = true
	}

	settingsModel, settingsEffort := readSettingsDefaultModelAndEffort()
	defaultModel := ""

	// 1. Explicit settings.json model if present in available models
	if settingsModel != "" && (len(modelExists) == 0 || modelExists[settingsModel]) {
		defaultModel = settingsModel
	}

	// 2. Preferred Gemini 4 Neon defaults (user's active model)
	if defaultModel == "" {
		for _, preferred := range []string{"gemini-4-neon-high", "gemini-4-neon-medium"} {
			if modelExists[preferred] {
				defaultModel = preferred
				break
			}
		}
	}

	// 3. First available gemini-4-neon-* model
	if defaultModel == "" {
		for _, m := range models {
			if strings.HasPrefix(strings.ToLower(m.ID), "gemini-4-neon-") {
				defaultModel = m.ID
				break
			}
		}
	}

	// 4. Most recent CLI transcript model
	if defaultModel == "" {
		if recent := inferRecentCLIModel(modelExists); recent != "" {
			defaultModel = recent
		}
	}

	// 5. Fallback to first listed model
	if defaultModel == "" && len(models) > 0 {
		defaultModel = models[0].ID
	}

	defaultEffort := parseEffortFromModelID(defaultModel)
	if defaultEffort == "" && settingsEffort != "" {
		defaultEffort = settingsEffort
	}
	if defaultEffort == "" {
		defaultEffort = "high"
	}

	return defaultModel, defaultEffort
}

func randomID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

func killCmdCleanly(cmd *exec.Cmd) bool {
	if cmd == nil || cmd.Process == nil {
		return false
	}
	if cmd.ProcessState != nil && cmd.ProcessState.Exited() {
		return false
	}
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return false
	}
	proc := cmd.Process
	go func() {
		time.Sleep(2 * time.Second)
		_ = proc.Kill()
	}()
	return true
}

func ensureJobPrunerStarted() {
	jobPrunerOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(5 * time.Minute)
			defer ticker.Stop()
			for now := range ticker.C {
				jobsMu.Lock()
				pruneOldJobsLocked(now)
				jobsMu.Unlock()
			}
		}()
	})
}

func pruneOldJobsLocked(now time.Time) {
	for id, entry := range chatJobs {
		if entry.job.Status == "running" || entry.doneTime.IsZero() {
			continue
		}
		if now.Sub(entry.doneTime) > chatJobTTL {
			delete(chatJobs, id)
			for _, k := range entry.keys {
				if chatJobsByConv[k] == entry {
					delete(chatJobsByConv, k)
				}
			}
		}
	}
}

func registerJobKeyLocked(entry *chatJobEntry, key string) {
	if key == "" {
		return
	}
	chatJobsByConv[key] = entry
	for _, k := range entry.keys {
		if k == key {
			return
		}
	}
	entry.keys = append(entry.keys, key)
}

func snapshotJobLocked(entry *chatJobEntry) ChatJob {
	cp := entry.job
	if len(entry.job.Tools) > 0 {
		cp.Tools = make([]ToolEvent, len(entry.job.Tools))
		copy(cp.Tools, entry.job.Tools)
	} else {
		cp.Tools = []ToolEvent{}
	}
	if entry.job.PendingPermission != nil {
		permCopy := *entry.job.PendingPermission
		if len(entry.job.PendingPermission.Options) > 0 {
			permCopy.Options = make([]PermissionOption, len(entry.job.PendingPermission.Options))
			copy(permCopy.Options, entry.job.PendingPermission.Options)
		}
		cp.PendingPermission = &permCopy
	}
	return cp
}

func isTerminalToolStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "done", "completed", "finished", "success", "succeeded", "error", "failed", "cancelled", "canceled", "stopped":
		return true
	default:
		return false
	}
}

func recordToolEventLocked(entry *chatJobEntry, name, status string) {
	name = strings.TrimSpace(name)
	if name == "" {
		return
	}
	status = strings.ToLower(strings.TrimSpace(status))
	if status == "" {
		status = "running"
	}
	n := len(entry.job.Tools)
	if n > 0 && entry.job.Tools[n-1].Name == name {
		entry.job.Tools[n-1].Status = status
	} else {
		entry.job.Tools = append(entry.job.Tools, ToolEvent{Name: name, Status: status})
	}
	if isTerminalToolStatus(status) {
		if entry.job.ActiveTool == name {
			entry.job.ActiveTool = ""
		}
	} else {
		entry.job.ActiveTool = name
	}
	entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
}

func stopChat(id string) bool {
	id = strings.TrimSpace(id)
	if id == "" {
		return false
	}

	var cmd *exec.Cmd
	var cancel context.CancelFunc
	var client *acpClient
	var acpSID string

	jobsMu.Lock()
	entry := chatJobs[id]
	if entry == nil {
		entry = chatJobsByConv[id]
	}
	if entry == nil {
		for _, candidate := range chatJobs {
			if candidate.job.Status == "running" && (candidate.job.ConversationID == id || candidate.job.DesktopSourceID == id) {
				entry = candidate
				break
			}
		}
	}
	if entry != nil && entry.job.Status == "running" {
		now := time.Now().UTC()
		entry.stoppedBy = true
		entry.job.Status = "stopped"
		entry.job.ActiveTool = ""
		entry.job.PendingPermission = nil
		if entry.pendingPermCh != nil {
			select {
			case entry.pendingPermCh <- "":
			default:
			}
			entry.pendingPermCh = nil
			entry.pendingPermID = ""
		}
		entry.job.UpdatedAt = now.Format(time.RFC3339)
		entry.job.DoneAt = now.Format(time.RFC3339)
		entry.doneTime = now
		cmd = entry.cmd
		cancel = entry.cancel
		client = entry.acpClient
		acpSID = entry.acpSessionID
	}
	jobsMu.Unlock()

	if cmd == nil && cancel == nil {
		return false
	}
	if client != nil {
		if acpSID != "" {
			_ = client.notify("session/cancel", map[string]any{"sessionId": acpSID})
		}
		client.closeStdin()
	}
	killed := killCmdCleanly(cmd)
	if cancel != nil {
		cancel()
	}
	return killed || cancel != nil
}

func stopAllChats() {
	type target struct {
		cmd    *exec.Cmd
		cancel context.CancelFunc
		client *acpClient
		sid    string
	}
	var list []target

	jobsMu.Lock()
	now := time.Now().UTC()
	for _, entry := range chatJobs {
		if entry.job.Status == "running" {
			entry.stoppedBy = true
			entry.job.Status = "stopped"
			entry.job.ActiveTool = ""
			entry.job.UpdatedAt = now.Format(time.RFC3339)
			entry.job.DoneAt = now.Format(time.RFC3339)
			entry.doneTime = now
			list = append(list, target{
				cmd:    entry.cmd,
				cancel: entry.cancel,
				client: entry.acpClient,
				sid:    entry.acpSessionID,
			})
		}
	}
	jobsMu.Unlock()

	for _, t := range list {
		if t.client != nil {
			if t.sid != "" {
				_ = t.client.notify("session/cancel", map[string]any{"sessionId": t.sid})
			}
			t.client.closeStdin()
		}
		killCmdCleanly(t.cmd)
		if t.cancel != nil {
			t.cancel()
		}
	}
}

func resolveWorkspaceCwd(ws string) string {
	ws = strings.TrimSpace(ws)
	if ws != "" {
		if abs, err := filepath.Abs(ws); err == nil {
			if info, err := os.Stat(abs); err == nil && info.IsDir() {
				return abs
			}
		}
	}
	return getProjectRoot()
}

func validateAttachmentPaths(attachments []ChatAttachment) ([]string, error) {
	if len(attachments) == 0 {
		return nil, nil
	}
	valid := make([]string, 0, len(attachments))
	for _, att := range attachments {
		raw := strings.TrimSpace(att.Path)
		if raw == "" {
			continue
		}
		realPath, err := filepath.EvalSymlinks(raw)
		if err != nil {
			return nil, fmt.Errorf("attachment not found: %s", filepath.Base(raw))
		}
		if !isPathWithinAllowedRoots(realPath) {
			return nil, fmt.Errorf("attachment path outside allowed directories")
		}
		info, err := os.Stat(realPath)
		if err != nil || !info.Mode().IsRegular() {
			return nil, fmt.Errorf("attachment must be a regular file")
		}
		valid = append(valid, realPath)
	}
	return valid, nil
}

const (
	inlineSafeAttachmentMaxBytes = 2 << 20 // 2 MB
)

func isVideoOrHeavyMediaExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".mp4", ".mov", ".m4v", ".webm", ".mkv", ".avi",
		".mp3", ".wav", ".m4a", ".ogg", ".flac", ".aac",
		".zip", ".tar", ".gz", ".tgz", ".7z", ".rar", ".dmg", ".pkg", ".ipa", ".apk":
		return true
	default:
		return false
	}
}

func formatAttachmentMB(size int64) string {
	mb := float64(size) / (1024.0 * 1024.0)
	if mb < 0.1 {
		return fmt.Sprintf("%.0f KB", float64(size)/1024.0)
	}
	return fmt.Sprintf("%.1f MB", mb)
}

func buildAttachmentPromptPrefix(validAttachments []string) string {
	if len(validAttachments) == 0 {
		return ""
	}
	var safeInspect []string
	var heavyFiles []string

	for _, p := range validAttachments {
		var size int64
		if info, err := os.Stat(p); err == nil {
			size = info.Size()
		}
		if isVideoOrHeavyMediaExt(p) || size > inlineSafeAttachmentMaxBytes {
			heavyFiles = append(heavyFiles, fmt.Sprintf("%s (%s)", p, formatAttachmentMB(size)))
		} else {
			safeInspect = append(safeInspect, p)
		}
	}

	var parts []string
	if len(safeInspect) > 0 {
		parts = append(parts, fmt.Sprintf("[Kullanıcı ekli dosya(lar) yükledi — incele: %s]", strings.Join(safeInspect, ", ")))
	}
	if len(heavyFiles) > 0 {
		parts = append(parts, fmt.Sprintf(
			"[Kullanıcı büyük/medya dosya(lar) yükledi: %s — DİKKAT: 24 MB inline medya limitini aşmamak için bu dosyaları doğrudan read_file ile açma; inceleme gerekiyorsa ffprobe/ffmpeg veya terminal araçlarıyla işle ve çıktıyı yalnızca dosya yolu/link olarak paylaş]",
			strings.Join(heavyFiles, ", "),
		))
	}
	return strings.Join(parts, "\n")
}

func formatPushPreview(text string, isErr bool) string {
	cleaned := strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
	if isErr {
		if cleaned == "" {
			return "Bir hata oluştu."
		}
		cleaned = "Hata: " + cleaned
	} else if cleaned == "" {
		return "Yanıt hazır."
	}
	runes := []rune(cleaned)
	if len(runes) > 140 {
		return string(runes[:137]) + "..."
	}
	return cleaned
}

func cliConversationDBExists(id string) bool {
	if !isValidConversationID(id) {
		return false
	}
	dbPath := filepath.Join(antigravityCLI, "conversations", id+".db")
	info, err := os.Stat(dbPath)
	return err == nil && !info.IsDir()
}

func loadChatLinksLocked() map[string]string {
	data, err := os.ReadFile(chatLinksFile)
	if err != nil {
		return make(map[string]string)
	}
	var links map[string]string
	if err := json.Unmarshal(data, &links); err != nil || links == nil {
		return make(map[string]string)
	}
	return links
}

func saveChatLinksLocked(links map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(chatLinksFile), 0755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(links, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(chatLinksFile, encoded, 0600)
}

func getLinkedCLIConversation(desktopID string) string {
	chatLinksMu.Lock()
	defer chatLinksMu.Unlock()
	links := loadChatLinksLocked()
	return strings.TrimSpace(links[desktopID])
}

func saveLinkedCLIConversation(desktopID, cliID string) {
	if desktopID == "" || cliID == "" || desktopID == cliID {
		return
	}
	chatLinksMu.Lock()
	defer chatLinksMu.Unlock()
	links := loadChatLinksLocked()
	links[desktopID] = cliID
	_ = saveChatLinksLocked(links)
}

func truncateRunes(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	if maxRunes <= 3 {
		return string(runes[:maxRunes])
	}
	return string(runes[:maxRunes-3]) + "..."
}

func buildDesktopContextPrefix(desktopID string) string {
	detail, ok := getConversationDetail(desktopID, 12, nil)
	if !ok || detail == nil {
		return ""
	}
	title := strings.TrimSpace(detail.Title)
	if title == "" {
		title = desktopID
	}

	const maxContextBytes = 12 * 1024
	const maxMsgRunes = 1200

	header := fmt.Sprintf("[Önceki masaüstü sohbetinden devam ediyorsun (%q). Son mesajların özeti:\n", title)
	footer := "\n---\nŞimdi kullanıcının yeni mesajı:]\n\n"

	var lines []string
	totalBytes := len(header) + len(footer)

	for i := len(detail.Messages) - 1; i >= 0; i-- {
		m := detail.Messages[i]
		content := strings.TrimSpace(m.Content)
		if content == "" && len(m.ToolCalls) > 0 {
			var names []string
			for _, tc := range m.ToolCalls {
				if tc.Name != "" {
					names = append(names, tc.Name)
				}
			}
			if len(names) > 0 {
				content = "[Araçlar: " + strings.Join(names, ", ") + "]"
			}
		}
		if content == "" {
			continue
		}
		content = truncateRunes(content, maxMsgRunes)
		roleLabel := "Asistan"
		if m.Role == "user" {
			roleLabel = "Kullanıcı"
		}
		entry := fmt.Sprintf("- %s: %s", roleLabel, content)
		if totalBytes+len(entry)+1 > maxContextBytes {
			break
		}
		lines = append(lines, entry)
		totalBytes += len(entry) + 1
	}

	if len(lines) == 0 {
		return ""
	}
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}

	return header + strings.Join(lines, "\n") + footer
}

func handleChatStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1024*1024)
	var reqBody ChatRequest
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}

	validAttachments, attErr := validateAttachmentPaths(reqBody.Attachments)
	if attErr != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": attErr.Error()})
		return
	}

	prompt := strings.TrimSpace(reqBody.Prompt)
	if prompt == "" && len(validAttachments) == 0 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "prompt is required"})
		return
	}
	if len(validAttachments) > 0 {
		prefix := buildAttachmentPromptPrefix(validAttachments)
		if prompt != "" {
			prompt = prefix + "\n\n" + prompt
		} else {
			prompt = prefix
		}
	}

	convID := strings.TrimSpace(reqBody.ConversationID)
	if convID != "" && !isValidConversationID(convID) {
		convID = ""
	}
	appDataDir, resumeID := resolveACPTarget(convID)
	cwd := resolveChatCwd(reqBody.Workspace, convID)

	model := strings.TrimSpace(reqBody.Model)
	if model == "" || !modelIDRe.MatchString(model) {
		model = ""
	}
	mode := strings.TrimSpace(reqBody.Mode)
	if !allowedModes[mode] {
		mode = ""
	}
	effort := strings.ToLower(strings.TrimSpace(reqBody.Effort))
	if !allowedEfforts[effort] {
		effort = ""
	}

	// Security: NEVER pass --dangerously-skip-permissions
	args := []string{"acp", "--app-data-dir", appDataDir}

	// Detached background context — NEVER tied to r.Context()!
	jobCtx, cancel := context.WithTimeout(context.Background(), chatJobTimeout)
	cmd := exec.Command(agyBin, args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(), "NO_COLOR=1")

	stdinPipe, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to open stdin pipe"})
		return
	}
	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdinPipe.Close()
		cancel()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to open stdout pipe"})
		return
	}
	var stderrBuf bytes.Buffer
	cmd.Stderr = &stderrBuf

	if err := cmd.Start(); err != nil {
		_ = stdinPipe.Close()
		cancel()
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": fmt.Sprintf("Failed to start agy acp: %v", err)})
		return
	}

	ensureJobPrunerStarted()

	now := time.Now().UTC()
	nowStr := now.Format(time.RFC3339)
	jobID := randomID()
	client := newACPClient(stdinPipe, stdoutPipe)

	entry := &chatJobEntry{
		job: ChatJob{
			ID:             jobID,
			ConversationID: resumeID,
			Status:         "running",
			Text:           "",
			Thinking:       "",
			Tools:          []ToolEvent{},
			ActiveTool:     "",
			Model:          model,
			Effort:         effort,
			StartedAt:      nowStr,
			UpdatedAt:      nowStr,
		},
		cmd:          cmd,
		cancel:       cancel,
		acpClient:    client,
		acpSessionID: resumeID,
	}

	jobsMu.Lock()
	pruneOldJobsLocked(now)
	chatJobs[jobID] = entry
	if convID != "" {
		registerJobKeyLocked(entry, convID)
	}
	if resumeID != "" {
		registerJobKeyLocked(entry, resumeID)
	}
	jobsMu.Unlock()

	go runACPChatJob(entry, jobCtx, cancel, cmd, client, &stderrBuf, cwd, resumeID, prompt, model, mode, effort)

	writeJSON(w, http.StatusOK, map[string]string{
		"jobId":          jobID,
		"conversationId": resumeID,
		"status":         "running",
	})
}

func runChatJob(entry *chatJobEntry, jobCtx context.Context, cancel context.CancelFunc, cmd *exec.Cmd, stdoutPipe io.ReadCloser, stderrBuf *bytes.Buffer) {
	defer cancel()
	defer stdoutPipe.Close()

	doneCh := make(chan struct{})
	defer close(doneCh)

	// Terminate child cleanly only on 15-minute job timeout or explicit stop/shutdown cancel
	go func() {
		select {
		case <-jobCtx.Done():
			killCmdCleanly(cmd)
		case <-doneCh:
		}
	}()

	desktopSourceID := entry.job.DesktopSourceID

	recordCLIID := func(cid string) {
		cid = strings.TrimSpace(cid)
		if cid == "" {
			return
		}
		jobsMu.Lock()
		if desktopSourceID != "" {
			if entry.job.ConversationID == "" {
				entry.job.ConversationID = desktopSourceID
			}
			registerJobKeyLocked(entry, desktopSourceID)
			registerJobKeyLocked(entry, cid)
		} else {
			entry.job.ConversationID = cid
			registerJobKeyLocked(entry, cid)
		}
		entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		jobsMu.Unlock()

		if desktopSourceID != "" {
			saveLinkedCLIConversation(desktopSourceID, cid)
		}
	}

	var fullText strings.Builder
	var fullThinking strings.Builder
	emittedTerminal := false
	pushNotified := false
	notifyPush := func(text string, isErr bool) {
		if pushNotified {
			return
		}
		pushNotified = true
		preview := formatPushPreview(text, isErr)
		jobsMu.Lock()
		cid := entry.job.DesktopSourceID
		if cid == "" {
			cid = entry.job.ConversationID
		}
		jobsMu.Unlock()
		go sendPushToAll("ZeroG", preview, cid)
	}

	type streamEvent struct {
		Event          string `json:"event"`
		ConversationID string `json:"conversation_id"`
		Message        string `json:"message"`
		Error          string `json:"error"`
		Init           *struct {
			ConversationID string `json:"conversation_id"`
		} `json:"init"`
		StepUpdate *struct {
			ConversationID string `json:"conversation_id"`
			StepType       string `json:"step_type"`
			State          string `json:"state"`
			TextDelta      string `json:"text_delta"`
			Delta          string `json:"delta"`
			ThinkingDelta  string `json:"thinking_delta"`
			Thinking       string `json:"thinking"`
			ToolName       string `json:"tool_name"`
			ToolCall       *struct {
				Name string `json:"name"`
			} `json:"tool_call"`
			Tool *struct {
				Name string `json:"name"`
			} `json:"tool"`
			ToolCalls []struct {
				Name string `json:"name"`
			} `json:"tool_calls"`
		} `json:"step_update"`
		Result *struct {
			ConversationID string `json:"conversation_id"`
			Status         string `json:"status"`
			Response       string `json:"response"`
			Error          string `json:"error"`
			Message        string `json:"message"`
		} `json:"result"`
	}

	reader := bufio.NewReaderSize(stdoutPipe, 256*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var ev streamEvent
			if jsonErr := json.Unmarshal(trimmed, &ev); jsonErr == nil {
				switch ev.Event {
				case "init":
					cid := ev.ConversationID
					if cid == "" && ev.Init != nil {
						cid = ev.Init.ConversationID
					}
					if cid != "" {
						recordCLIID(cid)
					}

				case "step_update":
					if su := ev.StepUpdate; su != nil {
						if su.ConversationID != "" {
							recordCLIID(su.ConversationID)
						}

						textDelta := su.TextDelta
						if textDelta == "" {
							textDelta = su.Delta
						}
						thinkingDelta := su.ThinkingDelta
						if thinkingDelta == "" {
							thinkingDelta = su.Thinking
						}

						toolName := su.ToolName
						if toolName == "" && su.ToolCall != nil {
							toolName = su.ToolCall.Name
						}
						if toolName == "" && su.Tool != nil {
							toolName = su.Tool.Name
						}
						if toolName == "" && su.StepType != "" && su.StepType != "user_input" && su.StepType != "agent_response" {
							toolName = su.StepType
						}

						status := strings.ToLower(strings.TrimSpace(su.State))
						if status == "" {
							status = "running"
						}

						if textDelta != "" || thinkingDelta != "" || toolName != "" || len(su.ToolCalls) > 0 {
							if textDelta != "" {
								fullText.WriteString(textDelta)
							}
							if thinkingDelta != "" {
								fullThinking.WriteString(thinkingDelta)
							}
							jobsMu.Lock()
							if textDelta != "" {
								entry.job.Text = fullText.String()
								if toolName == "" && len(su.ToolCalls) == 0 {
									entry.job.ActiveTool = ""
								}
							}
							if thinkingDelta != "" {
								entry.job.Thinking = fullThinking.String()
							}
							if toolName != "" {
								recordToolEventLocked(entry, toolName, status)
							} else if len(su.ToolCalls) > 0 {
								for _, tc := range su.ToolCalls {
									if tc.Name != "" {
										recordToolEventLocked(entry, tc.Name, status)
									}
								}
							}
							entry.job.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
							jobsMu.Unlock()
						}
					}

				case "result":
					if res := ev.Result; res != nil {
						cid := res.ConversationID
						if cid == "" {
							cid = ev.ConversationID
						}
						if cid != "" {
							recordCLIID(cid)
						}

						now := time.Now().UTC()
						nowStr := now.Format(time.RFC3339)

						if strings.EqualFold(res.Status, "ERROR") || res.Error != "" {
							msg := res.Error
							if msg == "" {
								msg = res.Message
							}
							if msg == "" {
								msg = "Agent returned an error"
							}
							jobsMu.Lock()
							if !entry.stoppedBy {
								entry.job.Status = "error"
								entry.job.Error = msg
								entry.job.ActiveTool = ""
								entry.job.UpdatedAt = nowStr
								entry.job.DoneAt = nowStr
								entry.doneTime = now
							}
							stopped := entry.stoppedBy
							jobModel := entry.job.Model
							jobsMu.Unlock()
							if !stopped {
								recordRateLimitIfMatched(jobModel, msg)
								notifyPush(msg, true)
							}
						} else {
							finalText := res.Response
							if finalText == "" {
								finalText = fullText.String()
							}
							jobsMu.Lock()
							if !entry.stoppedBy {
								entry.job.Text = finalText
								entry.job.Status = "done"
								entry.job.ActiveTool = ""
								entry.job.UpdatedAt = nowStr
								entry.job.DoneAt = nowStr
								entry.doneTime = now
							}
							stopped := entry.stoppedBy
							jobsMu.Unlock()
							if !stopped {
								notifyPush(finalText, false)
							}
						}
						emittedTerminal = true
					}

				case "error":
					msg := ev.Message
					if msg == "" {
						msg = ev.Error
					}
					if msg == "" {
						msg = "Unknown stream error"
					}
					now := time.Now().UTC()
					nowStr := now.Format(time.RFC3339)
					jobsMu.Lock()
					if !entry.stoppedBy {
						entry.job.Status = "error"
						entry.job.Error = msg
						entry.job.ActiveTool = ""
						entry.job.UpdatedAt = nowStr
						entry.job.DoneAt = nowStr
						entry.doneTime = now
					}
					stopped := entry.stoppedBy
					jobsMu.Unlock()
					if !stopped {
						notifyPush(msg, true)
					}
					emittedTerminal = true
				}
			}
		}
		if readErr != nil {
			break
		}
	}

	waitErr := cmd.Wait()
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

	if !emittedTerminal {
		if jobCtx.Err() == context.DeadlineExceeded {
			errMsg := "İşlem 15 dakikalık zaman aşımına ulaştı."
			entry.job.Status = "error"
			entry.job.Error = errMsg
			entry.job.ActiveTool = ""
			entry.job.UpdatedAt = nowStr
			entry.job.DoneAt = nowStr
			entry.doneTime = now
			jobsMu.Unlock()
			notifyPush(errMsg, true)
			return
		}
		if waitErr == nil {
			finalText := fullText.String()
			entry.job.Text = finalText
			entry.job.Status = "done"
			entry.job.ActiveTool = ""
			entry.job.UpdatedAt = nowStr
			entry.job.DoneAt = nowStr
			entry.doneTime = now
			jobsMu.Unlock()
			notifyPush(finalText, false)
			return
		}
		errMsg := strings.TrimSpace(stripANSI(stderrBuf.String()))
		if errMsg == "" {
			errMsg = fmt.Sprintf("agy exited: %v", waitErr)
		}
		jobModel := entry.job.Model
		entry.job.Status = "error"
		entry.job.Error = errMsg
		entry.job.ActiveTool = ""
		entry.job.UpdatedAt = nowStr
		entry.job.DoneAt = nowStr
		entry.doneTime = now
		jobsMu.Unlock()
		recordRateLimitIfMatched(jobModel, errMsg)
		notifyPush(errMsg, true)
		return
	}
	jobModel := entry.job.Model
	jobsMu.Unlock()
	if stderrStr := strings.TrimSpace(stripANSI(stderrBuf.String())); stderrStr != "" {
		recordRateLimitIfMatched(jobModel, stderrStr)
	}
}

func handleChatJob(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/chat/job/")
	if strings.HasSuffix(rest, "/permission") {
		rawID := strings.TrimSuffix(rest, "/permission")
		jobID, err := url.PathUnescape(rawID)
		if err != nil || jobID == "" || strings.Contains(jobID, "/") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid job ID"})
			return
		}
		handleChatJobPermission(w, r, jobID)
		return
	}

	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	jobID, err := url.PathUnescape(rest)
	if err != nil || jobID == "" || strings.Contains(jobID, "/") {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid job ID"})
		return
	}

	jobsMu.Lock()
	pruneOldJobsLocked(time.Now().UTC())
	entry, ok := chatJobs[jobID]
	var snap ChatJob
	if ok {
		snap = snapshotJobLocked(entry)
	}
	jobsMu.Unlock()

	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Job not found"})
		return
	}
	writeJSON(w, http.StatusOK, snap)
}

func handleChatActive(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	convID := strings.TrimSpace(r.URL.Query().Get("conversationId"))
	if convID == "" {
		writeJSON(w, http.StatusOK, map[string]any{"job": nil})
		return
	}

	linkedCLI := ""
	if isValidConversationID(convID) {
		linkedCLI = getLinkedCLIConversation(convID)
	}

	now := time.Now().UTC()
	jobsMu.Lock()
	pruneOldJobsLocked(now)

	isEligible := func(e *chatJobEntry) bool {
		if e == nil {
			return false
		}
		if e.job.Status == "running" {
			return true
		}
		if !e.doneTime.IsZero() && now.Sub(e.doneTime) <= activeJobGrace {
			return true
		}
		return false
	}

	var matched *chatJobEntry
	if e := chatJobsByConv[convID]; isEligible(e) {
		matched = e
	}
	if matched == nil && linkedCLI != "" {
		if e := chatJobsByConv[linkedCLI]; isEligible(e) {
			matched = e
		}
	}
	if matched == nil {
		for _, e := range chatJobs {
			if e.job.ConversationID != convID && e.job.DesktopSourceID != convID && (linkedCLI == "" || e.job.ConversationID != linkedCLI) {
				continue
			}
			if !isEligible(e) {
				continue
			}
			if matched == nil || (e.job.Status == "running" && matched.job.Status != "running") || e.job.StartedAt > matched.job.StartedAt {
				matched = e
			}
		}
	}

	if matched == nil {
		jobsMu.Unlock()
		writeJSON(w, http.StatusOK, map[string]any{"job": nil})
		return
	}

	snap := snapshotJobLocked(matched)
	jobsMu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"job": snap})
}
