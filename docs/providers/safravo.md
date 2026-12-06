# Safravo Provider Notes

Discovery notes for integrating Safravo's SMS API and webhook verification into `smskit-go`, verified against the official documentation at `https://docs.safravo.com`.

## Third-Party API Availability & Account Requirements

- Safravo exposes a documented REST SMS API for third-party clients at `https://api.safravo.co.ke` (`/sms/v1/*`) alongside its omnichannel API at `https://api.safravo.com` (`/v1/*`).
- Safravo does **not** issue or store messaging provider credentials for public sending. Callers must hold an active Safravo messaging account with:
  - `apikey`: Messaging account API key (`SAFRAVO_SMS_API_KEY`)
  - `partnerID`: Messaging account partner identifier (`SAFRAVO_SMS_PARTNER_ID`)
  - `shortcode`: Approved sender ID (`SAFRAVO_SMS_SENDER_ID`)

## Authentication

- **SMS API (`https://api.safravo.co.ke/sms/v1/*`)**: Credentials (`apikey`, `partnerID`, and `shortcode`) are sent in the JSON request body on each SMS operation.
- **Omnichannel API (`https://api.safravo.com/v1/*`)**: Uses the `X-API-Key` HTTP header with scoped keys.
- All requests must use HTTPS; plain HTTP requests are rejected.

## SMS Send Endpoint

- **Method & Path**: `POST https://api.safravo.co.ke/sms/v1/messages`
- **Headers**: `Content-Type: application/json`, `Accept: application/json`
- **Request Body**:
  ```json
  {
    "apikey": "your-api-key",
    "partnerID": "17042",
    "mobile": "254712345678",
    "message": "Your receipt is ready.",
    "shortcode": "YOUR-SENDER-ID"
  }
  ```
  - `timeToSend` (optional): Future delivery time or Unix timestamp.
- **Sender & Recipient Rules**:
  - `shortcode` is required and must be an approved sender ID. In `smskit-go`, `SMSMessage.From` overrides `safravo.Config.SenderID`; if both are empty, `SendSMS` returns `smskit.ErrInvalidRequest` without making a network call.
  - `mobile` must be in international format (e.g. `254712345678`; omnichannel `/v1/*` endpoints require E.164 with `+`).
  - Standard GSM-7 SMS messages are 160 characters per segment; longer messages are concatenated and billed per segment.
- **Success Response**:
  ```json
  {
    "id": "6a75f98e6a7ffaa197c19424",
    "status": "sent",
    "mobile": "254712345678",
    "providerMessageId": "796220792"
  }
  ```
  - `id` maps to `SendResult.MessageID`.
  - `status` is normalized via `smskit.NormalizeStatus` (`"sent"` -> `StatusSent`, unrecognized -> `StatusUnknown`).

## Errors, Rate Limits, and Retries

- **SMS API Error Shape**:
  ```json
  {
    "statusCode": 401,
    "error": "ProviderAuthenticationError",
    "code": "SMS_PROVIDER_AUTHENTICATION_FAILED",
    "message": "The messaging account credentials were rejected by the provider.",
    "providerCode": 1006
  }
  ```
- **Omnichannel API Error Shape**:
  ```json
  {
    "error": {
      "code": "forbidden",
      "message": "Your API key does not have the write:messages scope.",
      "statusCode": 403,
      "request_id": "req-01HT9ABC"
    }
  }
  ```
- **Documented SMS Provider Codes**:
  - `1001`: Invalid sender ID (`ErrorInvalidRequest`)
  - `1002`: Network not allowed (`ErrorRejected`)
  - `1003`: Invalid mobile number (`ErrorInvalidRequest`)
  - `1004`: Insufficient credits (`ErrorRejected`)
  - `1005`: Provider system error (`ErrorTemporary`, retryable)
  - `1006`: Invalid credentials (`ErrorAuthentication`)
  - `1008`: No delivery report (`ErrorProvider`)
  - `4090`: Internal provider error (`ErrorTemporary`, retryable)
  - `4091`: Partner ID missing (`ErrorInvalidRequest`)
  - `4092`: API key missing (`ErrorAuthentication`)
  - `4093`: Account details not found (`ErrorAuthentication`)
- **Rate Limits**: HTTP `429 Too Many Requests` (with optional `Retry-After` header) is mapped to `smskit.ErrorRateLimited` with `Retryable: true`.
- **Idempotency & Retries**: `SendSMS` never retries automatically so a message is never double-sent if a response is lost in transit. Callers should attach an application idempotency key or client reference when reconciling retries.

## Webhooks & Signature Verification

- **Headers**:
  - `X-Safravo-Signature`: `sha256=<hex_digest>` — HMAC-SHA256 of the raw request body using the endpoint's webhook signing secret (`whsec_<64 hex chars>`), hex-encoded and prefixed with `sha256=`.
  - `X-Safravo-Delivery`: Unique delivery attempt ID for deduplication/idempotency.
  - `X-Safravo-Event`: Event type (e.g., `message.created`, `message.status_updated`).
- **Verification**:
  - Always verify `X-Safravo-Signature` against the **raw, unparsed request body** using `hmac.Equal` before JSON decoding.
  - Note: Safravo's documented signature covers the raw request body only (no separate timestamp header is signed).
- **Callbacks**:
  - `message.status_updated`: Delivery status updates (`sent`, `delivered`, `read`, `failed`, or unknown -> `StatusUnknown`) with optional `failure_reason`.
  - `message.created`: Inbound/outbound message creation events (`direction: "inbound"` for incoming messages).
- **Webhook Retries & Circuit Breaker**:
  - Safravo retries failed webhook deliveries up to 10 times with exponential backoff (immediate, 5s, 30s, 2m, 10m, then 1h x 5).
  - After 25 consecutive failures, the endpoint is auto-disabled until manually re-enabled in `Settings -> Webhooks`.

## Sandbox / Test-Account Limitations

- Safravo does not offer a public unauthenticated sandbox for SMS sending.
- Local webhook testing requires tunneling (e.g., ngrok or Cloudflare Tunnel) registered in `Settings -> Webhooks`.
- All unit and contract tests in `safravo/` run completely offline against `net/http/httptest` servers and local sanitized fixtures.

## Capability Summary

| Capability | Supported | Notes |
| --- | --- | --- |
| `smskit.SMSSender` | Yes | Via `POST /sms/v1/messages` |
| Delivery Callbacks | Yes | `ParseDeliveryReport` (`message.status_updated`) |
| Inbound Parsing | Yes | `ParseInboundMessage` (`message.created`) |
| Webhook Verification | Yes | `VerifySignature` / `VerifyRequest` (`X-Safravo-Signature`, HMAC-SHA256) |
| WhatsApp Interfaces | Not yet | Planned for Phase 5 |
