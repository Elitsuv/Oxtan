param(
    [Parameter(Mandatory = $true)]
    [string]$Version,
    [ValidateSet("x64", "arm64")]
    [string]$Arch = "x64",
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"

$cleanVer = $Version.TrimStart("v")
$goArch = if ($Arch -eq "x64") { "amd64" } else { "arm64" }
$root = Resolve-Path (Join-Path $PSScriptRoot "..\..")
$outPath = Join-Path $root $OutDir
New-Item -ItemType Directory -Force -Path $outPath | Out-Null

$exePath = Join-Path $outPath "oxtan-windows-$goArch.exe"
$msiPath = Join-Path $outPath "oxtan-$cleanVer-windows-$goArch.msi"

$env:GOOS = "windows"
$env:GOARCH = $goArch
$env:CGO_ENABLED = "0"
go build -trimpath -ldflags="-s -w" -o $exePath "$root\cmd\oxtan"
if ($LASTEXITCODE -ne 0) { throw "go build failed" }

wix build "$PSScriptRoot\oxtan.wxs" `
    -arch $Arch `
    -d "Version=$cleanVer" `
    -d "BinPath=$exePath" `
    -d "IconPath=$root\assets\oxtan.ico" `
    -d "LicensePath=$root\LICENSE" `
    -d "NoticesPath=$root\THIRD_PARTY_NOTICES.md" `
    -o $msiPath
if ($LASTEXITCODE -ne 0) { throw "wix build failed" }

$hash = (Get-FileHash -Algorithm SHA256 $msiPath).Hash.ToLower()
"$hash  $(Split-Path -Leaf $msiPath)" | Set-Content -Encoding ascii "$msiPath.sha256"
Write-Host "Built $msiPath"
