# vive-go

Official Go client for the [RoutMe](https://routme.io) WhatsApp messaging API.

RoutMe was formerly called Vive. Package, module and class names keep the `vive` prefix for now.

```bash
go get github.com/techardentlabs/vive-go
```

```go
client, _ := vive.New("") // reads VIVE_API_KEY

msg, err := client.SendText(ctx, vive.SendTextInput{
	To:             "15551234567",
	Text:           "Your order shipped.",
	IdempotencyKey: "order-4417-shipped",
})
```

- All ten message types: text, template, media, buttons, list, CTA, location, reaction
- No dependencies beyond the standard library
- `*vive.Error` with `Retryable()`, `IsAuth()`, `IsRateLimited()`
- Automatic retry of `429` and `5xx` with backoff; never retries `4xx`
- Constant-time webhook signature verification

Full documentation: <https://docs.routme.io>. Product: <https://routme.io>.
