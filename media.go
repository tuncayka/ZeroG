package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

var (
	resolvedRootsMu   sync.RWMutex
	resolvedRootsInit bool
	resolvedRoots     []string
)

func getResolvedAllowedRoots() []string {
	resolvedRootsMu.RLock()
	if resolvedRootsInit {
		out := resolvedRoots
		resolvedRootsMu.RUnlock()
		return out
	}
	resolvedRootsMu.RUnlock()

	resolvedRootsMu.Lock()
	defer resolvedRootsMu.Unlock()
	if resolvedRootsInit {
		return resolvedRoots
	}
	resolvedRoots = make([]string, 0, len(allowedMediaRoots))
	for _, root := range allowedMediaRoots {
		if real, err := filepath.EvalSymlinks(root); err == nil {
			resolvedRoots = append(resolvedRoots, filepath.Clean(real))
		} else if abs, err := filepath.Abs(root); err == nil {
			resolvedRoots = append(resolvedRoots, filepath.Clean(abs))
		}
	}
	resolvedRootsInit = true
	return resolvedRoots
}

func resetResolvedAllowedRoots() {
	resolvedRootsMu.Lock()
	resolvedRootsInit = false
	resolvedRoots = nil
	resolvedRootsMu.Unlock()
}

func isBlockedMediaFile(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	if base == ".env" || strings.HasPrefix(base, ".env.") {
		return true
	}
	switch base {
	case "zerog_vapid.json", "zerog_push_subs.json":
		return true
	}
	return false
}

func getMimeType(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".mp4", ".m4v":
		return "video/mp4"
	case ".webm":
		return "video/webm"
	case ".mov":
		return "video/quicktime"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".heic":
		return "image/heic"
	case ".heif":
		return "image/heif"
	case ".svg":
		return "image/svg+xml"
	case ".ico":
		return "image/x-icon"
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a":
		return "audio/mp4"
	case ".ogg":
		return "audio/ogg"
	case ".html", ".htm":
		return "text/html; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".js", ".mjs":
		return "application/javascript; charset=utf-8"
	case ".json":
		return "application/json; charset=utf-8"
	case ".webmanifest":
		return "application/manifest+json; charset=utf-8"
	case ".md":
		return "text/markdown; charset=utf-8"
	case ".txt":
		return "text/plain; charset=utf-8"
	case ".pdf":
		return "application/pdf"
	default:
		return "application/octet-stream"
	}
}

func getArtifactKind(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".mp4", ".m4v", ".webm", ".mov":
		return "video"
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".heic", ".heif":
		return "image"
	case ".md":
		return "markdown"
	case ".html", ".htm":
		return "html"
	default:
		return "file"
	}
}

func isSupportedArtifactExt(filePath string) bool {
	return getArtifactKind(filePath) != "file"
}

func isLexicalPathUnderAllowedRoots(requestedPath string) bool {
	if !filepath.IsAbs(requestedPath) {
		return false
	}
	cleanTarget := filepath.Clean(requestedPath)
	for _, root := range allowedMediaRoots {
		cleanRoot := filepath.Clean(root)
		if rel, err := filepath.Rel(cleanRoot, cleanTarget); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	for _, root := range getResolvedAllowedRoots() {
		if rel, err := filepath.Rel(root, cleanTarget); err == nil && filepath.IsLocal(rel) {
			return true
		}
	}
	return false
}

func findAllowedMediaRoot(realTarget string) (string, string, bool) {
	cleanTarget := filepath.Clean(realTarget)
	for _, root := range getResolvedAllowedRoots() {
		rel, err := filepath.Rel(root, cleanTarget)
		if err == nil && rel != "." && filepath.IsLocal(rel) {
			return root, rel, true
		}
	}
	return "", "", false
}

func isPathWithinAllowedRoots(realTarget string) bool {
	_, _, ok := findAllowedMediaRoot(realTarget)
	return ok
}

func handleMedia(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	requestedPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if requestedPath == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing path parameter"})
		return
	}

	if !isLexicalPathUnderAllowedRoots(requestedPath) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: path outside allowed directories"})
		return
	}

	realTarget, err := filepath.EvalSymlinks(filepath.Clean(requestedPath))
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: invalid path"})
		return
	}

	rootDir, relPath, ok := findAllowedMediaRoot(realTarget)
	if !ok {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: path outside allowed directories"})
		return
	}

	if isBlockedMediaFile(realTarget) || isBlockedMediaFile(requestedPath) {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: sensitive file"})
		return
	}

	root, err := os.OpenRoot(rootDir)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
		return
	}
	defer root.Close()

	file, err := root.Open(relPath)
	if err != nil {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden"})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "Forbidden: not a regular file"})
		return
	}

	w.Header().Set("Content-Type", getMimeType(realTarget))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	switch strings.ToLower(filepath.Ext(realTarget)) {
	case ".html", ".htm", ".svg":
		w.Header().Set("Content-Security-Policy", "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'")
	}
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, max-age=60")

	// http.ServeContent natively handles Range, 206 Partial Content, 416, and HEAD for iOS Safari <video>.
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}
