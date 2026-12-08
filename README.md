# be261028

A group-buy marketing system with activity administration, trial pricing, team
orders, settlement, and refunds. The frontend uses Vite, Lit, and Tailwind CSS.

## Services

| Service  | Address                                             | Responsibilities                                                                                                                 |
| -------- | --------------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------- |
| Gateway  | `127.0.0.1:8091`                                    | Serves the frontend and HTTP API, routes requests to activity and trade over RPC, and publishes configuration updates to Redis   |
| Activity | RPC `127.0.0.1:19001`, monitoring `127.0.0.1:19101` | Manages activities, quotes prices, evaluates crowd tags, and lists teams using MySQL and Redis                                   |
| Trade    | RPC `127.0.0.1:19002`, monitoring `127.0.0.1:19102` | Requests trial pricing when locking orders, persists settlements and refunds, and dispatches notifications through HTTP or Kafka |

The service entry points are in `cmd/`. The application and transport code live
in `internal/`, service configuration in `configs/`, and the frontend in
`src/`.

## Run locally

Use Go 1.26, Node.js, pnpm, MySQL 8, Redis, and Kafka. The local dependencies in
`go.mod` and `package.json` expect the `yukino.go` and `yukino.js` repositories
next to this checkout. The frontend expects a built `yukino.js/packages/lit-jsx`
package. Check the MySQL, Redis, and Kafka addresses in `configs/` before
starting the services.

Initialize a fresh development database with
`deployments/sql/be261028.sql`. The script drops and recreates tables, so run it
against a disposable database. For the local Docker MySQL container configured
in the Makefile, use `make init-db`.

Open a terminal for each service and start them in this order.

```sh
make run-activity
make run-trade
make run-gateway
```

Run the Vite development server with `pnpm install` and `pnpm dev`. It proxies
`/api` to the gateway. Use `pnpm build` to generate `dist/` for serving directly
from the gateway at `http://127.0.0.1:8091`.

The frontend offers demo sign-in at `#/login`, product pricing and team orders
at `#/`, and activity administration at `#/admin`. Use `#/?goodsId=9890002`
to open the seeded two-person activity.

## Discounts

An activity write can include a `discountInfo` object with `discountMethod` and
`discountExpression`. Set the expression as a string. The same method IDs are
stored in MySQL and used in the admin form.

| Method                 | Example expression | Pricing rule                                            |
| ---------------------- | ------------------ | ------------------------------------------------------- |
| `FIXED_AMOUNT_OFF`     | `"20"`             | Subtract 20 from the original price                     |
| `THRESHOLD_AMOUNT_OFF` | `"100,20"`         | Subtract 20 when the original price is at least 100     |
| `FIXED_PRICE`          | `"80"`             | Charge 80                                               |
| `PERCENTAGE_DISCOUNT`  | `"0.8"`            | Charge 80% of the original price, equivalent to 20% off |

The storefront displays the payable price and savings returned by the trial.
A crowd-tag discount requires membership in the configured tag. Redis stores a
bitmap for each tag, keyed by tag ID, with offsets defined by `CrowdTagOffset`
in `internal/types/tag_bitmap.go`. An unset bit means the user is outside the
tag.

## HTTP API

| Method | Path                                              | Purpose                                |
| ------ | ------------------------------------------------- | -------------------------------------- |
| POST   | `/api/v1/admin/activity/create`                   | Create an activity                     |
| POST   | `/api/v1/admin/activity/update`                   | Update an activity                     |
| POST   | `/api/v1/admin/activity/delete/:activityId`       | Delete an activity                     |
| GET    | `/api/v1/admin/activity/detail/:activityId`       | Get activity details                   |
| GET    | `/api/v1/admin/activity/list`                     | List activities                        |
| POST   | `/api/v1/admin/activity/enable/:activityId`       | Enable an activity                     |
| POST   | `/api/v1/admin/activity/disable/:activityId`      | Disable an activity                    |
| GET    | `/api/v1/gbm/dcc/update_config?key=&value=`       | Publish a dynamic configuration update |
| POST   | `/api/v1/gbm/index/query_group_buy_market_config` | Quote a price and list active teams    |
| POST   | `/api/v1/gbm/trade/lock_market_pay_order`         | Reserve a team slot and lock an order  |
| POST   | `/api/v1/gbm/trade/settlement_market_pay_order`   | Settle an order                        |
| POST   | `/api/v1/gbm/trade/refund_market_pay_order`       | Refund an order                        |
| POST   | `/api/v1/test/group_buy_notify`                   | Receive the storefront demo callback   |

For an order lock, set `notifyConfigVO.notifyType` to `HTTP` with a `notifyUrl`,
or use `KAFKA` to publish completion to the configured team success topic.
Money fields are JSON numbers with two decimal places.

## Kafka and configuration

| Default topic           | Purpose                                                                               |
| ----------------------- | ------------------------------------------------------------------------------------- |
| `be261028_team_success` | Publishes the settlement event once the team forms when configured for Kafka delivery |
| `be261028_team_refund`  | Publishes refund events for the trade service to recover eligible stock               |

Set broker addresses and topics in `configs/trade.yaml`. The trade service
records notification tasks in MySQL and periodically processes pending and
retryable tasks.

Dynamic configuration includes `downgradeSwitch`, `cutRange`, `scBlacklist`,
and `cacheSwitch`. With a `cutRange` between 0 and 100, stable FNV-1a user
buckets determine admission. Changing the hash changes which users are admitted
at intermediate settings.

## Verification and monitoring

```sh
make test
make vet
pnpm build
curl http://127.0.0.1:8091/health
```

All three services expose Prometheus metrics and health probes. See
`deployments/prometheus/scrape-example.yml` for the scrape targets. Business
metrics cover HTTP and RPC requests, trade operations, notification tasks, and
Kafka messages.
