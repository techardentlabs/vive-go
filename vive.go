// Package vive is the official Go client for the RoutMe messaging API.
package vive

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	DefaultBaseURL = "https://api.routme.io"
	userAgent      = "vive-go/1.1"
)

// Client talks to the RoutMe messaging API.
type Client struct {
	apiKey     string
	baseURL    string
	httpClient *http.Client
	maxRetries int
}

// Option configures a Client.
type Option func(*Client)

func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = strings.TrimRight(url, "/") }
}

func WithHTTPClient(h *http.Client) Option {
	return func(c *Client) { c.httpClient = h }
}

func WithMaxRetries(n int) Option {
	return func(c *Client) { c.maxRetries = n }
}

// New builds a client. An empty apiKey falls back to VIVE_API_KEY.
func New(apiKey string, opts ...Option) (*Client, error) {
	if apiKey == "" {
		apiKey = os.Getenv("VIVE_API_KEY")
	}
	if apiKey == "" {
		return nil, errors.New("vive: an API key is required — pass one or set VIVE_API_KEY")
	}
	baseURL := os.Getenv("VIVE_BASE_URL")
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}

	c := &Client{
		apiKey:     apiKey,
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 30 * time.Second},
		maxRetries: 2,
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// Message is a message as the API returns it.
type Message struct {
	ID             string    `json:"id"`
	OrganizationID string    `json:"organizationId"`
	AppID          string    `json:"appId"`
	ConversationID string    `json:"conversationId"`
	Direction      string    `json:"direction"`
	Kind           string    `json:"kind"`
	Category       string    `json:"category"`
	TemplateName   string    `json:"templateName"`
	Body           string    `json:"body"`
	WAMessageID    string    `json:"waMessageId"`
	Status         string    `json:"status"`
	Error          string    `json:"error"`
	CreatedAt      time.Time `json:"createdAt"`
}

// Error is every non-2xx response from the API.
type Error struct {
	Status    int
	Message   string
	Code      string
	RequestID string
	Fields    map[string]string
}

func (e *Error) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("vive: %s (%s, status %d)", e.Message, e.Code, e.Status)
	}
	return fmt.Sprintf("vive: %s (status %d)", e.Message, e.Status)
}

// Retryable reports whether retrying this exact request may succeed.
func (e *Error) Retryable() bool { return e.Status == 429 || e.Status >= 500 }

// IsAuth reports a rejected or missing API key.
func (e *Error) IsAuth() bool { return e.Status == 401 || e.Status == 403 }

// IsRateLimited reports that the caller exceeded its throughput allowance.
func (e *Error) IsRateLimited() bool { return e.Status == 429 }

type envelope struct {
	Success bool              `json:"success"`
	Message string            `json:"message"`
	Errors  map[string]string `json:"errors"`
	Data    json.RawMessage   `json:"data"`
}

// SendTextInput sends a free-form message. WhatsApp only delivers these inside the 24-hour
// service window, which opens when the contact messages you.
type SendTextInput struct {
	To             string
	Text           string
	IdempotencyKey string
}

// SendTemplateInput sends an approved template, deliverable at any time.
type SendTemplateInput struct {
	To               string
	TemplateName     string
	TemplateLanguage string
	TemplateParams   []string
	Category         string
	IdempotencyKey   string
}

func (c *Client) SendText(ctx context.Context, in SendTextInput) (Message, error) {
	return c.send(ctx, map[string]any{
		"to":   in.To,
		"type": "text",
		"text": in.Text,
	}, in.IdempotencyKey)
}

func (c *Client) SendTemplate(ctx context.Context, in SendTemplateInput) (Message, error) {
	body := map[string]any{
		"to":           in.To,
		"type":         "template",
		"templateName": in.TemplateName,
	}
	if in.TemplateLanguage != "" {
		body["templateLanguage"] = in.TemplateLanguage
	}
	if len(in.TemplateParams) > 0 {
		body["templateParams"] = in.TemplateParams
	}
	if in.Category != "" {
		body["category"] = in.Category
	}
	return c.send(ctx, body, in.IdempotencyKey)
}

// Button is one quick-reply button. ID is echoed back on the reply webhook as replyId —
// route on that, not Title, which stops being unique the moment two buttons read the same.
type Button struct {
	ID    string
	Title string
}

type ListRow struct {
	ID          string
	Title       string
	Description string
}

type ListSection struct {
	Title string
	Rows  []ListRow
}

// SendMediaInput sends an image, video, audio clip, document, or sticker. Supply either
// MediaURL (an https link WhatsApp can fetch) or MediaID (already uploaded to Meta).
type SendMediaInput struct {
	To             string
	Type           string
	MediaURL       string
	MediaID        string
	Caption        string
	Filename       string
	ReplyTo        string
	IdempotencyKey string
}

type SendButtonsInput struct {
	To             string
	Text           string
	Buttons        []Button
	Header         string
	Footer         string
	ReplyTo        string
	IdempotencyKey string
}

type SendListInput struct {
	To             string
	Text           string
	Sections       []ListSection
	ButtonText     string
	Header         string
	Footer         string
	ReplyTo        string
	IdempotencyKey string
}

type SendCTAInput struct {
	To             string
	Text           string
	CTAURL         string
	CTAText        string
	Header         string
	Footer         string
	IdempotencyKey string
}

type SendLocationInput struct {
	To              string
	Latitude        float64
	Longitude       float64
	LocationName    string
	LocationAddress string
	IdempotencyKey  string
}

func (c *Client) SendMedia(ctx context.Context, in SendMediaInput) (Message, error) {
	body := map[string]any{"to": in.To, "type": in.Type}
	putNonEmpty(body, map[string]string{
		"mediaUrl": in.MediaURL, "mediaId": in.MediaID,
		"caption": in.Caption, "filename": in.Filename, "replyTo": in.ReplyTo,
	})
	return c.send(ctx, body, in.IdempotencyKey)
}

// SendButtons sends up to three quick-reply buttons.
func (c *Client) SendButtons(ctx context.Context, in SendButtonsInput) (Message, error) {
	buttons := make([]map[string]string, 0, len(in.Buttons))
	for _, b := range in.Buttons {
		entry := map[string]string{"title": b.Title}
		if b.ID != "" {
			entry["id"] = b.ID
		}
		buttons = append(buttons, entry)
	}
	body := map[string]any{"to": in.To, "type": "buttons", "text": in.Text, "buttons": buttons}
	putNonEmpty(body, map[string]string{"header": in.Header, "footer": in.Footer, "replyTo": in.ReplyTo})
	return c.send(ctx, body, in.IdempotencyKey)
}

// SendList sends a list picker. WhatsApp allows at most ten rows across all sections.
func (c *Client) SendList(ctx context.Context, in SendListInput) (Message, error) {
	sections := make([]map[string]any, 0, len(in.Sections))
	for _, sec := range in.Sections {
		rows := make([]map[string]string, 0, len(sec.Rows))
		for _, r := range sec.Rows {
			entry := map[string]string{"title": r.Title}
			if r.ID != "" {
				entry["id"] = r.ID
			}
			if r.Description != "" {
				entry["description"] = r.Description
			}
			rows = append(rows, entry)
		}
		section := map[string]any{"rows": rows}
		if sec.Title != "" {
			section["title"] = sec.Title
		}
		sections = append(sections, section)
	}
	body := map[string]any{"to": in.To, "type": "list", "text": in.Text, "sections": sections}
	putNonEmpty(body, map[string]string{
		"buttonText": in.ButtonText, "header": in.Header, "footer": in.Footer, "replyTo": in.ReplyTo,
	})
	return c.send(ctx, body, in.IdempotencyKey)
}

// SendCTA sends a message with a button that opens a URL.
func (c *Client) SendCTA(ctx context.Context, in SendCTAInput) (Message, error) {
	body := map[string]any{"to": in.To, "type": "cta_url", "text": in.Text, "ctaUrl": in.CTAURL}
	putNonEmpty(body, map[string]string{"ctaText": in.CTAText, "header": in.Header, "footer": in.Footer})
	return c.send(ctx, body, in.IdempotencyKey)
}

func (c *Client) SendLocation(ctx context.Context, in SendLocationInput) (Message, error) {
	body := map[string]any{
		"to": in.To, "type": "location",
		"latitude": in.Latitude, "longitude": in.Longitude,
	}
	putNonEmpty(body, map[string]string{"locationName": in.LocationName, "locationAddress": in.LocationAddress})
	return c.send(ctx, body, in.IdempotencyKey)
}

// React reacts to a message. An empty emoji removes the reaction.
func (c *Client) React(ctx context.Context, to, reactToWAMessageID, emoji string) (Message, error) {
	return c.send(ctx, map[string]any{
		"to": to, "type": "reaction", "reactTo": reactToWAMessageID, "emoji": emoji,
	}, "")
}

func putNonEmpty(body map[string]any, fields map[string]string) {
	for k, v := range fields {
		if v != "" {
			body[k] = v
		}
	}
}

func (c *Client) send(ctx context.Context, body map[string]any, idempotencyKey string) (Message, error) {
	raw, err := c.post(ctx, "/v1/messages", body, idempotencyKey)
	if err != nil {
		return Message{}, err
	}
	var msg Message
	if err := json.Unmarshal(raw, &msg); err != nil {
		return Message{}, fmt.Errorf("vive: could not decode the response: %w", err)
	}
	return msg, nil
}

func (c *Client) post(ctx context.Context, path string, body map[string]any, idempotencyKey string) (json.RawMessage, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}

	var lastErr error
	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", userAgent)
		if idempotencyKey != "" {
			req.Header.Set("Idempotency-Key", idempotencyKey)
		}

		resp, err := c.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("vive: request failed: %w", err)
			if attempt == c.maxRetries {
				return nil, lastErr
			}
			continue
		}

		data, readErr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if readErr != nil {
			lastErr = fmt.Errorf("vive: could not read the response: %w", readErr)
			if attempt == c.maxRetries {
				return nil, lastErr
			}
			continue
		}

		var env envelope
		_ = json.Unmarshal(data, &env)

		if resp.StatusCode >= 200 && resp.StatusCode < 300 && env.Success {
			return env.Data, nil
		}

		apiErr := &Error{
			Status:    resp.StatusCode,
			Message:   env.Message,
			Fields:    env.Errors,
			RequestID: resp.Header.Get("X-Request-Id"),
		}
		if apiErr.Message == "" {
			apiErr.Message = fmt.Sprintf("request failed with status %d", resp.StatusCode)
		}
		apiErr.Code = env.Errors["reason"]

		if !apiErr.Retryable() || attempt == c.maxRetries {
			return nil, apiErr
		}
		lastErr = apiErr
	}
	return nil, lastErr
}

func backoff(attempt int) time.Duration {
	d := time.Duration(1<<(attempt-1)) * time.Second
	if d > 8*time.Second {
		d = 8 * time.Second
	}
	return d + time.Duration(rand.Intn(250))*time.Millisecond
}

// VerifyWebhookSignature checks the X-Vive-Signature header on an incoming webhook.
//
// Pass the raw request body — a re-marshalled struct produces different bytes and will not
// match. Comparison is constant-time.
func VerifyWebhookSignature(rawBody []byte, signatureHeader, signingSecret string) bool {
	if signatureHeader == "" || signingSecret == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(signingSecret))
	mac.Write(rawBody)
	expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(signatureHeader), []byte(expected))
}

// WebhookEvent is the envelope RoutMe delivers to your endpoint.
type WebhookEvent struct {
	Event string          `json:"event"`
	Data  json.RawMessage `json:"data"`
}

// ParseWebhook verifies and decodes a webhook in one call.
func ParseWebhook(rawBody []byte, signatureHeader, signingSecret string) (WebhookEvent, error) {
	if !VerifyWebhookSignature(rawBody, signatureHeader, signingSecret) {
		return WebhookEvent{}, errors.New("vive: webhook signature verification failed")
	}
	var ev WebhookEvent
	if err := json.Unmarshal(rawBody, &ev); err != nil {
		return WebhookEvent{}, fmt.Errorf("vive: could not decode the webhook: %w", err)
	}
	return ev, nil
}
