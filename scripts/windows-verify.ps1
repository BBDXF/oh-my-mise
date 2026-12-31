<#
.SYNOPSIS
  Windows smoke/verification run for omm. Uses a scratch OMM_HOME (nothing of yours is touched) and writes a
  Markdown report you can send back.
.EXAMPLE
  powershell -ExecutionPolicy Bypass -File scripts\windows-verify.ps1 -Omm .\omm.exe
  powershell -ExecutionPolicy Bypass -File scripts\windows-verify.ps1 -Omm .\omm.exe -Full -TestPath
.PARAMETER Full
  Also installs one real package for each Scoop install kind found in the index (inno, msi, hooks, nsis/sfx, 7z).
  These download real software; allow several minutes.
.PARAMETER TestPath
  Also runs `omm path install` / `uninstall` (changes and then restores YOUR user environment).
#>
param(
    [string]$Omm = ".\omm.exe",
    [string]$Report = ".\omm-verify-report.md",
    [switch]$Full,
    [switch]$TestPath
)
$ErrorActionPreference = "Continue"
$Omm = (Resolve-Path $Omm).Path
$scratch = Join-Path $env:TEMP ("omm-verify-" + [guid]::NewGuid().ToString("N").Substring(0, 8))
New-Item -ItemType Directory -Force $scratch | Out-Null
$env:OMM_HOME = $scratch
$results = New-Object System.Collections.ArrayList

function Run([string]$name, [scriptblock]$body, [scriptblock]$check = $null) {
    $sw = [Diagnostics.Stopwatch]::StartNew()
    $out = ""; $ok = $false
    try {
        $out = (& $body 2>&1 | Out-String)
        $code = $LASTEXITCODE
        $ok = ($code -eq 0)
        if ($ok -and $check) { $ok = [bool](& $check $out) }
    } catch { $out += "`nEXCEPTION: $_" }
    $sw.Stop()
    $tail = ($out.Trim() -split "`r?`n" | Select-Object -Last 12) -join "`n"
    [void]$results.Add([pscustomobject]@{ Name = $name; Ok = $ok; Secs = [math]::Round($sw.Elapsed.TotalSeconds, 1); Tail = $tail })
    $mark = if ($ok) { "PASS" } else { "FAIL" }
    Write-Host ("[{0}] {1} ({2}s)" -f $mark, $name, [math]::Round($sw.Elapsed.TotalSeconds, 1))
}

Write-Host "omm: $Omm`nscratch home: $scratch`n"

# ---- A. basics
Run "version" { & $Omm version } { param($o) $o -match "omm " }
Run "home is the scratch dir" { & $Omm home } { param($o) $o.Trim() -eq $scratch }
Run "setup (mise, plugin, caches)" { & $Omm setup } { param($o) $o -match "plugin: scoop" }
Run "doctor" { & $Omm doctor } { param($o) $o -notmatch "NOT FOUND" }
Run "cache status" { & $Omm cache status }
Run "search ripgrep (versions shown)" { & $Omm search ripgrep --source scoop } { param($o) $o -match "ripgrep\s+\d" }
Run "versions ripgrep (old versions)" { & $Omm versions ripgrep --last 5 } { param($o) $o -match "14\." -or $o -match "13\." }

# ---- B. scoop install kinds
function Install-Check([string]$label, [string]$spec, [string]$exec) {
    Run "install $label ($spec)" { & $Omm mise install $spec } { param($o) $o -match "✓|installed|already" -and $o -notmatch "ERROR" }
    if ($exec) { Run "run $label" { & $Omm mise exec $spec -- cmd /c $exec } }
}
Install-Check "plain zip" "scoop:ripgrep" "rg --version"
Install-Check "plain zip 2" "scoop:jq" "jq --version"
Install-Check "plain zip 3" "scoop:fd" "fd --version"
Install-Check "old version" "scoop:ripgrep@14.1.0" "rg --version"

if ($Full) {
    $idx = Join-Path $scratch "cache\scoop\index.json"
    if (Test-Path $idx) {
        $entries = Get-Content $idx -Raw | ConvertFrom-Json
        foreach ($flag in @("inno", "msi", "nsis-or-sfx", "7z", "hooks")) {
            $pick = $entries | Where-Object { $_.flags -contains $flag -and $_.bucket -eq "main" } | Select-Object -First 1
            if ($pick) { Install-Check "kind=$flag" ("scoop:" + $pick.name) $null }
            else { Write-Host "[SKIP] no main-bucket package with flag $flag" }
        }
        $dep = $entries | Where-Object { $_.depends -and $_.bucket -eq "main" } | Select-Object -First 1
        if ($dep) { Install-Check "depends ($($dep.depends -join ','))" ("scoop:" + $dep.name) $null }
    }
    Run "7-Zip official download" { & $Omm update tools } { param($o) Test-Path (Join-Path $scratch "cache\tools\7zip\7z.exe") }
}

# ---- C. environment
Run "list" { & $Omm list } { param($o) $o -match "scoop:ripgrep" }
Run "activate pwsh" { & $Omm activate pwsh } { param($o) $o -match "MISE_DATA_DIR" }
Run "path print" { & $Omm path print } { param($o) $o -match "Path|PATH" }
if ($TestPath) {
    $before = [Environment]::GetEnvironmentVariable("Path", "User")
    Run "path install" { & $Omm path install }
    Run "path uninstall restores user PATH" { & $Omm path uninstall } { param($o) ([Environment]::GetEnvironmentVariable("Path", "User")) -eq $before }
}

# ---- D. daemon
Run "daemon start" { & $Omm daemon start } { param($o) $o -match "open:" }
Run "daemon status" { & $Omm daemon status } { param($o) $o -match "running" }
Run "daemon stop" { & $Omm daemon stop } { param($o) -not (Test-Path (Join-Path $scratch "daemon.json")) }
Run "autostart print" { & $Omm daemon autostart print } { param($o) $o -match "schtasks" }
Run "uninstall ripgrep" { & $Omm uninstall --keep-config scoop:ripgrep@14.1.0 }

# ---- report
$pass = ($results | Where-Object Ok).Count
$sb = New-Object System.Text.StringBuilder
[void]$sb.AppendLine("# omm Windows verification")
[void]$sb.AppendLine("")
[void]$sb.AppendLine(('- OS: {0}' -f [Environment]::OSVersion.VersionString))
[void]$sb.AppendLine(('- PowerShell: {0}' -f $PSVersionTable.PSVersion))
[void]$sb.AppendLine(('- omm: {0}' -f ((& $Omm version) -join " ")))
[void]$sb.AppendLine(('- Result: {0}/{1} passed' -f $pass, $results.Count))
[void]$sb.AppendLine("")
[void]$sb.AppendLine("| Check | Result | Secs |")
[void]$sb.AppendLine("|---|---|---|")
foreach ($r in $results) { [void]$sb.AppendLine(("| {0} | {1} | {2} |" -f $r.Name, $(if ($r.Ok) { "PASS" } else { "FAIL" }), $r.Secs)) }
$fails = $results | Where-Object { -not $_.Ok }
if ($fails) {
    [void]$sb.AppendLine("")
    [void]$sb.AppendLine("## Failures (last output lines)")
    foreach ($f in $fails) {
        [void]$sb.AppendLine("")
        [void]$sb.AppendLine(('### {0}' -f $f.Name))
        [void]$sb.AppendLine('```')
        [void]$sb.AppendLine($f.Tail)
        [void]$sb.AppendLine('```')
    }
}
$sb.ToString() | Set-Content -Encoding UTF8 $Report
Write-Host "`n$pass/$($results.Count) passed. Report: $Report"
Write-Host "Scratch home left at $scratch (delete it when done)."
exit ($(if ($fails) { 1 } else { 0 }))
