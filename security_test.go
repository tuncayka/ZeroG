package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSecurityMiddlewareHostValidation(t *testing.T) {
	okHandler := securityMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	allowed := []string{
		"127.0.0.1",
		"127.0.0.1:3847",
		"localhost",
		"localhost:3847",
		"LOCALHOST:3847",
		"[::1]",
		"[::1]:3847",
		"device.tailnet.ts.net",
		"device.tailnet.ts.net:443",
		"My-Host.Example-Tailnet.ts.net",
	}
	for _, host := range allowed {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3847/api/health", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Errorf("Host %q: got status %d, want 200", host, rec.Code)
		}
	}

	rejected := []string{
		"",
		"evil.example",
		"evil.example:3847",
		"evil.ts.net.attacker.example",
		"127.0.0.1.evil.example",
		".ts.net",
		"bad..host.ts.net",
		"127.0.0.1:notaport",
		"localhost:3847/path",
		"user@localhost:3847",
	}
	for _, host := range rejected {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3847/api/health", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		okHandler.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Host %q: got status %d, want 403", host, rec.Code)
		}
	}
}

func TestSecurityMiddlewareCSRFAndOrigin(t *testing.T) {
	okHandler := securityMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	cases := []struct {
		name         string
		method       string
		path         string
		host         string
		origin       string
		secFetchSite string
		contentType  string
		body         string
		wantStatus   int
	}{
		{
			name:         "cross-site POST blocked",
			method:       http.MethodPost,
			path:         "/api/chat",
			host:         "127.0.0.1:3847",
			secFetchSite: "cross-site",
			contentType:  "application/json",
			body:         `{"prompt":"hi"}`,
			wantStatus:   http.StatusForbidden,
		},
		{
			name:         "cross-site PATCH blocked",
			method:       http.MethodPatch,
			path:         "/api/conversations/abc",
			host:         "127.0.0.1:3847",
			secFetchSite: "Cross-Site",
			contentType:  "application/json",
			body:         `{"title":"x"}`,
			wantStatus:   http.StatusForbidden,
		},
		{
			name:         "cross-site GET allowed",
			method:       http.MethodGet,
			path:         "/api/health",
			host:         "127.0.0.1:3847",
			secFetchSite: "cross-site",
			wantStatus:   http.StatusOK,
		},
		{
			name:        "mismatched Origin blocked",
			method:      http.MethodPost,
			path:        "/api/chat",
			host:        "127.0.0.1:3847",
			origin:      "https://attacker.example",
			contentType: "application/json",
			body:        `{"prompt":"hi"}`,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "mismatched Origin port blocked",
			method:      http.MethodPost,
			path:        "/api/chat",
			host:        "127.0.0.1:3847",
			origin:      "http://127.0.0.1:9999",
			contentType: "application/json",
			body:        `{"prompt":"hi"}`,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "null Origin blocked",
			method:      http.MethodPost,
			path:        "/api/chat",
			host:        "127.0.0.1:3847",
			origin:      "null",
			contentType: "application/json",
			body:        `{"prompt":"hi"}`,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:         "same-origin localhost POST allowed",
			method:       http.MethodPost,
			path:         "/api/chat",
			host:         "127.0.0.1:3847",
			origin:       "http://127.0.0.1:3847",
			secFetchSite: "same-origin",
			contentType:  "application/json; charset=utf-8",
			body:         `{"prompt":"hi"}`,
			wantStatus:   http.StatusOK,
		},
		{
			name:        "ts.net default port omission allowed",
			method:      http.MethodPost,
			path:        "/api/workspaces",
			host:        "device.tailnet.ts.net",
			origin:      "https://device.tailnet.ts.net:443",
			contentType: "Application/JSON",
			body:        `{"name":"demo"}`,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "IPv6 loopback matching Origin allowed",
			method:      http.MethodPost,
			path:        "/api/workspaces",
			host:        "[::1]:3847",
			origin:      "http://[::1]:3847",
			contentType: "application/json",
			body:        `{"name":"demo"}`,
			wantStatus:  http.StatusOK,
		},
		{
			name:        "text/plain CSRF rejected with 415",
			method:      http.MethodPost,
			path:        "/api/terminal/run",
			host:        "127.0.0.1:3847",
			contentType: "text/plain",
			body:        `{"command":"id"}`,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:        "form-urlencoded CSRF rejected with 415",
			method:      http.MethodPost,
			path:        "/api/workspaces",
			host:        "127.0.0.1:3847",
			contentType: "application/x-www-form-urlencoded",
			body:        `name=demo`,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:        "missing Content-Type on JSON route rejected with 415",
			method:      http.MethodPost,
			path:        "/api/chat",
			host:        "127.0.0.1:3847",
			body:        `{"prompt":"hi"}`,
			wantStatus:  http.StatusUnsupportedMediaType,
		},
		{
			name:        "multipart upload allowed on /api/upload",
			method:      http.MethodPost,
			path:        "/api/upload",
			host:        "127.0.0.1:3847",
			origin:      "http://127.0.0.1:3847",
			contentType: "multipart/form-data; boundary=----ZeroGTest",
			body:        "--boundary--",
			wantStatus:  http.StatusOK,
		},
		{
			name:       "bodyless /api/push/test allowed without Content-Type",
			method:     http.MethodPost,
			path:       "/api/push/test",
			host:       "127.0.0.1:3847",
			origin:     "http://127.0.0.1:3847",
			wantStatus: http.StatusOK,
		},
		{
			name:       "bodyless /api/chat/:id/stop allowed without Content-Type",
			method:     http.MethodPost,
			path:       "/api/chat/job123/stop",
			host:       "127.0.0.1:3847",
			origin:     "http://127.0.0.1:3847",
			wantStatus: http.StatusOK,
		},
		{
			name:        "/api/push/test rejects text/plain Content-Type",
			method:      http.MethodPost,
			path:        "/api/push/test",
			host:        "127.0.0.1:3847",
			contentType: "text/plain",
			body:        "x",
			wantStatus:  http.StatusUnsupportedMediaType,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var bodyReader *strings.Reader
			if tc.body != "" {
				bodyReader = strings.NewReader(tc.body)
			} else {
				bodyReader = strings.NewReader("")
			}
			req := httptest.NewRequest(tc.method, "http://127.0.0.1:3847"+tc.path, bodyReader)
			req.Host = tc.host
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.secFetchSite != "" {
				req.Header.Set("Sec-Fetch-Site", tc.secFetchSite)
			}
			if tc.contentType != "" {
				req.Header.Set("Content-Type", tc.contentType)
			}
			rec := httptest.NewRecorder()
			okHandler.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Errorf("got status %d, want %d (body=%s)", rec.Code, tc.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestHandleMediaSecurity(t *testing.T) {
	tmpRoot := t.TempDir()
	origRoots := allowedMediaRoots
	allowedMediaRoots = []string{tmpRoot}
	resetResolvedAllowedRoots()
	t.Cleanup(func() {
		allowedMediaRoots = origRoots
		resetResolvedAllowedRoots()
	})

	const wantCSP = "sandbox; default-src 'none'; img-src 'self' data:; style-src 'unsafe-inline'"

	// Create test files inside allowed root
	files := map[string]string{
		"page.html":             "<html><body><script>alert(1)</script></body></html>",
		"doc.htm":               "<html><body>hi</body></html>",
		"icon.svg":              `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`,
		"note.txt":              "hello world",
		".env":                  "SECRET=123",
		".env.local":            "SECRET=456",
		"zerog_vapid.json":      `{"privateKey":"secret"}`,
		"zerog_push_subs.json":  `[]`,
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(tmpRoot, name), []byte(content), 0600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	// HTML, HTM, SVG must have nosniff and sandbox CSP
	for _, name := range []string{"page.html", "doc.htm", "icon.svg"} {
		target := filepath.Join(tmpRoot, name)
		req := httptest.NewRequest(http.MethodGet, "/api/media?path="+url.QueryEscape(target), nil)
		rec := httptest.NewRecorder()
		handleMedia(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: got status %d, want 200", name, rec.Code)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s: X-Content-Type-Options = %q, want nosniff", name, got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != wantCSP {
			t.Errorf("%s: CSP = %q, want %q", name, got, wantCSP)
		}
	}

	// Plain text has nosniff and no sandbox CSP
	{
		target := filepath.Join(tmpRoot, "note.txt")
		req := httptest.NewRequest(http.MethodGet, "/api/media?path="+url.QueryEscape(target), nil)
		rec := httptest.NewRecorder()
		handleMedia(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("note.txt: got status %d, want 200", rec.Code)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("note.txt: X-Content-Type-Options = %q, want nosniff", got)
		}
		if got := rec.Header().Get("Content-Security-Policy"); got != "" {
			t.Errorf("note.txt: unexpected CSP = %q", got)
		}
	}

	// Sensitive files must be blocked with 403 even inside allowed root
	for _, name := range []string{".env", ".env.local", "zerog_vapid.json", "zerog_push_subs.json"} {
		target := filepath.Join(tmpRoot, name)
		req := httptest.NewRequest(http.MethodGet, "/api/media?path="+url.QueryEscape(target), nil)
		rec := httptest.NewRecorder()
		handleMedia(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("sensitive file %s: got status %d, want 403", name, rec.Code)
		}
	}

	// Nonexistent paths (both inside and outside allowed roots) must return 403 (no existence oracle)
	outsideDir := t.TempDir()
	nonexistentPaths := []string{
		filepath.Join(tmpRoot, "does-not-exist.txt"),
		filepath.Join(outsideDir, "does-not-exist.txt"),
		"/etc/nonexistent-zerog-probe",
	}
	for _, p := range nonexistentPaths {
		req := httptest.NewRequest(http.MethodGet, "/api/media?path="+url.QueryEscape(p), nil)
		rec := httptest.NewRecorder()
		handleMedia(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("nonexistent path %q: got status %d, want 403", p, rec.Code)
		}
	}
}

func TestAllowedMediaRootsUsesUploadDirNotDataDir(t *testing.T) {
	// Ensure config.go registers uploadDir rather than dataDir in allowedMediaRoots.
	hasUpload := false
	for _, root := range allowedMediaRoots {
		if root == uploadDir {
			hasUpload = true
		}
		if root == dataDir && dataDir != antigravityDir && dataDir != antigravityCLI && dataDir != projectsDir && dataDir != projectsAppsDir {
			t.Errorf("dataDir (%q) must not be directly included in allowedMediaRoots", dataDir)
		}
	}
	if !hasUpload {
		t.Errorf("uploadDir (%q) not found in allowedMediaRoots: %v", uploadDir, allowedMediaRoots)
	}
}

func TestResolveChatCwdContainment(t *testing.T) {
	appsDir := t.TempDir()
	outsideDir := t.TempDir()
	insideApp := filepath.Join(appsDir, "demo-app")
	if err := os.MkdirAll(insideApp, 0755); err != nil {
		t.Fatalf("mkdir insideApp: %v", err)
	}
	escapeLink := filepath.Join(appsDir, "escape-link")
	if err := os.Symlink(outsideDir, escapeLink); err != nil {
		t.Fatalf("symlink escapeLink: %v", err)
	}

	origAppsDir := projectsAppsDir
	projectsAppsDir = appsDir
	t.Cleanup(func() {
		projectsAppsDir = origAppsDir
	})

	realApps, err := filepath.EvalSymlinks(appsDir)
	if err != nil {
		t.Fatalf("EvalSymlinks appsDir: %v", err)
	}
	realInside, err := filepath.EvalSymlinks(insideApp)
	if err != nil {
		t.Fatalf("EvalSymlinks insideApp: %v", err)
	}

	// Valid subdir inside projectsAppsDir is accepted
	if got := resolveChatCwd(insideApp, ""); got != realInside {
		t.Errorf("insideApp: got %q, want %q", got, realInside)
	}

	// Outside dir falls back to projectsAppsDir
	if got := resolveChatCwd(outsideDir, ""); got != realApps {
		t.Errorf("outsideDir: got %q, want fallback %q", got, realApps)
	}

	// Root "/" falls back to projectsAppsDir
	if got := resolveChatCwd("/", ""); got != realApps {
		t.Errorf("root '/': got %q, want fallback %q", got, realApps)
	}

	// Symlink escaping projectsAppsDir falls back to projectsAppsDir
	if got := resolveChatCwd(escapeLink, ""); got != realApps {
		t.Errorf("escapeLink: got %q, want fallback %q", got, realApps)
	}

	// Empty workspace falls back to projectsAppsDir
	if got := resolveChatCwd("", ""); got != realApps {
		t.Errorf("empty workspace: got %q, want fallback %q", got, realApps)
	}
}

func TestPushSubscribeSSRFRejection(t *testing.T) {
	tmpDir := t.TempDir()
	origSubsFile := pushSubsFile
	pushSubsFile = filepath.Join(tmpDir, "zerog_push_subs.json")
	t.Cleanup(func() {
		pushSubsFile = origSubsFile
	})

	validP256dh := base64.RawURLEncoding.EncodeToString(make([]byte, 65))
	validAuth := base64.RawURLEncoding.EncodeToString(make([]byte, 16))

	blockedEndpoints := []string{
		"http://fcm.googleapis.com/fcm/send/abc",
		"http://127.0.0.1:3847/api/health",
		"https://127.0.0.1/push",
		"https://[::1]/push",
		"https://localhost/push",
		"https://sub.localhost/push",
		"https://10.0.0.1/push",
		"https://172.16.0.1/push",
		"https://192.168.1.1/push",
		"https://169.254.169.254/latest/meta-data/",
		"https://0.0.0.0/push",
		"https://224.0.0.1/push",
		"https://100.64.0.1/push",
		"ftp://example.com/push",
		"https://user:pass@93.184.216.34/push",
	}

	for _, ep := range blockedEndpoints {
		payload, _ := json.Marshal(PushSubscription{
			Endpoint: ep,
			Keys: PushSubscriptionKeys{
				P256dh: validP256dh,
				Auth:   validAuth,
			},
		})
		req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewReader(payload))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		handlePushSubscribe(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("endpoint %q: got status %d, want 400", ep, rec.Code)
		}
	}

	// Public HTTPS IP should be accepted
	validPayload, _ := json.Marshal(PushSubscription{
		Endpoint: "https://93.184.216.34/push/sub-1",
		Keys: PushSubscriptionKeys{
			P256dh: validP256dh,
			Auth:   validAuth,
		},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/push/subscribe", bytes.NewReader(validPayload))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	handlePushSubscribe(rec, req)
	if rec.Code != http.StatusOK {
		t.Errorf("valid public HTTPS endpoint: got status %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
}

func TestCappedSyncBufferRaceAndCap(t *testing.T) {
	buf := newCappedSyncBuffer(128)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			chunk := bytes.Repeat([]byte("a"), 32)
			for j := 0; j < 20; j++ {
				n, err := buf.Write(chunk)
				if err != nil || n != len(chunk) {
					t.Errorf("Write returned (%d, %v), want (%d, nil)", n, err, len(chunk))
				}
				_ = buf.String()
			}
		}()
	}
	wg.Wait()
	if got := len(buf.String()); got != 128 {
		t.Errorf("capped buffer length = %d, want 128", got)
	}
}

func TestEncryptWebPushPayloadSizeLimit(t *testing.T) {
	uaPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	authSecret := make([]byte, 16)
	if _, err := rand.Read(authSecret); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	sub := PushSubscription{
		Endpoint: "https://93.184.216.34/push/sub-1",
		Keys: PushSubscriptionKeys{
			P256dh: base64.RawURLEncoding.EncodeToString(uaPriv.PublicKey().Bytes()),
			Auth:   base64.RawURLEncoding.EncodeToString(authSecret),
		},
	}

	if maxPushPlaintext != 3993 {
		t.Fatalf("maxPushPlaintext = %d, want 3993", maxPushPlaintext)
	}

	// Exact limit (3993 bytes) must succeed and produce a <= 4096 byte body
	body, err := encryptWebPushPayload(sub, bytes.Repeat([]byte("a"), maxPushPlaintext))
	if err != nil {
		t.Fatalf("encryptWebPushPayload at maxPushPlaintext failed: %v", err)
	}
	if len(body) > pushRecordMax {
		t.Errorf("encrypted body length = %d, want <= %d", len(body), pushRecordMax)
	}

	// Over limit (3994 bytes) must be rejected
	if _, err := encryptWebPushPayload(sub, bytes.Repeat([]byte("a"), maxPushPlaintext+1)); err == nil {
		t.Fatalf("expected error for plaintext > %d bytes, got nil", maxPushPlaintext)
	}
}

func TestHandleListFilesSkipsEscapingSymlink(t *testing.T) {
	appsDir := t.TempDir()
	outsideDir := t.TempDir()
	wsDir := filepath.Join(appsDir, "demo-ws")
	if err := os.MkdirAll(wsDir, 0o755); err != nil {
		t.Fatalf("mkdir wsDir: %v", err)
	}

	insideFile := filepath.Join(wsDir, "hello.txt")
	if err := os.WriteFile(insideFile, []byte("hello"), 0o600); err != nil {
		t.Fatalf("write insideFile: %v", err)
	}
	outsideFile := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideFile, []byte("top-secret"), 0o600); err != nil {
		t.Fatalf("write outsideFile: %v", err)
	}

	if err := os.Symlink(insideFile, filepath.Join(wsDir, "internal-link.txt")); err != nil {
		t.Fatalf("symlink internal: %v", err)
	}
	if err := os.Symlink(outsideFile, filepath.Join(wsDir, "escape-link.txt")); err != nil {
		t.Fatalf("symlink escape: %v", err)
	}

	origAppsDir := projectsAppsDir
	projectsAppsDir = appsDir
	t.Cleanup(func() {
		projectsAppsDir = origAppsDir
	})

	req := httptest.NewRequest(http.MethodGet, "/api/files?workspace="+url.QueryEscape(wsDir), nil)
	rec := httptest.NewRecorder()
	handleListFiles(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("handleListFiles status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}

	var resp struct {
		Entries []FileEntry `json:"entries"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	seen := make(map[string]bool, len(resp.Entries))
	for _, e := range resp.Entries {
		seen[e.Name] = true
	}
	if !seen["hello.txt"] {
		t.Errorf("expected hello.txt in entries: %+v", resp.Entries)
	}
	if !seen["internal-link.txt"] {
		t.Errorf("expected internal-link.txt in entries: %+v", resp.Entries)
	}
	if seen["escape-link.txt"] {
		t.Errorf("escaping symlink escape-link.txt must be skipped, got entries: %+v", resp.Entries)
	}
}

func TestServeStaticOpenRoot(t *testing.T) {
	pubDir := t.TempDir()
	outsideDir := t.TempDir()

	if err := os.WriteFile(filepath.Join(pubDir, "index.html"), []byte("<html>root</html>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "app.js"), []byte("console.log('ok');"), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(pubDir, "sub"), 0o755); err != nil {
		t.Fatalf("mkdir sub: %v", err)
	}
	if err := os.WriteFile(filepath.Join(pubDir, "sub", "index.html"), []byte("<html>sub</html>"), 0o600); err != nil {
		t.Fatalf("write sub/index.html: %v", err)
	}
	outsideSecret := filepath.Join(outsideDir, "secret.txt")
	if err := os.WriteFile(outsideSecret, []byte("secret"), 0o600); err != nil {
		t.Fatalf("write outsideSecret: %v", err)
	}
	if err := os.Symlink(outsideSecret, filepath.Join(pubDir, "escape.txt")); err != nil {
		t.Fatalf("symlink escape.txt: %v", err)
	}

	cases := []struct {
		name       string
		path       string
		wantStatus int
		wantBody   string
	}{
		{name: "root index", path: "/", wantStatus: http.StatusOK, wantBody: "<html>root</html>"},
		{name: "static js", path: "/app.js", wantStatus: http.StatusOK, wantBody: "console.log('ok');"},
		{name: "subdir index", path: "/sub", wantStatus: http.StatusOK, wantBody: "<html>sub</html>"},
		{name: "spa fallback", path: "/chat/123", wantStatus: http.StatusOK, wantBody: "<html>root</html>"},
		{name: "missing asset", path: "/missing.js", wantStatus: http.StatusNotFound},
		{name: "path traversal", path: "/../secret.txt", wantStatus: http.StatusForbidden},
		{name: "escaping symlink blocked", path: "/escape.txt", wantStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:3847"+tc.path, nil)
			rec := httptest.NewRecorder()
			serveStatic(pubDir, rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("path %q: got status %d, want %d (body=%q)", tc.path, rec.Code, tc.wantStatus, rec.Body.String())
			}
			if tc.wantBody != "" && rec.Body.String() != tc.wantBody {
				t.Errorf("path %q: got body %q, want %q", tc.path, rec.Body.String(), tc.wantBody)
			}
		})
	}
}
