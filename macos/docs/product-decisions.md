# Product decisions

The menu-bar UI is Relay's face. Every control must directly support one of
these jobs: know whether accounts can serve, add an account, enable or
disable an account, reset a cooldown, remove an account, or quit the app.

Relay serves all enabled accounts at once, so the app never switches,
activates, or highlights one account. The menu-bar text shows the lower pooled Claude percent across the 5-hour and weekly windows.

xAI is status-first. xAI does not expose the same passive quota signal as
Claude or OpenCode Go, so the panel shows health and rate-limit details when
Relay has them instead of inventing a percent.

X Search is explicit per API request. The app has no X Search toggle because
X Search can consume metered usage and its subscription cost treatment is
not clear enough for a hidden global switch.

Fallback-chain editing stays in `relay fallback` for now.
