# Exercise the production installer with an offline release in a temporary directory.
param([Parameter(Mandatory)][string] $Binary)
$ErrorActionPreference = 'Stop'
$fixture = Join-Path ([IO.Path]::GetTempPath()) ("learningwiki test " + [guid]::NewGuid())
$null = New-Item -ItemType Directory -Path $fixture

function Invoke-WebRequest {
    param([switch] $UseBasicParsing, $Uri, $OutFile, $TimeoutSec)
    Copy-Item -LiteralPath (Join-Path $fixture ($Uri.Split('/')[-1])) -Destination $OutFile
}

function Assert-Rejected {
    try { & "$PSScriptRoot/install.ps1" -InstallDir $bin -Version 'v1.2.3' }
    catch { return }
    throw 'Expected installation to fail.'
}

try {
    $bin = Join-Path $fixture 'bin'
    $name = 'learningwiki_1.2.3_windows_amd64.zip'
    $archive = Join-Path $fixture $name
    $sums = Join-Path $fixture 'checksums.txt'
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::Open($archive, 'Create')
    try {
        $null = [IO.Compression.ZipFileExtensions]::CreateEntryFromFile($zip, $Binary, 'learningwiki.exe')
    } finally { $zip.Dispose() }

    Set-Content -LiteralPath $sums -Value (('0' * 64) + "  $name") -Encoding Ascii
    Assert-Rejected
    $sum = (Get-FileHash -LiteralPath $archive).Hash.ToLowerInvariant()
    Set-Content -LiteralPath $sums -Value "$sum  $name" -Encoding Ascii
    & "$PSScriptRoot/install.ps1" -InstallDir $bin -Version 'v1.2.3'
    Assert-Rejected
    $exe = Join-Path $bin 'learningwiki.exe'
    if ((Get-FileHash -LiteralPath $exe).Hash -ne (Get-FileHash -LiteralPath $Binary).Hash) { throw 'Binary mismatch.' }
    if ([IO.File]::ReadAllText((Join-Path $bin '.learningwiki-install')) -cne "$exe`n") { throw 'Invalid marker.' }
} finally {
    Remove-Item -LiteralPath $fixture -Recurse -Force
}
