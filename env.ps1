# 在项目根目录执行：  . .\env.ps1
# 只影响当前终端会话，不修改系统环境变量。

$root = Split-Path -Parent $PSCommandPath

$env:GOROOT     = "$root\.goSDK\go1.27.5"
$env:PATH       = "$env:GOROOT\bin;$env:PATH"
$env:GOCACHE    = "$root\.cache\go-build"
$env:GOTMPDIR   = "$root\.cache\tmp"
$env:GOPATH     = "$root\.cache\gopath"
$env:GOMODCACHE = "$root\.cache\gopath\pkg\mod"
$env:GOENV      = "$root\.cache\go.env"
$env:GOPROXY    = "https://goproxy.cn,direct"
$env:GOSUMDB    = "sum.golang.google.cn"
$env:GOFLAGS    = "-tags=nomsgpack -modcacherw"
$env:CGO_ENABLED = "0"

Write-Host "Go ready: $((& go version))" -ForegroundColor Green
Write-Host "GOCACHE=$env:GOCACHE" -ForegroundColor DarkGray
Write-Host "GOTMPDIR=$env:GOTMPDIR" -ForegroundColor DarkGray
