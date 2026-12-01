package main

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultPort   = 23630
	leaseDuration = 35 * time.Second
	maxBodySize   = 4096
)

var productNamePattern = regexp.MustCompile(`^[a-z][a-z0-9]{0,63}$`)

type registration struct {
	Product        string `json:"product"`
	Port           int    `json:"port"`
	RegistrationID string `json:"registrationId"`
	expires        time.Time
}

type gateway struct {
	token         string
	mu            sync.Mutex
	registrations map[string]map[string]registration
	sessions      map[string]sessionBinding
	transport     *http.Transport
}

type sessionBinding struct {
	product        string
	registrationID string
	port           int
}

// pruneRegistrations must be called with g.mu held.
func (g *gateway) pruneRegistrations(now time.Time) {
	for product, entries := range g.registrations {
		for id, entry := range entries {
			if !entry.expires.After(now) {
				delete(entries, id)
			}
		}
		if len(entries) == 0 {
			delete(g.registrations, product)
		}
	}
}

func main() {
	configuredPort := flag.Int("port", 0, "listening port (defaults to the configured port)")
	token := flag.String("token", "", "bearer token for IDE registration")
	flag.Parse()
	port, err := loadOrCreatePort()
	if err != nil {
		log.Fatalf("initialize gateway port: %v", err)
	}
	if *configuredPort != 0 {
		if *configuredPort < 1 || *configuredPort > 65535 {
			log.Fatal("port must be between 1 and 65535")
		}
		port = *configuredPort
	}
	g := &gateway{
		token:         *token,
		registrations: make(map[string]map[string]registration),
		sessions:      make(map[string]sessionBinding),
		transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           (&net.Dialer{Timeout: 3 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
			ForceAttemptHTTP2:     false,
			MaxIdleConns:          100,
			IdleConnTimeout:       90 * time.Second,
			ResponseHeaderTimeout: 0,
		},
	}
	address := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	server := &http.Server{Addr: address, Handler: g, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("JetBrains MCP gateway listening on %s", address)
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("gateway stopped: %v", err)
	}
}

func gatewayDirectory() (string, error) {
	config, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(config, "JetBrainsMcpGateway")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	return dir, nil
}

func loadOrCreatePort() (int, error) {
	dir, err := gatewayDirectory()
	if err != nil {
		return 0, err
	}
	path := filepath.Join(dir, "port")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		f, createErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(createErr, os.ErrExist) {
			data, err = os.ReadFile(path)
		} else if createErr != nil {
			return 0, createErr
		} else {
			_, writeErr := fmt.Fprintln(f, defaultPort)
			closeErr := f.Close()
			if writeErr != nil || closeErr != nil {
				return 0, errors.Join(writeErr, closeErr)
			}
			return defaultPort, nil
		}
	}
	if err != nil {
		return 0, err
	}
	port, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || port < 1 || port > 65535 {
		return 0, errors.New("gateway port must be an integer between 1 and 65535")
	}
	return port, nil
}

func (g *gateway) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != "" || !isLoopbackHost(r.Host) {
		http.Error(w, "invalid request origin", http.StatusForbidden)
		return
	}
	if r.URL.Path == "/" && r.Method == http.MethodGet {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if _, err := io.WriteString(w, statusPage); err != nil {
			log.Printf("write status page: %v", err)
		}
		return
	}
	if r.URL.Path == "/api/registrations" && r.Method == http.MethodGet {
		g.status(w)
		return
	}
	if r.URL.Path == "/register" {
		g.register(w, r)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/mcp/") {
		http.NotFound(w, r)
		return
	}
	product := strings.TrimPrefix(r.URL.Path, "/mcp/")
	if !productNamePattern.MatchString(product) {
		http.NotFound(w, r)
		return
	}
	g.forward(w, r, product)
}

type statusEntry struct {
	Product   string `json:"product"`
	Port      int    `json:"port"`
	Endpoint  string `json:"endpoint"`
	ExpiresIn int    `json:"expiresIn"`
	Available bool   `json:"available"`
}

func (g *gateway) status(w http.ResponseWriter) {
	now := time.Now()
	items := make([]statusEntry, 0)
	g.mu.Lock()
	g.pruneRegistrations(now)
	for product, entries := range g.registrations {
		active := 0
		for _, entry := range entries {
			if entry.expires.After(now) {
				active++
			}
		}
		for id, entry := range entries {
			if !entry.expires.After(now) {
				delete(entries, id)
				continue
			}
			items = append(items, statusEntry{Product: product, Port: entry.Port, Endpoint: "/mcp/" + product, ExpiresIn: int(time.Until(entry.expires).Seconds()), Available: active == 1})
		}
	}
	g.mu.Unlock()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	if err := json.NewEncoder(w).Encode(items); err != nil {
		log.Printf("write gateway status: %v", err)
	}
}

func isLoopbackHost(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	return host == "127.0.0.1" || strings.EqualFold(host, "localhost")
}

func (g *gateway) register(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if g.token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+g.token)) != 1 {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	var item registration
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodySize))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&item); err != nil || !productNamePattern.MatchString(item.Product) || item.Port < 1 || item.Port > 65535 || len(item.RegistrationID) != 36 {
		http.Error(w, "invalid registration", http.StatusBadRequest)
		return
	}
	item.expires = time.Now().Add(leaseDuration)
	g.mu.Lock()
	defer g.mu.Unlock()
	g.pruneRegistrations(time.Now())
	if g.registrations[item.Product] == nil {
		g.registrations[item.Product] = make(map[string]registration)
	}
	g.registrations[item.Product][item.RegistrationID] = item
	g.pruneRegistrations(time.Now())
	w.WriteHeader(http.StatusNoContent)
}

func (g *gateway) forward(w http.ResponseWriter, r *http.Request, product string) {
	now := time.Now()
	g.mu.Lock()
	g.pruneRegistrations(now)
	var target registration
	count := 0
	for id, entry := range g.registrations[product] {
		if !entry.expires.After(now) {
			delete(g.registrations[product], id)
			continue
		}
		target = entry
		count++
	}
	sessionID := r.Header.Get("Mcp-Session-Id")
	sessionKey := product + "\x00" + sessionID
	if count != 1 {
		g.mu.Unlock()
		http.Error(w, "IDE unavailable or multiple instances registered", http.StatusServiceUnavailable)
		return
	}
	if sessionID != "" {
		binding, ok := g.sessions[sessionKey]
		if !ok || binding.product != product || binding.registrationID != target.RegistrationID || binding.port != target.Port {
			g.mu.Unlock()
			http.Error(w, "MCP session expired; initialize a new session", http.StatusNotFound)
			return
		}
	}
	g.mu.Unlock()
	upstream := &url.URL{Scheme: "http", Host: fmt.Sprintf("127.0.0.1:%d", target.Port)}
	proxy := httputil.NewSingleHostReverseProxy(upstream)
	proxy.Transport = g.transport
	proxy.FlushInterval = -1
	proxy.Director = func(req *http.Request) {
		req.URL.Scheme = upstream.Scheme
		req.URL.Host = upstream.Host
		req.URL.Path = "/stream"
		req.Host = upstream.Host
	}
	proxy.ModifyResponse = func(response *http.Response) error {
		id := response.Header.Get("Mcp-Session-Id")
		if sessionID != "" && (response.StatusCode == http.StatusNotFound || (r.Method == http.MethodDelete && response.StatusCode >= 200 && response.StatusCode < 300)) {
			g.mu.Lock()
			delete(g.sessions, sessionKey)
			g.mu.Unlock()
		}
		if sessionID == "" && id != "" && response.StatusCode >= 200 && response.StatusCode < 300 {
			g.mu.Lock()
			key := product + "\x00" + id
			binding := g.sessions[key]
			binding.product = product
			binding.registrationID = target.RegistrationID
			binding.port = target.Port
			g.sessions[key] = binding
			g.mu.Unlock()
		}
		return nil
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, _ *http.Request, err error) {
		log.Printf("MCP upstream connection failed for %s: %T", product, err)
		http.Error(w, "IDE MCP upstream unavailable", http.StatusBadGateway)
	}
	proxy.ServeHTTP(w, r)
}
