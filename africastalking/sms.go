package africastalking

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

const sendPath = "/version1/messaging"

var _ smskit.SMSSender = (*Client)(nil)

var statusMapping = map[string]smskit.MessageStatus{
	"processed": smskit.StatusAccepted,
	"submitted": smskit.StatusAccepted,
	"sent":      smskit.StatusSent,
	"success":   smskit.StatusSent,
	"queued":    smskit.StatusQueued,
}

// BulkSMSMessage configures a provider-specific multi-recipient SMS request.
type BulkSMSMessage struct {
	To          []string
	From        string
	Body        string
	BulkSMSMode *int // optional; Africa's Talking defaults to 1 when omitted
	Enqueue     bool // optional; queues messages asynchronously when true
}

// Validate checks that BulkSMSMessage has at least one non-empty recipient and a body.
func (m BulkSMSMessage) Validate() error {
	if len(m.To) == 0 {
		return fmt.Errorf("africastalking: at least one recipient is required: %w", smskit.ErrInvalidRequest)
	}
	for _, to := range m.To {
		if strings.TrimSpace(to) == "" {
			return fmt.Errorf("africastalking: recipient must not be empty: %w", smskit.ErrInvalidRequest)
		}
	}
	if m.Body == "" {
		return fmt.Errorf("africastalking: sms body is required: %w", smskit.ErrInvalidRequest)
	}
	return nil
}

// BulkSendResult contains the per-recipient outcomes of a bulk SMS request.
type BulkSendResult struct {
	Summary    string
	Recipients []RecipientResult
	Raw        json.RawMessage
}

// RecipientResult describes the gateway outcome for one recipient in a bulk send.
type RecipientResult struct {
	Number         string
	MessageID      string
	Status         smskit.MessageStatus
	ProviderStatus string
	StatusCode     int
	Cost           string
	Err            error
}

// SendSMS sends one SMS through Africa's Talking. SendSMS never retries.
func (c *Client) SendSMS(ctx context.Context, msg smskit.SMSMessage) (*smskit.SendResult, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}
	form := c.buildForm(msg.To, msg.From, msg.Body)
	httpStatus, body, resp, err := c.sendAndDecode(ctx, form)
	if err != nil {
		return nil, err
	}
	if len(resp.SMSMessageData.Recipients) == 0 {
		return nil, toEmptyRecipientsError(httpStatus, resp.SMSMessageData.Message, body)
	}
	rec := resp.SMSMessageData.Recipients[0]
	if isFailureRecipient(rec) {
		return nil, toRecipientError(httpStatus, rec, body)
	}
	return &smskit.SendResult{
		MessageID:      rec.MessageID,
		Status:         normalizeRecipientStatus(rec),
		Provider:       providerName,
		ProviderStatus: rec.Status,
		Raw:            json.RawMessage(body),
	}, nil
}

// SendBulkSMS sends an SMS to multiple recipients in a single Africa's Talking
// request. Partial failures are reported per recipient on BulkSendResult.Recipients.
func (c *Client) SendBulkSMS(ctx context.Context, msg BulkSMSMessage) (*BulkSendResult, error) {
	if err := msg.Validate(); err != nil {
		return nil, err
	}
	form := c.buildForm(strings.Join(msg.To, ","), msg.From, msg.Body)
	if msg.BulkSMSMode != nil {
		form.Set("bulkSMSMode", strconv.Itoa(*msg.BulkSMSMode))
	}
	if msg.Enqueue {
		form.Set("enqueue", "1")
	}
	httpStatus, body, resp, err := c.sendAndDecode(ctx, form)
	if err != nil {
		return nil, err
	}
	if len(resp.SMSMessageData.Recipients) == 0 {
		return nil, toEmptyRecipientsError(httpStatus, resp.SMSMessageData.Message, body)
	}
	out := &BulkSendResult{
		Summary:    resp.SMSMessageData.Message,
		Recipients: make([]RecipientResult, 0, len(resp.SMSMessageData.Recipients)),
		Raw:        json.RawMessage(body),
	}
	for _, rec := range resp.SMSMessageData.Recipients {
		rr := RecipientResult{
			Number:         rec.Number,
			MessageID:      rec.MessageID,
			ProviderStatus: rec.Status,
			StatusCode:     rec.StatusCode,
			Cost:           rec.Cost,
		}
		if isFailureRecipient(rec) {
			rr.Status = smskit.StatusFailed
			rr.Err = toRecipientError(httpStatus, rec, body)
		} else {
			rr.Status = normalizeRecipientStatus(rec)
		}
		out.Recipients = append(out.Recipients, rr)
	}
	return out, nil
}

func (c *Client) buildForm(to, from, message string) url.Values {
	form := url.Values{}
	form.Set("username", c.username)
	form.Set("to", to)
	form.Set("message", message)
	if from != "" {
		form.Set("from", from)
	}
	return form
}

func (c *Client) sendAndDecode(ctx context.Context, form url.Values) (int, []byte, *sendResponse, error) {
	httpStatus, body, err := c.postForm(ctx, sendPath, form)
	if err != nil {
		return httpStatus, nil, nil, err
	}
	if httpStatus/100 != 2 {
		return httpStatus, nil, nil, toHTTPError(httpStatus, body)
	}
	var resp sendResponse
	if err := json.Unmarshal(body, &resp); err != nil {
		// The message may have been dispatched: not retryable.
		return httpStatus, nil, nil, &smskit.ProviderError{
			Provider:   providerName,
			Kind:       smskit.ErrorProvider,
			Message:    "malformed response",
			HTTPStatus: httpStatus,
		}
	}
	return httpStatus, body, &resp, nil
}

func isFailureRecipient(rec recipient) bool {
	return rec.StatusCode >= 400
}

func normalizeRecipientStatus(rec recipient) smskit.MessageStatus {
	switch rec.StatusCode {
	case 100:
		return smskit.StatusAccepted
	case 101:
		return smskit.StatusSent
	case 102:
		return smskit.StatusQueued
	default:
		return smskit.NormalizeStatus(rec.Status, statusMapping)
	}
}
