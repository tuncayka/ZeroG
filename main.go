package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func writeJSON(w http.ResponseWriter, status int, data any) {
	b, err := json.Marshal(data)
	if err != nil {
		http.Error(w, `{"error":"json encode error"}`, http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

func serveStatic(publicDir string, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	cleanPublic, err := filepath.Abs(publicDir)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	rel := strings.TrimPrefix(r.URL.Path, "/")
	if rel == "" {
		rel = "index.html"
	}

	candidate := filepath.Clean(filepath.Join(cleanPublic, rel))
	sep := string(os.PathSeparator)
	if candidate != cleanPublic && !strings.HasPrefix(candidate, cleanPublic+sep) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}

	target := candidate
	info, err := os.Stat(target)
	if err == nil && info.IsDir() {
		target = filepath.Join(target, "index.html")
		info, err = os.Stat(target)
	}
	if err != nil {
		// SPA fallback to index.html when path has no file extension
		if filepath.Ext(rel) == "" {
			target = filepath.Join(cleanPublic, "index.html")
			info, err = os.Stat(target)
		}
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
	}

	f, err := os.Open(target)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", getMimeType(target))
	if strings.HasSuffix(target, "index.html") || strings.HasSuffix(target, ".js") || strings.HasSuffix(target, ".css") {
		w.Header().Set("Cache-Control", "no-cache")
	} else {
		w.Header().Set("Cache-Control", "public, max-age=300")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func main() {
	port := getPort()
	publicDir := filepath.Join(getProjectRoot(), "public")

	mux := http.NewServeMux()

	// 1. GET /api/health
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":                  true,
			"agyAvailable":        isAgyAvailable(),
			"port":                port,
			"allowedPathPrefixes": getAllowedMediaPrefixes(),
		})
	})

	// 2. GET /api/conversations
	mux.HandleFunc("/api/conversations", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		q := r.URL.Query().Get("q")
		limit := 300
		if rawLimit := r.URL.Query().Get("limit"); rawLimit != "" {
			if n, err := strconv.Atoi(rawLimit); err == nil {
				limit = n
			}
		}
		onlyApps := true
		if rawOnlyApps := strings.TrimSpace(r.URL.Query().Get("onlyApps")); rawOnlyApps != "" {
			lower := strings.ToLower(rawOnlyApps)
			if lower == "0" || lower == "false" || lower == "no" {
				onlyApps = false
			}
		}
		conversations := listConversations(q, limit, onlyApps)
		writeJSON(w, http.StatusOK, map[string]any{"conversations": conversations})
	})

	// 3. GET/PATCH /api/conversations/:id and GET /api/conversations/:id/watch
	mux.HandleFunc("/api/conversations/", func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/api/conversations/")
		if strings.HasSuffix(rest, "/watch") {
			if r.Method != http.MethodGet {
				writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
				return
			}
			rawID := strings.TrimSuffix(rest, "/watch")
			id, err := url.PathUnescape(rawID)
			if err != nil || id == "" || strings.Contains(id, "/") {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid conversation ID"})
				return
			}
			handleConversationWatch(w, r, id)
			return
		}
		id, err := url.PathUnescape(rest)
		if err != nil || id == "" || strings.Contains(id, "/") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid conversation ID"})
			return
		}
		if r.Method == http.MethodPatch {
			var req struct {
				Title string `json:"title"`
			}
			dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
			if err := dec.Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Geçersiz JSON isteği"})
				return
			}
			effectiveTitle, isCustom, err := setCustomTitle(id, req.Title)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{
				"ok":     true,
				"id":     id,
				"title":  effectiveTitle,
				"custom": isCustom,
			})
			return
		}
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		tail := 0
		if rawTail := r.URL.Query().Get("tail"); rawTail != "" {
			if n, err := strconv.Atoi(rawTail); err == nil {
				tail = n
			}
		}
		var before *int
		if rawBefore := r.URL.Query().Get("before"); rawBefore != "" {
			if n, err := strconv.Atoi(rawBefore); err == nil {
				before = &n
			}
		}
		detail, ok := getConversationDetail(id, tail, before)
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "Conversation not found"})
			return
		}
		writeJSON(w, http.StatusOK, detail)
	})

	// 4. GET/HEAD /api/media?path=<absPath>
	mux.HandleFunc("/api/media", handleMedia)

	// 5. GET /api/models
	mux.HandleFunc("/api/models", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		models, err := getModels()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{
				"error":         err.Error(),
				"models":        []ModelInfo{},
				"defaultModel":  "",
				"defaultEffort": "high",
			})
			return
		}
		defaultModel, defaultEffort := detectDefaultModelAndEffort(models)
		writeJSON(w, http.StatusOK, map[string]any{
			"models":        models,
			"defaultModel":  defaultModel,
			"defaultEffort": defaultEffort,
		})
	})

	// 6. GET/POST /api/workspaces
	mux.HandleFunc("/api/workspaces", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, map[string]any{"workspaces": listWorkspaces()})
		case http.MethodPost:
			var req struct {
				Name string `json:"name"`
			}
			dec := json.NewDecoder(io.LimitReader(r.Body, 1<<16))
			if err := dec.Decode(&req); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Geçersiz JSON isteği"})
				return
			}
			ws, status, errMsg := createWorkspace(req.Name)
			if errMsg != "" {
				writeJSON(w, status, map[string]string{"error": errMsg})
				return
			}
			writeJSON(w, status, map[string]any{"workspace": ws})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		}
	})

	// 7. POST /api/chat (detached background job)
	mux.HandleFunc("/api/chat", handleChatStart)

	// 8. GET /api/chat/active?conversationId=<id>
	mux.HandleFunc("/api/chat/active", handleChatActive)

	// 9. GET /api/chat/job/:jobId
	mux.HandleFunc("/api/chat/job/", handleChatJob)

	// 10. POST /api/chat/:id/stop (accepts jobId, conversationId, or desktopSourceId)
	mux.HandleFunc("/api/chat/", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		rest := strings.TrimPrefix(r.URL.Path, "/api/chat/")
		if !strings.HasSuffix(rest, "/stop") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "API route not found"})
			return
		}
		rawID := strings.TrimSuffix(rest, "/stop")
		id, err := url.PathUnescape(rawID)
		if err != nil || id == "" || strings.Contains(id, "/") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid job or conversation ID"})
			return
		}
		stopped := stopChat(id)
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "stopped": stopped})
	})

	// 9. POST /api/upload
	mux.HandleFunc("/api/upload", handleUpload)

	// 10. Git status & diff
	mux.HandleFunc("/api/git/status", handleGitStatus)
	mux.HandleFunc("/api/git/diff", handleGitDiff)

	// 11. PWA Web Push
	mux.HandleFunc("/api/push/vapid-public-key", handlePushVAPIDPublicKey)
	mux.HandleFunc("/api/push/subscribe", handlePushSubscribe)
	mux.HandleFunc("/api/push/unsubscribe", handlePushUnsubscribe)
	mux.HandleFunc("/api/push/test", handlePushTest)

	// 12. Token Usage
	mux.HandleFunc("/api/usage", handleUsage)

	// 12. Project Files, Media & Terminal (Right Panel)
	mux.HandleFunc("/api/files", handleListFiles)
	mux.HandleFunc("/api/file", handleReadFile)
	mux.HandleFunc("/api/project-media", handleProjectMedia)
	mux.HandleFunc("/api/terminal/run", handleTerminalRun)
	mux.HandleFunc("/api/terminal/stream", handleTerminalStream)
	mux.HandleFunc("/api/terminal/active", handleTerminalActive)
	mux.HandleFunc("/api/terminal/input", handleTerminalInput)
	mux.HandleFunc("/api/terminal/stop", handleTerminalStop)

	// Fallback: unknown /api/* -> 404 JSON, else static files from public/
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "API route not found"})
			return
		}
		serveStatic(publicDir, w, r)
	})

	addr := fmt.Sprintf("%s:%d", bindHost, port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		WriteTimeout:      0, // Required for long-running SSE streams
		IdleTimeout:       120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		log.Printf("[antigravity-mobile] listening on http://%s", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		log.Fatalf("[antigravity-mobile] server error: %v", err)
	case sig := <-sigCh:
		log.Printf("[antigravity-mobile] received %s, shutting down...", sig)
		stopAllChats()
		stopAllTerminals()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(ctx)
	}
}
