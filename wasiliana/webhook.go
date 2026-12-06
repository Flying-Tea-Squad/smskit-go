package wasiliana

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

// DeliveryReport is a parsed Wasiliana delivery-report callback.
//
// Wasiliana does not document any webhook signature or authentication header,
// so no signature verification is available. Applications should mitigate
// spoofed callbacks by using a secret URL path, allow-listing Wasiliana's
// published IP addresses (if available), and matching Correlator against
// message_uid values for messages they actually sent.
type DeliveryReport struct {
	Correlator     string
	Phones         []string
	Status         smskit.MessageStatus
	ProviderStatus string
	FailureReason  string
	Raw            json.RawMessage
}

var deliveryStatusMap = map[string]smskit.MessageStatus{
	"0": smskit.StatusSent,
	"1": smskit.StatusDelivered,
	"2": smskit.StatusFailed,
}

// flexString accepts a JSON string or number.
type flexString string

func (f *flexString) UnmarshalJSON(b []byte) error {
	var s string
	if err := json.Unmarshal(b, &s); err == nil {
		*f = flexString(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	*f = flexString(n.String())
	return nil
}

type deliveryPayload struct {
	Phone          []string   `json:"phone"`
	Correlator     string     `json:"correlator"`
	DeliveryStatus flexString `json:"deliveryStatus"`
	FailureReason  string     `json:"failure_reason"`
}

// ParseDeliveryReport parses a Wasiliana delivery-report callback body into a
// DeliveryReport. It never panics.
//
// Wasiliana documents no webhook signature verification; callers must not
// treat a successfully parsed payload as authenticated without external
// mitigations (such as a secret URL path, IP allow-listing, and matching
// Correlator against previously sent messages).
func ParseDeliveryReport(body []byte) (*DeliveryReport, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("wasiliana: empty delivery report body: %w", smskit.ErrInvalidRequest)
	}
	if bytes.Equal(trimmed, []byte("null")) {
		return nil, fmt.Errorf("wasiliana: null delivery report body: %w", smskit.ErrInvalidRequest)
	}

	var p deliveryPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return nil, fmt.Errorf("wasiliana: parse delivery report: %w", err)
	}

	providerStatus := string(p.DeliveryStatus)
	status := smskit.NormalizeStatus(providerStatus, deliveryStatusMap)

	raw := make(json.RawMessage, len(body))
	copy(raw, body)

	return &DeliveryReport{
		Correlator:     p.Correlator,
		Phones:         p.Phone,
		Status:         status,
		ProviderStatus: providerStatus,
		FailureReason:  strings.TrimSpace(p.FailureReason),
		Raw:            raw,
	}, nil
}
