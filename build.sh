#!/bin/sh

set -e
# Automatically get the current environment's GOARCH; if not defined, use the detected system architecture
GOARCH=${GOARCH:-$(go env GOARCH)}
DOCS="true"
# Safely remove the old release directory
rm -rf release

# Set Go environment variables (process-level only, do not pollute global go env)
export GO111MODULE=on
export GOPROXY=https://goproxy.cn,direct
export CGO_ENABLED=1
export GOOS=linux
export GOARCH

# ========== 0. Tidy go modules ==========
echo "[0/3] Running go mod tidy..."
go mod tidy

# ========== 1. Build frontend (rustdesk_api_web submodule) ==========
if [ -f "resources/rustdesk_api_web/package.json" ]; then
    echo "[1/3] Building frontend..."
    (
        cd resources/rustdesk_api_web || exit 1
        NODE_PLATFORM="$(node -p 'process.platform + "-" + process.arch')"
        if [ ! -d "node_modules" ] || ! ls -d node_modules/@rollup/rollup-${NODE_PLATFORM}* >/dev/null 2>&1; then
            echo "Installing frontend dependencies..."
            rm -rf node_modules
            npm install --registry=https://registry.npmmirror.com
        fi
        npm run build
    )
    echo "Copying frontend dist to resources/admin..."
    rm -rf resources/admin
    cp -ar resources/rustdesk_api_web/dist resources/admin
else
    echo "[warn] resources/rustdesk_api_web not found (did you run 'git submodule update --init --recursive'?), skip frontend build, use existing resources/admin"
fi

# ========== 2. Generate Swagger documentation ==========
if [ -n "${DOCS}" ]; then
    echo "[2/3] Generating swagger docs..."
    # Check if swag is installed
    if ! command -v swag &> /dev/null; then
        echo "swag command not found. Please install it using:"
        echo "go install github.com/swaggo/swag/cmd/swag@latest"
        echo "Skipping Swagger documentation generation due to missing swag tool."
    else
        swag init -g cmd/apimain.go --output docs/api --instanceName api --exclude http/controller/admin
        swag init -g cmd/apimain.go --output docs/admin --instanceName admin --exclude http/controller/api
    fi
else
    echo "Skipping Swagger documentation generation due to DOCS is empty."
fi

# ========== 3. Compile the Go code ==========
echo "[3/3] Building backend..."
# 从 resources/version 读取版本号, 通过 ldflags 注入 main.AppVersion
APP_VERSION=$(tr -d ' \r\n' < resources/version)
echo "Building version: ${APP_VERSION}"
go build -ldflags "-X main.AppVersion=${APP_VERSION}" -o release/apimain cmd/apimain.go

# Copy resource files to the release directory (exclude frontend source dir to keep node_modules out)
cp -ar resources release/
rm -rf release/resources/rustdesk_api_web
cp -ar docs release/
cp -ar conf release/

# Create necessary directory structures
mkdir -p release/data
mkdir -p release/runtime

echo "Build and setup completed successfully."