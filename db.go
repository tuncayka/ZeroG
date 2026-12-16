package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

var (
	customTitlesMu sync.Mutex
)

func loadCustomTitlesLocked() map[string]string {
	out := make(map[string]string)
	b, err := os.ReadFile(customTitlesFile)
	if err != nil {
		return out
	}
	_ = json.Unmarshal(b, &out)
	return out
}

func saveCustomTitlesLocked(m map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(customTitlesFile), 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(customTitlesFile, b, 0o600)
}

func getCustomTitlesMap() map[string]string {
	customTitlesMu.Lock()
	defer customTitlesMu.Unlock()
	return loadCustomTitlesLocked()
}

func getCustomTitle(id string) string {
	customTitlesMu.Lock()
	defer customTitlesMu.Unlock()
	return strings.TrimSpace(loadCustomTitlesLocked()[id])
}

func setCustomTitle(id string, rawTitle string) (string, bool, error) {
	if !isValidConversationID(id) {
		return "", false, fmt.Errorf("invalid conversation ID")
	}
	clean := strings.TrimSpace(strings.Join(strings.Fields(rawTitle), " "))
	runes := []rune(clean)
	if len(runes) > 140 {
		clean = string(runes[:140])
	}

	customTitlesMu.Lock()
	m := loadCustomTitlesLocked()
	isCustom := false
	if clean == "" {
		delete(m, id)
	} else {
		m[id] = clean
		isCustom = true
	}
	err := saveCustomTitlesLocked(m)
	customTitlesMu.Unlock()
	if err != nil {
		return "", false, err
	}
	if clean != "" {
		return clean, true, nil
	}
	if meta := getConversationMeta(id); meta != nil {
		if meta.Title != "" {
			return meta.Title, false, nil
		}
		if meta.Preview != "" {
			return meta.Preview, false, nil
		}
	}
	return "", isCustom, nil
}

var validWorkspaceNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)

const (
	desktopContinuePrefix       = "[Previous desktop conversation summary"
	desktopContinuePrefixLegacy = "[Önceki masaüstü sohbetinden devam ediyorsun"
)

func hasDesktopContinuePrefix(s string) bool {
	return strings.HasPrefix(s, desktopContinuePrefix) || strings.HasPrefix(s, desktopContinuePrefixLegacy)
}

var hiddenSmokeTestPrompts = map[string]bool{
	"reply with only: ok":            true,
	"reply with just the word: pong": true,
	"reply ok":                       true,
}

func getHiddenCLIConversationIDs() map[string]bool {
	chatLinksMu.Lock()
	links := loadChatLinksLocked()
	chatLinksMu.Unlock()

	hidden := make(map[string]bool, len(links))
	for _, cliID := range links {
		cliID = strings.TrimSpace(cliID)
		if cliID != "" {
			hidden[cliID] = true
		}
	}
	return hidden
}

func shouldHideConversation(c ConversationSummary, hiddenCLIIDs map[string]bool) bool {
	if hiddenCLIIDs[c.ID] {
		return true
	}
	title := strings.TrimSpace(c.Title)
	preview := strings.TrimSpace(c.Preview)
	if hasDesktopContinuePrefix(title) || hasDesktopContinuePrefix(preview) {
		return true
	}
	if title == "" && hiddenSmokeTestPrompts[strings.ToLower(preview)] {
		return true
	}
	if title == "" {
		lowerPreview := strings.ToLower(preview)
		if strings.HasPrefix(lowerPreview, "görev:") ||
			strings.HasPrefix(lowerPreview, "gorev:") ||
			strings.HasPrefix(lowerPreview, "görev (") ||
			strings.HasPrefix(lowerPreview, "gorev (") ||
			strings.HasPrefix(lowerPreview, "[görev") ||
			strings.HasPrefix(lowerPreview, "[gorev") ||
			strings.HasPrefix(lowerPreview, "hedef:") ||
			strings.HasPrefix(lowerPreview, "[hedef") ||
			strings.HasPrefix(lowerPreview, "# görev") ||
			strings.HasPrefix(lowerPreview, "## görev") ||
			strings.HasPrefix(lowerPreview, "**görev") ||
			strings.HasPrefix(lowerPreview, "**hedef") {
			return true
		}
		if (strings.Contains(lowerPreview, "görev") || strings.Contains(lowerPreview, "gorev")) && strings.Contains(lowerPreview, "hedef") {
			return true
		}
	}
	return false
}

type ConversationSummary struct {
	ID           string   `json:"id"`
	Title        string   `json:"title"`
	Preview      string   `json:"preview"`
	StepCount    int      `json:"stepCount"`
	LastModified string   `json:"lastModified"`
	Workspaces   []string `json:"workspaces"`
	Project      string   `json:"project"`
	Status       string   `json:"status"`
}

type WorkspaceInfo struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

type dbConversationRow struct {
	ConversationID   string `json:"conversation_id"`
	Title            string `json:"title"`
	Preview          string `json:"preview"`
	StepCount        int    `json:"step_count"`
	LastModifiedTime string `json:"last_modified_time"`
	WorkspaceURIs    string `json:"workspace_uris"`
	Status           string `json:"status"`
}

func escapeSQLString(s string) string {
	return strings.ReplaceAll(s, "'", "''")
}

func querySQLiteJSON[T any](dbPath string, query string) ([]T, error) {
	if _, err := os.Stat(dbPath); err != nil {
		return nil, err
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if attempt > 0 {
			time.Sleep(150 * time.Millisecond)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cmd := exec.CommandContext(ctx, sqlite3Bin, "-cmd", ".timeout 3000", "-cmd", "PRAGMA query_only = ON;", "-json", dbPath, query)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr

		err := cmd.Run()
		cancel()
		if err != nil {
			lastErr = fmt.Errorf("sqlite3 error: %w (%s)", err, strings.TrimSpace(stderr.String()))
			continue
		}

		out := bytes.TrimSpace(stdout.Bytes())
		if len(out) == 0 {
			return []T{}, nil
		}

		var rows []T
		if err := json.Unmarshal(out, &rows); err != nil {
			return nil, err
		}
		return rows, nil
	}
	return nil, lastErr
}

func normalizeWorkspaceURI(uri string) string {
	uri = strings.TrimSpace(uri)
	if uri == "" {
		return ""
	}
	if strings.HasPrefix(uri, "file://") {
		if u, err := url.Parse(uri); err == nil && u.Path != "" {
			if decoded, err := url.PathUnescape(u.Path); err == nil {
				return decoded
			}
			return u.Path
		}
		trimmed := strings.TrimPrefix(uri, "file://")
		if decoded, err := url.PathUnescape(trimmed); err == nil {
			return decoded
		}
		return trimmed
	}
	return uri
}

func parseWorkspaceURIs(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err == nil {
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if norm := normalizeWorkspaceURI(item); norm != "" {
				out = append(out, norm)
			}
		}
		return out
	}
	if norm := normalizeWorkspaceURI(raw); norm != "" {
		return []string{norm}
	}
	return []string{}
}

func normalizeTimestamp(ts string) string {
	ts = strings.TrimSpace(ts)
	if ts != "" && strings.Contains(ts, " ") && !strings.Contains(ts, "T") {
		return strings.Replace(ts, " ", "T", 1)
	}
	return ts
}

func listAppProjectDirs() map[string]string {
	dirs := make(map[string]string)
	absBase, err := filepath.Abs(projectsAppsDir)
	if err != nil {
		absBase = filepath.Clean(projectsAppsDir)
	}
	entries, err := os.ReadDir(absBase)
	if err != nil {
		return dirs
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		full := filepath.Join(absBase, name)
		info, err := os.Stat(full)
		if err != nil || !info.IsDir() {
			continue
		}
		dirs[name] = full
	}
	return dirs
}

func extractAppProject(wsPath string) (string, string, bool) {
	wsPath = strings.TrimSpace(wsPath)
	if wsPath == "" {
		return "", "", false
	}
	base, err := filepath.Abs(projectsAppsDir)
	if err != nil {
		base = filepath.Clean(projectsAppsDir)
	}
	cleaned := filepath.Clean(wsPath)
	sep := string(os.PathSeparator)
	prefix := base + sep
	if !strings.HasPrefix(cleaned, prefix) {
		return "", "", false
	}
	rel := strings.TrimPrefix(cleaned, prefix)
	if rel == "" {
		return "", "", false
	}
	parts := strings.SplitN(rel, sep, 2)
	proj := parts[0]
	if proj == "" || proj == "." || proj == ".." || strings.HasPrefix(proj, ".") {
		return "", "", false
	}
	return proj, filepath.Join(base, proj), true
}

func normalizeConversationProject(workspaces []string, appDirs map[string]string) (string, []string) {
	if len(workspaces) == 0 {
		return "", []string{}
	}
	out := make([]string, 0, len(workspaces)+1)
	seen := make(map[string]bool, len(workspaces)+1)
	appendUnique := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}

	var firstProject string
	var existingProject string
	for _, ws := range workspaces {
		appendUnique(ws)
		if proj, projRoot, ok := extractAppProject(ws); ok {
			appendUnique(projRoot)
			if firstProject == "" {
				firstProject = proj
			}
			if existingProject == "" && appDirs != nil {
				if _, exists := appDirs[proj]; exists {
					existingProject = proj
				}
			}
		}
	}

	if existingProject != "" {
		return existingProject, out
	}
	return firstProject, out
}

func mapConversationRow(row dbConversationRow, appDirs map[string]string) ConversationSummary {
	project, workspaces := normalizeConversationProject(parseWorkspaceURIs(row.WorkspaceURIs), appDirs)
	return ConversationSummary{
		ID:           row.ConversationID,
		Title:        row.Title,
		Preview:      row.Preview,
		StepCount:    row.StepCount,
		LastModified: normalizeTimestamp(row.LastModifiedTime),
		Workspaces:   workspaces,
		Project:      project,
		Status:       row.Status,
	}
}

func getSidebarAntigravityDirs() []string {
	dirs := make([]string, 0, len(antigravityDirs))
	for _, d := range antigravityDirs {
		if d == antigravityCLI {
			continue
		}
		dirs = append(dirs, d)
	}
	return dirs
}

func listConversations(q string, limit int, onlyApps bool) []ConversationSummary {
	if limit <= 0 {
		limit = 300
	}
	if limit > 1000 {
		limit = 1000
	}

	hiddenCLIIDs := getHiddenCLIConversationIDs()

	sqlLimit := limit
	if minLimit := limit + len(hiddenCLIIDs) + 50; sqlLimit < minLimit {
		sqlLimit = minLimit
	}
	if onlyApps && sqlLimit < 2000 {
		sqlLimit = 2000
	}

	appDirs := listAppProjectDirs()

	q = strings.TrimSpace(q)
	var sqlQuery string
	if q != "" {
		esc := escapeSQLString(q)
		sqlQuery = fmt.Sprintf(`
SELECT conversation_id, COALESCE(title,'') AS title, COALESCE(preview,'') AS preview,
       COALESCE(step_count,0) AS step_count, COALESCE(last_modified_time,'') AS last_modified_time,
       COALESCE(workspace_uris,'') AS workspace_uris, COALESCE(status,'') AS status
FROM conversation_summaries
WHERE parent_conversation_id = '' AND nesting_depth = 0
  AND COALESCE(source,'') != 'CORTEX_TRAJECTORY_SOURCE_CLI'
  AND COALESCE(app_data_dir,'') != 'antigravity-cli'
  AND (
    title LIKE '%%%s%%' COLLATE NOCASE
    OR preview LIKE '%%%s%%' COLLATE NOCASE
    OR workspace_uris LIKE '%%%s%%' COLLATE NOCASE
  )
ORDER BY last_modified_time DESC
LIMIT %d;`, esc, esc, esc, sqlLimit)
	} else {
		sqlQuery = fmt.Sprintf(`
SELECT conversation_id, COALESCE(title,'') AS title, COALESCE(preview,'') AS preview,
       COALESCE(step_count,0) AS step_count, COALESCE(last_modified_time,'') AS last_modified_time,
       COALESCE(workspace_uris,'') AS workspace_uris, COALESCE(status,'') AS status
FROM conversation_summaries
WHERE parent_conversation_id = '' AND nesting_depth = 0
  AND COALESCE(source,'') != 'CORTEX_TRAJECTORY_SOURCE_CLI'
  AND COALESCE(app_data_dir,'') != 'antigravity-cli'
ORDER BY last_modified_time DESC
LIMIT %d;`, sqlLimit)
	}

	customTitles := getCustomTitlesMap()
	byID := make(map[string]ConversationSummary)
	for _, baseDir := range getSidebarAntigravityDirs() {
		dbPath := filepath.Join(baseDir, "conversation_summaries.db")
		rows, err := querySQLiteJSON[dbConversationRow](dbPath, sqlQuery)
		if err != nil {
			continue
		}
		for _, r := range rows {
			mapped := mapConversationRow(r, appDirs)
			if ct := strings.TrimSpace(customTitles[mapped.ID]); ct != "" {
				mapped.Title = ct
			}
			if shouldHideConversation(mapped, hiddenCLIIDs) {
				continue
			}
			if onlyApps {
				if mapped.Project == "" {
					continue
				}
				if _, exists := appDirs[mapped.Project]; !exists {
					continue
				}
			}
			if existing, ok := byID[mapped.ID]; !ok || mapped.LastModified > existing.LastModified {
				byID[mapped.ID] = mapped
			}
		}
	}

	// If searching, also include any conversation whose custom title matches q
	if q != "" && len(customTitles) > 0 {
		lowerQ := strings.ToLower(q)
		for cid, ct := range customTitles {
			if _, already := byID[cid]; already {
				continue
			}
			if !strings.Contains(strings.ToLower(ct), lowerQ) {
				continue
			}
			if meta := getConversationMeta(cid); meta != nil {
				meta.Title = ct
				if shouldHideConversation(*meta, hiddenCLIIDs) {
					continue
				}
				if onlyApps {
					if meta.Project == "" {
						continue
					}
					if _, exists := appDirs[meta.Project]; !exists {
						continue
					}
				}
				byID[cid] = *meta
			}
		}
	}

	results := make([]ConversationSummary, 0, len(byID))
	for _, item := range byID {
		results = append(results, item)
	}
	sort.Slice(results, func(i, j int) bool {
		return results[i].LastModified > results[j].LastModified
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

func getConversationMeta(id string) *ConversationSummary {
	if !isValidConversationID(id) {
		return nil
	}
	appDirs := listAppProjectDirs()
	esc := escapeSQLString(id)
	sqlQuery := fmt.Sprintf(`
SELECT conversation_id, COALESCE(title,'') AS title, COALESCE(preview,'') AS preview,
       COALESCE(step_count,0) AS step_count, COALESCE(last_modified_time,'') AS last_modified_time,
       COALESCE(workspace_uris,'') AS workspace_uris, COALESCE(status,'') AS status
FROM conversation_summaries
WHERE conversation_id = '%s'
LIMIT 1;`, esc)

	var best *ConversationSummary
	for _, baseDir := range antigravityDirs {
		dbPath := filepath.Join(baseDir, "conversation_summaries.db")
		rows, err := querySQLiteJSON[dbConversationRow](dbPath, sqlQuery)
		if err != nil || len(rows) == 0 {
			continue
		}
		mapped := mapConversationRow(rows[0], appDirs)
		if best == nil || mapped.LastModified > best.LastModified {
			copyVal := mapped
			best = &copyVal
		}
	}
	if best != nil {
		if ct := getCustomTitle(id); ct != "" {
			best.Title = ct
		}
	}
	return best
}

func listWorkspaces() []WorkspaceInfo {
	appDirs := listAppProjectDirs()
	if len(appDirs) == 0 {
		return []WorkspaceInfo{}
	}

	type wsRow struct {
		WorkspaceURIs    string `json:"workspace_uris"`
		LastModifiedTime string `json:"last_modified_time"`
	}

	const sqlQuery = `
SELECT COALESCE(workspace_uris,'') AS workspace_uris, COALESCE(last_modified_time,'') AS last_modified_time
FROM conversation_summaries
WHERE parent_conversation_id = '' AND nesting_depth = 0
  AND COALESCE(source,'') != 'CORTEX_TRAJECTORY_SOURCE_CLI'
  AND COALESCE(app_data_dir,'') != 'antigravity-cli'
  AND workspace_uris IS NOT NULL AND workspace_uris != ''
ORDER BY last_modified_time DESC
LIMIT 2000;`

	lastActive := make(map[string]string, len(appDirs))
	for _, baseDir := range getSidebarAntigravityDirs() {
		dbPath := filepath.Join(baseDir, "conversation_summaries.db")
		rows, err := querySQLiteJSON[wsRow](dbPath, sqlQuery)
		if err != nil {
			continue
		}
		for _, r := range rows {
			ts := normalizeTimestamp(r.LastModifiedTime)
			for _, ws := range parseWorkspaceURIs(r.WorkspaceURIs) {
				if proj, _, ok := extractAppProject(ws); ok {
					if _, exists := appDirs[proj]; exists && ts > lastActive[proj] {
						lastActive[proj] = ts
					}
				}
			}
		}
	}

	result := make([]WorkspaceInfo, 0, len(appDirs))
	for name, path := range appDirs {
		result = append(result, WorkspaceInfo{Name: name, Path: path})
	}

	sort.Slice(result, func(i, j int) bool {
		ti := lastActive[result[i].Name]
		tj := lastActive[result[j].Name]
		if ti != tj {
			return ti > tj
		}
		li := strings.ToLower(result[i].Name)
		lj := strings.ToLower(result[j].Name)
		if li != lj {
			return li < lj
		}
		return result[i].Name < result[j].Name
	})

	return result
}

func createWorkspace(rawName string) (WorkspaceInfo, int, string) {
	name := strings.TrimSpace(rawName)
	if !validWorkspaceNameRe.MatchString(name) || strings.Contains(name, "..") {
		return WorkspaceInfo{}, 400, "Invalid project name. Must start with a letter or digit and contain only letters, digits, '.', '_', or '-'."
	}

	absBase, err := filepath.Abs(projectsAppsDir)
	if err != nil {
		return WorkspaceInfo{}, 500, "Failed to resolve projects directory"
	}
	baseInfo, err := os.Stat(absBase)
	if err != nil || !baseInfo.IsDir() {
		return WorkspaceInfo{}, 500, "Projects root directory not found"
	}

	targetPath, err := filepath.Abs(filepath.Join(absBase, name))
	if err != nil || targetPath == absBase || filepath.Dir(targetPath) != absBase || filepath.Base(targetPath) != name {
		return WorkspaceInfo{}, 400, "Invalid project path"
	}

	if _, err := os.Lstat(targetPath); err == nil {
		return WorkspaceInfo{}, 409, "A project with this name already exists"
	}

	if err := os.Mkdir(targetPath, 0o755); err != nil {
		if os.IsExist(err) {
			return WorkspaceInfo{}, 409, "A project with this name already exists"
		}
		return WorkspaceInfo{}, 500, fmt.Sprintf("Failed to create project: %v", err)
	}

	return WorkspaceInfo{Name: name, Path: targetPath}, 201, ""
}
