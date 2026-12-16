package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildAttachmentPromptPrefix(t *testing.T) {
	tmp := t.TempDir()

	smallImg := filepath.Join(tmp, "screenshot.jpg")
	const smallImgSize = 120 * 1024
	if err := os.WriteFile(smallImg, make([]byte, smallImgSize), 0o644); err != nil {
		t.Fatalf("write smallImg: %v", err)
	}

	videoFile := filepath.Join(tmp, "demo.mp4")
	const videoFileSize = 500 * 1024
	if err := os.WriteFile(videoFile, make([]byte, videoFileSize), 0o644); err != nil {
		t.Fatalf("write videoFile: %v", err)
	}

	largePDF := filepath.Join(tmp, "manual.pdf")
	const largePDFSize = 3 * 1024 * 1024
	if err := os.WriteFile(largePDF, make([]byte, largePDFSize), 0o644); err != nil {
		t.Fatalf("write largePDF: %v", err)
	}

	t.Run("small image uses normal inspect prefix", func(t *testing.T) {
		got := buildAttachmentPromptPrefix([]validatedAttachment{{Path: smallImg, Size: smallImgSize}})
		if !strings.Contains(got, "inspect: "+smallImg) {
			t.Fatalf("unexpected prefix: %q", got)
		}
		if strings.Contains(got, "do not open these files directly with read_file") {
			t.Fatalf("small image should not trigger heavy guard: %q", got)
		}
	})

	t.Run("video triggers read_file guard", func(t *testing.T) {
		got := buildAttachmentPromptPrefix([]validatedAttachment{{Path: videoFile, Size: videoFileSize}})
		if !strings.Contains(got, "do not open these files directly with read_file") {
			t.Fatalf("expected heavy media guard for video, got %q", got)
		}
		if !strings.Contains(got, videoFile) {
			t.Fatalf("expected video path in prefix, got %q", got)
		}
	})

	t.Run("large file over 2MB triggers read_file guard", func(t *testing.T) {
		got := buildAttachmentPromptPrefix([]validatedAttachment{{Path: largePDF, Size: largePDFSize}})
		if !strings.Contains(got, "do not open these files directly with read_file") || !strings.Contains(got, "3.0 MB") {
			t.Fatalf("expected heavy guard with size for large PDF, got %q", got)
		}
	})

	t.Run("mixed attachments emit both blocks", func(t *testing.T) {
		got := buildAttachmentPromptPrefix([]validatedAttachment{
			{Path: smallImg, Size: smallImgSize},
			{Path: videoFile, Size: videoFileSize},
		})
		if !strings.Contains(got, "inspect: "+smallImg) {
			t.Fatalf("missing safe inspect block: %q", got)
		}
		if !strings.Contains(got, "do not open these files directly with read_file") || !strings.Contains(got, videoFile) {
			t.Fatalf("missing heavy guard block: %q", got)
		}
	})

	t.Run("validateAttachmentPaths returns resolved path and size", func(t *testing.T) {
		origRoots := allowedMediaRoots
		allowedMediaRoots = []string{tmp}
		resetResolvedAllowedRoots()
		t.Cleanup(func() {
			allowedMediaRoots = origRoots
			resetResolvedAllowedRoots()
		})

		got, err := validateAttachmentPaths([]ChatAttachment{
			{Path: smallImg},
			{Path: largePDF},
		})
		if err != nil {
			t.Fatalf("validateAttachmentPaths failed: %v", err)
		}
		if len(got) != 2 {
			t.Fatalf("got %d attachments, want 2", len(got))
		}
		if got[0].Size != smallImgSize || got[1].Size != largePDFSize {
			t.Fatalf("unexpected sizes: %+v", got)
		}
	})
}
