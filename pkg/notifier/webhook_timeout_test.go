package notifier

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestSendWebhook_Timeout ensures a stalled endpoint cannot block
// delivery indefinitely.
func TestSendWebhook_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(2 * time.Second)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	m := &Manager{client: &http.Client{Timeout: 100 * time.Millisecond}}
	start := time.Now()
	err := m.sendWebhook(server.URL, map[string]string{"k": "v"})
	require.Error(t, err)
	require.Less(t, time.Since(start), time.Second)
}
