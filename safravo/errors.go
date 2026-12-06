package safravo

import (
	"encoding/json"
	"net/http"
	"strconv"

	smskit "github.com/Flying-Tea-Squad/smskit-go"
)

type smsErrorEnvelope struct {
	StatusCode   int    `json:"statusCode"`
	Error        string `json:"error"`
	Code         string `json:"code"`
	Message      string `json:"message"`
	ProviderCode int    `json:"providerCode"`
}

type apiErrorEnvelope struct {
	Error struct {
		Code       string `json:"code"`
		Message    string `json:"message"`
		StatusCode int    `json:"statusCode"`
		RequestID  string `json:"request_id"`
	} `json:"error"`
}

type providerCodeMapping struct {
	kind      smskit.ErrorKind
	retryable bool
	message   string
}

var providerCodes = map[int]providerCodeMapping{
	1001: {kind: smskit.ErrorInvalidRequest, message: "invalid sender id"},
	1002: {kind: smskit.ErrorRejected, message: "network not allowed"},
	1003: {kind: smskit.ErrorInvalidRequest, message: "invalid mobile number"},
	1004: {kind: smskit.ErrorRejected, message: "insufficient credits"},
	1005: {kind: smskit.ErrorTemporary, retryable: true, message: "provider system error"},
	1006: {kind: smskit.ErrorAuthentication, message: "invalid credentials"},
	1008: {kind: smskit.ErrorProvider, message: "no delivery report"},
	4090: {kind: smskit.ErrorTemporary, retryable: true, message: "internal provider error"},
	4091: {kind: smskit.ErrorInvalidRequest, message: "partner id missing"},
	4092: {kind: smskit.ErrorAuthentication, message: "api key missing"},
	4093: {kind: smskit.ErrorAuthentication, message: "account details not found"},
}

var apiErrorCodes = map[string]smskit.ErrorKind{
	"unauthorized":                       smskit.ErrorAuthentication,
	"invalid_api_key":                    smskit.ErrorAuthentication,
	"SMS_PROVIDER_AUTHENTICATION_FAILED": smskit.ErrorAuthentication,
	"forbidden":                          smskit.ErrorAuthorization,
	"validation_error":                   smskit.ErrorInvalidRequest,
	"channel_unavailable":                smskit.ErrorRejected,
	"rate_limit_exceeded":                smskit.ErrorRateLimited,
	"internal_error":                     smskit.ErrorTemporary,
}

func toError(httpStatus int, body []byte) error {
	e := &smskit.ProviderError{
		Provider:   providerName,
		HTTPStatus: httpStatus,
		Message:    http.StatusText(httpStatus),
	}
	if json.Valid(body) {
		e.Raw = json.RawMessage(body)
	}

	e.Kind, e.Retryable = classifyHTTPStatus(httpStatus)
	if httpStatus/100 == 2 && e.Message == "" {
		e.Message = "request rejected"
	}

	var smsErr smsErrorEnvelope
	if json.Unmarshal(body, &smsErr) == nil {
		if smsErr.Code != "" {
			e.Code = smsErr.Code
			if k, ok := apiErrorCodes[smsErr.Code]; ok {
				e.Kind = k
				e.Retryable = k == smskit.ErrorRateLimited || k == smskit.ErrorTemporary
			}
		}
		if smsErr.ProviderCode != 0 {
			if e.Code == "" {
				e.Code = strconv.Itoa(smsErr.ProviderCode)
			}
			if mapped, ok := providerCodes[smsErr.ProviderCode]; ok {
				e.Kind = mapped.kind
				e.Retryable = mapped.retryable
				e.Message = mapped.message
			}
		}
	}

	var apiErr apiErrorEnvelope
	if json.Unmarshal(body, &apiErr) == nil && apiErr.Error.Code != "" {
		e.Code = apiErr.Error.Code
		if k, ok := apiErrorCodes[apiErr.Error.Code]; ok {
			e.Kind = k
			e.Retryable = k == smskit.ErrorRateLimited || k == smskit.ErrorTemporary
		}
	}

	return e
}

func classifyHTTPStatus(httpStatus int) (smskit.ErrorKind, bool) {
	switch {
	case httpStatus == http.StatusBadRequest || httpStatus == http.StatusNotFound:
		return smskit.ErrorInvalidRequest, false
	case httpStatus == http.StatusUnauthorized:
		return smskit.ErrorAuthentication, false
	case httpStatus == http.StatusForbidden:
		return smskit.ErrorAuthorization, false
	case httpStatus == http.StatusUnprocessableEntity:
		return smskit.ErrorRejected, false
	case httpStatus == http.StatusTooManyRequests:
		return smskit.ErrorRateLimited, true
	case httpStatus == http.StatusInternalServerError ||
		httpStatus == http.StatusBadGateway ||
		httpStatus == http.StatusServiceUnavailable ||
		httpStatus == http.StatusGatewayTimeout:
		return smskit.ErrorTemporary, true
	case httpStatus/100 == 2:
		return smskit.ErrorRejected, false
	default:
		return smskit.ErrorProvider, false
	}
}
