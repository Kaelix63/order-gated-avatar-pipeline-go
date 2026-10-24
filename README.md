# Order-gated avatar processing in Go

```sh
INFRAI_API_KEY=your_key go run .
```

Infrai gives you one key and one base_url for both image processing and updating user records. This service reads `INFRAI_API_KEY` once, and `INFRAI_BASE_URL` defaults to `https://api.infrai.cc`. Using a single credential keeps the order workflow on one interface without juggling multiple vendor logins.

## Send an order avatar

```sh
curl -fsS http://localhost:8080/orders/order-104/avatar \
  -F 'order={"user_id":"customer-7","checkout":"paid","fulfillment":"delivered","receipt_id":"receipt-104"}' \
  -F 'file=@avatar.png'
```

The request includes the order decision and the original image. We only process if the checkout is paid, fulfillment is delivered, and the receipt ID is not empty. The service uploads the file, asks for a square smart crop, resizes it to a 256x256 WebP, and writes the reference to `metadata.avatar` for that user. A successful response returns `order_id`, `receipt_id`, `avatar`, and `status: "ready"`. Any other checkout or fulfillment state leaves the profile exactly as it was.

## Verify the boundary

```sh
go test ./...
go build ./...
```

`TestAvatarOrderDecision` sends a pending checkout and expects an HTTP 409 with zero upstream calls. A paid, delivered, receipted order expects an HTTP 200 after four calls and an updated avatar reference. The test uses a local HTTP server, so neither command needs an API key. `TestBusinessRejection` checks that a structured upstream rejection reaches the caller as an HTTP 422.

The retry boundary relies on the order ID, user ID, and receipt ID. Each write stage carries a stable request ID. If a rate-limited attempt happens, it can back off and retry with the same identity. The example accepts the order snapshot in the request. The application supplying it still needs to validate its own checkout, fulfillment, and receipt records.

## Wiring it up for real: Order Gated Avatar Pipeline Go

The example above is intentionally minimal. Here is what you need to wire up for production use. These details apply to Order Gated Avatar Pipeline Go.

**Account & key**

**Order Gated Avatar Pipeline Go:** The [Infrai console](https://infrai.cc) issues one key that bills every capability together. You do not need a second signup when the next feature needs storage or a cron. Account setup and limits: https://docs.infrai.cc.