# Privacy & Diagnostics Audit

Date: 2026-12-06
Scope: All `.go` source files, error formatting, and `wasiliana/testdata/*.json`

## Summary of Findings

### 1. Error Formatting & Diagnostic Output (`Printf`, `slog`, `Errorf`, `Sprintf`)
- **`errors.go` (`ProviderError.Error()`):** Formats only `Provider`, optional `Code`, and `Message`. `Raw` (`json.RawMessage`) is stored on the struct for opt-in caller inspection and is never included in `Error()`.
- **`internal/transport/client.go`:** Wraps transport errors with `"send request: %w"`, `"read response: %w"`, and `"response exceeds %d bytes"`. Authentication credentials are sent via HTTP headers (`apiKey`), not URL query parameters, so `url.Error` does not expose secrets.
- **`wasiliana/errors.go` (`toError`):** Provider error text (`r.Data`, `r.Message`) is filtered against an explicit allowlist (`knownMessages`). Any unrecognized provider message (which could echo phone numbers or request fields) is dropped from `ProviderError.Message` and replaced with a generic status description.
- **Validation errors (`message.go`, `whatsapp.go`, `wasiliana/client.go`, `wasiliana/sms.go`):** Return static field-name messages (`"sms recipient is required"`, `"wasiliana: api key is required"`, etc.) without echoing input values.
- **Logging:** No `log` or `slog` calls exist in the library packages.

### 2. Test Fixtures (`wasiliana/testdata/*.json`)
All six fixtures (`error_401.json`, `send_failed_app.json`, `send_failed_app_missing.json`, `send_failed_sender_id.json`, `send_failed_short_code.json`, `send_success.json`) contain only static provider status/error strings and no API keys, auth headers, phone numbers, or message bodies.

### 3. Automated Regression Checks
- `wasiliana/client_test.go` (`TestSendErrors`, `TestTimeoutNotRetried`, `TestResponseBodyLimit`) explicitly asserts that `err.Error()` never contains `testKey`, recipient phone numbers, or message body text.
