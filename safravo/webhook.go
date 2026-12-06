package safravo

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

const (
	// SignatureHeader is the HTTP header carrying the Safravo HMAC-SHA256 signature.
	SignatureHeader = "X-Safravo-Signature"
	// DeliveryHeader is the HTTP header carrying the unique webhook delivery ID.
	DeliveryHeader = "X-Safravo-Delivery"
	// EventHeader is the HTTP header carrying the webhook event type.
	EventHeader = "X-Safravo-Event"

	signaturePrefix    = "sha256="
	maxWebhookBodySize = 1 << 20
)

// ErrInvalidSignature indicates a missing, malformed, or mismatched webhook signature.
var ErrInvalidSignature = errors.New("safravo: invalid webhook signature")

// VerifySignature reports whether signature is a valid X-Safravo-Signature
// ("sha256=<hex>") HMAC-SHA256 of rawBody computed with secret.
func VerifySignature(secret, rawBody []byte, signature string) error {
	if len(secret) == 0 || !strings.HasPrefix(signature, signaturePrefix) {
		return ErrInvalidSignature
	}
	hexSig := strings.TrimPrefix(signature, signaturePrefix)
	got, err := hex.DecodeString(hexSig)
	if err != nil || len(got) != sha256.Size {
		return ErrInvalidSignature
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(rawBody)
	expected := mac.Sum(nil)
	if !hmac.Equal(got, expected) {
		return ErrInvalidSignature
	}
	return nil
}

// VerifyRequest reads up to 1 MiB from r.Body and verifies X-Safravo-Signature
// before returning the raw body bytes.
func VerifyRequest(secret []byte, r *http.Request) ([]byte, error) {
	if r == nil || r.Body == nil {
		return nil, ErrInvalidSignature
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxWebhookBodySize+1))
	if err != nil {
		return nil, fmt.Errorf("safravo: read webhook body: %w", err)
	}
	if int64(len(body)) > maxWebhookBodySize {
		return nil, fmt.Errorf("safravo: webhook body exceeds %d bytes", maxWebhookBodySize)
	}
	if err := VerifySignature(secret, body, r.Header.Get(SignatureHeader)); err != nil {
		return nil, err
	}
	return body, nil
}

type webhookEnvelope struct {
	ID          string          `json:"id"`
	Event       string          `json:"event"`
	CreatedAt   string          `json:"created_at"`
	WorkspaceID string          `json:"workspace_id"`
	Data        json.RawMessage `json:"data"`
}

type statusUpdatedData struct {
	MessageID     string `json:"message_id"`
	Status        string `json:"status"`
	FailureReason string `json:"failure_reason"`
}

type messageCreatedData struct {
	MessageID      string `json:"message_id"`
	ConversationID string `json:"conversation_id"`
	Channel        string `json:"channel"`
	Direction      string `json:"direction"`
	Type           string `json:"type"`
	Text           string `json:"text"`
	From           string `json:"from"`
	Contact        struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	} `json:"contact"`
}

// ParseDeliveryReport parses a verified message.status_updated webhook payload.
// Unrecognized statuses are mapped to smskit.StatusUnknown.
func ParseDeliveryReport(body []byte) (*DeliveryReport, error) {
	var env webhookEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("safravo: decode webhook: %w", err)
	}
	if env.Event != "message.status_updated" {
		return nil, fmt.Errorf("safravo: unexpected webhook event %q", env.Event)
	}
	var data statusUpdatedData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, fmt.Errorf("safravo: decode status_updated data: %w", err)
	}
	if data.MessageID == "" {
		return nil, fmt.Errorf("safravo: missing message_id in delivery report")
	}
	return &DeliveryReport{
		EventID:        env.ID,
		Event:          env.Event,
		CreatedAt:      env.CreatedAt,
		WorkspaceID:    env.WorkspaceID,
		MessageID:      data.MessageID,
		Status:         smskit.NormalizeStatus(data.Status, statusMapping),
		ProviderStatus: data.Status,
		FailureReason:  data.FailureReason,
		Raw:            json.RawMessage(body),
	}, nil
}

// ParseInboundMessage parses a verified inbound message.created webhook payload.
func ParseInboundMessage(body []byte) (*InboundMessage, error) {
	var env webhookEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("safravo: decode webhook: %w", err)
	}
	if env.Event != "message.created" {
		return nil, fmt.Errorf("safravo: unexpected webhook event %q", env.Event)
	}
	var data messageCreatedData
	if err := json.Unmarshal(env.Data, &data); err != nil {
		return nil, fmt.Errorf("safravo: decode message.created data: %w", err)
	}
	if data.Direction != "inbound" {
		return nil, fmt.Errorf("safravo: expected inbound message direction, got %q", data.Direction)
	}
	if data.MessageID == "" {
		return nil, fmt.Errorf("safravo: missing message_id in inbound message")
	}
	return &InboundMessage{
		EventID:        env.ID,
		Event:          env.Event,
		CreatedAt:      env.CreatedAt,
		WorkspaceID:    env.WorkspaceID,
		MessageID:      data.MessageID,
		ConversationID: data.ConversationID,
		Channel:        data.Channel,
		Direction:      data.Direction,
		Type:           data.Type,
		Text:           data.Text,
		From:           data.From,
		ContactID:      data.Contact.ID,
		ContactName:    data.Contact.Name,
		Raw:            json.RawMessage(body),
	}, nil
}
