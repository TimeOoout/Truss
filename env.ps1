# 在项目根目录执行：  . .\env.ps1
# 只影响当前终端会话，不修改系统环境变量。

$root = Split-Path -Parent $PSCommandPath

$env:GOROOT     = "$root\.goSDK\go1.27.5"
$env:PATH       = "$env:GOROOT\bin;$env:PATH"
$env:GOCACHE    = "$root\.cache\go-build"
# GOTMPDIR 放到系统临时目录（不能放仓库项目树内）：go test 的 t.TempDir() 会落在 GOTMPDIR 下，
# 若它位于 Truss 项目里，DSH 工作区测试的临时目录就可能被当成项目内目录（CR-384）。
$env:GOTMPDIR   = Join-Path $env:TEMP "truss-go-tmp"
New-Item -ItemType Directory -Force -Path $env:GOTMPDIR | Out-Null
$env:GOPATH     = "$root\.cache\gopath"
$env:GOMODCACHE = "$root\.cache\gopath\pkg\mod"
$env:GOENV      = "$root\.cache\go.env"
$env:GOPROXY    = "https://goproxy.cn,direct"
$env:GOSUMDB    = "sum.golang.google.cn"
$env:GOFLAGS    = "-modcacherw"
$env:CGO_ENABLED = "0"

Write-Host "Go ready: $((& go version))" -ForegroundColor Green
Write-Host "GOCACHE=$env:GOCACHE" -ForegroundColor DarkGray
Write-Host "GOTMPDIR=$env:GOTMPDIR" -ForegroundColor DarkGray
