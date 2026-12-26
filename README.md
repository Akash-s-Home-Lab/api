# labapi

    cp .env.example .env    # fill it in; key: openssl rand -hex 32
    docker compose -f labapi.docker-compose.yml up -d --build

    curl localhost:5012/health
    curl -H "Authorization: Bearer $KEY" -d '{"text":"hi"}' localhost:5012/notes
    curl -H "Authorization: Bearer $KEY" localhost:5012/pb/notes

- Add routes in routes.go, then rebuild.
- PocketBase must be reachable on database-access or cloudflared_access.
- PB_TOKEN is optional if the collection rules are public. Otherwise create a
  token in the PocketBase dashboard (_superusers, a record, Impersonate).
