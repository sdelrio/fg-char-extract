package server

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strconv"
	"time"

	"github.com/sdelrio/fg-char-extract/internal/auth"
	"github.com/sdelrio/fg-char-extract/internal/character"
)

const (
	defaultStartPort = 8080
	defaultEndPort   = 9090
	shutdownTimeout  = 5 * time.Second
)

// Serve loads the optional startup campaign, binds a listener, configures
// auth for non-loopback binds, and serves until ctx is cancelled. A startup
// file that cannot be read or parsed fails before anything listens.
func Serve(ctx context.Context, cfg Config) error {
	s := New(cfg)

	if cfg.CampaignFile != "" {
		campaign, err := character.LoadCampaign(cfg.CampaignFile)
		if err != nil {
			return err
		}
		s.SetCampaign(campaign)
		s.log.Info().
			Str("path", campaign.Path).
			Int("characters", len(campaign.Characters)).
			Msg("Campaign loaded")
	} else {
		s.log.Info().Msg("No campaign loaded; start with a db.xml path or load one in the UI")
	}

	ln, err := cfg.listen()
	if err != nil {
		return err
	}
	defer ln.Close()

	startupURL, err := configureAuth(s, ln)
	if err != nil {
		return err
	}
	s.log.Info().Str("url", startupURL).Msg("Server listening")

	if err := serveHTTP(ctx, newHTTPServer(s), ln); err != nil {
		return err
	}
	s.log.Info().Msg("Server stopped")
	return nil
}

// listen binds the explicit address, or scans the configured loopback range.
func (cfg Config) listen() (net.Listener, error) {
	if cfg.Addr != "" {
		ln, err := net.Listen("tcp", cfg.Addr)
		if err != nil {
			return nil, fmt.Errorf("listening on %s: %w", cfg.Addr, err)
		}
		return ln, nil
	}

	start, end := cfg.portRange()
	var lastErr error
	for port := start; port <= end; port++ {
		addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln, nil
		}
		lastErr = err
	}

	return nil, fmt.Errorf(
		"no free port in 127.0.0.1:%d-%d; pass --addr with a free port: %w",
		start, end, lastErr)
}

func (cfg Config) portRange() (start, end int) {
	start, end = cfg.StartPort, cfg.EndPort
	if start == 0 {
		start = defaultStartPort
	}
	if end == 0 {
		end = defaultEndPort
	}
	if end < start {
		end = start
	}
	return start, end
}

// listenURL renders the startup URL for a bound listener.
func listenURL(ln net.Listener) string {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return "http://" + ln.Addr().String() + "/"
	}
	host := addr.IP.String()
	if addr.IP == nil || addr.IP.IsUnspecified() {
		host = "127.0.0.1"
	}
	return "http://" + net.JoinHostPort(host, strconv.Itoa(addr.Port)) + "/"
}

func isNonLoopback(ln net.Listener) bool {
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return false
	}
	return !addr.IP.IsLoopback()
}

// configureAuth enables token auth for a non-loopback listener and returns the
// startup URL to log. Loopback listeners stay token-free.
func configureAuth(s *Server, ln net.Listener) (string, error) {
	base := listenURL(ln)
	if !isNonLoopback(ln) {
		return base, nil
	}
	token, err := auth.GenerateToken()
	if err != nil {
		return "", err
	}
	s.SetToken(token)
	return auth.AuthenticatedURL(base, token), nil
}

func newHTTPServer(h http.Handler) *http.Server {
	return &http.Server{
		Handler:           h,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
}

// serveHTTP serves until ctx is cancelled, then shuts down within 5 seconds.
func serveHTTP(ctx context.Context, srv *http.Server, ln net.Listener) error {
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			return fmt.Errorf("shutting down: %w", err)
		}
		return nil
	}
}
