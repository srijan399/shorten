# URL shortener

### inspiration behind:

was going through alex xu's book - read the chapter on url shortening and decided to implement from first principles in go.

A Go URL shortener backed by PostgreSQL, with Redis cache-aside lookups on redirects.

## Local setup

Requirements: Go 1.26 or a Go installation that can obtain the toolchain declared in `go.mod`, Docker Desktop with WSL integration, Python 3, and k6 for benchmarks.

Run commands from the project root in WSL.

1. Copy the environment template and fill in local values:

   ```bash
   cp .env.example .env
   ```

   `DOCKER_POSTGRES_CONNECTION_URL` must match the PostgreSQL user, password, database, and published host port. For a local connection its format is:

   ```text
   postgres://USER:PASSWORD@localhost:PORT/DATABASE?sslmode=disable
   ```

   Configure `REDIS_ADDR=localhost:PORT` to match `REDIS_PORT`. The current example publishes Redis on port 6439, whereas the Go client's default is localhost:6379; set `REDIS_ADDR=localhost:6439` when using that example port.

   Keep `.env` out of Git. Compose reads `.env` for substitution; Go does not load the file automatically.

2. Start the infrastructure and inspect readiness:

   ```bash
   docker compose up -d
   docker compose ps
   ```

Default API: http://localhost:8090. Set `APP_PORT` and `BASE_URL` together if changing the public address. Compose supplies container credentials; do not commit `.env`.

## Common commands

```bash
docker compose logs -f nginx app                       # Ctrl+C stops log viewing.
docker compose up -d --build --scale app=3 app nginx    # Rebuild app.
docker compose exec nginx nginx -t                     # Validate nginx config.
docker compose exec nginx nginx -s reload              # Apply nginx config edits.
docker compose down                                   # Stop everything; retain data.
```

`docker compose down -v` also deletes database and other named-volume data.

## API and replica checks

```bash
curl -i http://localhost:8090/shorten \
  -H 'Content-Type: application/json' \
  -d '{"long_url":"https://example.com/test"}'

curl -i http://localhost:8090/REPLACE_WITH_CODE
```

Expect 201 for creation, 200 for duplicates, 302 for redirects, and 404 for unknown codes. Do not use `curl -L` when measuring redirects.

Check that requests reach different replicas:

```bash
for request in $(seq 1 12); do
  curl -sS -D - -o /dev/null http://localhost:8090/ |
    tr -d '\r' | grep -i '^X-App-Instance:'
done
```

Stop one replica, repeat requests, then restore it:

```bash
victim=$(docker compose ps -q app | head -n 1)
docker stop "$victim"
# Repeat the API/replica checks; remaining instances should serve requests.
docker start "$victim"
# Allow a few seconds, then repeat to confirm the instance rejoins.
```

## Cache checks

```bash
docker compose exec redis redis-cli DEL REPLACE_WITH_CODE
curl -i http://localhost:8090/REPLACE_WITH_CODE  # Miss; PostgreSQL lookup.
curl -i http://localhost:8090/REPLACE_WITH_CODE  # Hit; no PostgreSQL lookup.
docker compose exec redis redis-cli TTL REPLACE_WITH_CODE
```

Logs report `cache_hit`, `cache_miss`, or `cache_error`. To test fallback, stop Redis after the apps have started, test valid/unknown codes, then restore it:

```bash
docker compose stop redis
# Repeat redirect and 404 checks.
docker compose start redis
```

## Benchmarks

Keep the same three-replica setup for every scenario. Create 1,500 mappings once while the API is running:

```bash
mkdir -p results
python3 benchmarks/seed.py
```

PostgreSQL only; bypass Redis without stopping it:

```bash
CACHE_ENABLED=false docker compose up -d --scale app=3 app nginx
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
k6 run -e MODE=hit -e DURATION=60s benchmarks/redirect.js >results/postgres-1.txt 2>&1
```

Cache hits; warm the cache first:

```bash
CACHE_ENABLED=true docker compose up -d --scale app=3 app nginx
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
k6 run -e MODE=hit -e DURATION=60s benchmarks/redirect.js >results/hit-1.txt 2>&1
```

Cache misses; clear only benchmark keys after warming connections:

```bash
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
python3 benchmarks/clear_cache.py
k6 run -e MODE=miss -e DURATION=60s benchmarks/redirect.js >results/miss-1.txt 2>&1
```

Verify `source=cache_miss db_lookup=true` in the app log. Clear the benchmark keys before every repeated miss trial. The clear script assumes raw short codes as Redis keys, matching the current handler.
