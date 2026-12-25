package edge

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"
)

// ServerConfig configures the edge server.
type ServerConfig struct {
	HTTPSAddr    string
	TCPPorts     map[int][16]byte
	UDPPorts     map[int][16]byte
	TLSConfig    *tls.Config
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	IdleTimeout  time.Duration
}

// DefaultServerConfig returns a ServerConfig with sensible defaults.
func DefaultServerConfig() ServerConfig {
	return ServerConfig{
		HTTPSAddr:    ":443",
		TCPPorts:     make(map[int][16]byte),
		UDPPorts:     make(map[int][16]byte),
		ReadTimeout:  30 * time.Second,
		WriteTimeout: 30 * time.Second,
		IdleTimeout:  120 * time.Second,
	}
}

// Server is the main edge server.
type Server struct {
	cfg         ServerConfig
	router      *Router
	rateLimiter *RateLimiter
	selector    *Selector
	retrier     *Retrier
	f2f         *F2FRouter
	health      *HealthChecker
	certMgr     *CertManager
	httpsLn     net.Listener
	tcpLns      map[int]net.Listener
	udpConns    map[int]*net.UDPConn
	forwarder   HostForwarder
	mu          sync.Mutex
	running     bool
	cancel      context.CancelFunc
}

// NewServer creates a new edge Server.
func NewServer(
	cfg ServerConfig,
	router *Router,
	rateLimiter *RateLimiter,
	selector *Selector,
	retrier *Retrier,
	f2f *F2FRouter,
	health *HealthChecker,
	certMgr *CertManager,
	forwarder HostForwarder,
) *Server {
	return &Server{
		cfg:         cfg,
		router:      router,
		rateLimiter: rateLimiter,
		selector:    selector,
		retrier:     retrier,
		f2f:         f2f,
		health:      health,
		certMgr:     certMgr,
		forwarder:   forwarder,
		tcpLns:      make(map[int]net.Listener),
		udpConns:    make(map[int]*net.UDPConn),
	}
}

// Start begins listening on all configured ports.
func (s *Server) Start(ctx context.Context) error {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return errors.New("edge: server already running")
	}
	s.running = true
	ctx, s.cancel = context.WithCancel(ctx)
	s.mu.Unlock()

	var wg sync.WaitGroup
	errCh := make(chan error, 1)

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := s.serveHTTPS(ctx); err != nil && !errors.Is(err, context.Canceled) {
			select {
			case errCh <- fmt.Errorf("https: %w", err):
			default:
			}
		}
	}()

	for port, funcID := range s.cfg.TCPPorts {
		wg.Add(1)
		go func(p int, fid [16]byte) {
			defer wg.Done()
			if err := s.serveTCP(ctx, p, fid); err != nil && !errors.Is(err, context.Canceled) {
				select {
				case errCh <- fmt.Errorf("tcp port %d: %w", p, err):
				default:
				}
			}
		}(port, funcID)
	}

	for port, funcID := range s.cfg.UDPPorts {
		wg.Add(1)
		go func(p int, fid [16]byte) {
			defer wg.Done()
			if err := s.serveUDP(ctx, p, fid); err != nil && !errors.Is(err, context.Canceled) {
				select {
				case errCh <- fmt.Errorf("udp port %d: %w", p, err):
				default:
				}
			}
		}(port, funcID)
	}

	select {
	case <-ctx.Done():
	case err := <-errCh:
		return err
	}
	wg.Wait()
	return nil
}

// Stop gracefully shuts down the server.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return
	}
	s.running = false
	if s.cancel != nil {
		s.cancel()
	}
	if s.httpsLn != nil {
		_ = s.httpsLn.Close()
	}
	for _, ln := range s.tcpLns {
		_ = ln.Close()
	}
	for _, conn := range s.udpConns {
		_ = conn.Close()
	}
}

func (s *Server) serveHTTPS(ctx context.Context) error {
	tlsCfg := s.cfg.TLSConfig
	if tlsCfg == nil {
		tlsCfg = &tls.Config{
			MinVersion: tls.VersionTLS12,
			NextProtos: []string{"h2", "http/1.1"},
		}
		if s.certMgr != nil {
			tlsCfg.GetCertificate = s.certMgr.GetCertificate
		}
	}
	ln, err := tls.Listen("tcp", s.cfg.HTTPSAddr, tlsCfg)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.httpsLn = ln
	s.mu.Unlock()

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", s.health.Handler)
	mux.HandleFunc("/", s.handleHTTP)

	srv := &http.Server{
		Handler:      mux,
		ReadTimeout:  s.cfg.ReadTimeout,
		WriteTimeout: s.cfg.WriteTimeout,
		IdleTimeout:  s.cfg.IdleTimeout,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

func (s *Server) handleHTTP(w http.ResponseWriter, r *http.Request) {
	proto := ProtocolHTTP1
	if r.ProtoMajor == 2 {
		proto = ProtocolHTTP2
		if IsGRPC(r.Header.Get("Content-Type")) {
			proto = ProtocolGRPC
		}
	}
	host := r.Host
	if h := r.Header.Get(":authority"); h != "" {
		host = h
	}
	funcCfg, err := s.router.Route(host)
	if err != nil {
		if errors.Is(err, ErrNoRoute) {
			if proto == ProtocolGRPC {
				w.Header().Set("Content-Type", "application/grpc")
				w.WriteHeader(http.StatusOK)
				w.Header().Set("Grpc-Status", "12")
				return
			}
			http.Error(w, "Misdirected Request", http.StatusMisdirectedRequest)
			return
		}
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	if !s.rateLimiter.Allow(funcCfg.FunctionID) {
		if proto == ProtocolGRPC {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(http.StatusOK)
			w.Header().Set("Grpc-Status", "8")
			return
		}
		http.Error(w, "Too Many Requests", http.StatusTooManyRequests)
		return
	}
	if r.ContentLength > 0 {
		maxSize := funcCfg.MaxRequestSize
		if maxSize == 0 {
			maxSize = funcCfg.MemoryLimit
		}
		if maxSize > 0 && uint64(r.ContentLength) > maxSize {
			if proto == ProtocolGRPC {
				w.Header().Set("Content-Type", "application/grpc")
				w.WriteHeader(http.StatusOK)
				w.Header().Set("Grpc-Status", "8")
				return
			}
			http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
			return
		}
	}
	var body []byte
	if r.Body != nil {
		body, err = readLimitedBody(r.Body, funcCfg.MemoryLimit)
		if err != nil {
			http.Error(w, "Request Entity Too Large", http.StatusRequestEntityTooLarge)
			return
		}
	}
	req := &Request{
		FunctionID: funcCfg.FunctionID,
		Protocol:   proto,
		Host:       host,
		Method:     r.Method,
		Path:       r.URL.Path,
		Headers:    r.Header,
		Body:       body,
	}
	if callerID := r.Header.Get("X-Zombie-Caller"); callerID != "" {
		req = s.f2f.EnrichRequest(req, callerID)
	}
	msgID, idErr := generateMessageID()
	if idErr != nil {
		http.Error(w, "Internal Server Error", http.StatusInternalServerError)
		return
	}
	req.MessageID = msgID
	resp, fwdErr := s.retrier.DoWithRetry(r.Context(), req, funcCfg, s.selector, s.forwarder)
	if fwdErr != nil {
		if proto == ProtocolGRPC {
			w.Header().Set("Content-Type", "application/grpc")
			w.WriteHeader(http.StatusOK)
			w.Header().Set("Grpc-Status", "14")
			w.Header().Set("Grpc-Message", "Zombie: all retries exhausted")
			return
		}
		http.Error(w, "Zombie: Bad Gateway", http.StatusBadGateway)
		return
	}
	for k, vals := range resp.Headers {
		for _, v := range vals {
			w.Header().Add(k, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if len(resp.Body) > 0 {
		_, _ = w.Write(resp.Body)
	}
}

func readLimitedBody(r interface{ Read([]byte) (int, error) }, limit uint64) ([]byte, error) {
	if limit == 0 {
		limit = 256 * 1024 * 1024
	}
	var buf []byte
	tmp := make([]byte, 32*1024)
	total := uint64(0)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			total += uint64(n)
			if total > limit {
				return nil, errors.New("body too large")
			}
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			break
		}
	}
	return buf, nil
}

func generateMessageID() ([16]byte, error) {
	var id [16]byte
	_, err := rand.Read(id[:])
	return id, err
}
