param([string]$Output = "native-dist", [switch]$AdapterOnly)
$ErrorActionPreference = "Stop"
$compiler = Get-Command gcc -ErrorAction SilentlyContinue
if (!$compiler) {
    foreach ($candidate in @('C:\msys64\mingw64\bin\gcc.exe', 'C:\mingw64\bin\gcc.exe')) {
        if (Test-Path $candidate) { $compiler = Get-Item $candidate; break }
    }
}
if (!$compiler) { throw 'Windows x64 GCC/MinGW is required to build the optional native producer' }
$gcc = $compiler.Source
if (!$gcc) { $gcc = $compiler.FullName }
New-Item -ItemType Directory -Force $Output | Out-Null
$Output = (Resolve-Path $Output).Path
& $gcc -m64 -std=c11 -O2 -Wall -Wextra -Werror -shared -static-libgcc -o (Join-Path $Output 'AntiPessimizerNative.dll') ./native/producer_windows.c "-Wl,--out-implib,$Output/libAPNative.a"
if ($LASTEXITCODE -ne 0) { throw 'Native producer build failed' }
if ($AdapterOnly) { return }
& $gcc -m64 -std=c11 -O2 -Wall -Wextra -Werror -shared -static-libgcc -DAP_NATIVE_RMW_LOADS=1 -o (Join-Path $Output 'AntiPessimizerNativeRMW.dll') ./native/producer_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Native RMW-load comparison build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -finstrument-functions -finstrument-functions-exclude-file-list=include -fno-optimize-sibling-calls -static-libgcc -o (Join-Path $Output 'APNativeLab.exe') ./native/lab_windows.c (Join-Path $Output 'libAPNative.a')
if ($LASTEXITCODE -ne 0) { throw 'Controlled native workload build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -static-libgcc -o (Join-Path $Output 'APHookLab.exe') ./native/hook_lab_windows.c (Join-Path $Output 'libAPNative.a')
if ($LASTEXITCODE -ne 0) { throw 'Controlled hook workload build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -static-libgcc -o (Join-Path $Output 'APLaunchTarget.exe') ./native/launch_target_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Unmodified launch target build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -fno-optimize-sibling-calls -static-libgcc -o (Join-Path $Output 'APFrameTarget.exe') ./native/frame_target_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Framed SEH target build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -fno-optimize-sibling-calls -static-libgcc -o (Join-Path $Output 'APTailTarget.exe') ./native/tail_target_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Selected tail call target build failed' }

& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -fno-optimize-sibling-calls -static-libgcc -o (Join-Path $Output 'APScopeTarget.exe') ./native/scope_target_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Catch/resume SEH target build failed' }
& $gcc -m64 -std=c11 -O2 -Wall -Wextra -Werror -shared -static-libgcc -o (Join-Path $Output 'APReferenceAdapter.dll') ./native/reference_adapter_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Reference-only native language bridge build failed' }
& $gcc -m64 -std=c11 -O1 -Wall -Wextra -Werror -municode -static-libgcc -o (Join-Path $Output 'APReferenceException.exe') ./native/reference_exception_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Isolated original Delphi exception child build failed' }
& $gcc -m64 -std=c11 -O2 -Wall -Wextra -Werror -municode -static-libgcc -o (Join-Path $Output 'APReferenceMove.exe') ./native/reference_move_windows.c
if ($LASTEXITCODE -ne 0) { throw 'Reviewed Move child build failed' }
Write-Host "Native producer and controlled workload built in $Output"
