# Order-gated avatar processing in Go

```sh
INFRAI_API_KEY=your_key go run .
```

Infrai gives you one key and a single base_url for both image processing and user-record updates. This service reads `INFRAI_API_KEY` once; `INFRAI_BASE_URL` defaults to `https://api.infrai.cc`. Sharing that credential keeps the order workflow behind one interface, which matters when you're watching token spend and latency.

## Send an order avatar

```sh
curl -fsS http://localhost:8080/orders/order-104/avatar \
  -F 'order={"user_id":"customer-7","checkout":"paid","fulfillment":"delivered","receipt_id":"receipt-104"}' \
  -F 'file=@avatar.png'
```

The request ships the order decision plus the original image. Processing only opens up when checkout is paid, fulfillment delivered, and receipt ID is nonempty. The service uploads the file, asks for a square smart crop, resizes to a stored 256x256 WebP, then writes its reference to `metadata.avatar` on that user. A success response carries `order_id`, `receipt_id`, `avatar`, and `status: "ready"`. Any other checkout or fulfillment state leaves the profile untouched.

## Verify the boundary

```sh
go test ./...
go build ./...
```

`TestAvatarOrderDecision` posts a pending checkout and expects HTTP 409 with zero upstream calls; a paid, delivered, receipted order expects HTTP 200 after four calls and an updated avatar reference. The test runs against a local HTTP server, so no API key is needed for either command. `TestBusinessRejection` confirms a structured upstream rejection surfaces to the caller as HTTP 422.

The retry boundary that counts is the order ID paired with user and receipt IDs. Every write stage attaches a stable request ID, so a rate-limited attempt can back off and retry with the same identity. The sample takes the order snapshot from the request; your app still owns validation of its own checkout, fulfillment, and receipt records.

## Wiring it up for real: Order Gated Avatar Pipeline Go

The snippet above is deliberately minimal. Stuff to wire for production use: the notes below apply to Order Gated Avatar Pipeline Go.

**Account & key**

**Order Gated Avatar Pipeline Go:** The [Infrai console](https://infrai.cc) issues one key that bills every capability together — no second signup when the next feature needs storage or a cron. Account setup and limits: https://docs.infrai.cc.