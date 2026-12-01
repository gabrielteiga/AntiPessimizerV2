$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
. "$PSScriptRoot/receive-reference-archive.ps1"
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $root
try {
    $source = Join-Path $root 'expected'
    [IO.File]::WriteAllBytes($source, [byte[]]@(0, 1, 255, 42))
    $hash = (Get-FileHash $source -Algorithm SHA256).Hash.ToLowerInvariant()
    $destination = Join-Path $root 'archive'
    $state = @{ calls = 0 }
    $fetch = {
        param($Uri, $Target)
        if (Test-Path $Target) { throw 'Partial response was retained before retry.' }
        $state.calls++
        if ($state.calls -lt 3) {
            Set-Content $Target 'partial response'
            throw 'Transient transport failure'
        }
        Copy-Item $source $Target
    }
    Receive-ReferenceArchive -Uri 'https://example.invalid/pinned' -Destination $destination -ExpectedBytes 4 -SHA256 $hash -Fetch $fetch -RetryDelaySeconds 0
    if ($state.calls -ne 3 -or (Get-FileHash $destination).Hash.ToLowerInvariant() -ne $hash) {
        throw 'A transport failure did not recover with a verified fresh response.'
    }
    $state.calls = 0
    $failed = $false
    try {
        Receive-ReferenceArchive -Uri 'https://example.invalid/pinned' -Destination $destination -ExpectedBytes 4 -SHA256 $hash -RetryDelaySeconds 0 -Fetch {
            param($Uri, $Target)
            $state.calls++
            Set-Content $Target 'partial'
            throw 'Persistent transport failure'
        }
    } catch { $failed = $true }
    if (!$failed -or $state.calls -ne 3 -or (Test-Path $destination)) {
        throw 'Persistent transport failure was hidden or retained a partial archive.'
    }
    foreach ($bad in @([byte[]]@(0, 1, 255), [byte[]]@(0, 1, 255, 43))) {
        $failed = $false
        $state.calls = 0
        try {
            Receive-ReferenceArchive -Uri 'https://example.invalid/pinned' -Destination $destination -ExpectedBytes 4 -SHA256 $hash -RetryDelaySeconds 0 -Fetch {
                param($Uri, $Target)
                $state.calls++
                [IO.File]::WriteAllBytes($Target, $bad)
            }
        } catch { $failed = $true }
        if (!$failed -or $state.calls -ne 1 -or (Test-Path $destination)) {
            throw 'Changed content must fail immediately and never leave an executable archive.'
        }
    }
    Write-Host 'Reference download retries, cleanup and pinned-content checks passed.'
} finally { Remove-Item -Recurse -Force $root }
