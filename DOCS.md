# API Docs

Base URL: `http://<host>:5012` (container listens on `:8080`).

## Auth

All routes except `GET /health` require:

```
Authorization: Bearer <API_KEY>
```

Missing or invalid token returns `401 {"error":"Unauthorized"}`. Request bodies are capped at 1 MB.

---

## Health

### `GET /health`

No auth required. Pings Postgres and PocketBase (`/api/health`).

- **200**: `{"postgres": true, "pocketbase": true}`
- **503**: `{"postgres": <bool>, "pocketbase": <bool>}` (if either is down)

---

## Notes (Postgres)

Backed by `labapi_notes` table.

### `GET /notes`

Returns up to 50 most recent notes (`ORDER BY id DESC`).

- **200**: `[{"id": 1, "text": "...", "created": "2026-01-01T00:00:00Z"}]`

### `POST /notes`

Body:
```json
{"text": "some note"}
```
`text` must be non-empty after trimming.

- **201**: `{"id": 1, "text": "some note", "created": "2026-01-01T00:00:00Z"}`
- **400**: `{"error": "text is required"}`

---

## Notes (PocketBase)

Proxies to PocketBase `notes` collection.

### `GET /pb/notes`

Proxies `GET /api/collections/notes/records?perPage=50`.

### `POST /pb/notes`

Body:
```json
{"text": "some note"}
```
Validates `text` is non-empty, then proxies `POST /api/collections/notes/records`.

- **400**: `{"error": "text is required"}`

---

## Sleep (PocketBase)

Proxies to PocketBase `sleep` collection.

### `GET /pb/sleep`

Proxies `GET /api/collections/sleep/records?perPage=50`.

### `POST /pb/sleep`

Body:
```json
{
  "fell_asleep_at": "2026-01-01T23:00:00+05:30",
  "woke_up_at": "2026-01-02T07:00:00+05:30",
  "type": "night",
  "quality": 4.5,
  "natural": true
}
```
Validation:
- `fell_asleep_at`, `woke_up_at`: valid RFC3339 datetimes; `woke_up_at` must not be before `fell_asleep_at`
- `type`: `"day"` or `"night"`
- `quality`: required number (`float64`)
- `natural`: required boolean

Proxies `POST /api/collections/sleep/records` on success. Returns `400` on validation failure.

---

## Transactions (PocketBase)

Reads/updates PocketBase `transactions` collection (overridable via `PB_COLLECTION` env var).

### `GET /transactions/today`

Returns all transactions created today in IST (`UTC+05:30`), newest first.

- **200**:
```json
{
  "transactions": [
    {
      "id": "abc123",
      "amount": 250,
      "type": "debit",
      "merchant": "Coffee",
      "account": "HDFC",
      "time": "2026-01-01T10:00:00.000Z",
      "logged": false
    }
  ]
}
```

### `GET /transactions/pending`

Returns all transactions where `hide = false`, newest first. Same response shape as `/transactions/today`.

### `POST /transactions/{id}/log`

Marks a transaction as logged (`{"hide": true}`) via `PATCH` to PocketBase. `{id}` must match `^[A-Za-z0-9_-]+$`.

- **400**: `{"error": "bad id"}`

---

## Tapo Smart Plug

Controls a TP-Link Tapo smart plug over the local network (KLAP protocol).

Required env vars: `TAPO_IP`, `TAPO_EMAIL`, `TAPO_PASSWORD` (mapped from `LABAPI_TAPO_IP`, `LABAPI_TAPO_EMAIL`, `LABAPI_TAPO_PASSWORD` in `labapi.docker-compose.yml`).

`TAPO_IP` is only where the API looks first. If the plug is not there (the router gave it a new IP), the API scans the same `/24` network, finds the plug and remembers the new address until restart.

Optional: `TAPO_MAC` (from `LABAPI_TAPO_MAC`), the plug's MAC address. Set it if you have more than one Tapo plug; without it the API refuses to pick between them.

### `POST /tapo/on`

Announces on Discord (if `DISCORD_WEBHOOK_URL` is configured), then turns the smart plug on. Failures are reported on Discord too. The same message is sent at most once per 30 minutes. Grafana calls this when the battery is below 15% and unplugged.

- **200**: `{"status": "on"}`
- **502**: `{"error": "Bad Gateway"}` (device unreachable or auth failed)
- **503**: `{"error": "Service Unavailable"}` (env vars not set)

### `POST /tapo/off`

Same as `/tapo/on`, but turns the plug off. Grafana calls this when the battery is full and plugged in.

- **200**: `{"status": "off"}`
- **502**: `{"error": "Bad Gateway"}` (device unreachable or auth failed)
- **503**: `{"error": "Service Unavailable"}` (env vars not set)

---

## Discord Webhook

Forwards a Discord webhook payload to `DISCORD_WEBHOOK_URL` (mapped from `LABAPI_DISCORD_WEBHOOK_URL` in `labapi.docker-compose.yml`).

### `POST /discord`

Body: standard Discord webhook JSON (`content` or `embeds` required; optional `username`, `avatar_url`, `tts`, etc. passed through as-is).

- **200**: `{"status": "sent"}`
- **400**: `{"error": "content or embeds is required"}` or `{"error": "invalid json"}`
- **502**: `{"error": "discord webhook failed"}`
- **503**: `{"error": "Service Unavailable"}` (`DISCORD_WEBHOOK_URL` not set)

---

## Audit Log (PocketBase)

Reads/writes the PocketBase `audit` collection (overridable via `PB_AUDIT_COLLECTION` env var). Collection schema is in `pocketbase-audit-collection.json`.

### `GET /audit`

Returns recent audit records (`sort=-created`, `perPage=50`). Supports `page`, `perPage`, and `filter` query parameters.

### `POST /audit`

Body:
```json
{
  "source": "host",
  "event": "nvme.critical_error",
  "level": "critical",
  "status": "failure",
  "message": "NVMe /dev/nvme0n1 reported a critical warning",
  "actor": "smartd",
  "details": {"device": "/dev/nvme0n1", "temperature": 78}
}
```
Required: `source`, `event`, `message`. Optional: `level` (`info`|`warn`|`error`|`critical`, default `info`), `status` (`success`|`failure`), `actor`, `details` (arbitrary JSON).

### `POST /tapo/off`

Turns the smart plug off.

- **200**: `{"status": "off"}`
- **502**: `{"error": "Bad Gateway"}` (device unreachable or auth failed)
- **503**: `{"error": "Service Unavailable"}` (env vars not set)
