<div align="center">

# RustDesk API Panel

*API server, web admin panel and browser client for self-hosted RustDesk — with authentication, audit logs and security hardening*

[简体中文](./README.md) | [English](./README_EN.md)

[![License](https://img.shields.io/badge/license-MIT-blue)](./LICENSE)
[![Go](https://img.shields.io/badge/go-1.23-00ADD8)](https://go.dev/)
[![Gin](https://img.shields.io/badge/gin-1.10.0-lightBlue)](https://github.com/gin-gonic/gin)
[![GORM](https://img.shields.io/badge/gorm-1.25.10-green)](https://gorm.io/)

</div>

## 📖 Overview

A self-hosted [RustDesk](https://rustdesk.com/) server (hbbs / hbbr) only registers IDs and relays traffic — it has no account system. This project implements the API that RustDesk clients expect, and ships a matching web admin panel and browser client. Users, devices, address books, groups and audit records are all managed from a browser, and clients pick up the ID server, relay server and key automatically after login.

- **Three components in one service**: PC API + Web Admin + Web Client, deployed as a single binary. SQLite by default, no external database needed.
- **Built for intranets and compliance**: LDAP (AD / OpenLDAP), OAuth (GitHub / Google / OIDC), login and connection auditing, file transfer auditing.
- **Aligned with RustDesk 1.5.x**: supports the new `audit/alarm` reports, `nonce`-based idempotent deduplication, and session notes.

## 🙏 Upstream and Credits

This project is a derivative of [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api). **The core functionality, web admin panel, web client, data models and the vast majority of commits come from the original author [lejianwen](https://github.com/lejianwen) and the upstream contributors.** This project would not exist without their work.

- Upstream backend: <https://github.com/lejianwen/rustdesk-api>
- Upstream frontend: <https://github.com/lejianwen/rustdesk-api-web>
- Companion server: <https://github.com/lejianwen/rustdesk-server>

This repository adds security hardening and RustDesk 1.5.x audit endpoints on top of upstream (see [Features](#-features)), and distributes builds via a Gitee mirror. For general questions, check the upstream [WIKI](https://github.com/lejianwen/rustdesk-api/wiki) and issues first.

## ✨ Features

- **PC client API**
  - Login, address books, groups, peer management; Personal edition API is supported (`rustdesk.personal` / `RUSTDESK_API_RUSTDESK_PERSONAL`)
  - Authorized login: GitHub, Google, OIDC, and web admin SSO
  - LDAP login (tested with AD and OpenLDAP), falls back to local users when validation fails
  - i18n: `en`, `zh-CN`, `zh-TW`, `es`, `fr`, `ko`, `ru`
- **Web admin panel** (`/_admin/`)
  - Users, devices, address books, tags, groups, OAuth apps
  - Login logs, connection logs, file transfer logs
  - Server command control: simple mode (GUI) and advanced mode (custom commands)
  - One-click jump to the web client, or generate a temporary share link for guests
- **Web client** (`/webclient/`)
  - Auto-discovers the API server, ID server, relay and key
  - Syncs address books after login; guests can reach a device directly through a share link
- **Auditing and security (added in this repository)**
  - `/api/audit/alarm` stores alarms; audit records are deduplicated by `nonce` and get a `guid`
  - `GET /audit/conn/active` lists active sessions, `PUT /api/audit` writes session notes
  - Per-IP token bucket rate limiting on unauthenticated endpoints (heartbeat / sysinfo / audit / OIDC / register / share)
  - Upload filenames are sanitized against path traversal; URL query strings are no longer logged, preventing OAuth code leakage
  - A 64-character random JWT key is generated and persisted to `data/jwt.key` when `jwt.key` is unset
  - Docker, systemd and deb packages all run as a non-root user
- **CLI**
  - Reset the admin password, or any user's password

## 🖼️ Screenshots

| Admin panel | Regular user panel |
|-------------|--------------------|
| ![Admin panel](./docs/en_img/web_admin.png) | ![User panel](./docs/en_img/web_admin_user.png) |

| PC login | PC address book | Groups |
|----------|-----------------|--------|
| ![PC login](./docs/en_img/pc_login.png) | ![Address book](./docs/en_img/pc_ab.png) | ![Groups](./docs/en_img/pc_gr.png) |

| Server commands (simple) | Server commands (advanced) | OAuth settings |
|--------------------------|----------------------------|----------------|
| ![Simple mode](./docs/en_img/rustdesk_command_simple.png) | ![Advanced mode](./docs/en_img/rustdesk_command_advance.png) | ![OAuth](./docs/en_img/web_admin_oauth.png) |

## 🚀 Quick Start

### Requirements

| Dependency | Version | Notes |
|------------|---------|-------|
| Go | >= 1.23 | Required to build from source; not needed for release binaries |
| SQLite | built in | Default database, zero configuration |
| MySQL / PostgreSQL | 5.7+ / 12+ | Optional, switch via `gorm.type` |
| Node.js | >= 18 | Only needed to build the admin frontend |
| OS | Linux (amd64 / arm64 / armv7l), Windows amd64 | See the CI build matrix |

### Option 1: Docker

```bash
docker run -d --name rustdesk-api -p 21114:21114 \
  -v $PWD/rustdesk_api/data:/app/data \
  -e TZ=Asia/Shanghai \
  -e RUSTDESK_API_LANG=en \
  -e RUSTDESK_API_RUSTDESK_ID_SERVER=192.168.1.66:21116 \
  -e RUSTDESK_API_RUSTDESK_RELAY_SERVER=192.168.1.66:21117 \
  -e RUSTDESK_API_RUSTDESK_API_SERVER=http://192.168.1.66:21114 \
  -e RUSTDESK_API_RUSTDESK_KEY=<key> \
  registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-api:latest
```

Or use the bundled `docker-compose.yaml`:

```bash
docker compose up -d
```

> The image above is hosted on Aliyun Container Registry (`registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-api`). To run this repository's hardened build, run `./build.sh` to produce `release/`, then build an image with the root `Dockerfile`.

After startup, check the initial admin password in the container logs:

```bash
docker logs rustdesk-api | grep "Admin Password"
```

### Option 2: Release binary

Download the archive for your platform from [Releases](https://github.com/lejianwen/rustdesk-api/releases) and run `apimain` (`apimain.exe` on Windows).

The working directory must contain `conf`, `resources` and `docs`. To run from another location, pass absolute paths with `-c` and `RUSTDESK_API_GIN_RESOURCES_PATH`:

```bash
RUSTDESK_API_GIN_RESOURCES_PATH=/opt/rustdesk-api/resources \
  ./apimain -c /opt/rustdesk-api/conf/config.yaml
```

### Option 3: Build from source

The admin frontend lives in the **git submodule** `resources/rustdesk_api_web/`; make sure it is fetched when cloning:

```bash
git clone --recurse-submodules git@gitee.com:toluckykoi/rustdesk_api_panel.git
# Or, if you already cloned the repository:
git submodule update --init --recursive

cd rustdesk_api_panel

go mod tidy
# Optional: needed only to generate Swagger docs
go install github.com/swaggo/swag/cmd/swag@latest
```

Then run `./build.sh` (Linux) or `build.bat` (Windows). The script builds the frontend from the submodule automatically and copies the output to `resources/admin/` — no manual steps required.

Build and run:

```bash
# Linux
./build.sh
# Windows
build.bat

# Or run directly (for development)
go run cmd/apimain.go
```

`build.sh` / `build.bat` place the binary together with `resources`, `docs` and `conf` into `release/`.

#### Run the built binary

`release/` is a self-contained run directory. Paths in the config (`gin.resources-path`, `logger.path`) and the SQLite database (`./data/rustdeskapi.db`) are resolved relative to the current working directory, so **enter `release/` before starting**:

```bash
cd release

# Linux
./apimain
# Windows
apimain.exe
```

Then open (listens on `0.0.0.0:21114` by default):

- Admin panel: `http://<server-ip>:21114/_admin/`
- Web Client: `http://<server-ip>:21114/webclient/`
- PC API endpoint: `http://<server-ip>:21114`

On first start the random admin password is printed to the console (see [First login](#first-login)), and `data/rustdeskapi.db`, `data/jwt.key` and `runtime/log.txt` are created automatically.

Common ways to start it:

```bash
# Use a specific config file (absolute path)
./apimain -c /opt/rustdesk-api/conf/config.yaml

# Override config via environment variables (prefix RUSTDESK_API_, dots and dashes -> underscores, upper-case)
RUSTDESK_API_RUSTDESK_ID_SERVER=192.168.1.66:21116 \
RUSTDESK_API_RUSTDESK_RELAY_SERVER=192.168.1.66:21117 \
RUSTDESK_API_RUSTDESK_API_SERVER=http://192.168.1.66:21114 \
RUSTDESK_API_RUSTDESK_KEY=<key> \
./apimain
```

> Note: When running outside `release/`, pass the config file with `-c` (absolute path) and point `RUSTDESK_API_GIN_RESOURCES_PATH` at the absolute `resources` path, otherwise static assets, templates and i18n files will not be found. For a background service, use the bundled `systemd/rustdesk-api.service`.

### First login

Open `http://<your server[:port]>/_admin/`. The username is `admin`; the password is randomly generated on first start and printed to the console:

```
Admin Password Is: xxxxxxxx
```

![Initial admin password](./docs/init_admin_pwd.png)

If you lose the password, reset it from the CLI:

```bash
./apimain reset-admin-pwd <new-pwd>
```

### Pairing with a RustDesk server

We recommend [lejianwen/rustdesk-server](https://github.com/lejianwen/rustdesk-server), a fork of the official server that fixes API connection timeouts, can require login before a connection starts, and supports client WebSocket. With the combined `s6` image, the API runs alongside hbbs/hbbr in one container:

```yaml
services:
  rustdesk:
    image: registry.cn-hangzhou.aliyuncs.com/alidock_svc/rustdesk-server-s6:latest
    ports:
      - 21114:21114
      - 21115:21115
      - 21116:21116
      - 21116:21116/udp
      - 21117:21117
      - 21118:21118
      - 21119:21119
    environment:
      - RELAY=<relay_server[:port]>
      - ENCRYPTED_ONLY=1
      - MUST_LOGIN=N
      - TZ=Asia/Shanghai
      - RUSTDESK_API_RUSTDESK_ID_SERVER=<id_server[:21116]>
      - RUSTDESK_API_RUSTDESK_RELAY_SERVER=<relay_server[:21117]>
      - RUSTDESK_API_RUSTDESK_API_SERVER=http://<api_server[:21114]>
      - RUSTDESK_API_KEY_FILE=/data/id_ed25519.pub
      - RUSTDESK_API_JWT_KEY=<jwt key>
    volumes:
      - /data/rustdesk/server:/data
      - $PWD/rustdesk_api/data:/app/data
    restart: unless-stopped
```

## ⚙️ Configuration

Config file: [`conf/config.yaml`](./conf/config.yaml). Every key can be overridden by an environment variable named `RUSTDESK_API_` plus the config path (dots and dashes become underscores, uppercased), e.g. `app.web-client` → `RUSTDESK_API_APP_WEB_CLIENT`.

### Common settings

| Key | Env var | Default | Description |
|-----|---------|---------|-------------|
| `lang` | `RUSTDESK_API_LANG` | `zh-CN` | UI language: `en`, `zh-CN`, `zh-TW`, … |
| `app.web-client` | `RUSTDESK_API_APP_WEB_CLIENT` | `1` | Enable the web client |
| `app.register` | `RUSTDESK_API_APP_REGISTER` | `false` | Allow self-registration |
| `app.register-status` | `RUSTDESK_API_APP_REGISTER_STATUS` | `1` | Default status for new users: `1` enabled, `2` disabled |
| `app.captcha-threshold` | `RUSTDESK_API_APP_CAPTCHA_THRESHOLD` | `3` | Captcha threshold: `<0` off, `0` always on, `>0` after N failures |
| `app.ban-threshold` | `RUSTDESK_API_APP_BAN_THRESHOLD` | `10` | Ban an IP after N failures; `0` disables |
| `app.disable-pwd-login` | `RUSTDESK_API_APP_DISABLE_PWD_LOGIN` | `false` | Disable password login (OAuth / LDAP only) |
| `app.token-expire` | `RUSTDESK_API_APP_TOKEN_EXPIRE` | `168h` | Login token lifetime |
| `app.show-swagger` | `RUSTDESK_API_APP_SHOW_SWAGGER` | `0` | Expose Swagger docs publicly |
| `gin.api-addr` | `RUSTDESK_API_GIN_API_ADDR` | `0.0.0.0:21114` | API listen address |
| `gin.resources-path` | `RUSTDESK_API_GIN_RESOURCES_PATH` | `resources` | Static asset directory |
| `gorm.type` | `RUSTDESK_API_GORM_TYPE` | `sqlite` | Database: `sqlite` / `mysql` / `postgresql` |
| `rustdesk.id-server` | `RUSTDESK_API_RUSTDESK_ID_SERVER` | — | hbbs address, e.g. `192.168.1.66:21116` |
| `rustdesk.relay-server` | `RUSTDESK_API_RUSTDESK_RELAY_SERVER` | — | hbbr address, e.g. `192.168.1.66:21117` |
| `rustdesk.api-server` | `RUSTDESK_API_RUSTDESK_API_SERVER` | — | Public URL of this service, e.g. `http://192.168.1.66:21114` |
| `rustdesk.key` | `RUSTDESK_API_RUSTDESK_KEY` | — | RustDesk public key |
| `rustdesk.key-file` | `RUSTDESK_API_RUSTDESK_KEY_FILE` | `/data/id_ed25519.pub` | Public key file path; alternative to `key` |
| `rustdesk.personal` | `RUSTDESK_API_RUSTDESK_PERSONAL` | `1` | Enable the Personal edition API |
| `rustdesk.ws-host` | `RUSTDESK_API_RUSTDESK_WS_HOST` | empty | Custom WebSocket host, e.g. `wss://192.168.1.3:4443` |
| `jwt.key` | `RUSTDESK_API_JWT_KEY` | empty | Custom JWT key; when empty a key is generated into `data/jwt.key` |
| `jwt.expire-duration` | `RUSTDESK_API_JWT_EXPIRE_DURATION` | `168h` | JWT lifetime |
| `ldap.enable` | `RUSTDESK_API_LDAP_ENABLE` | `false` | Enable LDAP login |
| `ldap.tls-verify` | `RUSTDESK_API_LDAP_TLS_VERIFY` | `true` | Verify LDAPS certificates; keep enabled in production |
| `proxy.enable` | `RUSTDESK_API_PROXY_ENABLE` | `false` | Outbound proxy for external calls such as OAuth |

### Database

- SQLite is the default; the file lives at `data/rustdeskapi.db` with no extra setup.
- MySQL: set `gorm.type: mysql` plus `mysql.*`. `mysql.tls` accepts `true` / `false` / `skip-verify` / `custom`.
- PostgreSQL: set `gorm.type: postgresql` plus `postgresql.*` (`host`, `port`, `user`, `password`, `dbname`, `sslmode`, `time-zone`).

### Reverse proxy

Behind Nginx or Traefik, set `gin.trust-proxy` to the actual proxy IPs (comma separated). Otherwise every request appears to come from one IP, which breaks rate limiting and IP bans. Also make sure `rustdesk.api-server` is the externally reachable URL — OAuth callbacks depend on it.

## 🧩 Usage

### Admin panel

- URL: `http://<your server[:port]>/_admin/`
- Regular users see only their own address books and devices; admins manage all users and logs.
- Each user can own multiple address books and share them with others. Groups come in two types: `shared` and `regular`.

### OAuth setup

1. Create an app on the admin panel's OAuth page.
2. GitHub / Google: leave `Issuer` and `Scopes` empty. Create a GitHub app under `Settings → Developer settings → OAuth Apps`.
3. OIDC: `Issuer` is required; `Scopes` defaults to `openid,profile,email`, and the provider must return `sub`, `email` and `preferred_username`.
4. Set the callback URL to `http://<your server[:port]>/api/oidc/callback`.

### API docs

| Docs | URL |
|------|-----|
| Admin | `http://<your server[:port]>/admin/swagger/index.html` |
| PC client | `http://<your server[:port]>/swagger/index.html` |

Set `app.show-swagger` to `1` to expose them.

![Swagger docs](./docs/api_swag.png)

### CLI

```bash
./apimain -h                       # help
./apimain -c /path/config.yaml     # custom config file
./apimain reset-admin-pwd <pwd>    # reset admin password
./apimain reset-pwd <userId> <pwd> # reset a user's password
```

### systemd / deb deployment

The repo ships `systemd/rustdesk-api.service` and packaging scripts under `debian/`. Both run as the dedicated `rustdesk-api` user (non-root). For a manual deployment, create the user and grant directory ownership:

```bash
sudo useradd -r -s /usr/sbin/nologin rustdesk-api
sudo mkdir -p /var/lib/rustdesk-api /var/log/rustdesk-api
sudo chown -R rustdesk-api:rustdesk-api /var/lib/rustdesk-api /var/log/rustdesk-api
```

## 🏗️ Project layout

```text
rustdesk_api_panel/
├── cmd/apimain.go          # Entry point and CLI commands
├── config/                 # Config structs (app / gorm / rustdesk / ldap / jwt …)
├── conf/config.yaml        # Default configuration
├── global/                 # Global singletons (Config / DB / Logger / Cache)
├── http/
│   ├── controller/api/     # RustDesk client endpoints
│   ├── controller/admin/   # Admin panel endpoints
│   ├── middleware/         # JWT, rate limiting, auth, logging
│   ├── request/response/   # Request and response models
│   └── router/             # Route registration
├── lib/                    # cache / jwt / lock / logger / orm / upload
├── model/                  # GORM models (users, peers, address books, audit …)
├── service/                # Business logic
├── resources/              # Static assets (web client, i18n, templates, version)
│   └── rustdesk_api_web/   # Admin frontend (git submodule, built output goes to resources/admin)
├── docs/                   # Swagger output and README screenshots
├── debian/                 # deb packaging scripts
├── systemd/                # systemd unit
├── build.sh / build.bat    # Build scripts
├── Dockerfile              # Runtime image (non-root)
└── Dockerfile_full_s6      # Combined API + hbbs/hbbr image
```

## ❓ FAQ

**Q: The client reports a connection timeout.**
A: The official RustDesk server has compatibility issues with API requests. Use [lejianwen/rustdesk-server](https://github.com/lejianwen/rustdesk-server) instead; see upstream [issue #92](https://github.com/lejianwen/rustdesk-api/issues/92).

**Q: No admin password in the logs on first start.**
A: The password is generated only once, when the database is initialized. Look for `Admin Password Is:` in the startup log; if you missed it, run `./apimain reset-admin-pwd <pwd>`.

**Q: I keep getting captchas, or my IP gets banned.**
A: Controlled by `app.captcha-threshold` (default 3) and `app.ban-threshold` (default 10). Behind a reverse proxy, configure `gin.trust-proxy`, otherwise all requests share the proxy IP.

**Q: Where did webclient2 go?**
A: Upstream removed webclient2 assets after a DMCA complaint. This repository follows that change and only serves `/webclient/`.

**Q: Will upgrading lose my data?**
A: No. The database lives in `data/` (`data/rustdeskapi.db` for SQLite). Upgrades replace the binary and static assets only; keep `data/` and `conf/`.

**Q: The frontend was not built when compiling from source.**
A: The admin frontend lives in the git submodule `resources/rustdesk_api_web/`. If the submodule was not fetched, that directory is empty and `build.sh` / `build.bat` skip the frontend build. Run `git submodule update --init --recursive` before building.

## 🤝 Contributing

Issues and pull requests are welcome. Please report upstream feature problems to [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api), and security-hardening issues specific to this repository here.

1. Fork this repository
2. Create a branch: `git checkout -b feature/<name>`
3. Commit: `git commit -m "feat: <description>"`
4. Push and open a pull request

## 📄 License

Released under the [MIT](./LICENSE) license. Copyright belongs to Lejianwen and contributors.

## 🙏 Acknowledgements

- Thanks to the original author **[lejianwen](https://github.com/lejianwen)** for creating and maintaining [rustdesk-api](https://github.com/lejianwen/rustdesk-api). The architecture, web admin panel, web client and data models of this project all originate there.
- Thanks to the [RustDesk](https://github.com/rustdesk/rustdesk) team for open-sourcing the remote desktop stack.
- Thanks to everyone who contributed code, docs and translations upstream:

<a href="https://github.com/lejianwen/rustdesk-api/graphs/contributors">
  <img src="https://contrib.rocks/image?repo=lejianwen/rustdesk-api" alt="Upstream contributors" />
</a>

If this project helps you, please give the upstream repository a ⭐️.
