# DingTalk delivery

See the [DingTalk webhook API reference](https://open.dingtalk.com/document/orgapp/custom-robots-send-group-messages)
for request and response fields.

`Client.Send` returns `nil` for a 2xx response with `errcode == 0`.
Use `errors.As` to distinguish two kinds of rejection.

- `*dingtalk.HTTPError` carries the non-2xx HTTP status in `StatusCode`.
- `*dingtalk.APIError` carries a nonzero `ErrCode` and the provider's
  `ErrMsg` from a 2xx response.

`Send` does not retry. A timeout or connection error can leave the delivery
outcome unknown, so retry only if duplicate delivery is acceptable or the
caller can confirm the original outcome.

Responses larger than 1 MiB are rejected with a read error.

The response must contain an integer `errcode` as a JSON number. A missing,
null, quoted, or fractional value is a decode error.

Webhook errors omit URLs and response content from their diagnostic text.
Transport failures preserve the cause for `errors.Is` and `errors.As` with
the request URL removed from `*url.Error`. Treat raw causes and `ErrMsg` as
sensitive. Custom message errors pass through unchanged.

## Verification

Use a local HTTP server and synthetic credentials. Check the success,
rejection and status paths separately. For transport errors, verify that
`errors.Is` and `errors.As` still reach the cause. See
[`client_test.go`](client_test.go) for delivery and
[`message_test.go`](message_test.go) for payloads.
