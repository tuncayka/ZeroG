package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"
)

func handleConversationWatch(w http.ResponseWriter, r *http.Request, id string) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	if !isValidConversationID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid conversation ID"})
		return
	}

	transcriptPath, _, found := findTranscriptPaths(id)
	if !found && getConversationMeta(id) == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "Conversation not found"})
		return
	}

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Streaming unsupported"})
		return
	}

	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	_, _ = io.WriteString(w, ": connected\n\n")
	flusher.Flush()

	var lastSize int64 = -1
	var lastModTime time.Time

	if found {
		if info, err := os.Stat(transcriptPath); err == nil {
			lastSize = info.Size()
			lastModTime = info.ModTime()
		}
	}

	pollTicker := time.NewTicker(1200 * time.Millisecond)
	defer pollTicker.Stop()

	keepaliveTicker := time.NewTicker(20 * time.Second)
	defer keepaliveTicker.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return

		case <-keepaliveTicker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()

		case <-pollTicker.C:
			if transcriptPath == "" {
				if p, _, ok := findTranscriptPaths(id); ok {
					transcriptPath = p
				} else {
					continue
				}
			}

			info, err := os.Stat(transcriptPath)
			if err != nil {
				continue
			}

			size := info.Size()
			modTime := info.ModTime()
			if size != lastSize || !modTime.Equal(lastModTime) {
				lastSize = size
				lastModTime = modTime

				payload, err := json.Marshal(map[string]any{
					"id":      id,
					"size":    size,
					"modTime": modTime.UTC().Format(time.RFC3339Nano),
				})
				if err != nil {
					continue
				}
				if _, err := fmt.Fprintf(w, "event: update\ndata: %s\n\n", payload); err != nil {
					return
				}
				flusher.Flush()
			}
		}
	}
}
