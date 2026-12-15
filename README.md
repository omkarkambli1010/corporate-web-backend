# corporate-web-backend

Read-only content API for the corporate website (`corporate-web-rev`), written in Go with Gin.

The CMS writes content to PostgreSQL. This service reads the **published** payloads from the same database and serves them, so an edit in the CMS reaches the website without a deploy.

```
CMS dashboard -> sbi-cms-backend -> PostgreSQL -> corporate-web-backend -> corporate-web-rev (Next.js)
```

## Endpoints

All `/api/v1/public/*` routes need `Authorization: Bearer <PUBLIC_API_TOKEN>`.

| Method | Path | Returns |
|---|---|---|
| GET | `/healthz` | `{"ok":true}` when the database answers |
| GET | `/api/v1/public/get-page/:slug` | `{"ok":true,"data":{seo, page, sections, menus, footer, settings}}`; 404 for an unknown or disabled page |
| GET | `/api/v1/public/get-site` | `{"ok":true,"data":{...}}` site settings, menus, footer |

Routes are `/api/v1/public/<action-name>/<params>`: a static action name, then the dynamic part.

The response shape matches the CMS backend's public endpoints, so the website only changes `HOME_CMS_URL`.

## Run

```
cp .env.example .env     # fill DATABASE_URL and PUBLIC_API_TOKEN
go run ./cmd/server
```

Website side (`corporate-web-rev/.env.local`):

```
HOME_CMS_URL=http://127.0.0.1:8081
HOME_CMS_TOKEN=<same as PUBLIC_API_TOKEN>
```

## How fresh is it

- This service keeps each payload in memory for `CACHE_TTL` (default 5s).
- The website revalidates every 60s in production, and on every request in `next dev`.
- So a CMS edit shows on the site within about a minute in production.

## Database access

The service calls `cms.public_page_payload(slug)` and `cms.public_site_payload()`, which come from the CMS repo's migration `025_public_payload_functions.sql`. Connections are opened read-only (`default_transaction_read_only=on`); give it a role that can only `EXECUTE` those functions and `SELECT` the tables they read.
