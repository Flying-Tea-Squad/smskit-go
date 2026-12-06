package africastalking

// sendResponse is the Africa's Talking SMS API response envelope.
type sendResponse struct {
	SMSMessageData smsMessageData `json:"SMSMessageData"`
}

type smsMessageData struct {
	Message    string      `json:"Message"`
	Recipients []recipient `json:"Recipients"`
}

type recipient struct {
	StatusCode int    `json:"statusCode"`
	Number     string `json:"number"`
	Cost       string `json:"cost"`
	Status     string `json:"status"`
	MessageID  string `json:"messageId"`
}
