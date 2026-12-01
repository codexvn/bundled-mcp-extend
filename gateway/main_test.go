package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestRegistrationAndSessionRouting(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/stream" {
			t.Errorf("upstream path = %q", r.URL.Path)
		}
		if r.Header.Get("Mcp-Session-Id") == "" {
			w.Header().Set("Mcp-Session-Id", "session-1")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer upstream.Close()
	_, portText, err := net.SplitHostPort(strings.TrimPrefix(upstream.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portText)
	if err != nil {
		t.Fatal(err)
	}
	g := &gateway{registrations: make(map[string]map[string]registration), sessions: make(map[string]sessionBinding), transport: http.DefaultTransport.(*http.Transport).Clone()}
	register := func(id string, port int) int {
		t.Helper()
		body, err := json.Marshal(registration{Product: "intellijidea", Port: port, RegistrationID: id})
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:23630/register", bytes.NewReader(body))
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w.Code
	}
	id := "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	if status := register(id, port); status != http.StatusNoContent {
		t.Fatalf("registration status = %d", status)
	}
	request := func(session string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:23630/mcp/intellijidea", strings.NewReader("{}"))
		if session != "" {
			r.Header.Set("Mcp-Session-Id", session)
		}
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		return w
	}
	w := request("")
	if w.Code != http.StatusOK || w.Header().Get("Mcp-Session-Id") != "session-1" {
		t.Fatalf("initialize response = %d, %v", w.Code, w.Header())
	}
	if w = request("session-1"); w.Code != http.StatusOK {
		t.Fatalf("session response = %d", w.Code)
	}
	if status := register(id, port+1); status != http.StatusNoContent {
		t.Fatalf("changed registration status = %d", status)
	}
	if w = request("session-1"); w.Code != http.StatusNotFound {
		t.Fatalf("stale session response = %d", w.Code)
	}
	if status := register("bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", port); status != http.StatusNoContent {
		t.Fatal(status)
	}
	if w = request(""); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("ambiguous registration response = %d", w.Code)
	}
}

func TestGatewayPortConfiguration(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS config directory is resolved from the user home")
	}
	root := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("APPDATA", root)
	} else {
		t.Setenv("XDG_CONFIG_HOME", root)
	}
	port, err := loadOrCreatePort()
	if err != nil || port != defaultPort {
		t.Fatalf("default port = %d, error = %v", port, err)
	}
	path := filepath.Join(root, "JetBrainsMcpGateway", "port")
	if err := os.WriteFile(path, []byte("27500\n"), 0600); err != nil {
		t.Fatal(err)
	}
	port, err = loadOrCreatePort()
	if err != nil || port != 27500 {
		t.Fatalf("configured port = %d, error = %v", port, err)
	}
	if err := os.WriteFile(path, []byte("65536\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = loadOrCreatePort(); err == nil {
		t.Fatal("invalid port was accepted")
	}
}

func TestRegistrationAndExpiry(t *testing.T) {
	g := &gateway{registrations: make(map[string]map[string]registration), sessions: make(map[string]sessionBinding)}
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:23630/register", strings.NewReader(`{"product":"webstorm","port":1234,"registrationId":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}`))
	w := httptest.NewRecorder()
	g.ServeHTTP(w, r)
	if w.Code != http.StatusNoContent {
		t.Fatalf("registration status = %d", w.Code)
	}
	g.registrations["webstorm"] = map[string]registration{"old": {Product: "webstorm", Port: 1234, expires: time.Now().Add(-time.Second)}}
	w = httptest.NewRecorder()
	g.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "http://127.0.0.1:23630/api/registrations", nil))
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != "[]" {
		t.Fatalf("expired status = %d %s", w.Code, w.Body.String())
	}
	if len(g.registrations["webstorm"]) != 0 {
		t.Fatal("expired registration was retained")
	}
}

func TestOptionalRegistrationBearerToken(t *testing.T) {
	g := &gateway{token: "secret", registrations: make(map[string]map[string]registration)}
	for _, tc := range []struct {
		authorization string
		want          int
	}{
		{"", http.StatusUnauthorized}, {"Bearer wrong", http.StatusUnauthorized}, {"Bearer secret", http.StatusNoContent},
	} {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:23630/register", strings.NewReader(`{"product":"rider","port":1234,"registrationId":"aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"}`))
		r.Header.Set("Authorization", tc.authorization)
		w := httptest.NewRecorder()
		g.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Fatalf("authorization status = %d, want %d", w.Code, tc.want)
		}
	}
}
