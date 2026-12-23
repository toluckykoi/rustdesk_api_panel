<div align="center">

# RustDesk API Panel — Organization Introduction

[简体中文](./ORG_INTRO.md) | **English** | [繁體中文](./ORG_INTRO_ZH_TW.md)

*Complete account and management capabilities for your self-hosted RustDesk server*

</div>

## 🏢 About the Organization

A self-hosted [RustDesk](https://rustdesk.com/) server (hbbs / hbbr) only registers IDs and relays traffic — it has no account system. **RustDesk API Panel** implements the API that RustDesk clients expect in Go, and ships a matching web admin panel and browser client. Users, devices, address books, groups and audit records are all managed from a browser, and clients pick up the ID server, relay server and key automatically after login.

**Our mission**: give enterprises and intranet users one lightweight service that brings remote desktop under manageable, auditable, compliance-ready control —

- 🧩 **Three components in one service**: PC API + Web Admin + Web Client, deployed as a single binary. SQLite by default, no external database needed
- 🔐 **Built for intranets and compliance**: LDAP (AD / OpenLDAP), OAuth (GitHub / Google / OIDC), login / connection / file-transfer auditing
- 🆕 **Aligned with RustDesk 1.5.x**: supports the new `audit/alarm` reports, `nonce`-based idempotent deduplication, and session notes
- 🛡️ **Security hardened**: IP rate limiting on unauthenticated endpoints, path-traversal protection, auto-generated persistent JWT key, non-root Docker / systemd operation
- 🌍 **Multilingual**: en / zh-CN / zh-TW / es / fr / ko / ru

This project is a derivative of [lejianwen/rustdesk-api](https://github.com/lejianwen/rustdesk-api). The core functionality and web admin panel were built by the original author and upstream contributors — our thanks to them. On top of upstream, we added security hardening and RustDesk 1.5.x audit interface support.

| Admin Panel | User Panel |
|-------------|------------|
| ![Admin Panel](./docs/web_admin.png) | ![User Panel](./docs/web_admin_user.png) |

## 🚀 Quick Start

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

Binary / systemd / deb deployments are also supported — see the [README](./README_EN.md) for details.

## 🤝 Contributing

Issues and PRs are always welcome. You can also reach out via email at **toluckykoi@163.com** to let me know which area you'd like to contribute to (backend / frontend / docs / testing).

## 📮 Contact

- Repository: <https://gitee.com/rustdesk_api/rustdesk_api_panel>
- Email: toluckykoi@163.com
- Support: check the upstream [WIKI](https://github.com/lejianwen/rustdesk-api/wiki) first; project-specific issues go to the Gitee repository

## 📄 License

Released under the [MIT](./LICENSE) license. Upstream copyright belongs to [lejianwen](https://github.com/lejianwen).
