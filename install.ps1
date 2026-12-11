# Installs the hugin-ci binary for Windows.
#
#   irm https://raw.githubusercontent.com/Tefouet/hugin-ci/main/install.ps1 | iex
#
# It downloads the archive of the latest release, checks it against the
# release's checksums.txt, and puts hugin-ci.exe in
# %LOCALAPPDATA%\Programs\hugin-ci. It needs no administrator rights and does
# not touch your Git configuration: run `hugin-ci install` yourself afterwards.
#
# Environment:
#   HUGIN_CI_VERSION      version to install, e.g. 0.3.0 (default: latest)
#   HUGIN_CI_INSTALL_DIR  where to put the binary
#   HUGIN_CI_BASE_URL     where releases are downloaded from
#   HUGIN_CI_LATEST_URL   the page that redirects to the latest release

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

# Throws rather than calling exit, so that `irm | iex` does not close the
# user's PowerShell window. Run with -File, the script still exits with 1.
function Stop-Install([string]$Message) {
    throw "hugin-ci: $Message"
}

function Get-Setting([string]$Name, [string]$Default) {
    $value = [Environment]::GetEnvironmentVariable($Name)
    if ([string]::IsNullOrEmpty($value)) { return $Default }
    return $value
}

$repo = 'https://github.com/Tefouet/hugin-ci/releases'
$baseUrl = Get-Setting 'HUGIN_CI_BASE_URL' "$repo/download"
$latestUrl = Get-Setting 'HUGIN_CI_LATEST_URL' "$repo/latest"
$installDir = Get-Setting 'HUGIN_CI_INSTALL_DIR' (Join-Path $env:LOCALAPPDATA 'Programs\hugin-ci')

$arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { Stop-Install "no build for the $($env:PROCESSOR_ARCHITECTURE) architecture." }
}

$version = Get-Setting 'HUGIN_CI_VERSION' ''
if ($version -eq '') {
    # The latest-release page redirects to .../tag/vX.Y.Z when a release exists.
    $final = ''
    try {
        $response = Invoke-WebRequest -Uri $latestUrl -UseBasicParsing -MaximumRedirection 5
        if ($response.BaseResponse.ResponseUri) {
            $final = $response.BaseResponse.ResponseUri.AbsoluteUri
        } elseif ($response.BaseResponse.RequestMessage) {
            $final = $response.BaseResponse.RequestMessage.RequestUri.AbsoluteUri
        }
    } catch {
        $final = ''
    }
    if ($final -notmatch '/tag/v([^/?#]+)') { Stop-Install "no release published yet. See $repo" }
    $version = $Matches[1]
}
$version = $version.TrimStart('v')

$archive = "hugin-ci_${version}_windows_${arch}.zip"
$url = "$baseUrl/v$version"
$tmp = Join-Path ([IO.Path]::GetTempPath()) ("hugin-ci." + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $tmp | Out-Null

try {
    Write-Output "Downloading hugin-ci $version for windows/$arch"
    try {
        Invoke-WebRequest -Uri "$url/$archive" -OutFile (Join-Path $tmp $archive) -UseBasicParsing
        Invoke-WebRequest -Uri "$url/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt') -UseBasicParsing
    } catch {
        Stop-Install "could not download $url/$archive"
    }

    $want = ''
    foreach ($line in Get-Content (Join-Path $tmp 'checksums.txt')) {
        $fields = $line -split '\s+'
        if ($fields.Count -ge 2 -and $fields[1] -eq $archive) { $want = $fields[0].ToLower() }
    }
    if ($want -eq '') { Stop-Install "checksums.txt has no entry for $archive" }
    $got = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $archive)).Hash.ToLower()
    if ($want -ne $got) { Stop-Install "checksum mismatch for ${archive}: nothing was installed." }

    Expand-Archive -Path (Join-Path $tmp $archive) -DestinationPath (Join-Path $tmp 'x') -Force
    New-Item -ItemType Directory -Path $installDir -Force | Out-Null
    Move-Item -Path (Join-Path $tmp 'x\hugin-ci.exe') -Destination (Join-Path $installDir 'hugin-ci.exe') -Force
} finally {
    Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
}

Write-Output "Installed $(Join-Path $installDir 'hugin-ci.exe')"
$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
$onPath = ($env:Path -split ';') + ($userPath -split ';') | Where-Object { $_.TrimEnd('\') -eq $installDir.TrimEnd('\') }
if (-not $onPath) {
    Write-Output "Note: $installDir is not on your PATH. Add it in Settings > System > About > Advanced system settings > Environment Variables."
}
Write-Output ''
Write-Output 'Next, turn on the hooks and check the setup:'
Write-Output '  hugin-ci install'
Write-Output '  hugin-ci doctor'
