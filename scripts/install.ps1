#Requires -Version 5.1
param(
    [string]$Version = $env:VERSION,
    [string]$InstallDir = "$env:LOCALAPPDATA\Programs\scrobbles"
)

$ErrorActionPreference = "Stop"

$Repo = "mbagusaditya/scrobbles-cli"
$Binary = "scrobbles.exe"

# Ensure TLS 1.2 for GitHub downloads
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

$arch = if ($env:PROCESSOR_ARCHITECTURE -eq "AMD64" -or $env:PROCESSOR_ARCHITEW6432 -eq "AMD64") {
    "amd64"
} else {
    throw "Unsupported Windows architecture: $env:PROCESSOR_ARCHITECTURE (only amd64 releases are currently published)."
}

if ([string]::IsNullOrWhiteSpace($Version)) {
    Write-Host "==> Fetching latest release metadata from GitHub..."
    $release = Invoke-RestMethod -Uri "https://api.github.com/repos/$Repo/releases/latest" -UseBasicParsing
    $tag = $release.tag_name
} else {
    $tag = $Version
}

if ([string]::IsNullOrWhiteSpace($tag)) {
    throw "Failed to determine latest release tag for $Repo."
}

# GoReleaser strips leading 'v' for {{ .Version }}
$ver = $tag.TrimStart('v')
$archive = "scrobbles-cli_${ver}_windows_${arch}.zip"
$baseUrl = "https://github.com/$Repo/releases/download/$tag"
$archiveUrl = "$baseUrl/$archive"
$checksumUrl = "$baseUrl/checksums.txt"

$tmpDir = Join-Path ([System.IO.Path]::GetTempPath()) ("scrobbles-install-" + [Guid]::NewGuid().ToString("N"))
New-Item -ItemType Directory -Path $tmpDir | Out-Null

try {
    $archivePath = Join-Path $tmpDir $archive
    Write-Host "==> Downloading $archive ($tag)..."
    Invoke-WebRequest -Uri $archiveUrl -OutFile $archivePath -UseBasicParsing

    $checksumPath = Join-Path $tmpDir "checksums.txt"
    try {
        Invoke-WebRequest -Uri $checksumUrl -OutFile $checksumPath -UseBasicParsing
        $line = Get-Content $checksumPath | Where-Object { $_ -match "\s+$([regex]::Escape($archive))$" } | Select-Object -First 1
        if ($line) {
            $expected = ($line -split '\s+')[0].ToLower()
            $actual = (Get-FileHash -Path $archivePath -Algorithm SHA256).Hash.ToLower()
            if ($expected -ne $actual) {
                throw "SHA-256 checksum mismatch for $archive! Expected $expected, got $actual."
            }
            Write-Host "==> SHA-256 checksum verified."
        } else {
            Write-Warning "Entry for $archive not found in checksums.txt, skipping verification."
        }
    } catch {
        if ($_.Exception.Message -like "SHA-256 checksum mismatch*") { throw }
        Write-Warning "Could not verify checksums.txt, skipping verification."
    }

    Write-Host "==> Extracting archive..."
    $extractDir = Join-Path $tmpDir "extracted"
    Expand-Archive -Path $archivePath -DestinationPath $extractDir -Force

    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
    Copy-Item -Path (Join-Path $extractDir $Binary) -Destination (Join-Path $InstallDir $Binary) -Force

    Write-Host "==> Installed $Binary ($tag) to $(Join-Path $InstallDir $Binary)"

    # Add InstallDir to User PATH if missing
    $userPath = [Environment]::GetEnvironmentVariable("Path", "User")
    $entries = if ($userPath) { $userPath.Split(';') | Where-Object { $_ -ne "" } } else { @() }
    if ($entries -notcontains $InstallDir) {
        $newPath = ($entries + $InstallDir) -join ';'
        [Environment]::SetEnvironmentVariable("Path", $newPath, "User")
        $env:Path = "$env:Path;$InstallDir"
        Write-Host "==> Added $InstallDir to your User PATH (restart terminal if needed)."
    }

    Write-Host "==> Done! Run: scrobbles version"
}
finally {
    Remove-Item -Path $tmpDir -Recurse -Force -ErrorAction SilentlyContinue
}
