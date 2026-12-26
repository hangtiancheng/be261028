# be261028 Group-Buy Marketing System

Three Go services manage campaigns, calculate discounts, reserve team slots, settle payments, process refunds, and send notifications. The storefront and admin console use Lit, JSX, TypeScript, Vite, and Tailwind CSS 4.

**Run this demo in a trusted development environment.** Sign-in stores a username in the browser. The trade API trusts the user and payment details supplied by the client. QR codes and solo purchases are simulated. Real transactions require server-side authentication, order ownership checks, payment signature verification, amount validation, and reconciliation.

| Service  | Default addresses                                   | Responsibilities                                                                                                |
| -------- | --------------------------------------------------- | --------------------------------------------------------------------------------------------------------------- |
| Activity | RPC `127.0.0.1:19001`, monitoring `127.0.0.1:19101` | Manage campaigns and SKUs, calculate prices, check audience eligibility, and list teams                         |
| Trade    | RPC `127.0.0.1:19002`, monitoring `127.0.0.1:19102` | Request quotes from Activity, record reservations, settlements, and refunds in MySQL, and deliver notifications |
| Gateway  | HTTP `127.0.0.1:8091`                               | Serve the frontend, HTTP API, monitoring endpoints, and dynamic configuration                                   |

[API request examples](tests/trade.integration.ts) · [Service configuration](configs/) · [Testing](#testing)

## Run locally

### Prerequisites

Install Go 1.26 or later, Node.js 22.18 or later (24 LTS or 26 recommended), pnpm 12.10.1, GNU Make, MySQL 8.0.17 or later, Redis, and Kafka. Use a Go toolchain that matches the host architecture.

Check out the two sibling repositories alongside this project. Go resolves the HTTP and RPC modules through local `replace` directives. The frontend uses a `file:` dependency on the compiled JSX runtime.

```text
workspace/
├── be261028/
├── yukino.go/libs/{yukino_http,yukino_rpc}/
└── yukino.js/packages/lit-jsx/dist/
```

### Build the application

Run these commands from the project root. Skip the first line if the JSX runtime is already built.

```sh
(cd ../yukino.js && pnpm install --frozen-lockfile && pnpm --filter @yukino.js/lit-jsx build)
make install
make build
```

### Initialize a disposable database

Check the addresses and credentials in all three [service configuration files](configs/). **The initialization script drops and recreates seven tables in the `be261028` database.** Verify the target host before running it. The MySQL client will prompt for a password.

```sh
make init-db RESET=be261028 MYSQL='mysql -h 127.0.0.1 -P 3306 -u root -p'
```

### Start the services

Start MySQL, Redis, and Kafka. Then run each command in a separate terminal, in the order shown. Press Ctrl+C in each terminal to stop its service.

```sh
make activity
make trade
make gateway
```

Open the [storefront](http://127.0.0.1:8091/) to use the built frontend. For live development, run `pnpm dev` and open the [Vite server](http://127.0.0.1:5173/). Vite proxies API requests to the gateway.

### Try a group buy

| Product                                                       | Team size | Original price | Group price | Orders per user |
| ------------------------------------------------------------- | --------: | -------------: | ----------: | --------------: |
| [9890001](http://127.0.0.1:8091/#/?goodsId=9890001) (default) |         1 |           ¥100 |         ¥80 |               1 |
| [9890002](http://127.0.0.1:8091/#/?goodsId=9890002)           |         2 |           ¥120 |        ¥110 |               5 |

To form a two-person team, open product `9890002` in two separate browser sessions and sign in with different usernames. Start a team in the first session, join it in the second, and confirm payment in both. Both sample campaigns expire in December 2029. Use the [admin console](http://127.0.0.1:8091/#/admin) to change the dates or create a new campaign.

## Command reference

Prefix entries in the first column with `make` and entries in the second with `pnpm`.

| Make target                    | pnpm command                                           | Purpose                                                                              |
| ------------------------------ | ------------------------------------------------------ | ------------------------------------------------------------------------------------ |
| `help`                         | `run`                                                  | List available commands                                                              |
| `install`, `deps`              | `install --frozen-lockfile`                            | Install locked frontend dependencies. Make also downloads Go modules                 |
| `build`, `all`                 | `run build:all`                                        | Build three executables in `bin/` and the frontend in `dist/`                        |
| `build-go`                     | —                                                      | Build the Go services                                                                |
| `build-web`, `client-build`    | `build`                                                | Check types and build the frontend                                                   |
| `client-install`               | `install --frozen-lockfile`                            | Install frontend dependencies                                                        |
| `activity`, `trade`, `gateway` | `run dev:activity`, `run dev:trade`, `run dev:gateway` | Run one service in the foreground. Make also accepts `run-<service>`                 |
| `dev`, `client-dev`            | `dev`, `start`                                         | Start the Vite development server                                                    |
| `preview`                      | `preview`, `serve`                                     | Preview the built frontend                                                           |
| `test`                         | `test`                                                 | Run TypeScript unit tests. Make also runs Go tests                                   |
| `test-go`, `test-web`          | `run test:go`, `test`                                  | Run the Go or frontend test suite separately                                         |
| `integration`                  | `run test:integration`                                 | Exercise the running demo API and create test orders                                 |
| `mobile`                       | `run test:mobile`                                      | Test the storefront and admin console with Playwright and Chromium                   |
| `typecheck`                    | `typecheck`, `type-check`                              | Check TypeScript application and test code                                           |
| `format`, `fmt`                | `format`, `fmt`                                        | Run Prettier. Make also formats Go code                                              |
| `format-check`, `lint`         | `run format:check`, `lint`                             | Check formatting. Lint also checks types, and Make lint includes Go vet              |
| `check`                        | `run check:all`                                        | Check formatting, run Go vet and unit tests, and build all services and the frontend |
| `clean`                        | `run clean`                                            | Remove `dist/`. Make also removes `bin/`                                             |

Use `make test-race` for race detection, `make vet` for Go static analysis, `make verify` to verify dependencies, and `make tidy` to update Go module metadata. Regular builds disable CGO by default. Race detection enables CGO and requires a native C compiler. Development scripts leave Git identity, commits, and remotes untouched.

## Testing

All unit, integration, and browser tests in [tests/](tests/) use TypeScript and the Node.js test runner. Run `pnpm check` for formatting, type checks, and TypeScript unit tests. The Go services use `go test`.

```sh
pnpm install --frozen-lockfile
pnpm check
```

Integration and mobile tests require all three services running locally, with the gateway serving the API and built frontend at `127.0.0.1:8091`. Use an isolated demo database with both seeded products and their original English names. The tests create orders, refunds, and notification records. If the gateway uses an admin password, set the same `BE_ADMIN_PASSWORD` in the test environment.

```sh
pnpm build
pnpm run test:integration
pnpm exec playwright install chromium
pnpm run test:mobile
```

Install the matching Chromium version when you first install or upgrade Playwright. The mobile test uses touch input and the New York time zone. It checks layouts at widths of 320, 390, 568, 768, and 1280 pixels while exercising sign-in, team creation, landscape payment, refunds, campaign forms, and dynamic configuration.

## Project conventions

Use English for documentation, comments, identifiers, interface text, logs, error messages, and test descriptions. Use Chinese where a business requirement calls for it or where a test needs CJK input or expected output.

## Code layout

- `cmd/` contains service entry points. `internal/bootstrap` and `internal/config` handle startup and configuration.
- `internal/gateway`, `internal/api`, and `internal/rpc` define HTTP and RPC contracts.
- `internal/activity` and `internal/trade` implement business rules. `internal/dao` maps records to the [MySQL schema](deployments/sql/be261028.sql).
- `internal/infra` manages database access, caching, dynamic configuration, Kafka, and metrics. `internal/types` defines shared time, money, status, and error types.
- `src/pages` contains the sign-in page, storefront, and admin console. `src/components` holds shared components, and `src/lib` contains the API client and utilities. See `src/styles.css` for theme tokens and shared utilities.
