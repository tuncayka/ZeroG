package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

type ToolCallSummary struct {
	Name        string `json:"name"`
	ArgsSummary string `json:"argsSummary"`
}

type MediaItem struct {
	MimeType string `json:"mimeType"`
	URL      string `json:"url"`
	Name     string `json:"name"`
}

type ChatMessage struct {
	StepIndex int               `json:"stepIndex"`
	Role      string            `json:"role"`
	Content   string            `json:"content"`
	Thinking  string            `json:"thinking"`
	ToolCalls []ToolCallSummary `json:"toolCalls"`
	Media     []MediaItem       `json:"media"`
	CreatedAt string            `json:"createdAt"`
}

type ArtifactItem struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	URL      string `json:"url"`
	MimeType string `json:"mimeType"`
	Size     int64  `json:"size"`
	Kind     string `json:"kind"`
	mtimeNs  int64
}

type ConversationDetail struct {
	ID              string         `json:"id"`
	Title           string         `json:"title"`
	Workspaces      []string       `json:"workspaces"`
	Messages        []ChatMessage  `json:"messages"`
	Artifacts       []ArtifactItem `json:"artifacts"`
	TotalMessages   int            `json:"totalMessages"`
	HasMore         bool           `json:"hasMore"`
	OldestStepIndex int            `json:"oldestStepIndex"`
}

type rawToolCall struct {
	Name string         `json:"name"`
	Args map[string]any `json:"args"`
}

type rawMedia struct {
	MimeType    string `json:"mime_type"`
	MimeTypeAlt string `json:"mimeType"`
	URI         string `json:"uri"`
	Path        string `json:"path"`
}

type rawTranscriptStep struct {
	StepIndex       int           `json:"step_index"`
	Source          string        `json:"source"`
	Type            string        `json:"type"`
	Status          string        `json:"status"`
	CreatedAt       string        `json:"created_at"`
	Content         string        `json:"content"`
	Thinking        string        `json:"thinking"`
	ToolCalls       []rawToolCall `json:"tool_calls"`
	Media           []rawMedia    `json:"media"`
	TruncatedFields []string      `json:"truncated_fields"`
}

var (
	validConvIDRe    = regexp.MustCompile(`^[a-zA-Z0-9_-]{4,128}$`)
	userRequestRe    = regexp.MustCompile(`(?is)<USER_REQUEST>([\s\S]*?)</USER_REQUEST>`)
	additionalMetaRe = regexp.MustCompile(`(?is)<ADDITIONAL_METADATA>[\s\S]*?</ADDITIONAL_METADATA>`)
	userSettingsRe   = regexp.MustCompile(`(?is)<USER_SETTINGS_CHANGE>[\s\S]*?</USER_SETTINGS_CHANGE>`)
	userReqTagRe     = regexp.MustCompile(`(?i)</?USER_REQUEST>`)
)

func isValidConversationID(id string) bool {
	return validConvIDRe.MatchString(id)
}

func stripDesktopContextPrefix(s string) string {
	trimmed := strings.TrimSpace(s)
	markers := [][2]string{
		{"[Previous desktop conversation summary", "User's new message:]"},
		{"[Önceki masaüstü sohbetinden devam ediyorsun", "Şimdi kullanıcının yeni mesajı:]"},
	}
	for _, m := range markers {
		if strings.HasPrefix(trimmed, m[0]) {
			if idx := strings.Index(trimmed, m[1]); idx >= 0 {
				return strings.TrimSpace(trimmed[idx+len(m[1]):])
			}
			return trimmed
		}
	}
	return trimmed
}

func cleanUserContent(raw string) string {
	if raw == "" {
		return ""
	}
	if m := userRequestRe.FindStringSubmatch(raw); len(m) > 1 {
		return stripDesktopContextPrefix(m[1])
	}
	s := additionalMetaRe.ReplaceAllString(raw, "")
	s = userSettingsRe.ReplaceAllString(s, "")
	s = userReqTagRe.ReplaceAllString(s, "")
	return stripDesktopContextPrefix(s)
}

func summarizeToolArgs(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	keys := make([]string, 0, len(args))
	for k := range args {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	parts := make([]string, 0, 3)
	for _, k := range keys {
		val := args[k]
		if val == nil {
			continue
		}
		var s string
		switch v := val.(type) {
		case string:
			s = v
			if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
				var unquoted string
				if err := json.Unmarshal([]byte(s), &unquoted); err == nil {
					s = unquoted
				}
			}
		default:
			if b, err := json.Marshal(v); err == nil {
				s = string(b)
			}
		}
		if s == "" {
			continue
		}
		if len(s) > 80 {
			s = s[:77] + "..."
		}
		parts = append(parts, k+"="+s)
		if len(parts) >= 3 {
			break
		}
	}
	return strings.Join(parts, ", ")
}

func buildMediaURL(absPath string) string {
	return "/api/media?path=" + url.QueryEscape(absPath)
}

func normalizeMediaList(items []rawMedia) []MediaItem {
	out := make([]MediaItem, 0, len(items))
	for _, item := range items {
		uri := item.URI
		if uri == "" {
			uri = item.Path
		}
		if uri == "" {
			continue
		}
		absPath := normalizeWorkspaceURI(uri)
		mime := item.MimeType
		if mime == "" {
			mime = item.MimeTypeAlt
		}
		if mime == "" {
			mime = getMimeType(absPath)
		}
		name := filepath.Base(absPath)
		if name == "" || name == "." || name == "/" {
			name = "media"
		}
		out = append(out, MediaItem{
			MimeType: mime,
			URL:      buildMediaURL(absPath),
			Name:     name,
		})
	}
	return out
}

func readJSONLSteps(filePath string) []rawTranscriptStep {
	f, err := os.Open(filePath)
	if err != nil {
		return nil
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 256*1024)
	var steps []rawTranscriptStep
	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var step rawTranscriptStep
			if jsonErr := json.Unmarshal(trimmed, &step); jsonErr == nil {
				steps = append(steps, step)
			}
		}
		if err != nil {
			if err == io.EOF {
				break
			}
			break
		}
	}
	return steps
}

func loadFullStepsByIndex(fullPath string, needed map[int]bool) map[int]rawTranscriptStep {
	result := make(map[int]rawTranscriptStep, len(needed))
	if len(needed) == 0 {
		return result
	}
	f, err := os.Open(fullPath)
	if err != nil {
		return result
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 256*1024)
	for {
		line, err := reader.ReadBytes('\n')
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) > 0 {
			var step rawTranscriptStep
			if jsonErr := json.Unmarshal(trimmed, &step); jsonErr == nil {
				if needed[step.StepIndex] {
					result[step.StepIndex] = step
					if len(result) == len(needed) {
						break
					}
				}
			}
		}
		if err != nil {
			break
		}
	}
	return result
}

func findTranscriptPaths(id string) (compactPath string, fullPath string, found bool) {
	for _, baseDir := range antigravityDirs {
		logsDir := filepath.Join(baseDir, "brain", id, ".system_generated", "logs")
		cPath := filepath.Join(logsDir, "transcript.jsonl")
		fPath := filepath.Join(logsDir, "transcript_full.jsonl")
		if _, err := os.Stat(cPath); err == nil {
			return cPath, fPath, true
		}
		if _, err := os.Stat(fPath); err == nil {
			return fPath, fPath, true
		}
	}
	return "", "", false
}

func scanDirForArtifacts(rootDir string, excludeDirs map[string]bool, maxDepth int, maxFiles int) []ArtifactItem {
	var found []ArtifactItem

	var walk func(dir string, depth int)
	walk = func(dir string, depth int) {
		if depth > maxDepth || len(found) >= maxFiles {
			return
		}
		entries, err := os.ReadDir(dir)
		if err != nil {
			return
		}
		for _, entry := range entries {
			if len(found) >= maxFiles {
				break
			}
			name := entry.Name()
			fullPath := filepath.Join(dir, name)
			if entry.IsDir() {
				if excludeDirs[name] {
					continue
				}
				walk(fullPath, depth+1)
				continue
			}
			if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".metadata.json") {
				continue
			}
			if !isSupportedArtifactExt(fullPath) {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			found = append(found, ArtifactItem{
				Name:     name,
				Path:     fullPath,
				URL:      buildMediaURL(fullPath),
				MimeType: getMimeType(fullPath),
				Size:     info.Size(),
				Kind:     getArtifactKind(fullPath),
				mtimeNs:  info.ModTime().UnixNano(),
			})
		}
	}

	walk(rootDir, 0)
	return found
}

func collectArtifacts(ids ...string) []ArtifactItem {
	seen := make(map[string]bool)
	artifacts := make([]ArtifactItem, 0)

	addItems := func(items []ArtifactItem) {
		for _, item := range items {
			if seen[item.Path] {
				continue
			}
			seen[item.Path] = true
			artifacts = append(artifacts, item)
		}
	}

	exclude := map[string]bool{
		".system_generated": true,
		".tempmediaStorage": true,
	}

	seenIDs := make(map[string]bool)
	for _, id := range ids {
		if id == "" || seenIDs[id] || !isValidConversationID(id) {
			continue
		}
		seenIDs[id] = true

		// 1. Scan brain/<id>/ across both antigravity and antigravity-cli dirs
		for _, baseDir := range antigravityDirs {
			convBrainDir := filepath.Join(baseDir, "brain", id)
			if info, err := os.Stat(convBrainDir); err == nil && info.IsDir() {
				addItems(scanDirForArtifacts(convBrainDir, exclude, 4, 200))
			}
		}

		// 2. Scan browser_recordings/<id>/ and matching top-level files
		for _, baseDir := range antigravityDirs {
			recRoot := filepath.Join(baseDir, "browser_recordings")
			convRecDir := filepath.Join(recRoot, id)
			if info, err := os.Stat(convRecDir); err == nil && info.IsDir() {
				addItems(scanDirForArtifacts(convRecDir, nil, 2, 100))
			}
			if entries, err := os.ReadDir(recRoot); err == nil {
				for _, entry := range entries {
					if entry.IsDir() || !strings.Contains(entry.Name(), id) {
						continue
					}
					fullPath := filepath.Join(recRoot, entry.Name())
					if !isSupportedArtifactExt(fullPath) {
						continue
					}
					if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
						addItems([]ArtifactItem{{
							Name:     entry.Name(),
							Path:     fullPath,
							URL:      buildMediaURL(fullPath),
							MimeType: getMimeType(fullPath),
							Size:     info.Size(),
							Kind:     getArtifactKind(fullPath),
							mtimeNs:  info.ModTime().UnixNano(),
						}})
					}
				}
			}
		}
	}

	sort.Slice(artifacts, func(i, j int) bool {
		return artifacts[i].mtimeNs > artifacts[j].mtimeNs
	})
	return artifacts
}

type indexedTranscriptCandidate struct {
	step          rawTranscriptStep
	origStepIndex int
	mergedIndex   int
	compactPath   string
	fullPath      string
}

func loadTranscriptCandidates(id string) ([]rawTranscriptStep, string, string, bool) {
	compactPath, fullPath, found := findTranscriptPaths(id)
	if !found {
		return nil, "", "", false
	}
	rawSteps := readJSONLSteps(compactPath)
	candidates := make([]rawTranscriptStep, 0, len(rawSteps))

	for _, s := range rawSteps {
		isUser := s.Type == "USER_INPUT" && s.Source == "USER_EXPLICIT"
		isModel := s.Type == "PLANNER_RESPONSE" && s.Source == "MODEL"
		if !isUser && !isModel {
			continue
		}
		if len(s.TruncatedFields) == 0 {
			if isUser {
				if cleanUserContent(s.Content) == "" && len(normalizeMediaList(s.Media)) == 0 {
					continue
				}
			} else if isModel {
				if s.Content == "" && s.Thinking == "" && len(s.ToolCalls) == 0 && len(normalizeMediaList(s.Media)) == 0 {
					continue
				}
			}
		}
		candidates = append(candidates, s)
	}
	return candidates, compactPath, fullPath, true
}

func getConversationDetail(id string, tail int, before *int) (*ConversationDetail, bool) {
	if !isValidConversationID(id) {
		return nil, false
	}

	meta := getConversationMeta(id)
	primaryCandidates, primaryCompact, primaryFull, hasPrimaryTranscript := loadTranscriptCandidates(id)

	linkedCLIID := getLinkedCLIConversation(id)
	if linkedCLIID == id || !isValidConversationID(linkedCLIID) {
		linkedCLIID = ""
	}

	var linkedCandidates []rawTranscriptStep
	var linkedCompact, linkedFull string
	var hasLinkedTranscript bool
	if linkedCLIID != "" {
		linkedCandidates, linkedCompact, linkedFull, hasLinkedTranscript = loadTranscriptCandidates(linkedCLIID)
	}

	if meta == nil && !hasPrimaryTranscript && !hasLinkedTranscript {
		return nil, false
	}

	allCandidates := make([]indexedTranscriptCandidate, 0, len(primaryCandidates)+len(linkedCandidates))
	maxMerged := -1

	for _, s := range primaryCandidates {
		mIdx := s.StepIndex
		if mIdx <= maxMerged {
			mIdx = maxMerged + 1
		}
		maxMerged = mIdx
		allCandidates = append(allCandidates, indexedTranscriptCandidate{
			step:          s,
			origStepIndex: s.StepIndex,
			mergedIndex:   mIdx,
			compactPath:   primaryCompact,
			fullPath:      primaryFull,
		})
	}

	if len(linkedCandidates) > 0 {
		offset := maxMerged + 1
		for _, s := range linkedCandidates {
			mIdx := offset + s.StepIndex
			if mIdx <= maxMerged {
				mIdx = maxMerged + 1
			}
			maxMerged = mIdx
			allCandidates = append(allCandidates, indexedTranscriptCandidate{
				step:          s,
				origStepIndex: s.StepIndex,
				mergedIndex:   mIdx,
				compactPath:   linkedCompact,
				fullPath:      linkedFull,
			})
		}
		// Keep legacy linked CLI messages chronologically interleaved with native desktop messages
		sort.SliceStable(allCandidates, func(i, j int) bool {
			ti := normalizeTimestamp(allCandidates[i].step.CreatedAt)
			tj := normalizeTimestamp(allCandidates[j].step.CreatedAt)
			if ti != "" && tj != "" && ti != tj {
				return ti < tj
			}
			return allCandidates[i].mergedIndex < allCandidates[j].mergedIndex
		})
		for i := range allCandidates {
			allCandidates[i].mergedIndex = i
		}
	}

	messages := make([]ChatMessage, 0)
	totalMessages := len(allCandidates)
	hasMore := false

	if totalMessages > 0 {
		var selected []indexedTranscriptCandidate
		if before != nil {
			beforeVal := *before
			filtered := make([]indexedTranscriptCandidate, 0, len(allCandidates))
			for _, c := range allCandidates {
				if c.mergedIndex < beforeVal {
					filtered = append(filtered, c)
				}
			}
			limit := tail
			if limit <= 0 {
				limit = 80
			}
			if len(filtered) > limit {
				hasMore = true
				selected = filtered[len(filtered)-limit:]
			} else {
				hasMore = false
				selected = filtered
			}
		} else if tail > 0 {
			if len(allCandidates) > tail {
				hasMore = true
				selected = allCandidates[len(allCandidates)-tail:]
			} else {
				hasMore = false
				selected = allCandidates
			}
		} else {
			hasMore = false
			selected = allCandidates
		}

		neededByFile := make(map[string]map[int]bool)
		for _, c := range selected {
			if c.fullPath != "" && c.fullPath != c.compactPath && len(c.step.TruncatedFields) > 0 {
				if neededByFile[c.fullPath] == nil {
					neededByFile[c.fullPath] = make(map[int]bool)
				}
				neededByFile[c.fullPath][c.origStepIndex] = true
			}
		}

		fullStepsByFile := make(map[string]map[int]rawTranscriptStep, len(neededByFile))
		for fPath, needed := range neededByFile {
			fullStepsByFile[fPath] = loadFullStepsByIndex(fPath, needed)
		}

		for _, c := range selected {
			rs := c.step
			isUser := rs.Type == "USER_INPUT" && rs.Source == "USER_EXPLICIT"
			isModel := rs.Type == "PLANNER_RESPONSE" && rs.Source == "MODEL"

			step := rs
			if fileSteps, ok := fullStepsByFile[c.fullPath]; ok {
				if full, found := fileSteps[c.origStepIndex]; found {
					step = full
				}
			}

			if isUser {
				content := cleanUserContent(step.Content)
				media := normalizeMediaList(step.Media)
				if content == "" && len(media) == 0 {
					continue
				}
				messages = append(messages, ChatMessage{
					StepIndex: c.mergedIndex,
					Role:      "user",
					Content:   content,
					Thinking:  "",
					ToolCalls: []ToolCallSummary{},
					Media:     media,
					CreatedAt: step.CreatedAt,
				})
			} else if isModel {
				toolCalls := make([]ToolCallSummary, 0, len(step.ToolCalls))
				for _, tc := range step.ToolCalls {
					name := tc.Name
					if name == "" {
						name = "tool"
					}
					toolCalls = append(toolCalls, ToolCallSummary{
						Name:        name,
						ArgsSummary: summarizeToolArgs(tc.Args),
					})
				}
				media := normalizeMediaList(step.Media)
				if step.Content == "" && step.Thinking == "" && len(toolCalls) == 0 && len(media) == 0 {
					continue
				}
				messages = append(messages, ChatMessage{
					StepIndex: c.mergedIndex,
					Role:      "assistant",
					Content:   step.Content,
					Thinking:  step.Thinking,
					ToolCalls: toolCalls,
					Media:     media,
					CreatedAt: step.CreatedAt,
				})
			}
		}
	}

	oldestStepIndex := -1
	if len(messages) > 0 {
		oldestStepIndex = messages[0].StepIndex
	}

	title := ""
	workspaces := []string{}
	if meta != nil {
		title = meta.Title
		if title == "" {
			title = meta.Preview
		}
		if meta.Workspaces != nil {
			workspaces = meta.Workspaces
		}
	}
	if linkedCLIID != "" && (title == "" || len(workspaces) == 0) {
		if linkedMeta := getConversationMeta(linkedCLIID); linkedMeta != nil {
			if title == "" {
				title = linkedMeta.Title
				if title == "" {
					title = linkedMeta.Preview
				}
			}
			if len(workspaces) == 0 && linkedMeta.Workspaces != nil {
				workspaces = linkedMeta.Workspaces
			}
		}
	}

	artifactIDs := []string{id}
	if linkedCLIID != "" {
		artifactIDs = append(artifactIDs, linkedCLIID)
	}

	return &ConversationDetail{
		ID:              id,
		Title:           title,
		Workspaces:      workspaces,
		Messages:        messages,
		Artifacts:       collectArtifacts(artifactIDs...),
		TotalMessages:   totalMessages,
		HasMore:         hasMore,
		OldestStepIndex: oldestStepIndex,
	}, true
}
