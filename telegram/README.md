# Telegram

`github.com/onnttf/kit/telegram` sends rich messages with the Telegram Bot API
`sendRichMessage` method. It does not render messages or choose a destination.

```go
client, err := telegram.New(botToken)
if err != nil {
    return err
}
return client.SendRichMessage(ctx, telegram.RichMessage{
    ChatID:   chatID,
    Markdown: "# Hello",
})
```

Set `ChatID` and exactly one of `HTML` and `Markdown`.
The client trims the chat ID and preserves whitespace in the selected
message body. Whitespace-only content counts as empty. A blank chat ID,
invalid UTF-8, or missing or conflicting content returns an error matching
`ErrInvalidMessage` before sending.

## Delivery outcomes

The client requires HTTP 200 with `ok: true`. Response errors include
the HTTP status and any reported `error_code` and `description`. A missing
`ok` field provides no confirmation of delivery.

Transport errors retain the original `*url.Error` and include the bot token
in their text. Redact the token and check server descriptions for sensitive
data before logging.

The client does not follow redirects or retry sends. If delivery is
unconfirmed, check the destination before resending to avoid duplicates.

The client sends requests to `https://api.telegram.org`. The default HTTP
client has a 30-second timeout. Use a context deadline for shorter calls or
pass `WithHTTPClient` to supply a custom HTTP client.

## Verification

Run `go test ./telegram` from the module root for loopback HTTP checks.
