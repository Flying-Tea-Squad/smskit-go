package safravo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
	"github.com/Flying-Tea-Squad/smskit-go/internal/transport"
)

const (
	providerName   = "safravo"
	defaultBaseURL = "https://api.safravo.co.ke"
)

// Config configures a Safravo SMS client.
type Config struct {
	APIKey     string
	PartnerID  string
	SenderID   string       // optional default shortcode; overridden by SMSMessage.From
	BaseURL    string       // optional; tests point this at httptest
	HTTPClient *http.Client // optional; never modified
	UserAgent  string       // optional
}

// Client talks to the Safravo SMS API. It is safe for concurrent use.
type Client struct {
	apiKey    string
	partnerID string
	senderID  string
	baseURL   string
	transport *transport.Client
}

// New validates cfg and returns a Client. It makes no network calls.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("safravo: api key is required: %w", smskit.ErrInvalidRequest)
	}
	if strings.TrimSpace(cfg.PartnerID) == "" {
		return nil, fmt.Errorf("safravo: partner id is required: %w", smskit.ErrInvalidRequest)
	}
	base := cfg.BaseURL
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		apiKey:    cfg.APIKey,
		partnerID: cfg.PartnerID,
		senderID:  cfg.SenderID,
		baseURL:   strings.TrimRight(base, "/"),
		transport: transport.New(cfg.HTTPClient, cfg.UserAgent),
	}, nil
}

// postJSON sends payload as JSON to the configured Safravo endpoint.
func (c *Client) postJSON(ctx context.Context, path string, payload any) (int, []byte, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, nil, fmt.Errorf("safravo: encode request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, bytes.NewReader(body))
	if err != nil {
		return 0, nil, fmt.Errorf("safravo: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	status, resp, err := c.transport.Do(ctx, req)
	if err != nil {
		// Never retried: the provider may already have the message.
		return status, nil, &smskit.ProviderError{
			Provider:   providerName,
			Kind:       smskit.ErrorTransport,
			Message:    err.Error(),
			HTTPStatus: status,
		}
	}
	return status, resp, nil
}
