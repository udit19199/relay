# System design

The menu-bar app is a native macOS client of Relay's management API. It
holds no provider tokens and writes no credential files directly.

## Management API contract

- List accounts: `GET /v8/management/credentials` -> `files[]` with
  provider, name, auth index, disabled/unavailable state, and passive quota
  signals.
- Usage per account: `POST /v0/management/quota/fetch` with
  `auth_index` for providers with live quota support. This quota route has no
  v8 replacement yet.
- Add account: `POST /v8/management/oauth/auth-url` with `provider`; browser
  providers return `url` and `state`, while xAI also returns `flow: device`
  and normally `user_code`.
- Poll with `GET /v8/management/oauth/status?state=` (`wait` -> keep polling,
  `ok` -> refresh). Cancel with `DELETE /v8/management/oauth/session?state=`.
- OpenCode Go is an API-key credential uploaded through
  `POST /v8/management/credentials` after Relay validates it.
- Enable or disable: `PATCH /v8/management/credentials/status` with `name`
  and `disabled`.
- Reset cooldown: `POST /v8/management/routing/cooldown/reset` with
  `auth_index`.
- Remove account: `DELETE /v8/management/credentials` with JSON body `name`.

All calls use loopback only and a bearer key read from
`~/.relay/management.key`.

## Shape

`RelayCore` owns API types, usage mapping, and the polling controller.
`Relay` owns the SwiftUI menu-bar shell and panel. macOS owns menu-bar
placement, click handling, spaces/fullscreen behavior, focus, and panel
dismissal; the app has no custom window positioning code.

The pooled Claude total is calculated in `RelayCore`: reset windows count as
full after their reset time, and a weekly-empty account contributes zero to
the 5-hour pool until its weekly reset.

Routing, credential selection, provider inference, and usage probing stay in
the Go proxy; the app only shows and asks.
