package main

import (
	"bytes"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxFileReadBytes      = 200 * 1024
	binaryCheckSampleSize = 8 * 1024
	maxProjectMediaDepth  = 4
	maxProjectMediaItems  = 60
)

type FileEntry struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	IsDir bool   `json:"isDir"`
	Size  int64  `json:"size"`
	Kind  string `json:"kind"`
	URL   string `json:"url,omitempty"`
}

type ProjectMediaItem struct {
	Name     string    `json:"name"`
	RelPath  string    `json:"relPath"`
	Path     string    `json:"path"`
	URL      string    `json:"url"`
	MimeType string    `json:"mimeType"`
	Size     int64     `json:"size"`
	Kind     string    `json:"kind"`
	ModTime  string    `json:"modTime"`
	modTime  time.Time `json:"-"`
}

var projectMediaSkipDirs = map[string]bool{
	".git":        true,
	"node_modules": true,
	".build":      true,
	"build":       true,
	"Pods":        true,
	"DerivedData": true,
	"dist":        true,
	".next":       true,
	".venv":       true,
	"__pycache__": true,
}

var codeFileExts = map[string]bool{
	".go":           true,
	".js":           true,
	".mjs":          true,
	".cjs":          true,
	".ts":           true,
	".tsx":          true,
	".jsx":          true,
	".py":           true,
	".rb":           true,
	".rs":           true,
	".swift":        true,
	".kt":           true,
	".kts":          true,
	".java":         true,
	".c":            true,
	".h":            true,
	".cpp":          true,
	".hpp":          true,
	".cc":           true,
	".cs":           true,
	".php":          true,
	".sh":           true,
	".zsh":          true,
	".bash":         true,
	".fish":         true,
	".json":         true,
	".yaml":         true,
	".yml":          true,
	".toml":         true,
	".xml":          true,
	".css":          true,
	".scss":         true,
	".less":         true,
	".sql":          true,
	".graphql":      true,
	".gql":          true,
	".vue":          true,
	".svelte":       true,
	".dart":         true,
	".lua":          true,
	".r":            true,
	".m":            true,
	".mm":           true,
	".pl":           true,
	".ex":           true,
	".exs":          true,
	".erl":          true,
	".hs":           true,
	".scala":        true,
	".clj":          true,
	".tf":           true,
	".hcl":          true,
	".proto":        true,
	".env":          true,
	".ini":          true,
	".conf":         true,
	".cfg":          true,
	".gitignore":    true,
	".dockerignore": true,
	".editorconfig": true,
	".txt":          true,
	".log":          true,
	".csv":          true,
	".plist":        true,
	".xcconfig":     true,
	".pbxproj":      true,
	".gradle":       true,
	".lock":         true,
	".sum":          true,
	".mod":          true,
}

var codeBaseNames = map[string]bool{
	"Makefile":     true,
	"Dockerfile":   true,
	"Procfile":     true,
	"Gemfile":      true,
	"Podfile":      true,
	"Rakefile":     true,
	"Vagrantfile":  true,
	"Justfile":     true,
	"Brewfile":     true,
	"LICENSE":      true,
	"README":       true,
	"CHANGELOG":    true,
	".gitignore":   true,
	".env":         true,
	".env.example": true,
	".env.local":   true,
}

func classifyFileKind(name string, isDir bool) string {
	if isDir {
		return "dir"
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch ext {
	case ".mp4", ".mov", ".m4v", ".webm":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".svg", ".ico":
		return "image"
	case ".md", ".mdx":
		return "markdown"
	case ".html", ".htm":
		return "html"
	}
	if codeFileExts[ext] || codeBaseNames[name] {
		return "code"
	}
	return "file"
}

func resolvePathInWorkspace(ws, rawRel string, allowEmpty bool) (realTarget string, cleanRel string, status int, errMsg string) {
	rel := strings.TrimSpace(rawRel)
	if rel == "" || rel == "." {
		if !allowEmpty {
			return "", "", http.StatusBadRequest, "Missing path parameter"
		}
		return ws, "", http.StatusOK, ""
	}

	if strings.Contains(rel, "\x00") || strings.Contains(rel, "..") || filepath.IsAbs(rel) || strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "\\") {
		return "", "", http.StatusForbidden, "Forbidden: invalid path"
	}

	cleaned := filepath.Clean(rel)
	if cleaned == "." {
		if !allowEmpty {
			return "", "", http.StatusBadRequest, "Missing path parameter"
		}
		return ws, "", http.StatusOK, ""
	}
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", "", http.StatusForbidden, "Forbidden: path escapes workspace"
	}

	candidate := filepath.Clean(filepath.Join(ws, cleaned))
	sep := string(os.PathSeparator)
	if candidate != ws && !strings.HasPrefix(candidate, ws+sep) {
		return "", "", http.StatusForbidden, "Forbidden: path outside workspace"
	}

	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", http.StatusNotFound, "Path not found"
		}
		return "", "", http.StatusForbidden, "Forbidden: invalid path"
	}
	resolved = filepath.Clean(resolved)
	if resolved != ws && !strings.HasPrefix(resolved, ws+sep) {
		return "", "", http.StatusForbidden, "Forbidden: symlink escapes workspace"
	}

	return resolved, filepath.ToSlash(cleaned), http.StatusOK, ""
}

func handleListFiles(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	ws, ok := validateGitWorkspace(r.URL.Query().Get("workspace"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	targetDir, relPath, status, errMsg := resolvePathInWorkspace(ws, r.URL.Query().Get("path"), true)
	if errMsg != "" {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	info, err := os.Stat(targetDir)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Directory not found"})
			return
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
		return
	}
	if !info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Path is not a directory"})
		return
	}

	dirEntries, err := os.ReadDir(targetDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read directory"})
		return
	}

	entries := make([]FileEntry, 0, len(dirEntries))
	for _, de := range dirEntries {
		name := de.Name()
		if name == ".DS_Store" {
			continue
		}

		absEntry := filepath.Join(targetDir, name)
		isDir := de.IsDir()
		var size int64

		if de.Type()&os.ModeSymlink != 0 {
			if st, err := os.Stat(absEntry); err == nil {
				isDir = st.IsDir()
				if !isDir {
					size = st.Size()
				}
			}
		} else if !isDir {
			if st, err := de.Info(); err == nil {
				size = st.Size()
			}
		}

		relEntry := name
		if relPath != "" {
			relEntry = relPath + "/" + name
		}

		entry := FileEntry{
			Name:  name,
			Path:  relEntry,
			IsDir: isDir,
			Size:  size,
			Kind:  classifyFileKind(name, isDir),
		}
		if !isDir {
			entry.URL = "/api/media?path=" + url.QueryEscape(absEntry)
		}
		entries = append(entries, entry)
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].IsDir != entries[j].IsDir {
			return entries[i].IsDir
		}
		li := strings.ToLower(entries[i].Name)
		lj := strings.ToLower(entries[j].Name)
		if li != lj {
			return li < lj
		}
		return entries[i].Name < entries[j].Name
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"workspace": ws,
		"path":      relPath,
		"entries":   entries,
	})
}

func handleReadFile(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	ws, ok := validateGitWorkspace(r.URL.Query().Get("workspace"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	realTarget, relPath, status, errMsg := resolvePathInWorkspace(ws, r.URL.Query().Get("path"), false)
	if errMsg != "" {
		writeJSON(w, status, map[string]string{"error": errMsg})
		return
	}

	f, err := os.Open(realTarget)
	if err != nil {
		if os.IsNotExist(err) {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "File not found"})
			return
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to stat file"})
		return
	}
	if info.IsDir() {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Path is a directory"})
		return
	}

	data, err := io.ReadAll(io.LimitReader(f, maxFileReadBytes+1))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read file"})
		return
	}

	truncated := false
	if len(data) > maxFileReadBytes {
		data = data[:maxFileReadBytes]
		truncated = true
	}

	sample := data
	if len(sample) > binaryCheckSampleSize {
		sample = sample[:binaryCheckSampleSize]
	}
	isBinary := bytes.IndexByte(sample, 0) >= 0

	content := ""
	if !isBinary {
		if truncated {
			// Trim trailing incomplete UTF-8 sequence at the cut boundary.
			cut := len(data)
			for cut > 0 && cut > len(data)-utf8.UTFMax && !utf8.RuneStart(data[cut-1]) {
				cut--
			}
			if cut > 0 {
				if r, size := utf8.DecodeRune(data[cut-1:]); r == utf8.RuneError && size == 1 {
					cut--
				}
			}
			data = data[:cut]
		}
		content = string(data)
	} else {
		truncated = false
	}

	name := filepath.Base(realTarget)
	writeJSON(w, http.StatusOK, map[string]any{
		"path":      relPath,
		"name":      name,
		"size":      info.Size(),
		"binary":    isBinary,
		"truncated": truncated,
		"content":   content,
		"url":       "/api/media?path=" + url.QueryEscape(realTarget),
		"kind":      classifyFileKind(name, false),
	})
}

func classifyProjectMediaKind(name string) (string, bool) {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".mp4", ".mov", ".m4v", ".webm":
		return "video", true
	case ".png", ".jpg", ".jpeg", ".webp", ".gif":
		return "image", true
	default:
		return "", false
	}
}

func handleProjectMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	ws, ok := validateGitWorkspace(r.URL.Query().Get("workspace"))
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: workspace must be an existing directory inside the configured projects directory"})
		return
	}

	items := make([]ProjectMediaItem, 0, 32)
	_ = filepath.WalkDir(ws, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			if d != nil && d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		rel, err := filepath.Rel(ws, path)
		if err != nil {
			return nil
		}
		if rel == "." {
			return nil
		}

		slashRel := filepath.ToSlash(rel)
		depth := strings.Count(slashRel, "/") + 1

		if d.IsDir() {
			name := d.Name()
			if projectMediaSkipDirs[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			if depth > maxProjectMediaDepth {
				return filepath.SkipDir
			}
			return nil
		}

		kind, supported := classifyProjectMediaKind(d.Name())
		if !supported {
			return nil
		}

		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}

		modTime := info.ModTime()
		items = append(items, ProjectMediaItem{
			Name:     d.Name(),
			RelPath:  slashRel,
			Path:     path,
			URL:      "/api/media?path=" + url.QueryEscape(path),
			MimeType: getMimeType(path),
			Size:     info.Size(),
			Kind:     kind,
			ModTime:  modTime.UTC().Format(time.RFC3339),
			modTime:  modTime,
		})
		return nil
	})

	sort.Slice(items, func(i, j int) bool {
		if !items[i].modTime.Equal(items[j].modTime) {
			return items[i].modTime.After(items[j].modTime)
		}
		return items[i].RelPath < items[j].RelPath
	})

	if len(items) > maxProjectMediaItems {
		items = items[:maxProjectMediaItems]
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"items": items,
	})
}
