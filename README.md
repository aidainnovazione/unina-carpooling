# car-pooling-go

Carpooling microservice for the MaaS (Mobility as a Service) platform. Provides:

- **Trip creation, search, and lifecycle management** (PENDING → STARTED → COMPLETED / CANCELLED)
- **Driver vehicle management**
- **Passenger booking flow** (PENDING → CONFIRMED / DENIED)
- **Trip recurrence** (daily, weekly, monthly, yearly) with scoped operations on series
- **GTFS real-time feeds** per tenant
- **Trip analytics / reports** (daily, weekly, total)

Built with **gRPC + grpc-gateway** so every service is reachable as both a native gRPC RPC and a REST endpoint.

## Tech stack

- Go 1.23
- [Echo](https://echo.labstack.com/) for HTTP, gRPC for native RPC
- PostgreSQL with **TimescaleDB** + **PostGIS** (geospatial trip search)
- [sqlc](https://sqlc.dev/) for type-safe SQL → Go
- [Goose](https://github.com/pressly/goose) for migrations
- [Casbin](https://casbin.org/) ABAC for authorization
- [Casdoor](https://casdoor.org/) for identity / JWT issuance
- Zap structured logging
- [goreleaser](https://goreleaser.com/) for release builds

## Repository layout

```
cmd/
  main.go                       Entrypoint: config → DB pool → migrations → DI → gRPC + REST
  res/configuration.yaml        Default config (placeholders only — see Configuration)
  assets/swagger/               Auto-generated OpenAPI specs
proto/
  services/                     gRPC service definitions (trip, vehicle, book, report)
  dtos/                         Protobuf message types
internal/
  pb/                           Generated Go code from proto (do not edit)
  controller/                   gRPC server impls; extract user from JWT context
  service/                      Business logic, notifications, identity lookups
  dtos/                         Proto ↔ model conversion (Validate / ToModel / FromModel)
  models/                       Domain models and enums (TripStatus, BookStatus, …)
  repository/queries/           Raw SQL files for sqlc
  repository/migrations/        Goose migration SQL files
  repository/                   sqlc-generated code + DAOs
  repository/jsonb/             Custom JSONB types (intermediate stops, rules)
  identity/                     Identity provider interface + Casdoor implementation
  config/                       Viper-based config structs with validation
pkg/
  authz/                        JWT auth interceptor, user context, Casbin model
  logger/                       Zap wrappers
  notification-client/          gRPC client to notification-manager
test/
  unit/                         DTO + DAO unit tests
  integration/                  Full lifecycle tests against an embedded PostgreSQL
requests.example.http           Example HTTP requests (REST Client format)
sqlc.yaml                       sqlc config
.goreleaser.yaml                Release build config
Makefile                        Common build / codegen / test targets
```

## Ports

| Port | Protocol | Purpose |
|---|---|---|
| `9091` | gRPC | Native gRPC API |
| `9093` | REST | HTTP API (grpc-gateway) |

## Quickstart

```bash
# 1. Configure
cp .env.example .env
# fill in DB password and Casdoor settings

# 2. Start PostgreSQL (TimescaleDB image works fine)
#    See ../maas-docker-compose for a ready-to-go stack.

# 3. Edit cmd/res/configuration.yaml — replace REPLACE_ME values
#    Migrations run automatically at startup.

# 4. Build and run
go build -o car-pooling-go ./cmd
./car-pooling-go
```

## Configuration

Loaded from `cmd/res/configuration.yaml`. Sections:

| Section | Purpose |
|---|---|
| `service` | Bind ports (REST + gRPC), start banner |
| `log` | Level, output (console/file), file rotation |
| `database` | PostgreSQL connection (host, port, user, **password**, db name) |
| `authentication` | `jwksUrl` for JWT validation, claim mappings (`usernameClaim`, `tenantClaim`, `rolesClaim`), public skip-paths |
| `notification` | gRPC host/port of `notification-manager` |
| `casdoor` | Casdoor admin SDK config (endpoint, clientId, clientSecret, organization, application) for identity lookups |

## Architecture

### Layered request flow

```
Proto request
  → Controller (validates via DTO)
  → Service (business logic, side effects)
  → Repository (sqlc-generated queries)
  → PostgreSQL
```

### Multi-tenancy

Every query is scoped by:

- `tenant` — extracted from JWT `owner` claim
- `username` — extracted from JWT `name` claim

`authz.GetUserFromContext()` retrieves the authenticated user from the gRPC context.

### DTO pattern

Each request type has a DTO struct that implements:

- `Validate() error` — business-rule validation
- `ToModel() *models.X` — proto → domain model
- `FromModel(model) *pb.X` — domain model → proto response

### gRPC services

| Service | Endpoints | Description |
|---|---|---|
| `TripService` | CRUD, search, status updates, scoped delete | Trip management with recurrence + geographic search |
| `VehicleService` | CRUD | Driver vehicle management |
| `BookService` | Book, process, list, delete | Passenger booking lifecycle |
| `ReportService` | Total, daily, weekly | Trip analytics |

### Trip recurrence

Trips can have recurring schedules (DAILY / WEEKLY / MONTHLY / YEARLY) via the `trip_series` table. Scoped operations (`THIS_EVENT_ONLY`, `THIS_AND_FOLLOWING`, `ALL_EVENTS`) allow modifying or deleting individual occurrences vs. the whole series. See `TripRecurrenceService`.

### External integrations

- **Casdoor** — Identity provider for user info (email, phone) via the `IdentityProvider` interface
- **notification-manager** — Async push/email notifications via gRPC client (default `localhost:9101`)
- **GTFS real-time** — Per-tenant feed at `GET /api/v1/gtfs/{tenant}`
- **maas-proxy** — Upstream API gateway handles JWT validation via JWKS (this service trusts a verified JWT)

## Development

```bash
# Code generation
make proto                 # regen Go from .proto (REST + gRPC + Swagger)
make proto-notification    # regen the notification-manager gRPC client
make sqlc-generate         # regen Go from SQL queries

# Tests
make unit_test             # DTO + DAO unit tests
make integration_test      # Full lifecycle on isolated PostgreSQL

# Release
make release               # goreleaser snapshot
make publish               # goreleaser publish
```

### Adding a new SQL query

1. Add the query to `internal/repository/queries/<file>.sql`
2. Run `make sqlc-generate`
3. Generated code lands in `internal/repository/`

### Adding a new migration

1. Create `internal/repository/migrations/YYYYMMDDHHMMSS_description.sql` (Goose format)
2. Migrations are applied automatically on service startup (see `migrate.go`)

## API examples

See [`requests.example.http`](./requests.example.http) for ready-to-run flows: get a Casdoor token, add a vehicle, create a trip, search, book, process the booking, and pull reports.

## License

See [`LICENSE`](./LICENSE) (add one before publishing).
