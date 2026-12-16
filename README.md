# Scrappy Doo

Asynchronous Go microservice that scrapes real-estate listing URLs, uploads property gallery images to S3, and upserts normalized records into PostgreSQL (`public."Product"`).

## Architecture

Hexagonal (Ports & Adapters) layout:
- `internal/domain`: core entities (`ListingPage`, `Property`, `ProductRecord`, `ScrapeJob`) and ports (`HTMLFetcher`, `SiteParser`, `ImageStorage`, `ProductRepository`, `JobStore`).
- `internal/application`: `ScrapeService` async orchestration with bounded worker pools for detail fetching and S3 uploads, plus decimal price formatting (`"50000000.00"`).
- `internal/adapters/fetcher`: `HTTPFetcher` for live requests, `RodFetcher` (go-rod/Chromium) for Cloudflare-protected pages, `FlareSolverrFetcher` (FlareSolverr solve + direct HTTP with cookies), and `LocalFixtureFetcher` for offline testing with `pagina_list` / `pagina_item`.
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

## Fetcher options

- `FETCHER=http` (default): plain HTTP client.
- `FETCHER=rod`: renders pages with a real Chromium browser via go-rod (useful for Cloudflare JS challenges).
- `FETCHER=flaresolverr` (or `flare`): solves Cloudflare once via FlareSolverr, reuses the returned cookies/user agent for direct HTTP fetches, and refreshes only on 403/429/challenge.
- `LOCAL_LIST_FIXTURE` / `LOCAL_ITEM_FIXTURE`: local HTML snapshots take precedence for offline demos.

ROD-related env vars:

- `ROD_BROWSER_BIN`: Chromium/Chrome binary path (optional; Docker image defaults to `/usr/bin/chromium-browser`).
- `ROD_HEADLESS`: run browser headless (`true` by default).
- `ROD_TIMEOUT_SECONDS`: navigation/challenge timeout in seconds (`45` by default).
- `SCRAPER_USER_AGENT`: optional user agent used by HTTP and ROD fetchers.

FlareSolverr-related env vars:

- `FLARESOLVERR_URL`: FlareSolverr base URL (`http://localhost:8191` by default).
- `FLARESOLVERR_TIMEOUT_SECONDS`: solve timeout in seconds (`90` by default).
- `FLARESOLVERR_SESSION`: optional FlareSolverr session name (`scrappy` by default).

To run the unit tests inside a Go container:

```bash
docker run --rm -v "$PWD":/app -w /app golang:1.23-alpine sh -c "go mod tidy && go test ./..."
```
