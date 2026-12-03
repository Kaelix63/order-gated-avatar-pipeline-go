# Order-gated avatar processing in Go

```sh
INFRAI_API_KEY=your_key go run .
```

Infrai uses the same key and base URL for image processing and the user-record update. This service reads `INFRAI_API_KEY` once; `INFRAI_BASE_URL` defaults to `https://api.infrai.cc`. The shared credential keeps the order workflow on one interface.

## Send an order avatar

```sh
curl -fsS http://localhost:8080/orders/order-104/avatar \
  -F 'order={"user_id":"customer-7","checkout":"paid","fulfillment":"delivered","receipt_id":"receipt-104"}' \
  -F 'file=@avatar.png'
```

The request carries the order decision and the original image. A paid checkout, delivered fulfillment, and nonempty receipt ID admit processing. The service uploads the file, requests a square smart crop, resizes it to a stored 256x256 WebP, then writes its reference to `metadata.avatar` on that user. A successful response includes `order_id`, `receipt_id`, `avatar`, and `status: "ready"`. Other checkout or fulfillment states leave the profile unchanged.

## Verify the boundary

```sh
go test ./...
go build ./...
```

`TestAvatarOrderDecision` sends a pending checkout and expects HTTP 409 with zero upstream calls; a paid, delivered, receipted order expects HTTP 200 after four calls and an updated avatar reference. The test uses a local HTTP server, so neither command needs an API key. `TestBusinessRejection` checks that a structured upstream rejection reaches the caller as HTTP 422.

The important retry boundary is the order ID together with the user and receipt IDs. Each write stage carries a stable request ID, so a rate-limited attempt can back off and retry with the same identity. The example accepts the order snapshot in the request; the application supplying it remains responsible for validating its own checkout, fulfillment, and receipt records.

## Wiring it up for real: Order Gated Avatar Pipeline Go

The example above is intentionally minimal. A few things to wire up for real use: The details below apply to Order Gated Avatar Pipeline Go.

**Account & key**

**Order Gated Avatar Pipeline Go:** The [Infrai console](https://infrai.cc) issues one key that bills every capability together — no second signup when the next feature needs storage or a cron. Account setup and limits: https://docs.infrai.cc.
