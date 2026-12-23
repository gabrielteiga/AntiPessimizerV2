# Public contract checks only: no Delphi compiler, EXE or TDS execution.
$ErrorActionPreference = 'Stop'
Set-StrictMode -Version Latest
$repository = Split-Path $PSScriptRoot
$tokens = $null
$parseErrors = $null
$ast = [System.Management.Automation.Language.Parser]::ParseFile((Join-Path $PSScriptRoot 'test-delphi104.ps1'), [ref]$tokens, [ref]$parseErrors)
if ($parseErrors.Count) { throw ($parseErrors | Out-String) }
$function = $ast.Find({ param($node) $node -is [System.Management.Automation.Language.FunctionDefinitionAst] -and $node.Name -eq 'Read-LabReport' }, $true)
if (!$function) { throw 'Missing owned workload report reader.' }
. ([ScriptBlock]::Create($function.Extent.Text))
$cases = @(
    @{ Worker = 'A'; Symbol = 'CPUHotspotA'; Checksum = '269958183'; Phase = 'cpu_a' },
    @{ Worker = 'B'; Symbol = 'CPUHotspotB'; Checksum = '429183498'; Phase = 'cpu_b' }
)
$fixture = [IO.File]::ReadAllBytes((Join-Path $repository 'testdata/delphi/ProfilerLab/LabWorkload.pas'))
if ($fixture.Length -lt 3 -or $fixture[0] -ne 239 -or $fixture[1] -ne 187 -or $fixture[2] -ne 191 -or
    !([Text.Encoding]::UTF8.GetString($fixture).Contains('function AçãoÁrvore('))) {
    throw 'Unicode identifier requires the owned UTF-8/BOM source fixture.'
}
$root = Join-Path ([IO.Path]::GetTempPath()) ([guid]::NewGuid().ToString('N'))
$null = New-Item -ItemType Directory -Path $root
try {
    $rows = @(
        [pscustomobject]@{ event = 'session_begin'; phase = 'startup'; worker = 'main'; iterations = '1000'; checksum = '0'; pid = '100'; tid = '1'; detail = 'compiler=34.0;module_base=0x0000000140000000;CPUHotspotA=0x0000000140001000;CPUHotspotB=0x0000000140002000;UnicodeHotspot=0x0000000140003000;qpc_frequency=10000000' },
        [pscustomobject]@{ event = 'work_end'; phase = 'cpu_a'; worker = 'A'; iterations = '1000'; checksum = '269958183'; pid = '100'; tid = '2'; detail = '' },
        [pscustomobject]@{ event = 'work_end'; phase = 'cpu_b'; worker = 'B'; iterations = '1000'; checksum = '429183498'; pid = '100'; tid = '3'; detail = '' },
        [pscustomobject]@{ event = 'work_end'; phase = 'parallel'; worker = 'A'; iterations = '1000'; checksum = '269958183'; pid = '100'; tid = '4'; detail = '' },
        [pscustomobject]@{ event = 'work_end'; phase = 'parallel'; worker = 'B'; iterations = '1000'; checksum = '429183498'; pid = '100'; tid = '5'; detail = '' },
        [pscustomobject]@{ event = 'unicode_result'; phase = 'unicode'; worker = 'main'; iterations = '1'; checksum = '122'; pid = '100'; tid = '1'; detail = '' },
        [pscustomobject]@{ event = 'session_end'; phase = 'complete'; worker = 'main'; iterations = '0'; checksum = '0'; pid = '100'; tid = '1'; detail = '' }
    )
    $path = Join-Path $root 'report.tsv'
    $rows | Export-Csv $path -Delimiter "`t" -Encoding utf8
    $report = Read-LabReport $path
    if ($report.PID -ne 100 -or $report.TID -ne 1 -or $report.Workers.Count -ne 4) { throw 'Report identity changed.' }
    foreach ($change in @('missing-unicode', 'unicode-checksum', 'unicode-thread', 'parallel-thread', 'compiler', 'worker-checksum')) {
        $modified = @($rows | ForEach-Object { $_.PSObject.Copy() })
        switch ($change) {
            'missing-unicode' { $modified = @($modified | Where-Object event -ne 'unicode_result') }
            'unicode-checksum' { $modified[5].checksum = '123' }
            'unicode-thread' { $modified[5].tid = '9' }
            'parallel-thread' { $modified[4].tid = '4' }
            'compiler' { $modified[0].detail = $modified[0].detail.Replace('compiler=34.0', 'compiler=35.0') }
            'worker-checksum' { $modified[1].checksum = '1' }
        }
        $modified | Export-Csv $path -Delimiter "`t" -Encoding utf8
        $rejected = $false
        try { $null = Read-LabReport $path } catch { $rejected = $true }
        if (!$rejected) { throw "Malformed owned workload report accepted: $change" }
    }
    Write-Host 'Owned report/Unicode source contracts passed; no compiler compatibility is claimed.'
} finally { Remove-Item -Recurse -Force $root }
