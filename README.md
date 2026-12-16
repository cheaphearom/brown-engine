# brown-engine

The front door for the **BROWN App**'s calls to the **LOK POS**. Written in Go, it sits between BROWN's server and
the POS API:

```
 BROWN server ──HTTPS──► Cloudflare ──► brown-engine (Go)
                                          ├─ checks the API key and the per-minute limit
                                          ├─ member balances and order status: straight from PostgreSQL
                                          └─ quotes, orders, status changes, member updates ──► brown-api (POS API copy)
                                                                                    └─ if brown-api is down ──► api
```

- **Price rules live in one place.** Checkout quotes, orders, promotions, coupons, member types and points are worked
  out by the POS API (`cheaphearom/pos-backend`). brown-engine passes those calls on unchanged; it never prices
  anything itself.
- **BROWN traffic stays off the tills.** The calls it passes on go to `brown-api`, a second copy of the POS API that
  answers only `/api/v1/brown/*`. The tills use `api`.
- **Fast reads.** `GET /api/v1/brown/members/:memberId` (points, wallet money, member type) and
  `GET /api/v1/brown/orders/:orderNo` (order status) are answered by brown-engine from the database, which is what
  the app calls most. On a 4-core test machine: about 15,000 member reads a second (median 6 ms) against about
  1,100 (median 80 ms) through the POS API.

BROWN's developers see no difference: same address, same API key, same answers (`test/contract.mjs` checks this).

## What it does with each call

| Call | brown-engine |
|---|---|
| any `/api/v1/brown/*` with `X-API-Key` | Checks the key like the POS API (sha256, not revoked, not expired, scope `brown:orders` or `*`), then the limit per key and endpoint (`BROWN_RATE_LIMIT_PER_MINUTE`) |
| `GET /api/v1/brown/members/:memberId` | Answers from the database |
| `GET /api/v1/brown/orders/:orderNo` | Answers from the database; a key limited to one store sees only that store's orders |
| everything else under `/api/v1/brown/` | Passed on to `brown-api`; to `api` only if `brown-api` cannot be reached at all (nothing was sent, so it is never done twice) |
| no `X-API-Key` (a staff login) | Passed on; the POS API checks it |
| `/health` | 200 when the database answers |
| anything else | 404 |

A key revoked in the POS stops working here within `KEY_CACHE_SECONDS` (default 30). `last_used_at` is updated at
most once a minute per key.

## Code layout

The code is in layers. Each layer only calls the one below it, and the services depend on small interfaces, so they
are tested without a database.

```
cmd/brown-engine/main.go   start-up: reads the settings and wires the layers together
internal/
  config/       settings from environment variables
  domain/       types and rules, no HTTP or SQL: APIKey, Member, Order, BrownStatus, point value, rounding
  repository/   SQL (pgx): api_keys, customers + wallet cards, sales (BROWN orders)
  service/      what a call does: Auth (key check + cache), Members, Orders; repository interfaces
  handler/      HTTP: the router, GET member, GET order, /health; turns answers into the POS API's JSON
  middleware/   access log, /brown path check, body limit, API key, rate limit
  proxy/        passes calls on to brown-api, or api when brown-api cannot be reached
  httpx/        JSON answers and errors shaped like the POS API's
```

A call goes: `middleware` (log → path → body → key → limit) → `handler` → `service` → `repository` → PostgreSQL. Calls
brown-engine does not answer itself go from `middleware` to `proxy` instead.

To add a call that brown-engine answers itself: add the query to `repository`, the rule to `service` (with a test
using a fake repository), the JSON to `handler`, then register it in `handler/router.go`.

## Settings (environment)

| Variable | Default | |
|---|---|---|
| `DATABASE_URL` | (required) | The POS database. Prisma's extra settings (`schema`, `connection_limit`…) are ignored |
| `DB_MAX_CONNS` | `5` | Database connections brown-engine may use |
| `POS_API_URL` | `http://brown-api:3000` | Where calls are passed on |
| `POS_API_FALLBACK_URL` | `http://api:3000` | Used when `POS_API_URL` cannot be reached; empty = none |
| `BROWN_RATE_LIMIT_PER_MINUTE` | `3000` | Per key and endpoint, like the POS API |
| `LOYALTY_POINT_VALUE` | `0.01` | Must be the same as the POS API's (what one point is worth) |
| `KEY_CACHE_SECONDS` | `30` | How long a checked key is remembered |
| `UPSTREAM_TIMEOUT_SECONDS` | `60` | Longest wait for the POS API |
| `PORT` | `8080` | |

## Run it

On the POS server it runs from `pos-backend/deploy/docker-compose.yml` (service `brown-engine`), built from this
repo cloned next to pos-backend: `~/pos-backend` and `~/brown-engine`. See pos-backend `deploy/README.md`.

Locally:

```bash
go test ./...
DATABASE_URL=postgresql://pos:pos@localhost:5432/pos POS_API_URL=http://localhost:3001 POS_API_FALLBACK_URL=http://localhost:3000 go run ./cmd/brown-engine
```

## Tests

- `go test ./...`: every layer, without a database: domain rules (status names, point value, rounding, key rules),
  services with fake repositories (key cache, store-limited keys), the whole router (keys, scopes, 404s, body limit,
  rate limit, what is passed on) and the proxy (fallback to api only when brown-api cannot be reached).
- `node test/contract.mjs`: with the POS API (seed data) and brown-engine running, sends the same calls to both and
  checks the answers are identical, including errors. `API_URL` and `ENGINE_URL` change the addresses.

## Keeping it in step with the POS API

brown-engine copies only small rules from the POS API: the order status names (`domain.BrownStatus`, from `brownStatus` in
`pos-backend/src/brown/brown-orders.ts`), the member answer (`handler/members.go`, from `memberCard` in `brown-members.ts`) and the point value.
When one of those changes in pos-backend, change it here too and run `test/contract.mjs`.
