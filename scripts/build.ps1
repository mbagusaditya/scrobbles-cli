#Requires -Version 5.1
Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$AppName = "scrobbles"
$Pkg = "github.com/mbagusaditya/scrobbles-cli/cmd"
$ConfigPkg = "github.com/mbagusaditya/scrobbles-cli/internal/config"
$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\$AppName"
$ConfigDir = Join-Path $env:APPDATA $AppName
$ConfigJson = Join-Path $ConfigDir "config.json"

Write-Host "==> 1. Syncing configuration (.env -> config.json)..."
if (-not (Test-Path $ConfigDir)) {
    New-Item -ItemType Directory -Path $ConfigDir -Force | Out-Null
}

if (Test-Path ".env") {
    $EnvMap = @{}
    foreach ($line in Get-Content ".env" -Encoding UTF8) {
        $trimmed = $line.Trim()
        if (-not $trimmed -or $trimmed.StartsWith("#") -or -not $trimmed.Contains("=")) { continue }
        $parts = $trimmed -split "=", 2
        $k = $parts[0].Trim()
        $v = $parts[1].Trim().Trim('"').Trim("'")
        $EnvMap[$k] = $v
    }

    $ConfigExisted = Test-Path $ConfigJson
    if ($ConfigExisted) {
        try {
            $Data = Get-Content $ConfigJson -Raw -Encoding UTF8 | ConvertFrom-Json -AsHashtable
        } catch {
            $Data = @{}
        }
    } else {
        $Data = @{}
    }

    if (-not $Data.ContainsKey("source") -or -not $Data["source"]) {
        $Data["source"] = "LISTENBRAINZ"
    }
    foreach ($sec in @("listenbrainz", "tealfm", "rocksky", "lastfm")) {
        if (-not $Data.ContainsKey($sec) -or $null -eq $Data[$sec]) {
            $Data[$sec] = @{}
        }
    }

    $Src = if ($EnvMap["SOURCE"]) { $EnvMap["SOURCE"] } else { $EnvMap["SCROBBLE_SOURCE"] }
    if ($Src -and -not $ConfigExisted) {
        $Data["source"] = $Src.ToUpper()
    }

    $Mappings = @(
        @{ Section = "listenbrainz"; Field = "username"; Keys = @("LISTENBRAINZ_USERNAME") },
        @{ Section = "listenbrainz"; Field = "token"; Keys = @("LISTENBRAINZ_TOKEN") },
        @{ Section = "tealfm"; Field = "identifier"; Keys = @("TEALFM_IDENTIFIER") },
        @{ Section = "tealfm"; Field = "pds_url"; Keys = @("TEALFM_PDS_URL") },
        @{ Section = "rocksky"; Field = "identifier"; Keys = @("ROCKSKY_IDENTIFIER") },
        @{ Section = "rocksky"; Field = "pds_url"; Keys = @("ROCKSKY_PDS_URL") },
        @{ Section = "lastfm"; Field = "username"; Keys = @("LASTFM_USERNAME") },
        @{ Section = "lastfm"; Field = "api_key"; Keys = @("LASTFM_API_KEY") },
        @{ Section = "lastfm"; Field = "shared_secret"; Keys = @("LASTFM_SHARED_SECRET") },
        @{ Section = "db"; Field = "path"; Keys = @("LOCAL_DB_PATH") },
        @{ Section = "turso"; Field = "url"; Keys = @("TURSO_DATABASE_URL", "DATABASE_URL") },
        @{ Section = "turso"; Field = "auth_token"; Keys = @("TURSO_AUTH_TOKEN", "DATABASE_AUTH_TOKEN") }
    )

    foreach ($m in $Mappings) {
        foreach ($ek in $m.Keys) {
            if ($EnvMap.ContainsKey($ek) -and $EnvMap[$ek]) {
                if (-not $Data.ContainsKey($m.Section) -or $null -eq $Data[$m.Section]) {
                    $Data[$m.Section] = @{}
                }
                $Data[$m.Section][$m.Field] = $EnvMap[$ek]
                break
            }
        }
    }

    $Data | ConvertTo-Json -Depth 5 | Set-Content -Path $ConfigJson -Encoding UTF8
    Write-Host "Synced .env values into $ConfigJson"
} elseif (-not (Test-Path $ConfigJson)) {
    @{
        source       = "LISTENBRAINZ"
        listenbrainz = @{ username = ""; token = "" }
        tealfm       = @{ identifier = ""; pds_url = "" }
        rocksky      = @{ identifier = ""; pds_url = "" }
        lastfm       = @{ username = ""; api_key = "" }
    } | ConvertTo-Json -Depth 5 | Set-Content -Path $ConfigJson -Encoding UTF8
    Write-Host "Initialized default configuration at $ConfigJson"
} else {
    Write-Host "Configuration found at $ConfigJson"
}

Write-Host "==> 2. Gathering git metadata & compiling..."
$Version = try { (git describe --tags --always 2>$null).Trim() } catch { "dev" }
if (-not $Version) { $Version = "dev" }
$Commit = try { (git rev-parse --short HEAD 2>$null).Trim() } catch { "none" }
if (-not $Commit) { $Commit = "none" }
$BuildDate = (Get-Date).ToUniversalTime().ToString("yyyy-MM-ddTHH:mm:ssZ")

if (-not (Test-Path $InstallDir)) {
    New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
}

$LdFlags = "-s -w -X '$Pkg.Version=$Version' -X '$Pkg.GitCommit=$Commit' -X '$Pkg.BuildDate=$BuildDate' -X '$ConfigPkg.AppEnvironment=production'"
$OutputPath = Join-Path $InstallDir "$AppName.exe"

go build -trimpath -ldflags "$LdFlags" -o $OutputPath main.go
Write-Host "Binary built successfully at: $OutputPath"

Write-Host "==> 3. Checking PATH environment..."
$UserPath = [Environment]::GetEnvironmentVariable("Path", "User")
if ($UserPath -notlike "*$InstallDir*") {
    Write-Host "Note: $InstallDir is not in your user PATH."
    Write-Host "Add it in PowerShell with:"
    Write-Host "  [Environment]::SetEnvironmentVariable('Path', `"$UserPath;$InstallDir`", 'User')"
}

Write-Host "==> Done! Run: $AppName version"
