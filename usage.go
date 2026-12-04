package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

type UsageBucket struct {
	InputTokens     int64 `json:"inputTokens"`
	CacheReadTokens int64 `json:"cacheReadTokens"`
	OutputTokens    int64 `json:"outputTokens"`
	TotalTokens     int64 `json:"totalTokens"`
	Turns           int   `json:"turns"`
	Conversations   int   `json:"conversations,omitempty"`
}

func (b *UsageBucket) add(in, cache, out int64) {
	b.InputTokens += in
	b.CacheReadTokens += cache
	b.OutputTokens += out
	b.TotalTokens += in + cache + out
	b.Turns++
}

type ProjectUsage struct {
	Project         string `json:"project"`
	InputTokens     int64  `json:"inputTokens"`
	CacheReadTokens int64  `json:"cacheReadTokens"`
	OutputTokens    int64  `json:"outputTokens"`
	TotalTokens     int64  `json:"totalTokens"`
	Turns           int    `json:"turns"`
	Conversations   int    `json:"conversations"`
}

type RateLimitEvent struct {
	Model      string `json:"model,omitempty"`
	Message    string `json:"message"`
	OccurredAt string `json:"occurredAt"`
	ResetAt    string `json:"resetAt,omitempty"`
}

type UsageResponse struct {
	Last5h              UsageBucket      `json:"last5h"`
	Today               UsageBucket      `json:"today"`
	Week                UsageBucket      `json:"week"`
	AllTime             UsageBucket      `json:"allTime"`
	CurrentConversation *UsageBucket     `json:"currentConversation"`
	ByProject           []ProjectUsage   `json:"byProject"`
	RateLimits          []RateLimitEvent `json:"rateLimits"`
	UpdatedAt           string           `json:"updatedAt"`
}

type usageCacheEntry struct {
	last5h    UsageBucket
	today     UsageBucket
	week      UsageBucket
	allTime   UsageBucket
	byProject []ProjectUsage
	updatedAt string
	expiresAt time.Time
}

type usageTranscriptLine struct {
	Type            string `json:"type"`
	CreatedAt       string `json:"created_at"`
	InputTokens     int64  `json:"input_tokens"`
	CacheReadTokens int64  `json:"cache_read_tokens"`
	OutputTokens    int64  `json:"output_tokens"`
}

type usageProjectRow struct {
	ConversationID string `json:"conversation_id"`
	WorkspaceURIs  string `json:"workspace_uris"`
}

var (
	usageMu          sync.Mutex
	cachedUsage      *usageCacheEntry
	plannerTokenHint = []byte(`"PLANNER_RESPONSE"`)

	rateLimitsMu     sync.Mutex
	rateLimitEvents  []RateLimitEvent
	isoTimestampRe   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})`)
)

func isRateLimitMessage(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "resource_exhausted") ||
		strings.Contains(lower, "429") ||
		strings.Contains(lower, "rate limit") ||
		strings.Contains(lower, "rate_limit") ||
		strings.Contains(lower, "too many requests") ||
		strings.Contains(lower, "quota exceeded") ||
		strings.Contains(lower, "quota exhausted") ||
		strings.Contains(lower, "exhausted")
}

func recordRateLimitIfMatched(model, errMsg string) {
	errMsg = strings.TrimSpace(errMsg)
	if errMsg == "" || !isRateLimitMessage(errMsg) {
		return
	}
	now := time.Now().UTC()
	cutoff := now.Add(-5 * time.Hour)
	resetAt := isoTimestampRe.FindString(errMsg)
	cleaned := truncateRunes(strings.Join(strings.Fields(errMsg), " "), 220)

	ev := RateLimitEvent{
		Model:      strings.TrimSpace(model),
		Message:    cleaned,
		OccurredAt: now.Format(time.RFC3339),
		ResetAt:    resetAt,
	}

	rateLimitsMu.Lock()
	defer rateLimitsMu.Unlock()

	kept := make([]RateLimitEvent, 0, len(rateLimitEvents)+1)
	kept = append(kept, ev)
	for _, old := range rateLimitEvents {
		ts, ok := parseUsageTimestamp(old.OccurredAt)
		if !ok || ts.Before(cutoff) {
			continue
		}
		if old.Model == ev.Model && old.Message == ev.Message && now.Sub(ts) < 10*time.Second {
			continue
		}
		kept = append(kept, old)
		if len(kept) >= 20 {
			break
		}
	}
	rateLimitEvents = kept
}

func getActiveRateLimits() []RateLimitEvent {
	cutoff := time.Now().UTC().Add(-5 * time.Hour)
	rateLimitsMu.Lock()
	defer rateLimitsMu.Unlock()

	out := make([]RateLimitEvent, 0, len(rateLimitEvents))
	for _, ev := range rateLimitEvents {
		ts, ok := parseUsageTimestamp(ev.OccurredAt)
		if ok && !ts.Before(cutoff) {
			out = append(out, ev)
		}
	}
	rateLimitEvents = out
	cp := make([]RateLimitEvent, len(out))
	copy(cp, out)
	return cp
}

func loadConversationProjectMap() map[string]string {
	appDirs := listAppProjectDirs()
	convProj := make(map[string]string, 256)
	const query = `SELECT conversation_id, COALESCE(workspace_uris,'') AS workspace_uris FROM conversation_summaries`

	for _, baseDir := range antigravityDirs {
		dbPath := filepath.Join(baseDir, "conversation_summaries.db")
		rows, err := querySQLiteJSON[usageProjectRow](dbPath, query)
		if err != nil {
			continue
		}
		for _, row := range rows {
			if row.ConversationID == "" {
				continue
			}
			if _, exists := convProj[row.ConversationID]; exists {
				continue
			}
			proj, _ := normalizeConversationProject(parseWorkspaceURIs(row.WorkspaceURIs), appDirs)
			if proj != "" {
				convProj[row.ConversationID] = proj
			}
		}
	}
	return convProj
}

func parseUsageTimestamp(raw string) (time.Time, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, true
	}
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func scanTranscriptUsageFile(path string, now, last5hCutoff, dayCutoff, weekCutoff time.Time, last5h, today, week, all *UsageBucket) (convLast5h, convToday, convWeek, convAll bool) {
	f, err := os.Open(path)
	if err != nil {
		return false, false, false, false
	}
	defer f.Close()

	reader := bufio.NewReaderSize(f, 128*1024)
	for {
		line, readErr := reader.ReadBytes('\n')
		if len(line) > 0 && bytes.Contains(line, plannerTokenHint) {
			var step usageTranscriptLine
			if json.Unmarshal(line, &step) == nil && step.Type == "PLANNER_RESPONSE" {
				if step.InputTokens > 0 || step.CacheReadTokens > 0 || step.OutputTokens > 0 {
					all.add(step.InputTokens, step.CacheReadTokens, step.OutputTokens)
					convAll = true

					if ts, ok := parseUsageTimestamp(step.CreatedAt); ok && !ts.After(now.Add(5*time.Minute)) {
						if !ts.Before(weekCutoff) {
							week.add(step.InputTokens, step.CacheReadTokens, step.OutputTokens)
							convWeek = true
						}
						if !ts.Before(dayCutoff) {
							today.add(step.InputTokens, step.CacheReadTokens, step.OutputTokens)
							convToday = true
						}
						if !ts.Before(last5hCutoff) {
							last5h.add(step.InputTokens, step.CacheReadTokens, step.OutputTokens)
							convLast5h = true
						}
					}
				}
			}
		}
		if readErr != nil {
			break
		}
	}
	return convLast5h, convToday, convWeek, convAll
}

func computeGlobalUsage() *usageCacheEntry {
	now := time.Now().UTC()
	last5hCutoff := now.Add(-5 * time.Hour)
	dayCutoff := now.Add(-24 * time.Hour)
	weekCutoff := now.Add(-7 * 24 * time.Hour)

	convProjects := loadConversationProjectMap()
	projectTotals := make(map[string]*ProjectUsage)

	var last5h, today, week, allTime UsageBucket
	seenConv := make(map[string]bool, 256)

	for _, baseDir := range antigravityDirs {
		brainDir := filepath.Join(baseDir, "brain")
		entries, err := os.ReadDir(brainDir)
		if err != nil {
			continue
		}
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			convID := entry.Name()
			if seenConv[convID] {
				continue
			}
			transcriptPath := filepath.Join(brainDir, convID, ".system_generated", "logs", "transcript.jsonl")
			if _, err := os.Stat(transcriptPath); err != nil {
				continue
			}
			seenConv[convID] = true

			var convLast5hBucket, convTodayBucket, convWeekBucket, convAllBucket UsageBucket
			hasLast5h, hasToday, hasWeek, hasAll := scanTranscriptUsageFile(transcriptPath, now, last5hCutoff, dayCutoff, weekCutoff, &convLast5hBucket, &convTodayBucket, &convWeekBucket, &convAllBucket)
			if !hasAll {
				continue
			}

			allTime.InputTokens += convAllBucket.InputTokens
			allTime.CacheReadTokens += convAllBucket.CacheReadTokens
			allTime.OutputTokens += convAllBucket.OutputTokens
			allTime.TotalTokens += convAllBucket.TotalTokens
			allTime.Turns += convAllBucket.Turns
			allTime.Conversations++

			if hasWeek {
				week.InputTokens += convWeekBucket.InputTokens
				week.CacheReadTokens += convWeekBucket.CacheReadTokens
				week.OutputTokens += convWeekBucket.OutputTokens
				week.TotalTokens += convWeekBucket.TotalTokens
				week.Turns += convWeekBucket.Turns
				week.Conversations++
			}
			if hasToday {
				today.InputTokens += convTodayBucket.InputTokens
				today.CacheReadTokens += convTodayBucket.CacheReadTokens
				today.OutputTokens += convTodayBucket.OutputTokens
				today.TotalTokens += convTodayBucket.TotalTokens
				today.Turns += convTodayBucket.Turns
				today.Conversations++
			}
			if hasLast5h {
				last5h.InputTokens += convLast5hBucket.InputTokens
				last5h.CacheReadTokens += convLast5hBucket.CacheReadTokens
				last5h.OutputTokens += convLast5hBucket.OutputTokens
				last5h.TotalTokens += convLast5hBucket.TotalTokens
				last5h.Turns += convLast5hBucket.Turns
				last5h.Conversations++
			}

			if proj := convProjects[convID]; proj != "" {
				pu, ok := projectTotals[proj]
				if !ok {
					pu = &ProjectUsage{Project: proj}
					projectTotals[proj] = pu
				}
				pu.InputTokens += convAllBucket.InputTokens
				pu.CacheReadTokens += convAllBucket.CacheReadTokens
				pu.OutputTokens += convAllBucket.OutputTokens
				pu.TotalTokens += convAllBucket.TotalTokens
				pu.Turns += convAllBucket.Turns
				pu.Conversations++
			}
		}
	}

	byProject := make([]ProjectUsage, 0, len(projectTotals))
	for _, pu := range projectTotals {
		byProject = append(byProject, *pu)
	}
	sort.Slice(byProject, func(i, j int) bool {
		if byProject[i].TotalTokens != byProject[j].TotalTokens {
			return byProject[i].TotalTokens > byProject[j].TotalTokens
		}
		return byProject[i].Project < byProject[j].Project
	})

	return &usageCacheEntry{
		last5h:    last5h,
		today:     today,
		week:      week,
		allTime:   allTime,
		byProject: byProject,
		updatedAt: now.Format(time.RFC3339),
		expiresAt: now.Add(30 * time.Second),
	}
}

func getGlobalUsageCached() *usageCacheEntry {
	usageMu.Lock()
	if cachedUsage != nil && time.Now().UTC().Before(cachedUsage.expiresAt) {
		entry := cachedUsage
		usageMu.Unlock()
		return entry
	}
	usageMu.Unlock()

	computed := computeGlobalUsage()

	usageMu.Lock()
	cachedUsage = computed
	usageMu.Unlock()
	return computed
}

func computeConversationUsage(convID string) *UsageBucket {
	convID = strings.TrimSpace(convID)
	if !isValidConversationID(convID) {
		return nil
	}
	now := time.Now().UTC()
	var dummyLast5h, dummyToday, dummyWeek, convBucket UsageBucket
	foundAny := false

	if compactPath, _, ok := findTranscriptPaths(convID); ok {
		scanTranscriptUsageFile(compactPath, now, now, now, now, &dummyLast5h, &dummyToday, &dummyWeek, &convBucket)
		foundAny = true
	}
	if linkedCLI := getLinkedCLIConversation(convID); linkedCLI != "" && linkedCLI != convID && isValidConversationID(linkedCLI) {
		if linkedPath, _, ok := findTranscriptPaths(linkedCLI); ok {
			scanTranscriptUsageFile(linkedPath, now, now, now, now, &dummyLast5h, &dummyToday, &dummyWeek, &convBucket)
			foundAny = true
		}
	}
	if !foundAny {
		return nil
	}
	convBucket.Conversations = 1
	return &convBucket
}

func handleUsage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	global := getGlobalUsageCached()

	var currentConv *UsageBucket
	if convID := strings.TrimSpace(r.URL.Query().Get("conversationId")); convID != "" {
		currentConv = computeConversationUsage(convID)
	}

	byProj := make([]ProjectUsage, len(global.byProject))
	copy(byProj, global.byProject)

	writeJSON(w, http.StatusOK, UsageResponse{
		Last5h:              global.last5h,
		Today:               global.today,
		Week:                global.week,
		AllTime:             global.allTime,
		CurrentConversation: currentConv,
		ByProject:           byProj,
		RateLimits:          getActiveRateLimits(),
		UpdatedAt:           global.updatedAt,
	})
}
