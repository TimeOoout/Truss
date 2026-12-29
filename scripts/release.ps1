[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [string]$Tag,

    [switch]$Push,
    [switch]$SkipChecks,
    [switch]$AllowDirty,
    [switch]$NoTag,
    [string]$Remote = "",
    [string]$Python = ""
)

# Truss 本地 Release 构建入口（Windows）。
# 与 .github/workflows/release.yml 共用：版本校验 -> 测试/冒烟 -> Windows exe
# -> 可选模板 bundle -> SHA256SUMS.txt -> annotated tag（可选 push）。
# 产物在 dist/（gitignored）；GitHub Release 上传由 tag workflow 完成。

$ErrorActionPreference = "Stop"
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root

function Fail([string]$Message) {
    Write-Error $Message
    exit 1
}

function Invoke-Native([string]$What, [scriptblock]$Run) {
    & $Run
    if ($LASTEXITCODE -ne 0) {
        Fail "$What failed (exit $LASTEXITCODE)"
    }
}

if ($Tag -notmatch '^v\d+\.\d+\.\d+(?:-[A-Za-z0-9.]+)?$') {
    Fail "Invalid release tag '$Tag' (expected e.g. v2.7.3-alpha)"
}
if ($env:OS -ne "Windows_NT") {
    Fail "scripts/release.ps1 currently builds the Windows amd64 exe only"
}

Write-Host "== Validate version consistency for $Tag =="
$roadmap = Get-Content -LiteralPath (Join-Path $root "ROADMAP.md") -Raw
$versionMatch = [regex]::Match($roadmap, '(?m)^-\s*当前版本：\*\*(v[^*\s]+)\*\*')
if (-not $versionMatch.Success) { Fail "ROADMAP.md: missing '- 当前版本：**v...**'" }
$roadmapVersion = $versionMatch.Groups[1].Value
$metaMatch = [regex]::Match($roadmap, '"currentVersion"\s*:\s*"([^"]+)"')
if (-not $metaMatch.Success) { Fail "ROADMAP.md: missing truss-meta currentVersion" }
$metaVersion = $metaMatch.Groups[1].Value
$ledger = Get-Content -LiteralPath (Join-Path $root ".codereview\ledger.json") -Raw | ConvertFrom-Json
$ledgerVersion = [string]$ledger.project.version
$readme = Get-Content -LiteralPath (Join-Path $root "README.md") -Raw
$readmeMatch = [regex]::Match($readme, '(?m)^>\s*对应版本：([^\s（]+)')
if (-not $readmeMatch.Success) { Fail "README.md: missing '对应版本：v...'" }
$readmeVersion = $readmeMatch.Groups[1].Value

foreach ($pair in @(
    @("ROADMAP current version", $roadmapVersion),
    @("ROADMAP truss-meta currentVersion", $metaVersion),
    @(".codereview/ledger.json project.version", $ledgerVersion),
    @("README current version", $readmeVersion)
)) {
    if ($pair[1] -ne $Tag) {
        Fail "$($pair[0]) is $($pair[1]), expected tag $Tag"
    }
}

if (-not $AllowDirty) {
    # 只门禁已跟踪改动；本地常驻的未跟踪草稿（如 .issues 候选清单）不参与发布产物。
    $dirty = @(& git status --porcelain --untracked-files=no)
    if ($LASTEXITCODE -ne 0) { Fail "git status failed" }
    if ($dirty.Count -gt 0) {
        Fail "Working tree is dirty; commit the version bump first (or pass -AllowDirty for a local dry build)"
    }
}

if (-not $Python) {
    if ($env:TRUSS_PYTHON -and (Test-Path -LiteralPath $env:TRUSS_PYTHON)) {
        $Python = $env:TRUSS_PYTHON
    } else {
        $py = Get-Command python -ErrorAction SilentlyContinue
        if ($py) { $Python = $py.Source }
    }
}
if (-not $Python) { Fail "Python not found (install python or pass -Python <path> / set TRUSS_PYTHON)" }
$go = Get-Command go -ErrorAction SilentlyContinue
if (-not $go) { Fail "go not found in PATH" }

# 严格复现 exe 哈希：release workflow 固定 Go 补丁版本，本地也必须用同一工具链。
$releaseWorkflow = Get-Content -LiteralPath (Join-Path $root ".github\workflows\release.yml") -Raw
$goPin = [regex]::Match($releaseWorkflow, '(?m)^\s*go-version:\s*"([^"]+)"').Groups[1].Value
if (-not $goPin) { Fail ".github/workflows/release.yml: missing pinned go-version" }
$actualGo = (& go env GOVERSION).Trim()
if ($actualGo -ne ("go" + $goPin)) {
    Fail "go version is $actualGo, expected go$goPin (pinned in .github/workflows/release.yml); use the same Go toolchain to reproduce release exe hashes"
}
Write-Host "== Go toolchain: $actualGo (matches release.yml) =="

$tagExists = $false
if (-not $NoTag) {
    & git rev-parse -q --verify "refs/tags/$Tag" *> $null
    $tagExists = ($LASTEXITCODE -eq 0)
    if ($tagExists) {
        $tagCommit = (& git rev-list -n 1 $Tag).Trim()
        $head = (& git rev-parse HEAD).Trim()
        if ($tagCommit -ne $head) {
            Fail "Tag $Tag points at $tagCommit, not HEAD $head"
        }
    } elseif ($AllowDirty) {
        Fail "Refusing to create tag $Tag while -AllowDirty is set"
    }
}

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"

if (-not $SkipChecks) {
    if (-not (Get-Command node -ErrorAction SilentlyContinue)) {
        Fail "node not found in PATH; workbench JS tests would be skipped. Install Node or pass -SkipChecks."
    }
    Write-Host "== go vet ./... =="
    Invoke-Native "go vet" { & go vet ./... }
    Write-Host "== go test -count=1 ./... =="
    Invoke-Native "go test" { & go test -count=1 ./... }
    Write-Host "== project/roadmap checks =="
    Invoke-Native "project check" { & go run ./cmd/truss project check . }
    Invoke-Native "roadmap check" { & go run ./cmd/truss roadmap check . }
    Write-Host "== CR ledger check =="
    Invoke-Native "cr_ledger check" { & $Python "truss-plugins/timeooout-cr-ledger/cr_ledger.py" check }
    Write-Host "== single-exe smoke =="
    # 注意：不要把 TEMP/TMP 改到仓库目录内。smoke 里的 new project 会沿祖先
    # 目录发现本仓库的 truss.workspace，把临时 demo 路径写进已跟踪的
    # truss.workspace/workspace.json。临时目录由 smoke 脚本在系统 TEMP 下创建并清理。
    Invoke-Native "single_exe_smoke" { & $Python "truss-plugins/timeooout-dev-workflow/scripts/single_exe_smoke.py" }
    Write-Host "== Linux cross-build =="
    $env:GOOS = "linux"
    Invoke-Native "linux cross-build" { & go build ./... }
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
}

Write-Host "== Build release exe =="
$dist = Join-Path $root "dist"
New-Item -ItemType Directory -Force -Path $dist | Out-Null
$exe = Join-Path $dist "Still_Here-$Tag-truss.exe"
Invoke-Native "go build release exe" {
    & go build -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$Tag" -o $exe ./cmd/truss
}
$binDir = Join-Path $root "bin"
New-Item -ItemType Directory -Force -Path $binDir | Out-Null
Copy-Item -LiteralPath $exe -Destination (Join-Path $binDir "truss.exe") -Force
$versionOut = (& (Join-Path $binDir "truss.exe") version).Trim()
if ($versionOut -ne "truss version $Tag") {
    Fail "rebuilt exe reports '$versionOut', expected 'truss version $Tag'"
}

Write-Host "== Build template distribution bundle =="
Invoke-Native "build_template_dist" {
    & $Python "truss-plugins/timeooout-dev-workflow/scripts/build_template_dist.py" $Tag
}
$zip = Join-Path $dist "$Tag.zip"
if (-not (Test-Path -LiteralPath $zip)) { Fail "bundle zip missing: $zip" }

Write-Host "== SHA256SUMS.txt =="
$sumLines = @()
foreach ($file in @($exe, $zip)) {
    $hash = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
    $sumLines += "$hash  $(Split-Path -Leaf $file)"
}
$sumFile = Join-Path $dist "SHA256SUMS.txt"
Set-Content -LiteralPath $sumFile -Value $sumLines -Encoding ascii
$sumLines | ForEach-Object { Write-Host $_ }

if (-not $NoTag) {
    if (-not $tagExists) {
        Write-Host "== Create annotated tag $Tag =="
        Invoke-Native "git tag" { & git tag -a $Tag -m "Truss $Tag — Still_Here" }
    }
    if ($Push) {
        if (-not $Remote) {
            $remotes = @(& git remote | Where-Object { $_.Trim() -ne "" })
            if ($remotes -contains "origin") { $Remote = "origin" } elseif ($remotes.Count -gt 0) { $Remote = $remotes[0] } else { Fail "No git remote configured" }
        }
        Write-Host "== Push tag $Tag to $Remote =="
        Invoke-Native "git push tag" { & git push $Remote $Tag }
    }
}

Write-Host "RELEASE_EXE=$exe"
Write-Host "RELEASE_SUMS=$sumFile"
Write-Host "RELEASE_ZIP=$zip"
Write-Host "RELEASE_TAG=$Tag"
