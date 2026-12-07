# 本文件必须保存为 UTF-8 with BOM + CRLF；Windows PowerShell 5.1 在无 BOM 时
# 会按系统 ANSI 代码页解析中文，导致引号被吞、脚本出现 ParserError。
<#
.SYNOPSIS
  构建 Windows 版（原生 Windows / PowerShell）。

.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1
  powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -Arch arm64
  powershell -ExecutionPolicy Bypass -File scripts\build-windows.ps1 -NoInstaller
#>
param(
  [ValidateSet('amd64', 'arm64')][string]$Arch = 'amd64',
  [string]$Version = '',
  [switch]$NoInstaller,
  [switch]$NoZip
)

$ErrorActionPreference = 'Stop'
Push-Location (Split-Path -Parent $PSScriptRoot)
try {
  # 独立模块：不要让父目录的 go.work 拉进其它 api-doc-go 模块。
  $env:GOWORK = 'off'

  $buildArgs = @('-platform', "windows/$Arch")
  if ($Version) { $buildArgs += @('-version', $Version) }
  if ($NoInstaller) { $buildArgs += '-skip-installer' }

  Write-Host "==> go tool mygo build $($buildArgs -join ' ')"
  & go tool mygo build @buildArgs .
  if ($LASTEXITCODE -ne 0) { throw "mygo build 失败（退出码 $LASTEXITCODE）" }

  $out = "build/windows-$Arch"
  $exe = Join-Path $out 'api-doc-mygo.exe'
  if (-not (Test-Path $exe)) { throw "构建结束但没有找到 $exe" }

  if (-not $Version) { $Version = (Get-Content mygo.json -Raw | ConvertFrom-Json).version }
  $dist = 'build/dist'
  New-Item -ItemType Directory -Force -Path $dist | Out-Null

  # mygo 在装了 NSIS 时会生成 *setup*.exe 与 install.ps1，一并放进 dist。
  Get-ChildItem $out -Filter '*setup*.exe' -ErrorAction SilentlyContinue |
    Copy-Item -Destination $dist -Force
  if (Test-Path (Join-Path $out 'install.ps1')) {
    Copy-Item (Join-Path $out 'install.ps1') $dist -Force
  }

  if (-not $NoZip) {
    $zip = Join-Path $dist "api-doc-mygo-$Version-windows-$Arch.zip"
    if (Test-Path $zip) { Remove-Item $zip -Force }
    Compress-Archive -Path (Join-Path $out '*') -DestinationPath $zip -Force
    Write-Host "==> $zip"
  }

  Get-FileHash $exe -Algorithm SHA256 | Format-List
  Write-Host "完成：$exe"
}
finally {
  Pop-Location
}
