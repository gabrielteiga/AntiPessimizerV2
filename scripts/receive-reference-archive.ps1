# Transport retries create fresh requests. Content mismatches never reach execution.
function Receive-ReferenceArchive {
    param(
        [Parameter(Mandatory)][uri]$Uri,
        [Parameter(Mandatory)][string]$Destination,
        [Parameter(Mandatory)][long]$ExpectedBytes,
        [Parameter(Mandatory)][ValidatePattern('^[0-9a-f]{64}$')][string]$SHA256,
        [ValidateRange(0, 10)][int]$RetryDelaySeconds = 2,
        [scriptblock]$Fetch = {
            param($Source, $Target)
            Invoke-WebRequest -Uri $Source -OutFile $Target -TimeoutSec 60 -ErrorAction Stop
        }
    )
    for ($attempt = 1; $attempt -le 3; $attempt++) {
        if (Test-Path -LiteralPath $Destination) { Remove-Item -LiteralPath $Destination -Force }
        try {
            & $Fetch $Uri $Destination | Out-Null
            break
        } catch {
            if (Test-Path -LiteralPath $Destination) { Remove-Item -LiteralPath $Destination -Force }
            if ($attempt -eq 3) { throw }
            Write-Warning "Reference download attempt $attempt failed; retrying with a fresh request."
            if ($RetryDelaySeconds) { Start-Sleep -Seconds $RetryDelaySeconds }
        }
    }
    if (!(Test-Path -LiteralPath $Destination -PathType Leaf) -or
        (Get-Item -LiteralPath $Destination).Length -ne $ExpectedBytes -or
        (Get-FileHash -LiteralPath $Destination -Algorithm SHA256).Hash.ToLowerInvariant() -ne $SHA256) {
        if (Test-Path -LiteralPath $Destination) { Remove-Item -LiteralPath $Destination -Force }
        throw 'Pinned original release archive changed; refuse extraction and execution.'
    }
}
