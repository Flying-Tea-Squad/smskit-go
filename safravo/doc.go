// Package safravo implements a Safravo SMS adapter and webhook verification
// for smskit-go.
//
// SendSMS targets Safravo's SMS API (POST /sms/v1/messages) with credential
// fields in the JSON payload. VerifySignature and VerifyRequest validate
// incoming webhook deliveries using HMAC-SHA256 against the raw request body
// and the X-Safravo-Signature header, and ParseDeliveryReport /
// ParseInboundMessage decode verified webhook payloads.
package safravo
