# DingTalk delivery

See the [DingTalk webhook API reference](https://open.dingtalk.com/document/orgapp/custom-robots-send-group-messages)
for request and response fields.

Create a client with `dingtalk.New(accessToken)`. It sends requests to
`https://oapi.dingtalk.com` and does not follow redirects. Pass `WithSecret`
when the robot requires signed requests. Reuse the client across calls.
The default HTTP client has a 30-second timeout. Use a context deadline for
shorter calls or pass `WithHTTPClient` to supply a custom HTTP client.

```go
client, err := dingtalk.New(accessToken, dingtalk.WithSecret(secret))
if err != nil {
    return err
}
return client.Send(ctx, dingtalk.NewMarkdown("Build", "All checks passed."))
```

## Delivery outcomes

- Invalid built-in messages, including invalid UTF-8, fail before sending.
  Use `errors.Is(err, dingtalk.ErrInvalidMessage)` to identify them.
  Action cards require either one named action or a nonempty button list.
  Each button needs a title and URL.
- A non-2xx response returns an error with the numeric HTTP status.
- A 2xx response must contain a JSON integer `errcode`. Zero means success.
  For a nonzero code, use `errors.AsType` to inspect `*dingtalk.APIError`.

`Send` does not retry. After a timeout or incomplete response, check the
destination before resending to avoid duplicates.

Use `errors.Is` for cancellation and deadlines.
Use `errors.AsType` to inspect network and JSON errors. Transport errors
include the request URL in their text. Redact the access token and any
signature before logging. Check JSON diagnostics and `APIError.ErrMsg` for
sensitive data. Custom message errors pass through unchanged.

## Verification

Use a local HTTP server and synthetic credentials. Check the success,
rejection and status paths separately. Verify that transport errors preserve
the original URL and cancellation cause. See
[`client_test.go`](client_test.go) for delivery and
[`message_test.go`](message_test.go) for payloads.
