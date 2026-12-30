package notifier

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/keitahigaki/tfdrift-falco/pkg/config"
	"github.com/keitahigaki/tfdrift-falco/pkg/types"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSend_GenericWebhookWithHeaders(t *testing.T) {
	var gotHeader string
	var gotPayload map[string]interface{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Get("X-Test-Token")
		require.NoError(t, json.NewDecoder(r.Body).Decode(&gotPayload))
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	m := &Manager{cfg: config.NotificationsConfig{
		Webhook: config.WebhookConfig{
			Enabled: true,
			URL:     server.URL,
			Headers: map[string]string{"X-Test-Token": "secret"},
		},
	}}
	err := m.Send(&types.DriftAlert{Severity: "high", ResourceType: "aws_s3_bucket", ResourceName: "b"})
	require.NoError(t, err)
	assert.Equal(t, "secret", gotHeader)
	assert.Equal(t, "terraform_drift_detected", gotPayload["event"])
	assert.Equal(t, "aws_s3_bucket", gotPayload["resource_type"])
}

func TestSend_GenericWebhookNon2xx(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	m := &Manager{cfg: config.NotificationsConfig{
		Webhook: config.WebhookConfig{Enabled: true, URL: server.URL},
	}}
	err := m.Send(&types.DriftAlert{Severity: "low"})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "webhook")
}

func TestFalcoPriority_ConfigOverride(t *testing.T) {
	m := &Manager{cfg: config.NotificationsConfig{
		FalcoOutput: config.FalcoOutputConfig{Enabled: true, Priority: "Critical"},
	}}
	assert.Equal(t, "Critical", m.falcoPriority("low"))

	m.cfg.FalcoOutput.Priority = "bogus"
	assert.Equal(t, "Notice", m.falcoPriority("low"))

	m.cfg.FalcoOutput.Priority = ""
	assert.Equal(t, "Error", m.falcoPriority("high"))
}
