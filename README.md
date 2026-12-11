# Scrappy Doo

Asynchronous Go microservice that scrapes real-estate listing URLs, uploads property gallery images to S3, and upserts normalized records into PostgreSQL (`public."Product"`).

## Architecture

Hexagonal (Ports & Adapters) layout:
- `internal/domain`: core entities (`ListingPage`, `Property`, `ProductRecord`, `ScrapeJob`) and ports (`HTMLFetcher`, `SiteParser`, `ImageStorage`, `ProductRepository`, `JobStore`).
- `internal/application`: `ScrapeService` async orchestration with bounded worker pools for detail fetching and S3 uploads, plus decimal price formatting (`"50000000.00"`).
- `internal/adapters/fetcher`: `HTTPFetcher` for live requests and `LocalFixtureFetcher` for offline testing with `pagina_list` / `pagina_item`.
- `internal/adapters/parser`: `MyRealtyParser` (`goquery`) for `myrealtyrealestate.com`.
- `internal/adapters/storage`: `S3ImageStorage` (`aws-sdk-go-v2`) and `PassthroughStorage`.
- `internal/adapters/repository`: `PostgresProductRepository` (`pgx/v5`) and `MemoryJobStore`.
- `internal/adapters/http`: `net/http` handlers.

## Endpoints

- `GET /healthz`
- `POST /api/v1/scrapes` — returns `202 Accepted` with a `job_id`:
  ```json
  {
    "url": "https://www.myrealtyrealestate.com/index.php?advanced=1&...",
    "accountId": "your-account-id",
    "categoryId": "optional-category-id",
    "assignedToId": "optional-user-id",
    "maxPages": 1
  }
  ```
- `GET /api/v1/scrapes/{id}` — returns current job progress and errors.

## Running

Copy `.env.example` to `.env`, configure `DATABASE_URL` and S3 variables, and run:

```bash
docker compose up --build
```

To run the unit tests inside a Go container:

```bash
docker run --rm -v "$PWD":/app -w /app golang:1.23-alpine sh -c "go mod tidy && go test ./..."
```
