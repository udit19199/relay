# AGENTS.md

Go 1.26+ proxy server providing OpenAI/Claude/Codex compatible APIs with OAuth and round-robin load balancing, plus its native macOS menu-bar app in `macos/`.

## Repository
- GitHub: https://github.com/udit19199/relay (Go module `github.com/udit19199/relay`). Started as a fork of https://github.com/router-for-me/CLIProxyAPI; upstream is never merged. Take ideas from upstream fixes and rewrite them here.
- One repo for both parts: the Go proxy (everything outside `macos/`) and the Swift menu-bar app (`macos/`). The former `sidekick` repo's history is merged into `macos/`.

## Menu-bar app (`macos/`)
- Native SwiftUI/AppKit, macOS only. The menu-bar app is the control panel: it lists accounts with usage or provider status, adds all five providers, enables/disables accounts, resets cooldowns, and removes credentials. Relay serves every enabled account at once, so the app never switches accounts or writes credential files.
- The only contract between the two parts is Relay's management API at `127.0.0.1:8317`: `GET`/`POST`/`DELETE /v8/management/credentials`, `PATCH /v8/management/credentials/status`, `POST /v0/management/quota/fetch` (the only quota route), `/v8/management/oauth/*`, and `POST /v8/management/routing/cooldown/reset`. Go code never imports or launches Swift code, and the reverse. Keep these routes working; the app depends on them. The full route list is the registration in `internal/api/server_management_v8.go`.
- Behavioral contract the app relies on: `GET /v8/management/credentials` summaries carry lifecycle fields per credential version — `adopted` (loaded in the running manager), `inference_verified`, `renewal_verified` — plus `requires_sign_in`, which means terminal grant rejection: only a fresh sign-in recovers, never re-importing the same token. Targeted re-login with `name`/`auth_index` pins recovery to one credential and rejects a different account rather than overwriting it; post-login inference verification is opt-in (`verify:true`) so logins never consume tokens unexpectedly. SIWC binding sessions are process-local and expire after 5 minutes; the callback requires the issued `client_id`, not the authorization URL's `dynamic_agent_client`.
- OpenCode Go is a first-class account type: an auth file with `"type": "opencode-go"` and `"api_key"`. Relay fetches its rolling/weekly/monthly limits natively (`opencode_go_quota.go`) and serves inference through the OpenAI-compatible executor against `https://opencode.ai/inference/go/v1` (the synthesizer sets `base_url`, `api_key`, `User-Agent: relay`, `X-Opencode-Session: $CPA-SESSION-ID` which OpenCode Go requires, and prefix `opencode-go`; no config block). Models are discovered from `/models` on load and hourly (`internal/service/opencode_go_models.go`, last list kept on failure) and exposed only as `opencode-go/<model>`, so catalog entries like Claude models never shadow the native providers.
- The app reads the management key from `~/.relay/management.key` (0600). It must match `remote-management.secret-key` in `~/.relay/config.yaml`.
- `macos/Sources/RelayCore` holds the Relay API client and usage mapping only. Small concrete types; no protocol layers, no Keychain, no daemon, no menu-bar item.
- Verify with `cd macos && swift build`, then package and install: `macos/scripts/package-local-app.sh`, replace `/Applications/Relay.app` with the built bundle, relaunch, and compare the panel's accounts and numbers with `auth-files`.
- `macos/` is MIT. The old GPL island implementation was removed; the historical GPL license text may remain only as documentation. The Go proxy stays MIT.

## Commands
```bash
gofmt -w . # Format (required after Go changes)
go build -trimpath -ldflags "-s -w" -o relay . # Build
go run . # Run dev server
go test ./... # Run all tests
go test -v -run TestName ./path/to/pkg # Run single test
go build -trimpath -ldflags "-s -w" -o test-output . && rm test-output # Verify compile (REQUIRED after changes)
```
- Common flags: `--config <path>`, `--local-model`, `--no-browser`, `--oauth-callback-port <port>`

## Config
- Default config: `config.yaml` (template: `config.example.yaml`)
- `.env` is auto-loaded from the working directory
- Auth material lives in `~/.relay/auths` (`auth-dir`)

## Architecture
- `main.go` — Relay executable entrypoint
- `internal/api/` — Gin HTTP API (routes, middleware, modules)
- `internal/api/modules/amp/` — Amp integration (Amp-style routes + reverse proxy)
- `internal/thinking/` — Main thinking/reasoning pipeline. `ApplyThinking()` (apply.go) parses suffixes (`suffix.go`, suffix overrides body), normalizes config to canonical `ThinkingConfig` (`types.go`), normalizes and validates centrally (`validate.go`/`convert.go`), then applies provider-specific output via `ProviderApplier`. Do not break this "canonical representation → per-provider translation" architecture.
- `internal/runtime/executor/` — Per-provider runtime executors (incl. Codex WebSocket)
- `internal/translator/` — Provider protocol translators (and shared `common`); `internal/translator/registry/` holds the translator registry they register into
- `internal/registry/` — Model registry + remote updater (`StartModelsUpdater`); `--local-model` disables remote updates
- `internal/service/` — Service core: builder, lifecycle, watchers. `internal/service/auth/` is the credential manager (selection, cooldowns, quota probe), `internal/service/executor/` the executor interfaces, `internal/service/usage/` usage records
- `internal/api/handlers/` — Inbound API handlers (`openai/`, `claude/`); `internal/api/handlers/management/` the management API
- `internal/auth/` — Provider OAuth clients; `internal/auth/login/` login flows and the file token store
- `internal/access/` — Inbound client API-key auth; `internal/access/config_access/` builds providers from config
- `internal/cache/` — Request signature caching
- `internal/watcher/` — Config hot-reload and watchers
- `internal/cli/` — Relay's command line: user commands (`setup`, `status`, `doctor`, `accounts`, `fallback`), provider login and service startup operations, and catalog maintenance. Management commands talk to the running proxy only through `/v8/management` (plus `/v0/management/quota/fetch`, which has no v8 route), print one JSON object with `--json`, and are what coding agents use to install and run Relay (README "Agent setup"). `RELAY_HOME` overrides `~/.relay`. Fallback chains are credential `priority` plus per-credential `model_aliases`, with each credential's place recorded under `relay_fallback`; OpenCode Go aliases are published without the `opencode-go/` prefix (`withOpenCodeGoAliases`) so a chain can include it.
- `test/` — Cross-module integration tests

## Code Conventions
- Keep changes small and simple (KISS)
- No comments in code. The codebase is comment-free except compiler directives (`//go:build`, `//go:embed`, `//go:noinline`, `//nolint`) and the SwiftPM tools-version line; do not add new ones. Design rules worth keeping belong in this file, not in code.
- For user-visible strings, keep the existing language used in that file/area
- New Markdown docs should be in English unless the file is explicitly language-specific (e.g. `README_CN.md`)
- As a rule, do not make standalone changes to `internal/translator/`. You may modify it only as part of broader changes elsewhere.
- If a task requires changing only `internal/translator/`, run `gh repo view --json viewerPermission -q .viewerPermission` to confirm you have `WRITE`, `MAINTAIN`, or `ADMIN`. If you do, you may proceed; otherwise, file a GitHub issue including the goal, rationale, and the intended implementation code, then stop further work.
- `internal/runtime/executor/` should contain executors and their unit tests only. Place any helper/supporting files under `internal/runtime/executor/helps/`.
- Do not use `github.com/tidwall/gjson`, `github.com/tidwall/sjson`, or Go's standard `encoding/base64`. Always use `github.com/MoeForge/moego/ojson` and `github.com/MoeForge/moego/base64` for all JSON and Base64 operations. All JSON write operations (`Set`, `SetRaw`, `Delete`, etc.) MUST be performed on `*ojson.Doc` (`ojson.NewDoc` / `ojson.NewDocString`), passing `*ojson.Doc` across mutation stages and serializing only once at the final exit (`doc.Bytes()` / `doc.String()`), rather than mutating raw `[]byte` or `string` payloads directly.
- Payload configuration MUST be the final semantic barrier before sending requests in every executor, including streaming, WebSocket, continuation, retry/fallback, and token-count paths where applicable. Complete all built-in payload translation, normalization, injection, and cleanup first, then evaluate and apply user payload rules exactly once to the final business payload. No subsequent logic may overwrite configured values or restore filtered fields. Only necessary transport framing, serialization, signature calculation, and read-only validation may follow without changing business payload semantics. Add regression tests when introducing or changing request-building paths to enforce this ordering.
- Follow `gofmt`; keep imports goimports-style; wrap errors with context where helpful
- Do not use `log.Fatal`/`log.Fatalf` (terminates the process); prefer returning errors and logging via logrus
- Shadowed variables: use method suffix (`errStart := server.Start()`)
- Wrap defer errors: `defer func() { if err := f.Close(); err != nil { log.Errorf(...) } }()`
- Use logrus structured logging; avoid leaking secrets/tokens in logs
- Avoid panics in HTTP handlers; prefer logged errors and meaningful HTTP status codes
- Timeouts are allowed only during credential acquisition; after an upstream connection is established, do not set timeouts for any subsequent network behavior. Intentional exceptions that must remain allowed are the Codex websocket liveness deadlines in `internal/runtime/executor/codex_websockets_executor.go`, the management APICall timeout in `internal/api/handlers/management/api_tools.go`, the OpenCode Go quota fetch timeout in `internal/api/handlers/management/opencode_go_quota.go`, the Claude quota fetch timeout in `internal/api/handlers/management/claude_quota.go`, the Codex quota fetch timeout in `internal/api/handlers/management/codex_quota.go`, the OpenCode Go model-list fetch timeout in `internal/service/opencode_go_models.go`
- Avoid wall-clock `time.Sleep` in TTL, expiration, ordering, or cache-eviction unit tests due to platform timer granularity (e.g. Windows default timer resolution of ~15.6ms) and CI jitter under load; prefer controllable clocks (`nowFunc` / mock clock), explicit timestamp manipulation, or deterministic synchronization primitives.
- Endpoints under the `/v0/management` base URL are deprecated and no longer maintained. For any feature changes, do not modify endpoints under `/v0/management` unless necessary to fix compilation errors. Exception: `/v0/management/quota/fetch` is the menu-bar app's only quota route, so providers add their live readings there.

## Decisions
- Product bar: do very few things reliably, with a menu-bar sign-in flow under 10 seconds and a small, clean codebase that a user's coding agent can inspect and modify.
- Scope: Claude, Grok (xAI), Codex, Devin and OpenCode Go only, with credentials as files in `~/.relay/auths` (API-key accounts are JSON files beside the OAuth ones). Removed: Meta, media routes (images, video, speech, TTS), Google providers (Antigravity, Gemini, Vertex, AI Studio), Kimi, Home, LAN discovery, TUI, Postgres, git and S3 storage, plugins, localhost response compression, selling-access machinery, generic openai-compatibility config, config-based API keys, and single-value server knobs (TLS, host, allow-remote, body limit).
- Routing: round-robin within priority tiers. Session affinity is always on (1 hour TTL, subagent inheritance) within the highest available tier, and a recovered higher-priority tier immediately beats an existing lower-tier binding (except `rebind-on: never`). The intended rule is that an account is chosen by when its limit resets, nothing else; main does not match that yet.
- Cursor is linked through the Grok sign-in (`relay accounts add xai`), never through Cursor's private API.
- One repo and a native app. Commit and push straight to `main`, no PRs or feature branches. Relay is the only product name.
- GitHub Issues are enabled on the public repo for bug reports.
- The menu-bar add-account flow covers all five retained providers (Claude, xAI, Codex, Devin and OpenCode Go), even where Codex and Devin remain inherited or unverified paths.
- X Search stays explicit per API request: no global inject-x-search config or path, and no X Search control in the menu panel while subscription metering is unclear.
- The menu-bar app uses standard notch placement; its collapsed item shows the lower pooled Claude percent across the 5-hour and weekly windows. The first panel controls account health and usage, add/remove/disable, cooldown reset and quit, not fallback editing or X Search.
- xAI usage display is status-first: show Grok account health and rate-limit details; API credit or spend usage is optional later and needs separate xAI management-key support.

## Operating notes
- Runs from LaunchAgent `com.relay.proxy`; binary `~/.local/bin/relay`; config `~/.relay/`; app `/Applications/Relay.app`.
- New build: `go build -trimpath -ldflags "-s -w" -o ~/.local/bin/relay.new .`, move it over `~/.local/bin/relay`, then `launchctl bootout gui/$(id -u)/com.relay.proxy` and `launchctl bootstrap gui/$(id -u) ~/Library/LaunchAgents/com.relay.proxy.plist`. A plain `kickstart -k` fails with OS_REASON_CODESIGNING; keep the previous binary.
- Test requests must use a model name from `/v1/models`. A retired name returns "not found", Relay stops using that model on the account for about 12 hours, and `relay status` shows it "limited". Clear it with `POST /v8/management/routing/cooldown/reset {"auth_index": ...}` (the v0 `reset-quota` route does not work). `routing.cooldown.save-cooldown-status: true` keeps cooldowns across restarts.
- Relay probes a blocked Claude account every 12 minutes (`internal/service/auth/quota_probe.go`) and reads live usage through `POST /v0/management/quota/fetch`. Known gap: usage fetched for the menu-bar app never unblocks an account, so an early reset waits for the next probe.
- Claude weekly limit: read `Anthropic-Ratelimit-Unified-7d-Utilization` by exact window name, never by substring (`...-7d_oi-...` is a smaller scoped allowance). The app shows % left; Claude's page shows % used.
- A Claude auth URL started through the API (`GET /v0/management/anthropic-auth-url` without `is_webui=true`) does not open the 54545 forwarder; pass the code to `http://127.0.0.1:8317/anthropic/callback?code=...&state=...`.
- The Codex refresh replay-protection journal is `.codex-refresh/` beside the auth files. Its invariants: a claim is recorded before a refresh grant is sent and never expires; an incomplete claim is never reclaimed, even after a crash or a storage timeout; a successful rotation's receipt is saved before its credentials are returned, and caller cancellation must not discard it; redirects never replay a refresh POST; the journal lives outside the credential JSON so watcher reloads and credential replacement cannot erase unresolved outcomes; receipts contain credentials and get the same protection as auth files. The journal must travel with the credentials in any backup or migration — restoring credentials without their journal is unsafe — and a claim is never deleted to force a retry. Recovery from `refresh_outcome_unknown` is adopting the successful owner's credentials or signing in again, not re-importing the same token or restarting.

## Menu-bar app preferences
- Menu-bar totals are pooled: 5H/WK is the capacity-weighted average of every enabled Claude account, where an account's `capacity` metadata (from the Claude plan rate-limit tier, default 1) is its weight; a passed reset counts as full; an account at 0% weekly adds 0 to the 5-hour pool until its weekly reset. OpenCode Go shows blue and Claude orange; the menu-bar percent stays Claude-only.
- The collapsed menu-bar item is the lower pooled Claude percent across the 5-hour and weekly windows. Limit resets are handled automatically, never checked by hand.
