# Retry & Duplicate-Message Audit

Date: 2026-12-06
Scope: `internal/transport`, `wasiliana`, and core error semantics (`errors.go`)

## Inventory of HTTP Request & Retry Surfaces

| Location | Operation | Is it a send? | Ambiguous failure? | Max attempts / max elapsed time | `Retry-After` handling |
|---|---|---|---|---|---|
| `internal/transport/client.go` (`Client.Do`) | Single HTTP execution | Depends on caller | N/A (executes once) | 1 attempt; bounded by caller `ctx` and `http.Client.Timeout` (default `30s`) | Not applicable (no automatic retry loop) |
| `wasiliana/client.go` (`Client.postJSON`) | POST JSON to Wasiliana | Yes (`SendSMS`) | Transport errors (`ErrorTransport`) are ambiguous; `Retryable` is `false` | 1 attempt; no retry loop | Not applicable |
| `wasiliana/sms.go` (`Client.SendSMS`) | Send single SMS | Yes | Malformed 2xx JSON (`ErrorProvider`) is ambiguous; `Retryable` is `false` | 1 attempt; explicitly never retried | Not applicable |
| `wasiliana/errors.go` (`toError`) | Map HTTP status to `ProviderError` | Yes | `429` (`ErrorRateLimited`) and `500`/`503` (`ErrorTemporary`) set `Retryable: true` as advisory metadata; `504`, `422`, `4xx`, and `2xx` rejected/malformed keep `Retryable: false` | N/A (metadata only; SDK does not retry) | Not parsed yet; callers implementing opt-in retries should inspect HTTP response or apply backoff |

## Conclusions

1. **No duplicate-message risk from automatic retries:** Neither `internal/transport` nor `wasiliana` implements an automatic retry loop. Every `SendSMS` call performs at most 1 HTTP attempt.
2. **Ambiguous failures are non-retryable:** Transport failures (`context.DeadlineExceeded`, connection resets after write) and malformed `2xx` responses set `Retryable: false` because the provider may have already accepted and dispatched the SMS.
3. **Bounded time & memory:** `internal/transport.Client` enforces a default `30s` HTTP client timeout (when no custom `http.Client` is supplied) and bounds response bodies to `MaxResponseSize` (default `1 MiB`).
