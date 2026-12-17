package server

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewHTTPServer(t *testing.T) {
	t.Run("sets slow-connection timeouts to guard against CWE-400", func(t *testing.T) {
		handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})

		srv := NewHTTPServer(":1234", handler)

		require.NotNil(t, srv)
		require.Equal(t, ":1234", srv.Addr)
		require.NotNil(t, srv.Handler)

		// ReadHeaderTimeout bounds the time a slow client can spend sending
		// request headers. A zero value lets a slow-loris client hold a
		// goroutine and connection forever.
		require.Equal(t, DefaultReadHeaderTimeout, srv.ReadHeaderTimeout)
		require.NotZero(t, srv.ReadHeaderTimeout)

		// IdleTimeout reaps idle keep-alive connections so they cannot
		// accumulate indefinitely.
		require.Equal(t, DefaultIdleTimeout, srv.IdleTimeout)
		require.NotZero(t, srv.IdleTimeout)

		// ReadTimeout and WriteTimeout are intentionally left unset: the
		// reverse proxy streams multi-GB image layers, and these cap the
		// whole request/response including body, which would kill legitimate
		// large transfers on slow links.
		require.Zero(t, srv.ReadTimeout)
		require.Zero(t, srv.WriteTimeout)
	})
}
