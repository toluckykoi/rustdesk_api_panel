@echo off
setlocal
rmdir /s /q release
go env -w GO111MODULE=on
go env -w GOPROXY=https://goproxy.cn,direct
go env -w CGO_ENABLED=1
go env -w GOOS=windows
go env -w GOARCH=amd64

rem ========== 0. tidy go modules ==========
echo [0/3] Running go mod tidy...
go mod tidy || goto :err

rem ========== 1. build frontend (rustdesk_api_web submodule) ==========
if exist resources\rustdesk_api_web\package.json (
    echo [1/3] Building frontend...
    pushd resources\rustdesk_api_web
    if not exist node_modules (
        echo Installing frontend dependencies...
        call npm install --registry=https://registry.npmmirror.com || goto :err
    )
    call npm run build || goto :err
    popd
    echo Copying frontend dist to resources\admin...
    if exist resources\admin rmdir /s /q resources\admin
    xcopy resources\rustdesk_api_web\dist resources\admin /E /I /Y || goto :err
) else (
    echo [warn] resources\rustdesk_api_web not found, skip frontend build, use existing resources\admin
)

rem ========== 2. swagger docs ==========
echo [2/3] Generating swagger docs...
swag init -g cmd/apimain.go --output docs/api --instanceName api --exclude http/controller/admin
swag init -g cmd/apimain.go --output docs/admin --instanceName admin --exclude http/controller/api

rem ========== 3. build backend ==========
echo [3/3] Building backend...
go build -o release/apimain.exe cmd/apimain.go || goto :err

rem ========== copy to release ==========
xcopy resources release\resources /E /I /Y || goto :err
rem 删除前端源码目录，避免把 node_modules 打进 release
if exist release\resources\rustdesk_api_web rmdir /s /q release\resources\rustdesk_api_web
xcopy docs release\docs /E /I /Y
xcopy conf release\conf /E /I /Y
mkdir release\runtime
mkdir release\data
echo Build completed successfully.
goto :eof

:err
popd
echo Build FAILED.
exit /b 1