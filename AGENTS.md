# Minager

Web panel for managing Minecraft servers (Paper / Purpur / Fabric) running in Podman containers across several Linux machines, behind a Velocity proxy. A central Go **panel** talks to one Go **agent** per machine. The front end is SvelteKit, and Java companion plugins feed in-game metrics to the agents. The full spec is `docs/SPEC.md` (in French). Read it before you design anything.

## Current state

- The repo is a **skeleton**. Every component directory contains only `.gitkeep`. There are no manifests (`go.mod`, `package.json`, Gradle), no CI, no tests and no lint config yet.
- **No build, test or lint commands exist yet.** Don't invent them. If you scaffold a component, add its exact commands to this file in the same change.
- Follow the milestones in `docs/SPEC.md` §6. MVP = agent + panel + web, mTLS enrollment, create/start/stop of one Paper server under Podman, console, and a real-time dashboard.

## Layout

| Dir | Stack | Role |
|---|---|---|
| `panel/` | Go | REST + WebSocket API for the front end, auth/roles, aggregation, history, alerts, scheduling |
| `agent/` | Go | Podman driver, server lifecycle, console, files, local backups, container metrics |
| `web/` | SvelteKit | UI: dark theme by default, responsive (stacked cards, tabs collapse into a dropdown on mobile) |
| `plugins/paper/` | Java (Paper API) | Companion plugin: TPS, MSPT, players, worlds → agent |
| `plugins/fabric/` | Java (Fabric API) | Same companion, for Fabric |
| `plugins/velocity/` | Java (Velocity API) | Proxy stats, topology, player transfers |
| `deploy/` | Podman / Quadlet / systemd | Deployment units |
| `docs/` | Markdown | Spec and documentation |

Data store: PostgreSQL + TimescaleDB. Metrics go into hypertables (`server_metrics`, `host_metrics`, `proxy_metrics`, `player_sessions`) with 1 min and 1 h continuous aggregates. Raw data is kept 48 h, aggregates 30 days.

## Architectural rules (from the spec)

- **No root required.** Panel and agent install and run under a regular user account: rootless Podman, systemd user units, files under `~` (XDG dirs). Root mode stays supported but optional. Never add a step that needs root beyond the one-time system prerequisites (Podman, subuid/subgid, linger), and keep every port ≥ 1024.
- **Only Velocity (25565) is exposed to the Internet.** Backend MC servers listen only on the private network, with `online-mode=false` plus Velocity modern forwarding using a secret.
- **Panel ↔ agent: HTTPS + WebSocket over mTLS.** The panel generates an internal CA and issues one cert per agent at enrollment, using a single-use token.
- **Companion ↔ agent:** local socket only (localhost, or a Unix socket mounted into the container), plus a token per server.
- **Browser ↔ panel:** HTTPS, HttpOnly session cookie, CSRF protection, argon2id password hashing.
- Alert channels sit behind a Go `Notifier` interface: Discord, Telegram, Pushbullet, generic webhook, SMTP; shoutrrr is still under evaluation. Identical alerts are grouped and rate-limited.
- Stopping a server sends the console `stop` command first and kills the process only after a timeout. Auto-restart after a crash uses backoff and a retry limit, and raises an alert when it gives up. A crash means an unrequested process exit or missing companion heartbeats.
- Backups live **on the agent's machine** (configurable dir), not on the panel. Run `save-off`/`save-all` before archiving, compress with tar + zstd, and only restore while the server is stopped.
- Roles are Admin, Moderator and Read-only. The permission matrix is in `docs/SPEC.md` §2. Moderators can start a backup but cannot restore one, and cannot change settings, files or plugins. Enforce roles in the panel, not only in the UI.

## Conventions

- Documentation and specs are written in **French**. Keep `README.md` and `docs/` in French.
- Component names use the `minager-` prefix (`minager-velocity`, `minager-companion`).
- Default branch is `main` (remote `origin`).

## Commits, pushes and releases

- **Commit and push regularly**, without waiting to be asked: once a coherent change works (`make check` and `make test` pass), commit it on `main` and `git push origin main`. Prefer small, frequent commits over one big batch. Use Conventional Commit messages (`feat(web): …`, `fix(panel): …`, `docs: …`), as in the existing history.
- **Cut releases regularly** once a feature or a set of fixes is usable. Bump the latest tag following semver (`git tag --sort=-v:refname | head -1`): patch for fixes, minor for features. Then run `git tag -a vX.Y.Z -m "vX.Y.Z" && git push origin vX.Y.Z`. Pushing the tag triggers `.github/workflows/release.yml`, which runs the CI, publishes the GitHub release (binaries, installers, SHA256SUMS) and pushes the `ghcr.io/<owner>/minager-panel` image.
- Never tag a commit whose CI is red. Check the CI run after each push (`gh run list` / `gh run watch`) and fix any failure before releasing.
- Never force-push or rewrite history on `main`.
- The repo is edited from Windows (`core.fileMode=false`), so new shell scripts are committed without the executable bit and CI fails with `Permission denied`. Run `git update-index --chmod=+x <file>.sh` for every new script.
