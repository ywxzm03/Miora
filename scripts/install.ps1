# Miora installer for Windows (PowerShell 5.1+ / PowerShell 7+).
#
# Usage:
#   irm https://raw.githubusercontent.com/ywxzm03/Miora/main/scripts/install.ps1 | iex
#
# Environment variables:
#   MIORA_VERSION      Release tag to install (e.g. v0.1.0); defaults to latest GitHub release
#   MIORA_INSTALL_DIR  Override install directory (default: existing install dir or %LOCALAPPDATA%\Miora)
#   MIORA_NO_OPEN      Set to 1 to skip launching Miora after install
#   MIORA_REPO         Override GitHub repository (default: ywxzm03/Miora)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$AppName = 'Miora'
$Slug = 'miora'
$ExeName = 'Miora.exe'
$Identifier = 'io.github.ywxzm03.miora'
$Repo = if ($env:MIORA_REPO) { $env:MIORA_REPO } else { 'ywxzm03/Miora' }
$Headers = @{ 'User-Agent' = 'Miora-Installer' }

function Get-NativeArch {
    $arch = $env:PROCESSOR_ARCHITEW6432
    if (-not $arch) { $arch = $env:PROCESSOR_ARCHITECTURE }
    if ($arch -eq 'AMD64') {
        # ARM64 Windows 上通过 x64 PowerShell 运行时仍选择原生 arm64 安装包
        try {
            if ((Get-CimInstance Win32_Processor -ErrorAction Stop | Select-Object -First 1).Architecture -eq 12) {
                $arch = 'ARM64'
            }
        } catch {}
    }
    switch ($arch) {
        'ARM64' { return 'arm64' }
        'AMD64' { return 'amd64' }
        default { throw "$AppName is not supported on architecture: $arch" }
    }
}

function Resolve-ReleaseTag {
    if ($env:MIORA_VERSION) {
        if ($env:MIORA_VERSION.StartsWith('v')) {
            return $env:MIORA_VERSION
        }
        return 'v' + $env:MIORA_VERSION
    }
    $apiUrl = "https://api.github.com/repos/$Repo/releases/latest"
    try {
        $release = Invoke-RestMethod -UseBasicParsing -Headers $Headers -Uri $apiUrl
    } catch {
        throw "Failed to fetch latest release from https://github.com/$Repo/releases (is a release published yet?): $_"
    }
    if (-not $release.tag_name) {
        throw "No published release found in $Repo"
    }
    return [string]$release.tag_name
}

function Get-AppProcesses([string]$Folder) {
    $prefix = $Folder.TrimEnd('\') + '\'
    Get-CimInstance Win32_Process -Property ProcessId, ExecutablePath -ErrorAction SilentlyContinue |
        Where-Object {
            $_.ExecutablePath -and $_.ProcessId -ne $PID -and
            $_.ExecutablePath.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)
        } |
        ForEach-Object { Get-Process -Id $_.ProcessId -ErrorAction SilentlyContinue }
}

function Stop-RunningApp([string]$Folder) {
    $running = @(Get-AppProcesses $Folder)
    if ($running.Count -eq 0) { return }

    Write-Host "Closing running $AppName..."
    foreach ($p in $running) { try { [void]$p.CloseMainWindow() } catch {} }
    $deadline = (Get-Date).AddSeconds(10)
    foreach ($p in $running) {
        $left = [int]($deadline - (Get-Date)).TotalMilliseconds
        if ($left -gt 0) { try { [void]$p.WaitForExit($left) } catch {} }
    }

    $running = @(Get-AppProcesses $Folder)
    if ($running.Count -gt 0) {
        $running | Stop-Process -Force -ErrorAction SilentlyContinue
        Start-Sleep -Seconds 1
    }
    if (@(Get-AppProcesses $Folder).Count -gt 0) {
        throw "$AppName is still running in $Folder. Please close it and run this script again."
    }
}

function Install-Miora {
    try {
        [Net.ServicePointManager]::SecurityProtocol =
            [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
    } catch {}

    $arch = Get-NativeArch
    $tag = Resolve-ReleaseTag
    $ver = $tag.TrimStart('v')
    $asset = "$Slug-setup-$ver-$arch.exe"
    $baseUrl = "https://github.com/$Repo/releases/download/$tag"

    $workDir = Join-Path ([IO.Path]::GetTempPath()) ("miora-install-" + [IO.Path]::GetRandomFileName())
    New-Item -ItemType Directory -Path $workDir | Out-Null

    try {
        $setupPath = Join-Path $workDir $asset
        $sumsPath = Join-Path $workDir 'SHA256SUMS.txt'

        Write-Host "Downloading $AppName $tag (windows/$arch)..."
        Invoke-WebRequest -UseBasicParsing -Headers $Headers -Uri "$baseUrl/$asset" -OutFile $setupPath
        Invoke-WebRequest -UseBasicParsing -Headers $Headers -Uri "$baseUrl/SHA256SUMS.txt" -OutFile $sumsPath

        $expected = $null
        $pattern = '^([0-9a-fA-F]{64})\s+\*?' + [regex]::Escape($asset) + '$'
        foreach ($line in [IO.File]::ReadAllLines($sumsPath)) {
            if ($line.Trim() -match $pattern) {
                $expected = $Matches[1].ToUpperInvariant()
                break
            }
        }
        if (-not $expected) {
            throw "Checksum entry for $asset not found in SHA256SUMS.txt"
        }
        $actual = (Get-FileHash -Algorithm SHA256 -Path $setupPath).Hash.ToUpperInvariant()
        if ($actual -ne $expected) {
            throw "SHA-256 mismatch for $asset (expected $expected, got $actual)"
        }

        # 优先沿用已有安装目录，避免静默升级时重复装到默认目录
        $installDir = $env:MIORA_INSTALL_DIR
        if (-not $installDir) {
            $uninstallKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\$Identifier"
            $existing = (Get-ItemProperty -Path $uninstallKey -ErrorAction SilentlyContinue).InstallLocation
            if ($existing) {
                $installDir = $existing.TrimEnd('\')
            } else {
                $installDir = Join-Path $env:LOCALAPPDATA $AppName
            }
        }

        Stop-RunningApp $installDir

        Write-Host "Installing $AppName $tag to $installDir..."
        # NSIS 规范要求 /D 放在参数末尾且不加引号
        $proc = Start-Process -FilePath $setupPath -ArgumentList "/S /D=$installDir" -Wait -PassThru
        if ($proc.ExitCode -ne 0) {
            throw "Installer exited with code $($proc.ExitCode)"
        }

        $exePath = Join-Path $installDir $ExeName
        if (-not (Test-Path -LiteralPath $exePath)) {
            throw "Installation completed but $exePath was not found"
        }

        Write-Host "Installed $AppName $tag to $installDir"
        if ($env:MIORA_NO_OPEN -ne '1') {
            Start-Process -FilePath $exePath
        }
    } finally {
        Remove-Item -LiteralPath $workDir -Recurse -Force -ErrorAction SilentlyContinue
    }
}

Install-Miora
