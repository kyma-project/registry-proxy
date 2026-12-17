package reverseproxy

import (
	"testing"

	"github.com/kyma-project/registry-proxy/components/connection/internal/server"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestNew(t *testing.T) {
	t.Run("should return a new reverse proxy", func(t *testing.T) {
		log := zap.NewNop().Sugar()
		proxy, err := New(":1234", "http://connectivity.proxy", "target", "id", "123", "", log)
		require.NoError(t, err)
		require.NotNil(t, proxy)
	})
	t.Run("should set slow-connection timeouts on the server", func(t *testing.T) {
		log := zap.NewNop().Sugar()
		proxy, err := New(":1234", "http://connectivity.proxy", "target", "id", "123", "", log)
		require.NoError(t, err)
		require.Equal(t, server.DefaultReadHeaderTimeout, proxy.HTTPServer.ReadHeaderTimeout)
		require.Equal(t, server.DefaultIdleTimeout, proxy.HTTPServer.IdleTimeout)
	})
	t.Run("return error on invalid connectivityProxyURL", func(t *testing.T) {
		log := zap.NewNop().Sugar()
		_, err := New(":1234", ":invalid", "target", "id", "123", "", log)
		require.Error(t, err)
	})
}
