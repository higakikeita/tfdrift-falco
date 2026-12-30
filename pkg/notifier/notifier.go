// Package notifier handles alert notifications via multiple channels.
package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/keitahigaki/tfdrift-falco/pkg/config"
	"github.com/keitahigaki/tfdrift-falco/pkg/diff"
	"github.com/keitahigaki/tfdrift-falco/pkg/telemetry"
	"github.com/keitahigaki/tfdrift-falco/pkg/types"
	"go.opentelemetry.io/otel/trace"
)

// Manager manages notification delivery.
// defaultWebhookTimeout bounds a single webhook delivery so a stalled
// endpoint cannot block notification delivery indefinitely.
const defaultWebhookTimeout = 10 * time.Second

type Manager struct {
	cfg       config.NotificationsConfig
	formatter *diff.Formatter
	client    *http.Client
}

// NewManager creates a new notification manager
func NewManager(cfg config.NotificationsConfig) (*Manager, error) {
	formatter := diff.NewFormatter(false) // No colors for notifications

	return &Manager{
		cfg:       cfg,
		formatter: formatter,
		client:    &http.Client{Timeout: defaultWebhookTimeout},
	}, nil
}

// Send sends a drift alert to configured channels
func (m *Manager) Send(alert *types.DriftAlert) error {
	_, span := telemetry.StartSpan(context.Background(), "notifier.send",
		trace.WithAttributes(
			telemetry.AttrSeverity.String(alert.Severity),
			telemetry.AttrResourceType.String(alert.ResourceType),
			telemetry.AttrResourceID.String(alert.ResourceID),
		),
	)
	defer span.End()

	var errors []error

	if m.cfg.Slack.Enabled {
		span.AddEvent("sending_slack")
		if err := m.sendSlack(alert); err != nil {
			errors = append(errors, fmt.Errorf("slack: %w", err))
		}
	}

	if m.cfg.Discord.Enabled {
		span.AddEvent("sending_discord")
		if err := m.sendDiscord(alert); err != nil {
			errors = append(errors, fmt.Errorf("discord: %w", err))
		}
	}

	if m.cfg.Webhook.Enabled {
		span.AddEvent("sending_webhook")
		if err := m.sendGenericWebhook(alert); err != nil {
			errors = append(errors, fmt.Errorf("webhook: %w", err))
		}
	}

	if m.cfg.FalcoOutput.Enabled {
		span.AddEvent("sending_falco_output")
		if err := m.sendFalcoOutput(alert); err != nil {
			errors = append(errors, fmt.Errorf("falco: %w", err))
		}
	}

	if len(errors) > 0 {
		err := fmt.Errorf("notification errors: %v", errors)
		telemetry.RecordError(span, err)
		return err
	}

	telemetry.SetOK(span)
	return nil
}

// sendSlack sends alert to Slack
func (m *Manager) sendSlack(alert *types.DriftAlert) error {
	// Use Markdown formatter for Slack
	markdownText := m.formatter.FormatMarkdown(alert)

	// Also include Slack blocks for better formatting
	blocks := m.formatSlackMessage(alert)

	payload := map[string]interface{}{
		"channel": m.cfg.Slack.Channel,
		"text":    markdownText, // Fallback text
		"blocks":  blocks,
	}

	return m.sendWebhook(m.cfg.Slack.WebhookURL, payload)
}

// formatSlackMessage formats the alert for Slack
func (m *Manager) formatSlackMessage(alert *types.DriftAlert) []map[string]interface{} {
	severityEmoji := map[string]string{
		"critical": ":rotating_light:",
		"high":     ":warning:",
		"medium":   ":large_orange_diamond:",
		"low":      ":information_source:",
	}

	emoji := severityEmoji[alert.Severity]

	return []map[string]interface{}{
		{
			"type": "header",
			"text": map[string]string{
				"type": "plain_text",
				"text": fmt.Sprintf("%s Drift Detected: %s.%s", emoji, alert.ResourceType, alert.ResourceName),
			},
		},
		{
			"type": "section",
			"fields": []map[string]string{
				{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Attribute:*\n`%s`", alert.Attribute),
				},
				{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Severity:*\n`%s`", alert.Severity),
				},
				{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*Changed:*\n`%v` → `%v`", alert.OldValue, alert.NewValue),
				},
				{
					"type": "mrkdwn",
					"text": fmt.Sprintf("*User:*\n%s", alert.UserIdentity.UserName),
				},
			},
		},
		{
			"type": "context",
			"elements": []map[string]string{
				{
					"type": "mrkdwn",
					"text": fmt.Sprintf("Resource ID: `%s` | Time: %s", alert.ResourceID, alert.Timestamp),
				},
			},
		},
	}
}

// sendDiscord sends alert to Discord
func (m *Manager) sendDiscord(alert *types.DriftAlert) error {
	severityColor := map[string]int{
		"critical": 0xFF0000, // Red
		"high":     0xFF8C00, // Orange
		"medium":   0xFFFF00, // Yellow
		"low":      0x00FF00, // Green
	}

	embed := map[string]interface{}{
		"title":       fmt.Sprintf("Drift Detected: %s.%s", alert.ResourceType, alert.ResourceName),
		"description": fmt.Sprintf("Attribute `%s` was modified", alert.Attribute),
		"color":       severityColor[alert.Severity],
		"fields": []map[string]interface{}{
			{
				"name":   "Old Value",
				"value":  fmt.Sprintf("`%v`", alert.OldValue),
				"inline": true,
			},
			{
				"name":   "New Value",
				"value":  fmt.Sprintf("`%v`", alert.NewValue),
				"inline": true,
			},
			{
				"name":  "User",
				"value": alert.UserIdentity.UserName,
			},
			{
				"name":  "Resource ID",
				"value": fmt.Sprintf("`%s`", alert.ResourceID),
			},
		},
		"timestamp": alert.Timestamp,
	}

	payload := map[string]interface{}{
		"embeds": []map[string]interface{}{embed},
	}

	return m.sendWebhook(m.cfg.Discord.WebhookURL, payload)
}

// sendFalcoOutput sends alert as Falco-compatible output
func (m *Manager) sendFalcoOutput(alert *types.DriftAlert) error {
	// Format as Falco JSON output
	falcoEvent := map[string]interface{}{
		"output": fmt.Sprintf("Terraform drift detected: %s.%s attribute %s changed from %v to %v (user=%s resource=%s)",
			alert.ResourceType, alert.ResourceName, alert.Attribute,
			alert.OldValue, alert.NewValue,
			alert.UserIdentity.UserName, alert.ResourceID),
		"priority": m.falcoPriority(alert.Severity),
		"rule":     "Terraform Drift Detection",
		"time":     alert.Timestamp,
		"output_fields": map[string]interface{}{
			"resource.type":   alert.ResourceType,
			"resource.name":   alert.ResourceName,
			"resource.id":     alert.ResourceID,
			"drift.attribute": alert.Attribute,
			"drift.old_value": alert.OldValue,
			"drift.new_value": alert.NewValue,
			"user.name":       alert.UserIdentity.UserName,
			"severity":        alert.Severity,
		},
	}

	// Write to stdout in JSON format (standard Falco output pattern)
	jsonData, err := json.MarshalIndent(falcoEvent, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal Falco event: %w", err)
	}

	_, err = os.Stdout.Write(append(jsonData, '\n'))
	if err != nil {
		return fmt.Errorf("failed to write to stdout: %w", err)
	}

	return nil
}

// sendGenericWebhook delivers the alert to the configured generic webhook
// with the configured headers and a stable payload contract.
func (m *Manager) sendGenericWebhook(alert *types.DriftAlert) error {
	if m.cfg.Webhook.URL == "" {
		return fmt.Errorf("webhook enabled but url is empty")
	}
	payload := map[string]interface{}{
		"event":         "terraform_drift_detected",
		"severity":      alert.Severity,
		"resource_type": alert.ResourceType,
		"resource_name": alert.ResourceName,
		"resource_id":   alert.ResourceID,
		"attribute":     alert.Attribute,
		"old_value":     alert.OldValue,
		"new_value":     alert.NewValue,
		"user_name":     alert.UserIdentity.UserName,
		"timestamp":     alert.Timestamp,
	}
	return m.sendWebhookWithHeaders(m.cfg.Webhook.URL, payload, m.cfg.Webhook.Headers)
}

// sendWebhook sends a generic webhook
func (m *Manager) sendWebhook(url string, payload interface{}) error {
	return m.sendWebhookWithHeaders(url, payload, nil)
}

func (m *Manager) sendWebhookWithHeaders(url string, payload interface{}, headers map[string]string) error {
	jsonData, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("failed to marshal payload: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), defaultWebhookTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(jsonData))
	if err != nil {
		return fmt.Errorf("failed to create webhook request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	client := m.client
	if client == nil {
		client = &http.Client{Timeout: defaultWebhookTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("failed to send webhook: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 400 {
		return fmt.Errorf("webhook returned error status: %d", resp.StatusCode)
	}

	return nil
}

// mapSeverityToPriority maps severity to Falco priority
func (m *Manager) mapSeverityToPriority(severity string) string {
	mapping := map[string]string{
		"critical": "Critical",
		"high":     "Error",
		"medium":   "Warning",
		"low":      "Notice",
	}

	if priority, ok := mapping[severity]; ok {
		return priority
	}

	return "Info"
}

// falcoPriority returns the configured Falco output priority when set to a
// valid Falco priority, otherwise it derives one from the alert severity.
func (m *Manager) falcoPriority(severity string) string {
	for _, p := range []string{"Emergency", "Alert", "Critical", "Error", "Warning", "Notice", "Info", "Debug"} {
		if strings.EqualFold(m.cfg.FalcoOutput.Priority, p) {
			return p
		}
	}
	return m.mapSeverityToPriority(severity)
}
