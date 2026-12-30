#!/usr/bin/env bash
# 构建飞牛 fnOS 安装包 (.fpk, Native 模板)
#
# 用法:
#   scripts/build-fnos.sh --arch x86 --version 1.0.0 --nosign
#   scripts/build-fnos.sh --arch arm --version 1.0.0 --key dev.key --cert dev.crt
#
# 常用环境变量:
#   APIMAIN=/path/to/apimain   使用已构建好的二进制（CI 产出的 amd64/arm64 版本）
#   REQUIRE_ADMIN=0            允许 resources/admin 缺失（仅本地冒烟，正式包必须为 1）
#   CC=...                     交叉编译使用的 C 编译器
#   FNPACK_KEY / FNPACK_CERT   签名证书（也可用 --key/--cert）
#
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "${ROOT}"

ARCH="${ARCH:-x86}"
VERSION="${VERSION:-}"
APIMAIN="${APIMAIN:-}"
NOSIGN="${NOSIGN:-0}"
FNPACK_KEY="${FNPACK_KEY:-}"
FNPACK_CERT="${FNPACK_CERT:-}"
REQUIRE_ADMIN="${REQUIRE_ADMIN:-1}"

usage() {
    cat <<'EOF'
Usage: scripts/build-fnos.sh [options]
  --arch <x86|arm>        目标架构（默认 x86）
  --version <x.y.z>       版本号，默认读取 resources/version（去掉前缀 v）
  --apimain <path>        使用已有 apimain 二进制（默认按架构用 go build 编译）
  --nosign                生成未签名 fpk（仅本地调试，不可上传商店）
  --key <path>            开发者私钥（必须与 --cert 成对提供）
  --cert <path>           开发者证书（必须与 --key 成对提供）
  --allow-missing-admin   允许缺少 resources/admin 静态资源（仅本地冒烟）
  -h, --help              显示帮助

签名模式（三种，互斥）:
  1) --nosign                         不签名（仅本地调试）
  2) --key <key> --cert <cert>        显式使用指定开发者证书签名（缺一即报错）
  3) 不传 --nosign 且不传 --key/--cert  使用本机已导入的开发者证书（fnpack cert status 可见）
EOF
}

while [ $# -gt 0 ]; do
    case "$1" in
    --arch) ARCH="$2"; shift 2 ;;
    --version) VERSION="$2"; shift 2 ;;
    --apimain) APIMAIN="$2"; shift 2 ;;
    --nosign) NOSIGN=1; shift ;;
    --key) FNPACK_KEY="$2"; shift 2 ;;
    --cert) FNPACK_CERT="$2"; shift 2 ;;
    --allow-missing-admin) REQUIRE_ADMIN=0; shift ;;
    -h | --help) usage; exit 0 ;;
    *) echo "unknown option: $1" >&2; usage; exit 1 ;;
    esac
done

if [ "${NOSIGN}" = "1" ] && { [ -n "${FNPACK_KEY}" ] || [ -n "${FNPACK_CERT}" ]; }; then
    echo "--nosign cannot be combined with --key/--cert" >&2
    exit 1
fi
if [ -n "${FNPACK_KEY}" ] && [ -z "${FNPACK_CERT}" ]; then
    echo "--key requires --cert (signing parameters must be provided as a pair)" >&2
    exit 1
fi
if [ -z "${FNPACK_KEY}" ] && [ -n "${FNPACK_CERT}" ]; then
    echo "--cert requires --key (signing parameters must be provided as a pair)" >&2
    exit 1
fi
if [ "${NOSIGN}" = "1" ]; then
    SIGN_MODE="nosign"
elif [ -n "${FNPACK_KEY}" ] && [ -n "${FNPACK_CERT}" ]; then
    SIGN_MODE="explicit"
    if [ ! -f "${FNPACK_KEY}" ]; then
        echo "key file not found: ${FNPACK_KEY}" >&2
        exit 1
    fi
    if [ ! -f "${FNPACK_CERT}" ]; then
        echo "cert file not found: ${FNPACK_CERT}" >&2
        exit 1
    fi
else
    SIGN_MODE="local"
fi

if [ -z "${VERSION}" ]; then
    VERSION="$(tr -d ' \r\n' < resources/version)"
fi
VERSION="${VERSION#v}"

if ! [[ "${VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "version must be three-part (x.y.z), got: ${VERSION}" >&2
    exit 1
fi

case "${ARCH}" in
x86 | x86_64 | amd64)
    FNOS_PLATFORM="x86"
    GOARCH="amd64"
    ABI="x86_64"
    ;;
arm | arm64 | aarch64)
    FNOS_PLATFORM="arm"
    GOARCH="arm64"
    ABI="aarch64"
    ;;
*)
    echo "arch must be x86 or arm, got: ${ARCH}" >&2
    exit 1
    ;;
esac

if ! command -v fnpack >/dev/null 2>&1; then
    echo "fnpack not found; install fnpack 1.3.4 first" >&2
    exit 1
fi

verify_apimain_arch() {
    local path=$1 expect=$2 hdr machine
    if ! command -v readelf >/dev/null 2>&1; then
        echo "readelf not found; cannot verify apimain architecture" >&2
        return 1
    fi
    if ! hdr="$(LC_ALL=C readelf -h "${path}" 2>/dev/null)"; then
        echo "apimain is not a valid ELF binary: ${path}" >&2
        return 1
    fi
    machine="$(printf '%s\n' "${hdr}" | awk -F: '/Machine:/ {gsub(/^[ \t]+/, "", $2); print $2; exit}')"
    if [ "${expect}" = "x86" ]; then
        if ! printf '%s\n' "${machine}" | grep -q 'X86-64'; then
            echo "apimain architecture mismatch: target=x86, got '${machine}', expected 'Advanced Micro Devices X86-64' (${path})" >&2
            return 1
        fi
    else
        if ! printf '%s\n' "${machine}" | grep -q 'AArch64'; then
            echo "apimain architecture mismatch: target=arm, got '${machine}', expected 'AArch64' (${path})" >&2
            return 1
        fi
    fi
    echo "  apimain ELF OK (${expect}): ${machine}"
    return 0
}

case "${SIGN_MODE}" in
nosign)
    echo "[sign] mode: --nosign (unsigned, local debugging only)"
    ;;
explicit)
    echo "[sign] mode: explicit --key/--cert (key=${FNPACK_KEY}, cert=${FNPACK_CERT})"
    ;;
local)
    echo "[sign] mode: local imported developer certificate (fnpack cert status)"
    if ! fnpack cert status >/dev/null 2>&1; then
        echo "no local developer certificate imported; pass --nosign or --key/--cert" >&2
        exit 1
    fi
    ;;
esac

OUT_ROOT="${ROOT}/release/fnos"
STAGE="${OUT_ROOT}/${FNOS_PLATFORM}"
PKG="${STAGE}/pkg"
rm -rf "${PKG}"
mkdir -p "${PKG}/app/target"

# ---------- 1. 准备 apimain ----------
if [ -z "${APIMAIN}" ]; then
    BIN_TMP="${STAGE}/apimain"
    CC_BIN="${CC:-}"
    CGO_LDFLAGS_VALUE="${CGO_LDFLAGS:-}"
    if [ "$GOARCH" = "arm64" ]; then
        if [ -z "${CC_BIN}" ]; then
            CC_BIN="aarch64-linux-musl-gcc"
        fi
        if ! command -v "${CC_BIN}" >/dev/null 2>&1; then
            echo "cross compiler ${CC_BIN} not found; pass --apimain with a prebuilt arm64 binary" >&2
            exit 1
        fi
        CGO_LDFLAGS_VALUE="${CGO_LDFLAGS_VALUE:--static}"
    elif [ -z "${CC_BIN}" ]; then
        if command -v musl-gcc >/dev/null 2>&1; then
            CC_BIN="musl-gcc"
            CGO_LDFLAGS_VALUE="${CGO_LDFLAGS_VALUE:--static}"
        elif command -v gcc >/dev/null 2>&1; then
            CC_BIN="gcc"
        else
            echo "no C compiler found; pass --apimain with a prebuilt binary" >&2
            exit 1
        fi
    fi

    echo "[1/4] Building apimain for ${GOARCH} (CC=${CC_BIN})..."
    mkdir -p "${STAGE}"
    CGO_ENABLED=1 GOOS=linux GOARCH="${GOARCH}" CC="${CC_BIN}" CGO_LDFLAGS="${CGO_LDFLAGS_VALUE}" \
        go build -ldflags "-s -w -X main.AppVersion=v${VERSION}" -o "${BIN_TMP}" ./cmd/apimain.go
    APIMAIN="${BIN_TMP}"
fi
if [ ! -f "${APIMAIN}" ]; then
    echo "apimain not found: ${APIMAIN}" >&2
    exit 1
fi
verify_apimain_arch "${APIMAIN}" "${FNOS_PLATFORM}" || exit 1

# ---------- 2. 准备前端管理后台静态资源 ----------
# 优先使用 rustdesk_api_web 子模块的构建产物（已存在 dist 直接同步，否则尝试构建），
# 仅在子模块不可用/构建失败时回退到仓库内的 resources/admin 预构建。
WEB_DIR="resources/rustdesk_api_web"
if [ -f "${WEB_DIR}/package.json" ]; then
    if [ ! -f "${WEB_DIR}/dist/index.html" ]; then
        echo "[2/4] Building admin frontend from submodule..."
        if ! (
            cd "${WEB_DIR}"
            npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com
            NODE_ENV=production npm run build
        ); then
            echo "[warn] submodule frontend build failed; falling back to existing resources/admin" >&2
        fi
    fi
    if [ -f "${WEB_DIR}/dist/index.html" ]; then
        echo "[2/4] Using admin frontend from submodule dist..."
        rm -rf resources/admin
        cp -a "${WEB_DIR}/dist" resources/admin
    fi
fi
if [ ! -f resources/admin/index.html ]; then
    if [ "${REQUIRE_ADMIN}" = "1" ]; then
        echo "resources/admin/index.html missing; run scripts/build.sh first or init the rustdesk_api_web submodule" >&2
        echo "(use --allow-missing-admin only for a local smoke build)" >&2
        exit 1
    fi
    echo "[warn] resources/admin missing; the admin UI will be unavailable in this package" >&2
fi

# ---------- 3. 组装 fnOS 工程 ----------
echo "[3/4] Assembling fnOS package directory..."
cp -a fnos/manifest fnos/ICON.PNG fnos/ICON_256.PNG fnos/app fnos/cmd fnos/config "${PKG}/"
cp "${APIMAIN}" "${PKG}/app/target/apimain"
chmod 0755 "${PKG}/app/target/apimain"
verify_apimain_arch "${PKG}/app/target/apimain" "${FNOS_PLATFORM}" || exit 1
chmod 0755 "${PKG}/cmd/main"
cp -a conf "${PKG}/app/target/conf"
cp -a resources "${PKG}/app/target/resources"
rm -rf "${PKG}/app/target/resources/rustdesk_api_web"
if [ -d docs ]; then
    cp -a docs "${PKG}/app/target/docs"
fi

sed -i -E "s/^version[[:space:]]*=.*/version               = ${VERSION}/" "${PKG}/manifest"
sed -i -E "s/^platform[[:space:]]*=.*/platform              = ${FNOS_PLATFORM}/" "${PKG}/manifest"

# ---------- 4. 调用 fnpack ----------
echo "[4/4] Running fnpack build..."
mkdir -p "${OUT_ROOT}"
rm -f "${OUT_ROOT}/rustdesk-api-panel.fpk"
BUILD_ARGS=(-d "${PKG}")
if [ "${SIGN_MODE}" = "nosign" ]; then
    BUILD_ARGS+=(--nosign)
elif [ "${SIGN_MODE}" = "explicit" ]; then
    BUILD_ARGS+=(--key "${FNPACK_KEY}" --cert "${FNPACK_CERT}")
fi
(cd "${OUT_ROOT}" && fnpack build "${BUILD_ARGS[@]}")

ARTIFACT="${OUT_ROOT}/rustdesk-api-panel-${VERSION}-Linux-${ABI}.fpk"
mv -f "${OUT_ROOT}/rustdesk-api-panel.fpk" "${ARTIFACT}"

# 打包后复核: manifest.platform 与包内 apimain 架构必须与目标一致
VERIFY_DIR="${OUT_ROOT}/.verify"
rm -rf "${VERIFY_DIR}"
mkdir -p "${VERIFY_DIR}"
tar -xzf "${ARTIFACT}" -C "${VERIFY_DIR}" manifest app.tgz
if [ "${SIGN_MODE}" != "nosign" ]; then
    tar -xzf "${ARTIFACT}" -C "${VERIFY_DIR}" META-INF/developer.crt
fi
PKG_PLATFORM="$(awk -F= '/^platform[[:space:]]*=/ {gsub(/[ \t]/, "", $2); print $2; exit}' "${VERIFY_DIR}/manifest")"
if [ "${PKG_PLATFORM}" != "${FNOS_PLATFORM}" ]; then
    echo "package manifest platform mismatch: got '${PKG_PLATFORM}', expected '${FNOS_PLATFORM}'" >&2
    rm -rf "${VERIFY_DIR}"
    exit 1
fi
echo "  manifest platform OK: ${PKG_PLATFORM}"
tar -xzf "${VERIFY_DIR}/app.tgz" -C "${VERIFY_DIR}" target/apimain
if ! verify_apimain_arch "${VERIFY_DIR}/target/apimain" "${FNOS_PLATFORM}"; then
    rm -rf "${VERIFY_DIR}"
    exit 1
fi
if [ "${SIGN_MODE}" != "nosign" ]; then
    if [ -f "${VERIFY_DIR}/META-INF/developer.crt" ] && command -v openssl >/dev/null 2>&1; then
        PKG_CERT_FP="$(openssl x509 -in "${VERIFY_DIR}/META-INF/developer.crt" -noout -fingerprint -sha256 2>/dev/null | sed 's/^.*=//')"
        echo "  signing certificate SHA256: ${PKG_CERT_FP:-unknown}"
    else
        echo "  signing certificate: META-INF/developer.crt not found in package" >&2
        rm -rf "${VERIFY_DIR}"
        exit 1
    fi
fi
rm -rf "${VERIFY_DIR}"

SIZE="$(stat -c '%s' "${ARTIFACT}")"
SHA="$(sha256sum "${ARTIFACT}" | awk '{print $1}')"
echo
echo "Artifact: ${ARTIFACT}"
echo "Size:     ${SIZE} bytes"
echo "SHA256:   ${SHA}"
