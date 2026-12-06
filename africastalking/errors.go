package africastalking

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

// knownGatewayMessages are fixed, non-sensitive summary messages returned by
// Africa's Talking when Recipients is empty.
var knownGatewayMessages = map[string]bool{
	"InvalidSenderId":     true,
	"InvalidPhoneNumber":  true,
	"UserInBlackList":     true,
	"InsufficientBalance": true,
	"RiskHold":            true,
}

// toHTTPError translates a non-2xx HTTP response into a safe *smskit.ProviderError.
func toHTTPError(httpStatus int, body []byte) *smskit.ProviderError {
	e := &smskit.ProviderError{
		Provider:   providerName,
		HTTPStatus: httpStatus,
	}
	if json.Valid(body) {
		e.Raw = json.RawMessage(body)
	}
	switch {
	case httpStatus == http.StatusBadRequest:
		e.Kind = smskit.ErrorInvalidRequest
	case httpStatus == http.StatusUnauthorized:
		e.Kind = smskit.ErrorAuthentication
	case httpStatus == http.StatusForbidden:
		e.Kind = smskit.ErrorAuthorization
	case httpStatus == http.StatusTooManyRequests:
		e.Kind, e.Retryable = smskit.ErrorRateLimited, true
	case httpStatus >= 500 && httpStatus < 600:
		e.Kind, e.Retryable = smskit.ErrorTemporary, true
	case httpStatus >= 400 && httpStatus < 500:
		e.Kind = smskit.ErrorRejected
	default:
		e.Kind = smskit.ErrorProvider
	}
	e.Message = http.StatusText(httpStatus)
	if e.Message == "" {
		e.Message = "request failed"
	}
	return e
}

// toRecipientError translates a failed Africa's Talking per-recipient statusCode
// into a safe *smskit.ProviderError without leaking recipient numbers or secrets.
func toRecipientError(httpStatus int, rec recipient, body []byte) *smskit.ProviderError {
	e := &smskit.ProviderError{
		Provider:   providerName,
		Code:       strconv.Itoa(rec.StatusCode),
		HTTPStatus: httpStatus,
	}
	if json.Valid(body) {
		e.Raw = json.RawMessage(body)
	}
	switch rec.StatusCode {
	case 401:
		e.Kind, e.Message = smskit.ErrorRejected, "risk hold"
	case 402:
		e.Kind, e.Message = smskit.ErrorInvalidRequest, "invalid sender id"
	case 403:
		e.Kind, e.Message = smskit.ErrorInvalidRequest, "invalid phone number"
	case 404:
		e.Kind, e.Message = smskit.ErrorRejected, "unsupported number type"
	case 405:
		e.Kind, e.Message = smskit.ErrorRejected, "insufficient balance"
	case 406:
		e.Kind, e.Message = smskit.ErrorRejected, "recipient blacklisted"
	case 407:
		e.Kind, e.Message = smskit.ErrorRejected, "could not route"
	case 500, 501, 502:
		e.Kind, e.Retryable, e.Message = smskit.ErrorTemporary, true, "provider gateway error"
	default:
		if rec.StatusCode >= 500 && rec.StatusCode < 600 {
			e.Kind, e.Retryable, e.Message = smskit.ErrorTemporary, true, "provider temporary error"
		} else {
			e.Kind, e.Message = smskit.ErrorRejected, "recipient rejected"
		}
	}
	return e
}

// toEmptyRecipientsError handles a 2xx response containing no Recipients entries.
func toEmptyRecipientsError(httpStatus int, gatewayMsg string, body []byte) *smskit.ProviderError {
	e := &smskit.ProviderError{
		Provider:   providerName,
		Kind:       smskit.ErrorRejected,
		Message:    "no recipients accepted",
		HTTPStatus: httpStatus,
	}
	if json.Valid(body) {
		e.Raw = json.RawMessage(body)
	}
	trimmed := strings.TrimSpace(gatewayMsg)
	if knownGatewayMessages[trimmed] {
		e.Message = trimmed
		if trimmed == "InvalidSenderId" || trimmed == "InvalidPhoneNumber" {
			e.Kind = smskit.ErrorInvalidRequest
		}
	}
	return e
}
