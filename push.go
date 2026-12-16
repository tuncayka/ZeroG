package main

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	pushRecordMax    = 4096
	maxPushPlaintext = pushRecordMax - 86 - 17 // 3993 bytes: 4096 body cap - 86-byte RFC 8291 header - 16-byte AES-GCM tag - 1-byte delimiter
)

type VAPIDKeys struct {
	PublicKey  string `json:"publicKey"`
	PrivateKey string `json:"privateKey"`
}

type PushSubscriptionKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}

type PushSubscription struct {
	Endpoint string               `json:"endpoint"`
	Keys     PushSubscriptionKeys `json:"keys"`
}

var (
	pushMu         sync.Mutex
	cachedVAPID    *VAPIDKeys
	cachedECDSAPrv *ecdsa.PrivateKey
	pushHTTPClient = &http.Client{Timeout: 15 * time.Second}
)

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimRight(s, "=")
	return base64.RawURLEncoding.DecodeString(s)
}

func parseECDSAPrivateKey(keys *VAPIDKeys) (*ecdsa.PrivateKey, error) {
	privBytes, err := decodeBase64URL(keys.PrivateKey)
	if err != nil || len(privBytes) != 32 {
		return nil, fmt.Errorf("invalid VAPID private key")
	}
	pubBytes, err := decodeBase64URL(keys.PublicKey)
	if err != nil || len(pubBytes) != 65 || pubBytes[0] != 0x04 {
		return nil, fmt.Errorf("invalid VAPID public key")
	}
	return &ecdsa.PrivateKey{
		PublicKey: ecdsa.PublicKey{
			Curve: elliptic.P256(),
			X:     new(big.Int).SetBytes(pubBytes[1:33]),
			Y:     new(big.Int).SetBytes(pubBytes[33:65]),
		},
		D: new(big.Int).SetBytes(privBytes),
	}, nil
}

func ensureVAPIDKeys() (*VAPIDKeys, *ecdsa.PrivateKey, error) {
	pushMu.Lock()
	defer pushMu.Unlock()

	if cachedVAPID != nil && cachedECDSAPrv != nil {
		return cachedVAPID, cachedECDSAPrv, nil
	}

	if data, err := os.ReadFile(vapidKeyFile); err == nil {
		var keys VAPIDKeys
		if jsonErr := json.Unmarshal(data, &keys); jsonErr == nil {
			if priv, pErr := parseECDSAPrivateKey(&keys); pErr == nil {
				cachedVAPID = &keys
				cachedECDSAPrv = priv
				return cachedVAPID, cachedECDSAPrv, nil
			}
		}
	}

	ecdhPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate VAPID key: %w", err)
	}

	keys := &VAPIDKeys{
		PublicKey:  base64.RawURLEncoding.EncodeToString(ecdhPriv.PublicKey().Bytes()),
		PrivateKey: base64.RawURLEncoding.EncodeToString(ecdhPriv.Bytes()),
	}

	priv, err := parseECDSAPrivateKey(keys)
	if err != nil {
		return nil, nil, err
	}

	if err := os.MkdirAll(filepath.Dir(vapidKeyFile), 0755); err != nil {
		return nil, nil, err
	}
	encoded, err := json.MarshalIndent(keys, "", "  ")
	if err != nil {
		return nil, nil, err
	}
	if err := os.WriteFile(vapidKeyFile, encoded, 0600); err != nil {
		return nil, nil, err
	}

	cachedVAPID = keys
	cachedECDSAPrv = priv
	return cachedVAPID, cachedECDSAPrv, nil
}

func loadPushSubsLocked() []PushSubscription {
	data, err := os.ReadFile(pushSubsFile)
	if err != nil {
		return []PushSubscription{}
	}
	var subs []PushSubscription
	if err := json.Unmarshal(data, &subs); err != nil || subs == nil {
		return []PushSubscription{}
	}
	return subs
}

func savePushSubsLocked(subs []PushSubscription) error {
	if err := os.MkdirAll(filepath.Dir(pushSubsFile), 0755); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(subs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(pushSubsFile, encoded, 0600)
}

func upsertPushSub(sub PushSubscription) error {
	pushMu.Lock()
	defer pushMu.Unlock()

	subs := loadPushSubsLocked()
	updated := false
	for i := range subs {
		if subs[i].Endpoint == sub.Endpoint {
			subs[i] = sub
			updated = true
			break
		}
	}
	if !updated {
		subs = append(subs, sub)
	}
	return savePushSubsLocked(subs)
}

func removePushSub(endpoint string) error {
	pushMu.Lock()
	defer pushMu.Unlock()

	subs := loadPushSubsLocked()
	filtered := make([]PushSubscription, 0, len(subs))
	for _, s := range subs {
		if s.Endpoint != endpoint {
			filtered = append(filtered, s)
		}
	}
	return savePushSubsLocked(filtered)
}

func listPushSubs() []PushSubscription {
	pushMu.Lock()
	defer pushMu.Unlock()
	subs := loadPushSubsLocked()
	out := make([]PushSubscription, len(subs))
	copy(out, subs)
	return out
}

// HKDF-SHA-256 primitives (RFC 5869)
func hkdfExtract(salt, ikm []byte) []byte {
	mac := hmac.New(sha256.New, salt)
	mac.Write(ikm)
	return mac.Sum(nil)
}

func hkdfExpand(prk, info []byte, length int) []byte {
	var out []byte
	var prev []byte
	for counter := byte(1); len(out) < length; counter++ {
		mac := hmac.New(sha256.New, prk)
		mac.Write(prev)
		mac.Write(info)
		mac.Write([]byte{counter})
		prev = mac.Sum(nil)
		out = append(out, prev...)
	}
	return out[:length]
}

// RFC 8291 aes128gcm payload encryption
func encryptWebPushPayload(sub PushSubscription, plaintext []byte) ([]byte, error) {
	if len(plaintext) > maxPushPlaintext {
		return nil, fmt.Errorf("push payload too large: %d bytes (max %d)", len(plaintext), maxPushPlaintext)
	}
	uaPubBytes, err := decodeBase64URL(sub.Keys.P256dh)
	if err != nil {
		return nil, fmt.Errorf("invalid p256dh: %w", err)
	}
	uaPub, err := ecdh.P256().NewPublicKey(uaPubBytes)
	if err != nil {
		return nil, fmt.Errorf("parse p256dh: %w", err)
	}

	authSecret, err := decodeBase64URL(sub.Keys.Auth)
	if err != nil || len(authSecret) != 16 {
		return nil, fmt.Errorf("invalid auth secret")
	}

	asPriv, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate ephemeral key: %w", err)
	}
	asPubBytes := asPriv.PublicKey().Bytes()

	ecdhSecret, err := asPriv.ECDH(uaPub)
	if err != nil {
		return nil, fmt.Errorf("ecdh: %w", err)
	}

	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return nil, fmt.Errorf("generate salt: %w", err)
	}

	// RFC 8291 Section 3.3: IKM derivation
	prkKey := hkdfExtract(authSecret, ecdhSecret)
	keyInfo := make([]byte, 0, len("WebPush: info\x00")+len(uaPubBytes)+len(asPubBytes))
	keyInfo = append(keyInfo, "WebPush: info\x00"...)
	keyInfo = append(keyInfo, uaPubBytes...)
	keyInfo = append(keyInfo, asPubBytes...)
	ikm := hkdfExpand(prkKey, keyInfo, 32)

	// RFC 8188 Section 2.2 & 2.3: CEK and Nonce derivation
	prk := hkdfExtract(salt, ikm)
	cek := hkdfExpand(prk, []byte("Content-Encoding: aes128gcm\x00"), 16)
	nonce := hkdfExpand(prk, []byte("Content-Encoding: nonce\x00"), 12)

	// Append final-record delimiter 0x02
	padded := make([]byte, len(plaintext)+1)
	copy(padded, plaintext)
	padded[len(plaintext)] = 0x02

	block, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	ciphertext := gcm.Seal(nil, nonce, padded, nil)

	// RFC 8188 header: salt(16) || rs(4) || idlen(1) || keyid(65)
	rs := uint32(pushRecordMax)
	if minRS := uint32(len(ciphertext) + 1); minRS > rs {
		rs = minRS
	}

	body := make([]byte, 0, 16+4+1+len(asPubBytes)+len(ciphertext))
	body = append(body, salt...)
	var rsBuf [4]byte
	binary.BigEndian.PutUint32(rsBuf[:], rs)
	body = append(body, rsBuf[:]...)
	body = append(body, byte(len(asPubBytes)))
	body = append(body, asPubBytes...)
	body = append(body, ciphertext...)

	return body, nil
}

// RFC 8292 VAPID ES256 JWT
func buildVAPIDJWT(endpoint string, priv *ecdsa.PrivateKey) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", fmt.Errorf("invalid endpoint URL")
	}
	aud := u.Scheme + "://" + u.Host

	headerJSON := `{"typ":"JWT","alg":"ES256"}`
	claimsJSON, err := json.Marshal(map[string]any{
		"aud": aud,
		"exp": time.Now().Add(12 * time.Hour).Unix(),
		"sub": vapidSubject,
	})
	if err != nil {
		return "", err
	}

	signingInput := base64.RawURLEncoding.EncodeToString([]byte(headerJSON)) + "." +
		base64.RawURLEncoding.EncodeToString(claimsJSON)

	hash := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, hash[:])
	if err != nil {
		return "", err
	}

	var sig [64]byte
	r.FillBytes(sig[0:32])
	s.FillBytes(sig[32:64])

	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig[:]), nil
}

func isDisallowedPushIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	// Block RFC 6598 shared/CGNAT range (100.64.0.0/10)
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 100 && ip4[1] >= 64 && ip4[1] <= 127 {
			return true
		}
	}
	return false
}

func validatePushEndpoint(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.User != nil {
		return fmt.Errorf("push endpoint must be a valid https URL")
	}
	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" || host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return fmt.Errorf("push endpoint host is not allowed")
	}
	if ip := net.ParseIP(host); ip != nil {
		if isDisallowedPushIP(ip) {
			return fmt.Errorf("push endpoint IP address is not allowed")
		}
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if addrs, err := net.DefaultResolver.LookupIPAddr(ctx, host); err == nil {
		for _, a := range addrs {
			if isDisallowedPushIP(a.IP) {
				return fmt.Errorf("push endpoint resolves to a disallowed IP address")
			}
		}
	}
	return nil
}

func sendPushToSubscription(sub PushSubscription, payload []byte, keys *VAPIDKeys, priv *ecdsa.PrivateKey) (expired bool, err error) {
	if err := validatePushEndpoint(sub.Endpoint); err != nil {
		return false, err
	}
	body, err := encryptWebPushPayload(sub, payload)
	if err != nil {
		return false, err
	}

	jwt, err := buildVAPIDJWT(sub.Endpoint, priv)
	if err != nil {
		return false, err
	}

	req, err := http.NewRequest(http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("TTL", "86400")
	req.Header.Set("Urgency", "normal")
	req.Header.Set("Authorization", fmt.Sprintf("vapid t=%s, k=%s", jwt, keys.PublicKey))

	resp, err := pushHTTPClient.Do(req)
	if err != nil {
		return false, err
	}
	defer resp.Body.Close()
	respBodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	errSnippet := strings.TrimSpace(string(respBodyBytes))
	if len(errSnippet) > 200 {
		errSnippet = errSnippet[:200]
	}

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		if errSnippet != "" {
			return true, fmt.Errorf("subscription expired (HTTP %d): %s", resp.StatusCode, errSnippet)
		}
		return true, fmt.Errorf("subscription expired (HTTP %d)", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if errSnippet != "" {
			return false, fmt.Errorf("push service returned HTTP %d: %s", resp.StatusCode, errSnippet)
		}
		return false, fmt.Errorf("push service returned HTTP %d", resp.StatusCode)
	}
	return false, nil
}

func sendPushToAll(title, body string, conversationIDs ...string) (int, []string) {
	subs := listPushSubs()
	errs := make([]string, 0)
	if len(subs) == 0 {
		return 0, errs
	}

	keys, priv, err := ensureVAPIDKeys()
	if err != nil {
		log.Printf("[push] VAPID key error: %v", err)
		return 0, []string{err.Error()}
	}

	convID := ""
	if len(conversationIDs) > 0 {
		convID = strings.TrimSpace(conversationIDs[0])
	}
	payloadMap := map[string]string{
		"title": title,
		"body":  body,
	}
	if convID != "" {
		payloadMap["conversationId"] = convID
		payloadMap["url"] = "/#c=" + url.QueryEscape(convID)
	} else {
		payloadMap["url"] = "/"
	}

	payload, err := json.Marshal(payloadMap)
	if err != nil {
		return 0, []string{err.Error()}
	}

	sent := 0
	for _, sub := range subs {
		expired, sendErr := sendPushToSubscription(sub, payload, keys, priv)
		if expired {
			_ = removePushSub(sub.Endpoint)
		}
		if sendErr != nil {
			errs = append(errs, sendErr.Error())
		} else {
			sent++
		}
	}
	return sent, errs
}

func handlePushVAPIDPublicKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	keys, _, err := ensureVAPIDKeys()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to load VAPID key"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"publicKey": keys.PublicKey})
}

func handlePushSubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	var sub PushSubscription
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&sub); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}
	sub.Endpoint = strings.TrimSpace(sub.Endpoint)
	sub.Keys.P256dh = strings.TrimSpace(sub.Keys.P256dh)
	sub.Keys.Auth = strings.TrimSpace(sub.Keys.Auth)

	if err := validatePushEndpoint(sub.Endpoint); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid push endpoint"})
		return
	}
	if sub.Keys.P256dh == "" || sub.Keys.Auth == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing push subscription keys"})
		return
	}
	if _, err := decodeBase64URL(sub.Keys.P256dh); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid p256dh key"})
		return
	}
	if authBytes, err := decodeBase64URL(sub.Keys.Auth); err != nil || len(authBytes) != 16 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid auth key"})
		return
	}

	if err := upsertPushSub(sub); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to save subscription"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handlePushUnsubscribe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	var req struct {
		Endpoint string `json:"endpoint"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Invalid JSON body"})
		return
	}
	endpoint := strings.TrimSpace(req.Endpoint)
	if endpoint == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Missing endpoint"})
		return
	}
	if err := removePushSub(endpoint); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "Failed to remove subscription"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func handlePushTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		return
	}
	sent, errs := sendPushToAll("ZeroG", "Notifications are active!")
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"sent":   sent,
		"errors": errs,
	})
}
