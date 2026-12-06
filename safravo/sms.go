package safravo

import (
	"context"
	"encoding/json"
	"fmt"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

const sendPath = "/sms/v1/messages"

var _ smskit.SMSSender = (*Client)(nil)

var statusMapping = map[string]smskit.MessageStatus{
	"accepted":  smskit.StatusAccepted,
	"queued":    smskit.StatusQueued,
	"sent":      smskit.StatusSent,
	"delivered": smskit.StatusDelivered,
	"read":      smskit.StatusRead,
	"failed":    smskit.StatusFailed,
}

// SendSMS sends one transactional SMS via POST /sms/v1/messages.
// It uses msg.From if set, falling back to Config.SenderID.
// SendSMS never retries automatically.
func (c *Client) SendSMS(ctx context.Context, msg smskit.SMSMessage) (*smskit.SendResult, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}
	sender := msg.From
	if sender == "" {
		sender = c.senderID
	}
	if sender == "" {
		return nil, fmt.Errorf("safravo: sender (From or Config.SenderID) is required: %w", smskit.ErrInvalidRequest)
	}

	reqPayload := sendRequest{
		APIKey:    c.apiKey,
		PartnerID: c.partnerID,
		Mobile:    msg.To,
		Message:   msg.Body,
		Shortcode: sender,
	}
	status, body, err := c.postJSON(ctx, sendPath, reqPayload)
	if err != nil {
		return nil, err
	}
	return parseSendResponse(status, body)
}

func parseSendResponse(status int, body []byte) (*smskit.SendResult, error) {
	if status/100 != 2 {
		return nil, toError(status, body)
	}
	var r sendResponse
	if err := json.Unmarshal(body, &r); err != nil {
		// The message may have been dispatched: not retryable.
		return nil, &smskit.ProviderError{
			Provider:   providerName,
			Kind:       smskit.ErrorProvider,
			Message:    "malformed response",
			HTTPStatus: status,
		}
	}
	if r.ID == "" && r.Status == "" {
		return nil, &smskit.ProviderError{
			Provider:   providerName,
			Kind:       smskit.ErrorProvider,
			Message:    "malformed response",
			HTTPStatus: status,
			Raw:        json.RawMessage(body),
		}
	}
	normalized := smskit.NormalizeStatus(r.Status, statusMapping)
	if normalized == smskit.StatusFailed {
		return nil, toError(status, body)
	}
	return &smskit.SendResult{
		MessageID:      r.ID,
		Status:         normalized,
		Provider:       providerName,
		ProviderStatus: r.Status,
		Raw:            json.RawMessage(body),
	}, nil
}
