# Collect only outputs of the owned fixture; never collect the compiler installation.
param(
    [Parameter(Mandatory)][string]$Output,
    [string]$Lab = (Join-Path (Split-Path $PSScriptRoot) 'testdata/delphi/ProfilerLab'),
    [ValidateRange(1, 268435456)][long]$MaxFileBytes = 67108864
)
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$null = New-Item -ItemType Directory -Force -Path $Output
$Output = (Resolve-Path $Output).Path
$Lab = [IO.Path]::GetFullPath($Lab)
$repository = Split-Path $PSScriptRoot
$candidate = & git -C $repository rev-parse HEAD
if ($LASTEXITCODE -ne 0 -or $candidate -notmatch '^[0-9a-f]{40}$') {
    throw 'Cannot identify the checked-out candidate.'
}
$paths = @()
foreach ($config in @('Symbols', 'NoSymbols')) {
    foreach ($extension in @('exe', 'tds', 'map')) {
        $paths += "bin/$config/ProfilerLab.$extension"
    }
    foreach ($kind in @('selftest', 'smoke')) { $paths += "logs/$kind-$config.tsv" }
    foreach ($extension in @('stdout', 'stderr')) { $paths += "logs/invalid-$config.$extension" }
    $paths += "logs/sha256-$config.txt"
}
$paths += @('logs/build-symbols.txt', 'logs/build-nosymbols.txt')
$entries = @()
$failed = $false
foreach ($relative in $paths) {
    $source = Join-Path $Lab $relative
    $entry = [ordered]@{ path = $relative; status = 'missing'; bytes = $null; sha256 = $null }
    try {
        # Refuse links in every component, including a redirected fixture root.
        $component = $source
        while ($component) {
            if (Test-Path -LiteralPath $component) {
                $item = Get-Item -LiteralPath $component -Force
                if ($item.Attributes -band [IO.FileAttributes]::ReparsePoint) {
                    throw 'Linked fixture paths cannot be collected.'
                }
            }
            $component = Split-Path $component -Parent
        }
        if (Test-Path -LiteralPath $source) {
            $item = Get-Item -LiteralPath $source -Force
            if ($item.PSIsContainer -or $item.Length -gt $MaxFileBytes) {
                throw 'Fixture output is a directory or exceeds the evidence size limit.'
            }
            $destination = Join-Path $Output "owned-build/$relative"
            $null = New-Item -ItemType Directory -Force -Path (Split-Path $destination)
            # No stale artifact can be substituted for the source selected by this run.
            if (Test-Path -LiteralPath $destination) { throw 'Evidence destination already exists.' }
            $hash = (Get-FileHash -LiteralPath $source -Algorithm SHA256).Hash.ToLowerInvariant()
            Copy-Item -LiteralPath $source -Destination $destination
            if ((Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant() -ne $hash) {
                Remove-Item -LiteralPath $destination
                throw 'Fixture output changed during evidence collection.'
            }
            $entry.status = 'copied'
            $entry.bytes = $item.Length
            $entry.sha256 = $hash
        }
    } catch {
        $entry.status = 'error'
        $entry['error'] = $_.Exception.Message
        $failed = $true
    }
    $entries += $entry
}
[ordered]@{
    schema = 1
    candidate_sha = $candidate
    evidence_kind = 'owned-build-files'
    # Missing outputs describe a partial build, not successful certification.
    files = $entries
} | ConvertTo-Json -Depth 6 | Set-Content -LiteralPath (Join-Path $Output 'build-evidence.json') -Encoding utf8
if ($failed) { throw 'Some owned build evidence could not be collected; see build-evidence.json.' }
