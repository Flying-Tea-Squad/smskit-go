package safravo

import (
	"encoding/json"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

type sendRequest struct {
	APIKey     string `json:"apikey"`
	PartnerID  string `json:"partnerID"`
	Mobile     string `json:"mobile"`
	Message    string `json:"message"`
	Shortcode  string `json:"shortcode"`
	TimeToSend string `json:"timeToSend,omitempty"`
}

type sendResponse struct {
	ID                string `json:"id"`
	Status            string `json:"status"`
	Mobile            string `json:"mobile"`
	ProviderMessageID string `json:"providerMessageId"`
}

// DeliveryReport represents a parsed Safravo message.status_updated webhook.
type DeliveryReport struct {
	EventID        string
	Event          string
	CreatedAt      string
	WorkspaceID    string
	MessageID      string
	Status         smskit.MessageStatus
	ProviderStatus string
	FailureReason  string
	Raw            json.RawMessage
}

// InboundMessage represents a parsed Safravo inbound message.created webhook.
type InboundMessage struct {
	EventID        string
	Event          string
	CreatedAt      string
	WorkspaceID    string
	MessageID      string
	ConversationID string
	Channel        string
	Direction      string
	Type           string
	Text           string
	From           string
	ContactID      string
	ContactName    string
	Raw            json.RawMessage
}
