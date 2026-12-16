package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxUploadSize = 25 << 20 // 25 MB
)

func sanitizeUploadFilename(raw string) string {
	base := filepath.Base(strings.TrimSpace(raw))
	if base == "" || base == "." || base == "/" || base == string(os.PathSeparator) {
		return "upload.bin"
	}

	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)

	cleanPart := func(s string) string {
		var b strings.Builder
		b.Grow(len(s))
		for _, r := range s {
			if (r >= 'a' && r <= 'z') ||
				(r >= 'A' && r <= 'Z') ||
				(r >= '0' && r <= '9') ||
				r == '.' || r == '_' || r == '-' {
				b.WriteRune(r)
			} else {
				b.WriteByte('_')
			}
		}
		return b.String()
	}

	safeStem := strings.Trim(cleanPart(stem), "._-")
	safeExt := cleanPart(ext)
	if len(safeExt) > 16 {
		safeExt = safeExt[:16]
	}
	if safeStem == "" {
		safeStem = "file"
	}
	if len(safeStem) > 80 {
		safeStem = safeStem[:80]
	}

	return safeStem + safeExt
}

func detectUploadMime(filename string, headerBuf []byte) string {
	detected := ""
	if len(headerBuf) > 0 {
		detected = http.DetectContentType(headerBuf)
	}
	extMime := getMimeType(filename)
	if extMime != "application/octet-stream" {
		if detected == "" || detected == "application/octet-stream" || strings.HasPrefix(detected, "text/plain") {
			return extMime
		}
	}
	if detected != "" {
		return detected
	}
	return extMime
}

func handleUpload(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}

	// Allow 25MB file + 1MB multipart overhead
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadSize+(1<<20))

	if err := r.ParseMultipartForm(8 << 20); err != nil {
		log.Printf("[upload] ParseMultipartForm error: %v", err)
		if strings.Contains(strings.ToLower(err.Error()), "too large") {
			writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "File exceeds 25MB limit"})
			return
		}
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid multipart form data"})
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}

	src, header, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing 'file' field"})
		return
	}
	defer src.Close()

	origName := filepath.Base(strings.TrimSpace(header.Filename))
	if origName == "" || origName == "." || origName == "/" {
		origName = "upload.bin"
	}
	safeName := sanitizeUploadFilename(origName)

	if err := os.MkdirAll(uploadDir, 0755); err != nil {
		log.Printf("[upload] MkdirAll(%s) error: %v", uploadDir, err)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to prepare upload directory"})
		return
	}

	targetName := fmt.Sprintf("%d_%s", time.Now().UnixMilli(), safeName)
	absPath := filepath.Join(uploadDir, targetName)
	if _, err := os.Stat(absPath); err == nil {
		var rnd [4]byte
		_, _ = rand.Read(rnd[:])
		targetName = fmt.Sprintf("%d_%s_%s", time.Now().UnixMilli(), hex.EncodeToString(rnd[:]), safeName)
		absPath = filepath.Join(uploadDir, targetName)
	}

	dst, err := os.OpenFile(absPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0644)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to create upload file"})
		return
	}

	// Read first 512 bytes for MIME sniffing
	sniffBuf := make([]byte, 512)
	nSniff, sniffErr := io.ReadFull(src, sniffBuf)
	if sniffErr != nil && sniffErr != io.EOF && sniffErr != io.ErrUnexpectedEOF {
		_ = dst.Close()
		_ = os.Remove(absPath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to read upload"})
		return
	}
	sniffBuf = sniffBuf[:nSniff]

	var totalWritten int64
	if nSniff > 0 {
		wn, werr := dst.Write(sniffBuf)
		if werr != nil {
			_ = dst.Close()
			_ = os.Remove(absPath)
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to write upload"})
			return
		}
		totalWritten += int64(wn)
	}

	remainingLimit := int64(maxUploadSize) - totalWritten + 1
	copied, copyErr := io.Copy(dst, io.LimitReader(src, remainingLimit))
	totalWritten += copied

	closeErr := dst.Close()
	if copyErr != nil || closeErr != nil {
		_ = os.Remove(absPath)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to save upload"})
		return
	}

	if totalWritten > maxUploadSize {
		_ = os.Remove(absPath)
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "File exceeds 25MB limit"})
		return
	}

	detectedMime := detectUploadMime(origName, sniffBuf)

	// On macOS, convert uploaded HEIC/HEIF photos to compact 1600px JPEG via built-in `sips`
	// so they preview everywhere and stay tiny inside Antigravity's 24MB inline media budget.
	if convertedPath, convertedName, convertedOrig, convertedSize, ok := maybeConvertHEICToJPEG(absPath, targetName, origName); ok {
		absPath = convertedPath
		targetName = convertedName
		origName = convertedOrig
		totalWritten = convertedSize
		detectedMime = "image/jpeg"
	}

	log.Printf("[upload] saved %s (%d bytes, %s)", targetName, totalWritten, detectedMime)

	writeJSON(w, http.StatusCreated, map[string]any{
		"path":     absPath,
		"url":      "/api/media?path=" + url.QueryEscape(absPath),
		"name":     origName,
		"mimeType": detectedMime,
		"size":     totalWritten,
	})
}

func maybeConvertHEICToJPEG(srcPath, targetName, origName string) (string, string, string, int64, bool) {
	ext := strings.ToLower(filepath.Ext(srcPath))
	if ext != ".heic" && ext != ".heif" {
		return "", "", "", 0, false
	}

	sipsBin, err := exec.LookPath("sips")
	if err != nil || sipsBin == "" {
		if info, statErr := os.Stat("/usr/bin/sips"); statErr == nil && !info.IsDir() {
			sipsBin = "/usr/bin/sips"
		} else {
			return "", "", "", 0, false
		}
	}

	dstPath := strings.TrimSuffix(srcPath, filepath.Ext(srcPath)) + ".jpg"
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, sipsBin, "-s", "format", "jpeg", "-s", "formatOptions", "82", "-Z", "1600", srcPath, "--out", dstPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		log.Printf("[upload] sips HEIC->JPEG failed (%v): %s", err, strings.TrimSpace(string(out)))
		_ = os.Remove(dstPath)
		return "", "", "", 0, false
	}

	info, err := os.Stat(dstPath)
	if err != nil || info.Size() <= 0 {
		_ = os.Remove(dstPath)
		return "", "", "", 0, false
	}

	_ = os.Remove(srcPath)
	newTarget := strings.TrimSuffix(targetName, filepath.Ext(targetName)) + ".jpg"
	newOrig := strings.TrimSuffix(origName, filepath.Ext(origName)) + ".jpg"
	log.Printf("[upload] converted HEIC -> JPEG: %s (%d bytes)", newTarget, info.Size())
	return dstPath, newTarget, newOrig, info.Size(), true
}
