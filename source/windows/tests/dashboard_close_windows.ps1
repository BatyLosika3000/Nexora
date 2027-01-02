# Opt-in on Windows with WebView2 installed. Starts only a dashboard child,
# with a fake parent pipe; it does not read or change pairing or run a worker.
[CmdletBinding()]
param([Parameter(Mandatory=$true)][string]$ExePath)
$ErrorActionPreference = 'Stop'
$exe = (Resolve-Path -LiteralPath $ExePath).Path
1..2 | ForEach-Object {
    $info = New-Object Diagnostics.ProcessStartInfo
    $info.FileName = $exe
    $info.Arguments = '--dashboard'
    $info.WorkingDirectory = [IO.Path]::GetDirectoryName($exe)
    $info.UseShellExecute = $false
    $info.RedirectStandardInput = $true
    $info.RedirectStandardOutput = $true
    $child = [Diagnostics.Process]::Start($info)
    try {
        # Deliberately leave the first real dashboard RPC unanswered.
        $read = $child.StandardOutput.ReadLineAsync()
        if (-not $read.Wait(30000) -or -not $read.Result) { throw 'No dashboard RPC within 30 seconds.' }
        $rpc = $read.Result | ConvertFrom-Json
        if (-not $rpc.seq) { throw 'Unexpected dashboard RPC.' }
        $child.Refresh()
        if (-not $child.CloseMainWindow()) { throw 'No dashboard window accepted WM_CLOSE.' }
        if (-not $child.WaitForExit(5000)) { throw 'Dashboard failed to exit while the worker was busy.' }
        if ($child.ExitCode -ne 0) { throw "Dashboard exit code: $($child.ExitCode)." }
        Write-Output "PASS: dashboard close with blocked request, run $_."
    } finally {
        if (-not $child.HasExited) { $child.Kill(); $null = $child.WaitForExit(5000) }
        $child.Dispose()
    }
}
