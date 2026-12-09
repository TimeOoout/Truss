# 在项目根目录执行：  . .\env.ps1
# 只影响当前终端会话，不修改系统环境变量。

$root = Split-Path -Parent $PSCommandPath

$env:GOROOT     = "$root\.goSDK\go1.27.5"
$env:PATH       = "$env:GOROOT\bin;$env:PATH"
$env:GOCACHE    = "$root\.cache\go-build"
$env:GOPATH     = "$root\.cache\gopath"
$env:GOMODCACHE = "$env:GOPATH\pkg\mod"
$env:GOPROXY    = "https://goproxy.cn,direct"
$env:GOSUMDB    = "sum.golang.google.cn"
$env:CGO_ENABLED = "0"

Write-Host "Go ready: $((& go version))" -ForegroundColor Green
