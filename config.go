package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	bindHost               = "127.0.0.1"
	defaultPort            = 3847
	defaultChatIdleTimeout = 15 * time.Minute
)

var (
	antigravityDir  string
	antigravityCLI  string
	projectsDir     string
	projectsAppsDir string
	agyBin          string
	sqlite3Bin      string
	dataDir         string

	uploadDir        string
	customTitlesFile string
	chatLinksFile    string
	vapidKeyFile     string
	pushSubsFile     string
	vapidSubject     string
	chatIdleTimeout  time.Duration

	antigravityDirs   []string
	allowedMediaRoots []string
)

func init() {
	initConfig()
}

func initConfig() {
	loadDotEnv(filepath.Join(getProjectRoot(), ".env"))

	home, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(home) == "" {
		home = os.Getenv("HOME")
	}

	antigravityDir = envPathOrDefault("ZEROG_ANTIGRAVITY_DIR", filepath.Join(home, ".gemini", "antigravity"), home)
	antigravityCLI = envPathOrDefault("ZEROG_ANTIGRAVITY_CLI_DIR", filepath.Join(home, ".gemini", "antigravity-cli"), home)
	projectsDir = envPathOrDefault("ZEROG_PROJECTS_ROOT", filepath.Join(home, "projects"), home)
	projectsAppsDir = envPathOrDefault("ZEROG_PROJECTS_DIR", filepath.Join(projectsDir, "apps"), home)

	agyDefault := filepath.Join(home, ".local", "bin", "agy")
	if resolved, err := exec.LookPath("agy"); err == nil && resolved != "" {
		agyDefault = resolved
	}
	agyBin = envPathOrDefault("ZEROG_AGY_BIN", agyDefault, home)

	sqliteDefault := "/usr/bin/sqlite3"
	if resolved, err := exec.LookPath("sqlite3"); err == nil && resolved != "" {
		sqliteDefault = resolved
	}
	sqlite3Bin = envPathOrDefault("ZEROG_SQLITE3_BIN", sqliteDefault, home)

	dataDir = envPathOrDefault("ZEROG_DATA_DIR", filepath.Join(antigravityDir, "scratch"), home)

	uploadDir = filepath.Join(dataDir, "zerog_uploads")
	customTitlesFile = filepath.Join(dataDir, "zerog_custom_titles.json")
	chatLinksFile = filepath.Join(dataDir, "zerog_chat_links.json")
	vapidKeyFile = filepath.Join(dataDir, "zerog_vapid.json")
	pushSubsFile = filepath.Join(dataDir, "zerog_push_subs.json")

	vapidSubject = strings.TrimSpace(os.Getenv("ZEROG_VAPID_SUBJECT"))
	if vapidSubject == "" {
		vapidSubject = "mailto:zerog@example.com"
	}

	chatIdleTimeout = parseChatIdleTimeout(os.Getenv("ZEROG_CHAT_IDLE_TIMEOUT_MINUTES"))

	antigravityDirs = uniquePaths([]string{
		antigravityDir,
		antigravityCLI,
	})

	allowedMediaRoots = uniquePaths([]string{
		antigravityDir,
		antigravityCLI,
		projectsDir,
		projectsAppsDir,
		uploadDir,
	})
}

func loadDotEnv(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if strings.HasPrefix(line, "export ") {
			line = strings.TrimSpace(strings.TrimPrefix(line, "export "))
		}
		idx := strings.IndexByte(line, '=')
		if idx <= 0 {
			continue
		}
		key := strings.TrimSpace(line[:idx])
		val := strings.TrimSpace(line[idx+1:])
		if key == "" {
			continue
		}
		if len(val) >= 2 {
			if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
				val = val[1 : len(val)-1]
			}
		}
		// Never override variables already set in the process environment.
		if _, exists := os.LookupEnv(key); !exists {
			_ = os.Setenv(key, val)
		}
	}
}

func envPathOrDefault(envKey, fallback, home string) string {
	raw := strings.TrimSpace(os.Getenv(envKey))
	if raw == "" {
		return filepath.Clean(fallback)
	}
	return filepath.Clean(expandHomePath(raw, home))
}

func expandHomePath(p, home string) string {
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func uniquePaths(paths []string) []string {
	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		clean := filepath.Clean(strings.TrimSpace(p))
		if clean == "" || clean == "." {
			continue
		}
		if _, ok := seen[clean]; ok {
			continue
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}
	return out
}

func getAllowedMediaPrefixes() []string {
	out := make([]string, 0, len(allowedMediaRoots))
	for _, root := range allowedMediaRoots {
		if root == "" {
			continue
		}
		if !strings.HasSuffix(root, string(os.PathSeparator)) {
			root += string(os.PathSeparator)
		}
		out = append(out, root)
	}
	return out
}

func getPort() int {
	if raw := os.Getenv("PORT"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 && p < 65536 {
			return p
		}
	}
	return defaultPort
}

func getProjectRoot() string {
	if wd, err := os.Getwd(); err == nil {
		if _, err := os.Stat(filepath.Join(wd, "public")); err == nil {
			return wd
		}
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "public")); err == nil {
			return dir
		}
	}
	if wd, err := os.Getwd(); err == nil {
		return wd
	}
	return "."
}

func parseChatIdleTimeout(raw string) time.Duration {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return defaultChatIdleTimeout
	}
	mins, err := strconv.Atoi(raw)
	if err != nil {
		return defaultChatIdleTimeout
	}
	if mins <= 0 {
		return 0
	}
	return time.Duration(mins) * time.Minute
}

func getChatIdleTimeout() time.Duration {
	return chatIdleTimeout
}
