# Runs on public CI without Delphi; tests collection, not compiler compatibility.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('N'))
$lab = Join-Path $root 'lab'
try {
    $null = New-Item -ItemType Directory -Force -Path (Join-Path $lab 'bin/Symbols'), (Join-Path $lab 'logs')
    [IO.File]::WriteAllBytes((Join-Path $lab 'bin/Symbols/ProfilerLab.exe'), [byte[]]@(0, 255, 13, 10, 42))
    Set-Content (Join-Path $lab 'logs/build-symbols.txt') 'partial compiler diagnostic'
    Set-Content (Join-Path $lab 'logs/license-secret.txt') 'must not be copied'
    $output = Join-Path $root 'evidence'
    & "$PSScriptRoot/collect-delphi104-evidence.ps1" -Lab $lab -Output $output
    $manifest = Get-Content (Join-Path $output 'build-evidence.json') -Raw | ConvertFrom-Json
    $copied = @($manifest.files | Where-Object status -eq 'copied')
    $missing = @($manifest.files | Where-Object status -eq 'missing')
    if ($manifest.candidate_sha -notmatch '^[0-9a-f]{40}$' -or $copied.Count -ne 2 -or $missing.Count -ne 16) {
        throw 'Partial build evidence must identify the candidate and every missing output.'
    }
    foreach ($entry in $copied) {
        $copy = Join-Path $output "owned-build/$($entry.path)"
        $source = Join-Path $lab $entry.path
        if ($entry.sha256 -ne (Get-FileHash $source).Hash.ToLowerInvariant() -or
            $entry.sha256 -ne (Get-FileHash $copy).Hash.ToLowerInvariant() -or
            $entry.bytes -ne (Get-Item $copy).Length) { throw 'Evidence hash or byte count changed.' }
    }
    if (@(Get-ChildItem (Join-Path $output 'owned-build') -Recurse -File).Count -ne 2) {
        throw 'Collector copied files outside the explicit owned-output allowlist.'
    }
    $limited = Join-Path $root 'limited'
    $rejected = $false
    try { & "$PSScriptRoot/collect-delphi104-evidence.ps1" -Lab $lab -Output $limited -MaxFileBytes 4 }
    catch { $rejected = $true }
    $failure = Get-Content (Join-Path $limited 'build-evidence.json') -Raw | ConvertFrom-Json
    if (!$rejected -or @($failure.files | Where-Object status -eq 'error').Count -ne 2 -or
        (Test-Path (Join-Path $limited 'owned-build/bin/Symbols/ProfilerLab.exe'))) {
        throw 'Oversized evidence must fail explicitly and preserve its diagnostic manifest.'
    }
    $empty = Join-Path $root 'empty'
    & "$PSScriptRoot/collect-delphi104-evidence.ps1" -Lab (Join-Path $root 'missing-lab') -Output $empty
    $missingBuild = Get-Content (Join-Path $empty 'build-evidence.json') -Raw | ConvertFrom-Json
    if (@($missingBuild.files | Where-Object status -eq 'missing').Count -ne 18) {
        throw 'A failed build must still produce an explicit missing-output manifest.'
    }
    $reused = $false
    try { & "$PSScriptRoot/collect-delphi104-evidence.ps1" -Lab $lab -Output $output }
    catch { $reused = $true }
    if (!$reused) { throw 'Existing evidence must not silently stand in for a new collection.' }

    $redirected = Join-Path $root 'redirected'
    $secret = Join-Path $root 'outside-fixture'
    $null = New-Item -ItemType Directory -Force -Path (Join-Path $redirected 'bin'), $secret
    Set-Content (Join-Path $secret 'ProfilerLab.exe') 'outside fixture'
    $link = Join-Path $redirected 'bin/Symbols'
    $linkType = if ($IsWindows) { 'Junction' } else { 'SymbolicLink' }
    $null = New-Item -ItemType $linkType -Path $link -Target $secret
    try {
        $linkedOutput = Join-Path $root 'linked-evidence'
        $rejected = $false
        try { & "$PSScriptRoot/collect-delphi104-evidence.ps1" -Lab $redirected -Output $linkedOutput }
        catch { $rejected = $true }
        $linked = Get-Content (Join-Path $linkedOutput 'build-evidence.json') -Raw | ConvertFrom-Json
        if (!$rejected -or @($linked.files | Where-Object status -eq 'copied').Count -ne 0 -or
            @($linked.files | Where-Object status -eq 'error').Count -ne 3) {
            throw 'Linked output directories must not expose files outside the fixture.'
        }
    } finally { Remove-Item -LiteralPath $link -Force }
    Write-Host 'Owned Delphi evidence collection passed (no compiler execution or certification).'
} finally {
    if (Test-Path $root) { Remove-Item -Recurse -Force $root }
}
