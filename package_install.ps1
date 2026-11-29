# Install script of the googet package (see googet.goospec). Runs install.ps1,
# which secures the GooGet root and sets the machine GooGetRoot and Path
# variables, then creates the root's repos folder and a commented googet.conf
# if they don't exist. An existing googet.conf is never changed, and no repo is
# added.
#
# Like install.ps1, the script must run under PowerShell Constrained Language
# Mode, so it uses only cmdlets, operators and core types.
# package_install_script_test.go checks this statically, and the Windows tests
# run the script in that mode.
param(
  [string]$GooGetRoot = "${env:ProgramData}\GooGet",
  # Leaves the machine GooGetRoot and Path variables unchanged.
  [switch]$SkipEnvironment
)

$ErrorActionPreference = 'Stop'

# Written to googet.conf on a new install. Every setting is commented out, so
# googet uses its defaults until someone edits the file. Keep the values shown
# in sync with the defaults in settings/settings.go, client/stall.go and
# goolib/goolib.go.
$defaultConf = @'
# GooGet configuration. Uncomment a setting to change its default.
# See https://github.com/google/googet#conf-file for details.

# Architectures whose packages may be installed (default: derived from the
# system).
#archs: [noarch, x86_64]

# How long a downloaded repo index is used before it's fetched again.
#cachelife: 3m

# How old the googet lock file must be before it's treated as stale.
#lockfilemaxage: 24h

# How long to wait for a server, or for more data during a download, before
# treating the transfer as stalled.
#stalltimeout: 2m

# Proxy server for repo and package downloads.
#proxyserver: http://proxy.example.com:3128

# Allow plain HTTP repos.
#allowunsafeurl: false

# Fail an install that would overwrite files owned by another package.
#strictconflicts: false

# Show a download progress bar and install spinner on interactive terminals.
#progress: true

# How long an installer, uninstaller or verify command may run before it's
# killed; 0 disables the limit.
#installtimeout: 4h

# How long such a command may go without activity (minimum 1m, 0 disables),
# and what to do then: monitor (log a warning), enforce (kill it) or off.
#inactivitytimeout: 5m
#inactivitymode: monitor
'@

# Reports whether the directory $dir has an entry named $name. It lists $dir
# rather than testing the path, so a dangling link counts as present and an
# access error fails the script.
function Test-DirectoryEntry([string]$dir, [string]$name) {
  foreach ($child in @(Get-ChildItem -LiteralPath $dir -Force)) {
    if ($child.Name -eq $name) {
      return $true
    }
  }
  return $false
}

# Creates the repos folder and googet.conf in $root unless an entry of that
# name already exists. They inherit the root's permissions. $root is the
# -GooGetRoot value install.ps1 accepted, which it requires to be canonical.
function Initialize-GooGetRootContents([string]$root) {
  if (-not (Test-DirectoryEntry $root 'repos')) {
    $repos = Join-Path $root 'repos'
    $null = New-Item -ItemType Directory -Path $repos
    Write-Host "Created $repos."
  }
  if (Test-DirectoryEntry $root 'googet.conf') {
    return
  }
  $conf = Join-Path $root 'googet.conf'
  # Without -Force, New-Item fails rather than replace a googet.conf created
  # since the check.
  $null = New-Item -ItemType File -Path $conf -Value (($defaultConf -replace "`r?`n", "`r`n") + "`r`n")
  Write-Host "Created $conf."
}

if ($MyInvocation.InvocationName -ne '.') {
  # install.ps1 exits with a non-zero code if it fails.
  $global:LASTEXITCODE = 0
  & (Join-Path $PSScriptRoot 'install.ps1') -GooGetRoot $GooGetRoot -SkipEnvironment:$SkipEnvironment
  if ($LASTEXITCODE -ne 0) {
    exit $LASTEXITCODE
  }
  try {
    Initialize-GooGetRootContents $GooGetRoot
    # The release workflow's smoke test looks for this line to check that
    # reinstalling the googet package ran this script.
    Write-Host "GooGet root $GooGetRoot is ready."
  } catch {
    # Written line by line, as install.ps1 does, because Windows PowerShell
    # wraps formatted errors, which splits long words.
    Write-Host $_.Exception.Message
    Write-Host $_.InvocationInfo.PositionMessage
    Write-Host "$($_.CategoryInfo)"
    exit 1
  }
}
