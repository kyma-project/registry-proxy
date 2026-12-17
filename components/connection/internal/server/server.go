package server

import (
	"net/http"
	"time"

	"go.uber.org/zap"
)

const (
	// DefaultReadHeaderTimeout bounds how long a client may take to send the
	// request headers. Without it, a slow or idle client holds a goroutine and
	// connection indefinitely (slow-loris, CWE-400).
	DefaultReadHeaderTimeout = 10 * time.Second
	// DefaultIdleTimeout bounds how long an idle keep-alive connection is kept
	// open, so idle connections cannot accumulate without limit.
	DefaultIdleTimeout = 120 * time.Second
)

// Server represents a general server instance with logs
type Server struct {
	HTTPServer *http.Server
	Log        *zap.SugaredLogger
}

// NewHTTPServer builds an *http.Server with slow-connection timeouts set to
// guard against resource exhaustion (CWE-400). ReadTimeout and WriteTimeout are
// intentionally left unset: the reverse proxy streams multi-GB image layers and
// those timeouts cap the whole request/response body, which would abort
// legitimate large transfers on slow links.
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: DefaultReadHeaderTimeout,
		IdleTimeout:       DefaultIdleTimeout,
	}
}

// Serve wraps the default ListenAndServe method and enriches it with error handling and multi-threading support
func (s *Server) Serve(stop chan bool) {
	err := s.HTTPServer.ListenAndServe()
	if err != nil {
		stop <- true
		s.Log.Errorf("error while serving: %v", err)
	}
}
