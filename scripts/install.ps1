#Requires -Version 5.1
[CmdletBinding()]
param(
    [string] $Version = $env:LEARNINGWIKI_VERSION,
    [string] $InstallDir = $env:LEARNINGWIKI_INSTALL_DIR
)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'
if (!$InstallDir) { $InstallDir = Join-Path $env:LOCALAPPDATA 'LearningWiki\bin' }
if ($InstallDir -notmatch '^(?:[A-Za-z]:[\\/]|\\\\|/)') { throw 'Use an absolute installation path.' }
$dir = [IO.Directory]::CreateDirectory($InstallDir).FullName
$dest = Join-Path $dir 'learningwiki.exe'
$marker = Join-Path $dir '.learningwiki-install'
if (Test-Path -LiteralPath $dest) { throw "$dest already exists. Use learningwiki update or choose another directory." }

$cpu = $env:PROCESSOR_ARCHITEW6432
if (!$cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
switch ($cpu) {
    'AMD64' { $arch = 'amd64' }
    'ARM64' { $arch = 'arm64' }
    default { throw "Unsupported Windows architecture: $cpu" }
}

$base = 'https://github.com/mochenya/learning_wiki/releases'
$number = '(?:0|[1-9][0-9]*)'
$pattern = "$number\.$number\.$number(?:-rc\.$number)?"
$manifest = "$base/latest/download/checksums.txt"
if ($Version) {
    $Version = $Version -creplace '^v', ''
    if ($Version -cnotmatch "^$pattern\z") { throw 'Expected X.Y.Z or X.Y.Z-rc.N.' }
    $manifest = "$base/download/v$Version/checksums.txt"
}

$tmp = Join-Path $dir ('.learningwiki-install.' + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $tmp
try {
    $sums = Join-Path $tmp 'checksums.txt'
    Invoke-WebRequest -UseBasicParsing -Uri $manifest -OutFile $sums -TimeoutSec 120
    $lines = @(Get-Content -LiteralPath $sums | Where-Object { $_ -cmatch "_windows_$arch\.zip$" })
    if ($lines.Count -ne 1 -or $lines[0] -cnotmatch "^([a-f0-9]{64})\s+(learningwiki_($pattern)_windows_$arch\.zip)$") {
        throw 'Missing or invalid Windows release checksum.'
    }
    $expected, $name, $target = $Matches[1], $Matches[2], $Matches[3]
    if (($Version -and $target -cne $Version) -or (!$Version -and $target.Contains('-'))) {
        throw 'Unexpected release version.'
    }

    $archive = Join-Path $tmp 'release.zip'
    Write-Host "Downloading Learning Wiki $target (windows/$arch)"
    Invoke-WebRequest -UseBasicParsing -Uri "$base/download/v$target/$name" -OutFile $archive -TimeoutSec 120
    if ((Get-FileHash -Algorithm SHA256 -LiteralPath $archive).Hash -ne $expected) { throw 'SHA256 mismatch.' }

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $next = Join-Path $tmp 'learningwiki.exe'
    $zip = [IO.Compression.ZipFile]::OpenRead($archive)
    try {
        if ($zip.Entries.Count -ne 1 -or $zip.Entries[0].FullName -cne 'learningwiki.exe' -or $zip.Entries[0].Length -gt 128MB) {
            throw 'Unexpected ZIP contents.'
        }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($zip.Entries[0], $next)
    } finally { $zip.Dispose() }

    $actual = & $next version --json
    if ($LASTEXITCODE -ne 0 -or $actual -cne ('"' + $target + '"')) { throw 'Executable version mismatch.' }

    $record = "$dest`n"
    if (Test-Path -LiteralPath $marker) {
        if ([IO.File]::ReadAllText($marker) -cne $record) { throw 'Conflicting installation record.' }
    } else {
        $newMarker = Join-Path $tmp 'marker'
        [IO.File]::WriteAllText($newMarker, $record, [Text.UTF8Encoding]::new($false))
        [IO.File]::Move($newMarker, $marker)
    }
    [IO.File]::Move($next, $dest)
    Write-Host "Installed $dest"
    if (($env:Path -split ';') -notcontains $dir) { Write-Host "Add $dir to your user PATH." }
} finally {
    Remove-Item -LiteralPath $tmp -Recurse -Force
}
