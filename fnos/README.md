# 飞牛 fnOS Native 打包工程

本目录是 rustdesk_api_panel 的 fnOS 应用打包模板（`fnpack` Native 模板，非 Docker）。

> 品牌中立说明：应用商店展示名称为「远程桌面API面板」（manifest 的 `display_name` 与 `app/ui/config` 的 `title`），介绍文案与图标已改为中性素材，管理后台顶部标题由启动脚本覆盖为「远程桌面API面板」；`appname` 包名、`RUSTDESK_API_*` 环境变量与运行文件路径保持不变，仅用于兼容既有安装与升级。前端登录页标题/logo/i18n 文案属上游前端构建产物，未在本次范围。

## 目录结构

```
fnos/
├── manifest              # 应用元数据（appname/version/platform/service_port 等）
├── ICON.PNG              # 64x64 应用图标
├── ICON_256.PNG          # 256x256 应用图标
├── app/
│   └── ui/
│       ├── config        # 桌面入口：/_admin/ 与 /
│       └── images/       # icon_64.png / icon_256.png
├── cmd/
│   ├── main              # start/stop/status 生命周期脚本
│   └── *_init|*_callback # fnpack 必需的生命周期钩子（当前空实现）
└── config/
    ├── privilege         # run-as: package（非 root）
    └── resource          # fnpack 必需，空对象 {}（不声明 data-share）
```

`app/target/`（apimain + conf + resources + docs）由 `scripts/build-fnos.sh` 在构建时组装，不入库。

## 构建

```bash
# 本地未签名试构（仅调试，不可上传商店）
scripts/build-fnos.sh --arch x86 --version 1.0.0 --nosign

# 正式签名包（证书由开发者中心签发）
scripts/build-fnos.sh --arch x86 --version 1.0.0 --key developer.key --cert developer.crt

# arm 架构：使用 CI 产出的 arm64 二进制
scripts/build-fnos.sh --arch arm --version 1.0.0 --apimain /path/to/apimain --nosign
```

- 版本号默认取自 `resources/version`（去掉前缀 `v`），必须是三段式 `x.y.z`。
- 产物：`release/fnos/rustdesk-api-panel-<version>-Linux-<x86_64|aarch64>.fpk`，脚本会打印 SHA256 与字节大小。
- 需要先有 `resources/admin`（管理后台前端）；若缺失，脚本会尝试构建 `resources/rustdesk_api_web` 子模块，否则报错。仅本地冒烟可加 `--allow-missing-admin`。
- x86 默认使用 `musl-gcc` 静态编译（缺少时回退 gcc）；arm64 需要 `aarch64-linux-musl-gcc`，或直接传 `--apimain`。

## 运行时路径

`cmd/main` 使用 fnOS 环境变量：

| 变量 | 用途 |
| --- | --- |
| `TRIM_APPDEST` | 应用根目录（真机为 `/vol1/@appcenter/<app>`），包内 `apimain`、`conf`、`resources` 位于其下 `target/` 目录 |
| `TRIM_PKGETC` | 配置目录，`config.yaml` 放这里（首次启动复制，不覆盖） |
| `TRIM_PKGVAR` | 数据目录，SQLite / jwt.key / 日志写这里 |
| `TRIM_SERVICE_PORT` | 服务端口，默认 21114 |

启动时 `cd $TRIM_PKGVAR`，因此程序内置的 `./data/rustdeskapi.db`、`./data/jwt.key` 落在数据目录；同时注入：

- `RUSTDESK_API_GIN_RESOURCES_PATH=$TRIM_APPDEST/target/resources`
- `RUSTDESK_API_ADMIN_HELLO_FILE=$TRIM_APPDEST/target/conf/admin/hello.html`
- `RUSTDESK_API_LOGGER_PATH=$TRIM_PKGVAR/logs/rustdesk-api.log`
- `RUSTDESK_API_GIN_API_ADDR=0.0.0.0:$TRIM_SERVICE_PORT`
- `RUSTDESK_API_ALLOW_IFRAME=1`（仅 fnOS 脚本设置）：允许 fnOS 桌面以 iframe 嵌入页面，
  服务端会移除 `X-Frame-Options: DENY` 并返回 `Content-Security-Policy: frame-ancestors *`；
  可通过 `RUSTDESK_API_IFRAME_ANCESTORS` 收紧允许的来源（如 `'self' http://<fnOS 地址>:5666`）。
  未设置该变量时默认保持 `X-Frame-Options: DENY`。
- `RUSTDESK_API_ADMIN_TITLE=远程桌面API面板`：覆盖配置 `admin.title`，使后台顶部标题与浏览器标签显示中性名称。

另外 `http/router/api.go` 里 `resources/templates/*` 是硬编码相对路径（`RUSTDESK_API_GIN_RESOURCES_PATH` 管不到），
启动脚本会在 `$TRIM_PKGVAR` 下建立 `resources -> $TRIM_APPDEST/target/resources` 软链接来解析，
数据仍全部写 `TRIM_PKGVAR`，不会写入包内 target 目录。

> 兼容说明：若 `TRIM_APPDEST` 直接指向包含 `apimain` 的目录（旧语义），脚本会回退使用该目录。
> 首次启动日志写入 `$TRIM_PKGVAR/logs/service.log`（启动时 `umask 077`，日志仅属主可读），
> 其中 `Admin Password Is:` 行包含初始管理员密码明文，供首次安装后查看（不脱敏）。

## 未做 / 后续

- `wizard/install` 安装向导（收集远程协助 ID/Relay/Key）未实现，当前通过管理后台 `/_admin/` 配置，或由部署方通过 `RUSTDESK_API_*` 环境变量注入。
- `config/resource` 是 fnpack 必需文件，这里写成 `{}`，不声明 `data-share`：数据在 `TRIM_PKGVAR` 即可，避免把 SQLite/JWT 密钥暴露到文件管理器共享目录。
