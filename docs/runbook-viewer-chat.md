# Runbook: in-viewer chat (Persona + Eino)

Signed-in viewers with `chat=yes` in `config/users.csv` get an **Ask** pane (Persona). The backend agent is Eino OpenAI **Responses** (`gpt-6.1-terra` by default) with hosted **`web_search`** (discovery only; low context; not on yes/confirm turns) plus in-process itinerary tools. Tool implementations share `internal/tripops` with HTTP/MCP (chat binders only fix trip id, viewer-day defaults, logging).

## Enable

1. **ACL:** `config/users.csv` column `chat` = `yes` / `true` / `1` (see `users.example.csv`). Rows without `chat` can still sign in.
2. **OpenAI:** set `OPENAI_API_KEY` or `OPENAI_SECRET_JSON` (`{"api_key":"sk-..."}`). Optional `OPENAI_MODEL` (default `gpt-6.1-terra`). Hosted `web_search` uses the same key (OpenAI bills search separately).
3. Without a key, chat dark-ships: `/auth/me` → `chat_enabled: false`, `POST …/api/chat` → 503.

Deploy: `tripmapd` reads the key from Parameter Store `/tripmap/secrets/openai`, and `infra/lambda.yaml` sets `OPENAI_MODEL=gpt-6.1-terra`. Bake `users.csv` with chat ACL into the image (same file as the sign-in allowlist).

## Local smoke

```bash
# Terminal A
set -a && source .env && set +a
export PUBLIC_BASE_URL=http://127.0.0.1:8080
export ROUTE_MODE=straight
unset ITINERARIES_BUCKET COMMENTS_BUCKET
go run ./cmd/tripmapd

# Terminal B
set -a && source .env && set +a
BASE_URL=http://127.0.0.1:8080 ./scripts/smoke-chat.sh
```

Requires `AGENT_BEARER_TOKEN`, `SESSION_SECRET`, `OPENAI_API_KEY`, and a `chat=yes` email in `users.csv` (or `CHAT_EMAIL=…`).

## Viewer-chat e2e (laptop)

[`test/viewerchat-suite`](../test/viewerchat-suite/) runs MT (multi-turn context) and S (one-shot sophistication) scripts through in-process tripmapd (session cookie + SSE). With `ITINERARIES_BUCKET` unset, the runner uses a mem store and seeds `adk-eval` from prod (`TRIPMAP_SEED_URL`, default `https://tripmap.sheffer.org`) via agent `getVersion`. Needs OpenAI + session secrets + agent Bearer.

```bash
set -a && source .env && set +a
go run ./test/viewerchat-suite \
  --scenario test/viewerchat-suite/scenarios/S06_overnight_delta.json \
  --log test/viewerchat-suite/runs/S06.jsonl

# Full suite (MT + S):
go run ./test/viewerchat-suite --dir test/viewerchat-suite/scenarios
```

See that directory’s README. Scoring uses [`internal/mteval`](../internal/mteval).

## Logs (CloudWatch / stdout)

Structured `log/slog` lines with `component=viewerchat` and `request_id`:

| `msg` | Meaning |
|-------|---------|
| `turn_start` | trip, sub, day, msg count, truncated user text |
| `model_call` | latency, model, response_id, function `tool_calls`, `web_search` count (or error) |
| `tool_call` | tool name, truncated args (~500 runes), latency, result bytes, mutate flag |
| `turn_end` | total ms, trip_updated, outcome `done` / `error` |

Never log API keys or full YAML. Filter Insights by `trip_id` or `tool`.

## SSE contract

`POST /me/trips/{id}/api/chat` → `text/event-stream`: keepalive comments (`: ping`), then `text` / `trip_updated` / `error` / `done`. Heartbeats every ~10s for the whole tool loop.
