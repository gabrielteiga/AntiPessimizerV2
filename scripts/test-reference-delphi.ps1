param(
    [string]$Output = (Join-Path $env:RUNNER_TEMP 'ap-reference-delphi'),
    [ValidateRange(6,7200)][int]$EnduranceSeconds = 6,
    [ValidateSet('all','both','constructor','typed-worker','constructor-normal')][string]$EnduranceCase = 'all'
)
$ErrorActionPreference = 'Stop'
New-Item -ItemType Directory -Force $Output | Out-Null
$Output = (Resolve-Path $Output).Path
$archive = Join-Path $Output 'AntiPessimizer-v0.3.zip'
$uri = 'https://github.com/Hoshoyo/AntiPessimizer/releases/download/v0.3/AntiPessimizer.zip'
. "$PSScriptRoot/receive-reference-archive.ps1"
Receive-ReferenceArchive -Uri $uri -Destination $archive -ExpectedBytes 1065718 -SHA256 'b86572ca883bd3e4ddf6fdce3df70947a553154a4eeaefdc4a4e7d42357a39a8'
Expand-Archive -Path $archive -DestinationPath (Join-Path $Output 'extracted') -Force
$dll = Join-Path $Output 'extracted/AntiPessimizerDLL.dll'
if ((Get-FileHash $dll -Algorithm SHA256).Hash.ToLowerInvariant() -ne '1c1bf9288a3bfd05303f2b9a86d29693c0a449e716f575a25a59059f1c0d02b5') {
    throw 'Pinned original Delphi DLL changed; refuse all execution'
}
$env:AP_REFERENCE_DELPHI_DLL = $dll
$env:AP_REFERENCE_DELPHI_REPORT = Join-Path $Output 'reference-delphi.json'
$env:AP_REFERENCE_DELPHI_EXCEPTION_REPORT = Join-Path $Output 'reference-delphi-exceptions.json'
$env:AP_REFERENCE_DELPHI_ENDURANCE_SECONDS = $EnduranceSeconds
try {
    go test -v -count=1 -timeout=45s ./internal/instrumentation/x64 -run '^TestReferenceDelphi(ReviewedRoutinesPreserveNativeResults|StaticPlanCoverage|MemoryManagerTrio|MoveRequiresCompleteSelectionAndExactBody|InheritedScopeChainsPreserveCode|PaddedInheritedScopesPreserveCode)$'
    if ($LASTEXITCODE -ne 0) { throw 'Reviewed original Delphi routines changed results after relocation' }
    go test -v -count=1 -timeout=45s ./internal/instrumentation/native -run '^TestReferenceDelphiMovePreservesBuffersAndTailMetrics$'
    if ($LASTEXITCODE -ne 0) { throw 'Original Move changed buffers or exact tail metrics' }
    go test -v -count=1 -timeout=45s ./internal/instrumentation/native -run '^TestReferenceDelphiAllocatorPreservesOwnedBuffers$'
    if ($LASTEXITCODE -ne 0) { throw 'Original allocator changed owned buffers, frees or native metrics' }
    go test -v -count=1 -timeout=45s ./internal/instrumentation/native -run '^TestReferenceDelphiExceptionHandlerPreservesCatchAndReraise$'
    if ($LASTEXITCODE -ne 0) { throw 'Original Delphi handler, native events or Go accounting changed behavior' }
    go test -v -count=1 -timeout=45s ./internal/instrumentation/native -run '^TestReferenceDelphiNestedExceptionSearchPreservesReentrantFrames$'
    if ($LASTEXITCODE -ne 0) { throw 'Nested Delphi exceptions changed physical frames or recursive timing' }
    go test -v -count=1 -timeout=60s ./internal/instrumentation/native -run '^TestReferenceDelphi(PaddedInheritedScopeChains|InheritedScopeChains)$'
    if ($LASTEXITCODE -ne 0) { throw 'Derived inherited metadata changed real Delphi exception behavior' }
    go test -v -count=1 -timeout=45s ./internal/instrumentation/native -run '^TestReferenceDelphiPairedInstrumentedCost$'
    if ($LASTEXITCODE -ne 0) { throw 'Paired cost comparison changed real Delphi results or counts' }
    $workloads = if ($EnduranceCase -eq 'all') { @('constructor', 'typed-worker', 'constructor-normal') } elseif ($EnduranceCase -eq 'both') { @('constructor', 'typed-worker') } else { @($EnduranceCase) }
    foreach ($workload in $workloads) {
        $test = switch ($workload) {
            'typed-worker' { '^TestReferenceDelphiTypedInstrumentedEndurance$' }
            'constructor-normal' { '^TestReferenceDelphiNormalConstructorEndurance$' }
            'constructor' { '^TestReferenceDelphiInstrumentedEndurance$' }
        }
        go test -v -count=1 -timeout "$($EnduranceSeconds * 2 + 90)s" ./internal/instrumentation/native -run $test
        if ($LASTEXITCODE -ne 0) { throw "Real Delphi endurance changed calls, resources or exception behavior: $workload" }
    }
    go test -v -count=32 -timeout=90s ./internal/instrumentation/native -run '^TestReferenceDelphiTypedHandlerCatchesWorkerReadFailure$'
    if ($LASTEXITCODE -ne 0) { throw 'Repeated Delphi typed handler validation failed' }
} finally {
    Remove-Item Env:AP_REFERENCE_DELPHI_DLL -ErrorAction SilentlyContinue
    Remove-Item Env:AP_REFERENCE_DELPHI_REPORT -ErrorAction SilentlyContinue
    Remove-Item Env:AP_REFERENCE_DELPHI_ENDURANCE_SECONDS -ErrorAction SilentlyContinue
    Remove-Item Env:AP_REFERENCE_DELPHI_EXCEPTION_REPORT -ErrorAction SilentlyContinue
}
