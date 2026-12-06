package africastalking

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
	"github.com/Flying-Tea-Squad/smskit-go/internal/transport"
)

const (
	providerName      = "africastalking"
	productionBaseURL = "https://api.africastalking.com"
	sandboxBaseURL    = "https://api.sandbox.africastalking.com"
)

// Config configures an Africa's Talking client.
type Config struct {
	Username   string
	APIKey     string
	Sandbox    bool
	BaseURL    string       // optional override; tests point this at httptest
	HTTPClient *http.Client // optional; never modified
	UserAgent  string       // optional
}

// Client sends SMS messages through the Africa's Talking API.
// It is safe for concurrent use.
type Client struct {
	username  string
	apiKey    string
	baseURL   string
	transport *transport.Client
}

// New validates cfg and returns a Client. It makes no network calls.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Username) == "" || strings.TrimSpace(cfg.APIKey) == "" {
		return nil, fmt.Errorf("africastalking: username and api key are required: %w", smskit.ErrInvalidRequest)
	}
	base := cfg.BaseURL
	if base == "" {
		if cfg.Sandbox {
			base = sandboxBaseURL
		} else {
			base = productionBaseURL
		}
	}
	return &Client{
		username:  cfg.Username,
		apiKey:    cfg.APIKey,
		baseURL:   strings.TrimRight(base, "/"),
		transport: transport.New(cfg.HTTPClient, cfg.UserAgent),
	}, nil
}

// postForm sends a form-urlencoded POST request with apiKey authentication.
func (c *Client) postForm(ctx context.Context, path string, form url.Values) (int, []byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return 0, nil, fmt.Errorf("africastalking: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("apiKey", c.apiKey)
	status, resp, err := c.transport.Do(ctx, req)
	if err != nil {
		// Never retried: the provider may already have accepted the message.
		return status, nil, &smskit.ProviderError{
			Provider:   providerName,
			Kind:       smskit.ErrorTransport,
			Message:    err.Error(),
			HTTPStatus: status,
		}
	}
	return status, resp, nil
}
