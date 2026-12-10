package mcpserver

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Network defaults. The service only ever binds the IPv4 loopback address.
const (
	DefaultPort  = 47631
	EndpointPath = "/mcp"
	listenHost   = "127.0.0.1"
	// maxRequestBody fits MaxImages inline base64 images plus JSON framing.
	maxRequestBody = MaxImages*MaxImageBytes*4/3 + 1<<20
)

// Service owns the MCP HTTP listener and the external request queue.
// The queue outlives Start/Stop cycles; Stop cancels unfinished requests.
type Service struct {
	runner   Runner
	inboxDir string
	version  string
	jobs     *jobQueue

	mu   sync.Mutex
	srv  *http.Server
	addr string
}

// New creates a stopped service. inboxDir holds staged reference images per request.
func New(runner Runner, inboxDir, version string) *Service {
	return &Service{
		runner:   runner,
		inboxDir: inboxDir,
		version:  version,
		jobs:     newJobQueue(runner),
	}
}

// NewToken returns a random bearer token suitable for Start.
func NewToken() string {
	var b [32]byte
	_, _ = rand.Read(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// URL returns the endpoint clients should connect to for a port.
func URL(port int) string {
	return "http://" + net.JoinHostPort(listenHost, strconv.Itoa(port)) + EndpointPath
}

// Start listens on 127.0.0.1:port. Calling Start while running restarts the listener.
// It never blocks on open connections, so it is safe to call from the UI actor.
func (s *Service) Start(port int, token string) error {
	if port < 1 || port > 65535 {
		return fmt.Errorf("端口 %d 无效", port)
	}
	if len(strings.TrimSpace(token)) < 16 {
		return errors.New("访问令牌过短")
	}
	s.closeListener()
	ln, err := net.Listen("tcp", net.JoinHostPort(listenHost, strconv.Itoa(port)))
	if err != nil {
		return fmt.Errorf("监听 %s:%d 失败: %w", listenHost, port, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(token),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	s.mu.Lock()
	s.srv, s.addr = srv, ln.Addr().String()
	s.mu.Unlock()
	go func() { _ = srv.Serve(ln) }()
	return nil
}

// Running reports whether the HTTP listener is up.
func (s *Service) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.srv != nil
}

// Addr returns the bound host:port, or "" when stopped.
func (s *Service) Addr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addr
}

// Counts reports queued and active (waiting or running) requests.
func (s *Service) Counts() (queued, active int) {
	return s.jobs.counts()
}

// Stop closes the listener and cancels every unfinished request without waiting.
// Running requests finish once the Runner observes its canceled context.
func (s *Service) Stop() {
	s.closeListener()
	s.jobs.cancelAll()
}

// Wait blocks until no request is being processed or ctx ends.
func (s *Service) Wait(ctx context.Context) error {
	return s.jobs.waitIdle(ctx)
}

func (s *Service) closeListener() {
	s.mu.Lock()
	srv := s.srv
	s.srv, s.addr = nil, ""
	s.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// Handler returns the authenticated MCP HTTP handler. Exposed for tests.
func (s *Service) Handler(token string) http.Handler {
	server := s.newMCPServer()
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return server }, &mcp.StreamableHTTPOptions{
		Stateless:                    true,
		MaxRequestBodyBytes:          maxRequestBody,
		PropagateRequestCancellation: true,
	})
	mux := http.NewServeMux()
	mux.Handle(EndpointPath, requireToken(token, http.NewCrossOriginProtection().Handler(streamable)))
	return mux
}

func requireToken(token string, next http.Handler) http.Handler {
	want := []byte("Bearer " + token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(r.Header.Get("Authorization"))
		if subtle.ConstantTimeCompare(got, want) != 1 {
			w.Header().Set("WWW-Authenticate", `Bearer realm="tulai"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}
