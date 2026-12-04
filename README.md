# URL shortener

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

3. Export the application environment and start Go:

   ```bash
   set -a
   source .env
   set +a
   go run .
   ```

   Only source your own trusted environment file. Keep this terminal open while the server runs. Stop it with Ctrl+C before restarting on the same port.

   The app currently checks Redis at startup even when `CACHE_ENABLED=false`; keep Redis running for all three benchmark scenarios.

## API smoke checks

Create a mapping using the actual request field, `long_url`:

```bash
curl -i http://localhost:8090/shorten \
  -H 'Content-Type: application/json' \
  -d '{"long_url":"https://example.com/benchmark/test"}'
```

Expect 201 for a new mapping or 200 for an existing one, with `short_url` in the JSON response. Repeat the same request and confirm the code is reused.

Request the returned URL without `-L`:

```bash
curl -i http://localhost:8090/REPLACE_WITH_CODE
```

Expect 302 and a `Location` header containing the destination. An unknown code should return 404. The current validator accepts HTTP and HTTPS URLs.

## Build checks

```bash
go test ./...
git diff --check
```

Packages without test files are compiled by `go test`; this does not verify live database or cache behavior.

## Cache behavior checks

With caching enabled:

1. Delete one known mapping's Redis key with `docker compose exec redis redis-cli DEL CODE`.
2. Request the mapping: logs should report `source=cache_miss db_lookup=true`.
3. Request it again: logs should report `source=cache_hit db_lookup=false`.
4. Inspect expiry with `docker compose exec redis redis-cli TTL CODE`. The current handler uses a five-minute TTL.
5. Stop Redis after the app has started using `docker compose stop redis`. Valid codes should still redirect through PostgreSQL, and unknown codes should still return 404. Observe fallback latency.
6. Restore Redis using `docker compose start redis`.

Redis persistence may restore unexpired cache entries after restart, so a restart alone does not guarantee a cold cache. Do not use `docker compose down -v` to clear the cache: it also deletes PostgreSQL and other project volumes.

## Redirect benchmarks

Install k6 using the [official installation instructions](https://grafana.com/docs/k6/latest/set-up/install-k6/) and verify it with `k6 version`.

Use two WSL terminals in the project root: Terminal 1 runs Go, Terminal 2 runs k6. Export `.env` in Terminal 1 as shown above.

### Prepare the dataset

While the app is running, execute in Terminal 2:

```bash
mkdir -p results
python3 benchmarks/seed.py
```

This inserts 1,500 mappings and writes `benchmarks/codes.json`. Run it once for a comparison set; rerunning adds a fresh dataset. Do not reseed between scenarios. If the database is reset, seed again.

### Workload and measurement boundaries

`benchmarks/redirect.js` sends 20 requests per second, checks for 302 and a Location header, and disables redirect following. A 60-second run produces approximately 1,200 requests; boundary scheduling may add one request.

- `MODE=hit` reuses one code. It does not control whether the application uses Redis.
- `MODE=miss` selects a different code for each request. The selected keys must be absent from Redis first.
- `CACHE_ENABLED=false` bypasses Redis reads and writes in the application.
- `DURATION` controls each run; the default is 60 seconds.
- `BASE_URL` changes the benchmark target; the default is http://localhost:8090.

Handler logs measure server execution. k6's `http_req_duration` measures HTTP sending, waiting, and receiving, excluding initial connection setup. Neither follows the destination website in this test.

### PostgreSQL-only baseline

Stop the previous app with Ctrl+C. In Terminal 1:

```bash
CACHE_ENABLED=false go run . 2>results/postgres-app.log
```

In Terminal 2, warm up separately and measure:

```bash
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
k6 run -e MODE=hit -e DURATION=60s benchmarks/redirect.js >results/postgres-1.txt 2>&1
result=$?
echo "PostgreSQL trial 1: exit=$result"
```

Verify `source=postgres_only db_lookup=true` in `results/postgres-app.log`.

### Cache hits

Stop the baseline app. In Terminal 1:

```bash
CACHE_ENABLED=true go run . 2>results/cache-app.log
```

In Terminal 2:

```bash
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
k6 run -e MODE=hit -e DURATION=60s benchmarks/redirect.js >results/hit-1.txt 2>&1
result=$?
echo "Cache-hit trial 1: exit=$result"
```

Warm-up fills the selected entry. Start measurement immediately afterward so it remains within the five-minute TTL. Verify `source=cache_hit db_lookup=false` in the app log.

### Cache misses

Keep caching enabled. Warm connections first, then delete only benchmark keys, outside the measured run:

```bash
k6 run -e MODE=hit -e DURATION=10s benchmarks/redirect.js
python3 benchmarks/clear_cache.py
k6 run -e MODE=miss -e DURATION=60s benchmarks/redirect.js >results/miss-1.txt 2>&1
result=$?
echo "Cache-miss trial 1: exit=$result"
```

Verify `source=cache_miss db_lookup=true` in the app log. Clear the benchmark keys before every repeated miss trial. The clear script assumes raw short codes as Redis keys, matching the current handler.

Do not extend a miss trial beyond the available unique dataset without creating more mappings: 1,500 codes cover about 75 seconds at 20 requests per second.

### Repeat, inspect, and compare

Repeat each scenario three times, changing result filenames to `-2.txt` and `-3.txt`. Warm up before each trial, and clear benchmark cache entries again before each miss trial. Let each measured command finish naturally; its redirected output means the terminal is quiet for about one minute.

Watch progress from another terminal if needed:

```bash
tail -f results/postgres-1.txt
```

Ctrl+C in the watching terminal stops only `tail`. Ctrl+C in the benchmark terminal interrupts the test and produces partial results.

Extract summaries:

```bash
for scenario in postgres hit miss; do
  for trial in 1 2 3; do
    file="results/${scenario}-${trial}.txt"
    echo
    echo "$scenario - trial $trial"
    if [ -f "$file" ]; then
      grep -E 'http_req_duration\.|http_req_failed\.|dropped_iterations\.|http_reqs\.' "$file"
    else
      echo "Result file missing"
    fi
  done
done
```

Record median (`med`), p95, failed requests, request count, and dropped iterations. Require all checks to pass, zero failed requests, zero dropped iterations, and a completed duration before treating a run as a successful full trial. A nonzero k6 exit code requires inspecting the full result file and app logs.

| Scenario | Trial | Requests | Median | p95 | Failed requests | Complete? |
| --- | --- | --- | --- | --- | --- | --- |
| PostgreSQL only | | | | | | |
| Cache hit | | | | | | |
| Cache miss | | | | | | |

Keep workload, machine conditions, and logging consistent. Compare successful full trials separately from failures and interrupted runs. A cache miss includes Redis lookup, PostgreSQL lookup, and a cache write; it is not the PostgreSQL-only baseline. Cache hits may primarily reduce database load rather than substantially improve local latency.

### Initial observations

User-reported completed first trials at about 20 requests per second:

| Scenario | Requests | Median | p95 | Failed requests |
| --- | --- | --- | --- | --- |
| PostgreSQL only, trial 1 | 1200 | 1.88 ms | 2.62 ms | 0 |
| Cache hit, trial 1 | 1201 | 1.84 ms | 2.33 ms | 0 |

Later trials were stopped manually and the full three-trial comparison was not completed. The reported PostgreSQL trial 2 also contained 32 failed requests out of 1201; that remains a separate reliability finding. These observations are exploratory, not evidence of a repeatable performance improvement.
