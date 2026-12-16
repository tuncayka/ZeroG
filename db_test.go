package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestFilterShouldHideConversation(t *testing.T) {
	hidden := map[string]bool{
		"shadow-cli-1": true,
	}

	cases := []struct {
		name string
		conv ConversationSummary
		want bool
	}{
		{
			name: "linked shadow CLI conversation",
			conv: ConversationSummary{ID: "shadow-cli-1", Title: "Normal title", Preview: "Normal preview"},
			want: true,
		},
		{
			name: "desktop continuation prefix (legacy Turkish) in preview",
			conv: ConversationSummary{ID: "c1", Title: "", Preview: `[Önceki masaüstü sohbetinden devam ediyorsun ("My Chat"). Son mesajların özeti:`},
			want: true,
		},
		{
			name: "desktop continuation prefix (legacy Turkish) in title with leading spaces",
			conv: ConversationSummary{ID: "c2", Title: `  [Önceki masaüstü sohbetinden devam ediyorsun ("Test")`, Preview: "hello"},
			want: true,
		},
		{
			name: "desktop continuation prefix (English) in preview",
			conv: ConversationSummary{ID: "c1-en", Title: "", Preview: `[Previous desktop conversation summary ("My Chat"). Recent messages:`},
			want: true,
		},
		{
			name: "desktop continuation prefix (English) in title with leading spaces",
			conv: ConversationSummary{ID: "c2-en", Title: `  [Previous desktop conversation summary ("Test")`, Preview: "hello"},
			want: true,
		},
		{
			name: "smoke test reply with only ok",
			conv: ConversationSummary{ID: "c3", Title: "", Preview: "Reply with only: ok"},
			want: true,
		},
		{
			name: "smoke test reply with just the word pong mixed case and whitespace",
			conv: ConversationSummary{ID: "c4", Title: "   ", Preview: "  REPLY WITH JUST THE WORD: PONG \n"},
			want: true,
		},
		{
			name: "smoke test reply ok",
			conv: ConversationSummary{ID: "c5", Title: "", Preview: "Reply ok"},
			want: true,
		},
		{
			name: "non-empty title with reply ok preview is kept",
			conv: ConversationSummary{ID: "c6", Title: "Real conversation", Preview: "Reply ok"},
			want: false,
		},
		{
			name: "normal conversation without title is kept",
			conv: ConversationSummary{ID: "c7", Title: "", Preview: "Fix sidebar filtering"},
			want: false,
		},
		{
			name: "normal conversation with title is kept",
			conv: ConversationSummary{ID: "c8", Title: "Sidebar Cleanup", Preview: "Remove noise entries"},
			want: false,
		},
		{
			name: "untitled bracketed gorev task is hidden",
			conv: ConversationSummary{ID: "c9", Title: "", Preview: "[GOREV] Fix something"},
			want: true,
		},
		{
			name: "titled desktop chat with gorev preview is kept",
			conv: ConversationSummary{ID: "c10", Title: "Sample Project Rate Limit Setting", Preview: "GÖREV: Supabase config"},
			want: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldHideConversation(tc.conv, hidden); got != tc.want {
				t.Fatalf("shouldHideConversation(%+v) = %v, want %v", tc.conv, got, tc.want)
			}
		})
	}
}

func TestFilterListConversationsSQLite(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "conversation_summaries.db")

	origChatLinksFile := chatLinksFile
	origCustomTitlesFile := customTitlesFile
	chatLinksFile = filepath.Join(tmpDir, "chat_links.json")
	customTitlesFile = filepath.Join(tmpDir, "custom_titles.json")
	t.Cleanup(func() {
		chatLinksFile = origChatLinksFile
		customTitlesFile = origCustomTitlesFile
	})

	const linkedShadowID = "shadow-linked-cli-1"
	if err := os.WriteFile(chatLinksFile, []byte(`{"real-1":"`+linkedShadowID+`"}`), 0o600); err != nil {
		t.Fatalf("failed to seed chat links file: %v", err)
	}

	hiddenFromFile := getHiddenCLIConversationIDs()
	if !hiddenFromFile[linkedShadowID] {
		t.Fatalf("expected seeded shadow ID %q in hidden CLI map, got %+v", linkedShadowID, hiddenFromFile)
	}

	schemaAndSeed := `
CREATE TABLE conversation_summaries (
	conversation_id TEXT PRIMARY KEY,
	parent_conversation_id TEXT,
	nesting_depth INTEGER,
	title TEXT,
	preview TEXT,
	step_count INTEGER,
	last_modified_time TEXT,
	workspace_uris TEXT,
	status TEXT,
	source TEXT NOT NULL DEFAULT '',
	app_data_dir TEXT NOT NULL DEFAULT ''
);
INSERT INTO conversation_summaries VALUES
('real-1', '', 0, 'Real Desktop Chat', 'Hello world', 4, '2026-11-24T18:20:00Z', '[]', 'done', '', 'antigravity'),
('smoke-1', '', 0, '', 'Reply with only: ok', 2, '2026-11-24T18:21:00Z', '[]', 'done', '', 'antigravity'),
('smoke-2', '', 0, '  ', 'Reply with just the word: pong', 2, '2026-11-24T18:22:00Z', '[]', 'done', '', 'antigravity'),
('smoke-3', '', 0, '', 'Reply ok', 2, '2026-11-24T18:23:00Z', '[]', 'done', '', 'antigravity'),
('cont-1', '', 0, '', '[Önceki masaüstü sohbetinden devam ediyorsun ("Real Desktop Chat"). Son mesajların özeti:', 3, '2026-11-24T18:24:00Z', '[]', 'done', '', 'antigravity'),
('cont-2', '', 0, '[Önceki masaüstü sohbetinden devam ediyorsun ("Another")', 'Normal preview', 3, '2026-11-24T18:25:00Z', '[]', 'done', '', 'antigravity'),
('cont-3', '', 0, '', '[Previous desktop conversation summary ("Real Desktop Chat"). Recent messages:', 3, '2026-11-24T18:25:15Z', '[]', 'done', '', 'antigravity'),
('cli-src-1', '', 0, '', 'GÖREV (tek): Claude agy task', 3, '2026-11-24T18:25:30Z', '[]', 'done', 'CORTEX_TRAJECTORY_SOURCE_CLI', 'antigravity'),
('cli-dir-1', '', 0, '', 'HEDEF: Another CLI task', 3, '2026-11-24T18:25:45Z', '[]', 'done', '', 'antigravity-cli'),
('real-2', '', 0, '', 'Actual user question', 1, '2026-11-24T18:26:00Z', '[]', 'done', '', 'antigravity'),
('` + escapeSQLString(linkedShadowID) + `', '', 0, 'Shadow Linked Chat', 'Already merged', 5, '2026-11-24T18:27:00Z', '[]', 'done', '', 'antigravity');
`

	cmd := exec.Command(sqlite3Bin, dbPath, schemaAndSeed)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to seed sqlite db: %v (%s)", err, strings.TrimSpace(string(out)))
	}

	origDirs := antigravityDirs
	antigravityDirs = []string{tmpDir}
	t.Cleanup(func() { antigravityDirs = origDirs })

	got := listConversations("", 50, false)
	if len(got) != 2 {
		t.Fatalf("expected 2 conversations, got %d: %+v", len(got), got)
	}
	if got[0].ID != "real-2" || got[1].ID != "real-1" {
		t.Fatalf("unexpected conversation IDs: %+v", got)
	}
	for _, c := range got {
		if c.ID == linkedShadowID {
			t.Fatalf("linked shadow conversation %s should have been filtered out", linkedShadowID)
		}
		if hasDesktopContinuePrefix(strings.TrimSpace(c.Title)) ||
			hasDesktopContinuePrefix(strings.TrimSpace(c.Preview)) {
			t.Fatalf("continuation entry should have been filtered out: %+v", c)
		}
		if strings.TrimSpace(c.Title) == "" && hiddenSmokeTestPrompts[strings.ToLower(strings.TrimSpace(c.Preview))] {
			t.Fatalf("smoke-test entry should have been filtered out: %+v", c)
		}
	}
}

func TestCustomConversationTitles(t *testing.T) {
	tmpDir := t.TempDir()
	origFile := customTitlesFile
	customTitlesFile = filepath.Join(tmpDir, "custom_titles.json")
	defer func() { customTitlesFile = origFile }()

	title, isCustom, err := setCustomTitle("conv-123", "  New   Custom Title  ")
	if err != nil {
		t.Fatalf("setCustomTitle failed: %v", err)
	}
	if !isCustom || title != "New Custom Title" {
		t.Fatalf("unexpected result: title=%q custom=%v", title, isCustom)
	}
	if got := getCustomTitle("conv-123"); got != "New Custom Title" {
		t.Fatalf("expected persisted custom title, got %q", got)
	}

	// Clearing reverts to non-custom
	_, isCustom, err = setCustomTitle("conv-123", "   ")
	if err != nil {
		t.Fatalf("clear custom title failed: %v", err)
	}
	if isCustom {
		t.Fatalf("expected isCustom=false after clearing")
	}
	if got := getCustomTitle("conv-123"); got != "" {
		t.Fatalf("expected empty custom title after clear, got %q", got)
	}
}

func TestStripDesktopContextPrefix(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "English desktop context prefix",
			in:   "[Previous desktop conversation summary (\"My Chat\"). Recent messages:\n- User: hi\n---\nUser's new message:]\n\nFollow up question",
			want: "Follow up question",
		},
		{
			name: "Legacy Turkish desktop context prefix",
			in:   "[Önceki masaüstü sohbetinden devam ediyorsun (\"My Chat\"). Son mesajların özeti:\n- Kullanıcı: selam\n---\nŞimdi kullanıcının yeni mesajı:]\n\nDevam sorusu",
			want: "Devam sorusu",
		},
		{
			name: "Normal message unchanged",
			in:   "  Hello world  ",
			want: "Hello world",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := stripDesktopContextPrefix(tc.in); got != tc.want {
				t.Fatalf("stripDesktopContextPrefix() = %q, want %q", got, tc.want)
			}
		})
	}
}
