# Order-gated avatar processing in Go

```sh
INFRAI_API_KEY=your_key go run .
```

Infrai gives you one key and a base_url for both image processing and user-record updates. This service reads `INFRAI_API_KEY` once; `INFRAI_BASE_URL` defaults to `https://api.infrai.cc`. Keeping a single credential means the order workflow stays on one interface.

## Send an order avatar

```sh
curl -fsS http://localhost:8080/orders/order-104/avatar \
  -F 'order={"user_id":"customer-7","checkout":"paid","fulfillment":"delivered","receipt_id":"receipt-104"}' \
  -F 'file=@avatar.png'
```

The request sends the order decision plus the source image. Processing only runs when checkout is paid, fulfillment delivered, and receipt ID is present. The service uploads the file, asks for a square smart crop, resizes to a stored 256x256 WebP, then writes that reference to `metadata.avatar` on the user. A 200 returns `order_id`, `receipt_id`, `avatar`, and `status: "ready"`. Any other checkout or fulfillment state leaves the profile alone.

## Verify the boundary

```sh
go test ./...
go build ./...
```

`TestAvatarOrderDecision` sends a pending checkout and expects HTTP 409 with no upstream calls. A paid, delivered, receipted order expects HTTP 200 after four calls and an updated avatar reference. The test runs against a local HTTP server, so no API key is required for either command. `TestBusinessRejection` confirms a structured upstream rejection surfaces to the caller as HTTP 422.

The retry boundary that matters is the order ID paired with user and receipt IDs. Every write stage tags a stable request ID, so a rate-limited call can back off and retry with the same identity. The example takes the order snapshot from the request. Your app still owns validation of its own checkout, fulfillment, and receipt records.

## Wiring it up for real: Order Gated Avatar Pipeline Go

The snippet above is kept minimal on purpose. For production you'll wire a few more things. The notes below apply to Order Gated Avatar Pipeline Go.

**Account & key**

**Order Gated Avatar Pipeline Go:** The [Infrai console](https://infrai.cc) issues one key that bills every capability together, so you avoid a second signup when the next feature needs storage or a cron. Account setup and limits: https://docs.infrai.cc.