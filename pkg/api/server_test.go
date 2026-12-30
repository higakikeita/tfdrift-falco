package api

import (
	"context"
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestServerStart_OccupiedPortReturnsError ensures a bind failure is
// returned to the caller instead of terminating the process.
func TestServerStart_OccupiedPortReturnsError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	port := listener.Addr().(*net.TCPAddr).Port
	s := &Server{port: port}

	err = s.Start(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "listen")
}
