# DingTalk delivery

See the [DingTalk webhook API reference](https://open.dingtalk.com/document/orgapp/custom-robots-send-group-messages)
for request and response fields.

Create a client with `dingtalk.New(webhook)`. Pass `WithSecret(secret)` for
signed requests. Reuse the client across calls. The default timeout is
30 seconds. To override a custom HTTP client's timeout, pass `WithTimeout`
after `WithHTTPClient`.

```go
client := dingtalk.New(webhook, dingtalk.WithSecret(secret))
msg := dingtalk.NewMarkdown("Build", "All checks passed.")
err := client.Send(ctx, msg)
```

## Delivery outcomes

- Invalid built-in messages return `ErrInvalidMessage` before sending.
  Action cards require either one named action or a nonempty button list.
  Each button needs a title and URL.
- A non-2xx response returns an error with the numeric HTTP status.
- A 2xx response must contain a JSON integer `errcode` within a response of
  at most 1 MiB. Zero means success. For a nonzero code, use `errors.As`
  to inspect `*dingtalk.APIError`.

`Send` does not retry. After a timeout or incomplete response, check the
destination before resending to avoid duplicates.

Use `errors.Is` for cancellation, deadlines and truncated responses.
Use `errors.As` to inspect network and JSON errors. The client omits
webhook URLs and response content from its error text. Treat unwrapped
causes and `APIError.ErrMsg` as sensitive. Custom message errors pass through
unchanged.

## Verification

Use a local HTTP server and synthetic credentials. Check the success,
rejection and status paths separately. Verify that diagnostics omit
tokens, signatures and response bodies. See
[`client_test.go`](client_test.go) for delivery and
[`message_test.go`](message_test.go) for payloads.
