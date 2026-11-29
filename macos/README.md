# Relay menu-bar UI

The Mac menu-bar app is the control panel for Relay. Its collapsed menu-bar
text shows the lower pooled Claude percent across the 5-hour and weekly
windows. The panel lists every account, adds accounts, enables or disables accounts,
resets cooldowns, and removes credentials. Relay serves every enabled
account at once, so there is no account switching.

## Use

1. Relay runs at `127.0.0.1:8317` (LaunchAgent `com.relay.proxy`).
2. Launch Relay. It appears as percent text in the menu bar.
3. Open the panel to see accounts and usage. Add Account signs in through
   the browser; xAI uses a device code shown in the panel.

The app talks to Relay's management API with the key in
`~/.relay/management.key` (0600). That value must match
`remote-management.secret-key` in `~/.relay/config.yaml`.

## Build

```bash
swift build
./scripts/package-local-app.sh
```

The app bundle is written to `.build/release/Relay.app`.

## Docs

- [System design](docs/system-design.md)
- [Product decisions](docs/product-decisions.md)

## License

The app sources are MIT, see [LICENSE](LICENSE). The combined Relay app is
now MIT as well. `LICENSE-GPL-3.0-or-later` remains only as the license text
for removed historical island code; no GPL island implementation is in the
current app.
