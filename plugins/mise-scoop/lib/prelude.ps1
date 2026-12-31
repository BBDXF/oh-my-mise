# Prelude for Scoop manifest hook scripts, run by mise-scoop (oh-my-mise).
# Adapted from usegelato/gelato's prelude.ps1 (MIT, see NOTICE-gelato-LICENSE), itself adapted from
# Scoop (https://github.com/ScoopInstaller/Scoop). Changes: OMM_* variables; helpers resolved from
# OMM_HELPER_* paths; PATH/env changes are recorded to $env:OMM_SIDE for mise instead of the registry.

# omm reads this script's output through a pipe, as UTF-8.
[Console]::OutputEncoding = [Text.Encoding]::UTF8

$app = $env:OMM_APP
$version = $env:OMM_VERSION
$dir = $env:OMM_DIR
$original_dir = $env:OMM_DIR
$persist_dir = $env:OMM_PERSIST_DIR
$architecture = $env:OMM_ARCH
$bucket = $env:OMM_BUCKET
$cmd = $env:OMM_CMD
$global = $false
$scoopdir = $env:OMM_ROOT
$globaldir = "$env:ProgramData\scoop"
$cachedir = $env:OMM_CACHE
$bucketsdir = $env:OMM_BUCKETS
$fname = @($env:OMM_FNAME -split '\|' | Where-Object { $_ })
if ($fname.Count -eq 1) { $fname = $fname[0] }
$manifest = Get-Content -Raw -LiteralPath $env:OMM_MANIFEST | ConvertFrom-Json
$url = @($env:OMM_URL -split '\|' | Where-Object { $_ })
if ($url.Count -eq 1) { $url = $url[0] }
elseif ($url.Count -eq 0) { $url = $manifest.url }

function info($msg) { Write-Host "INFO  $msg" -ForegroundColor DarkGray }
function warn($msg) { Write-Host "WARN  $msg" -ForegroundColor DarkYellow }
function error($msg) { Write-Host "ERROR $msg" -ForegroundColor DarkRed }
function success($msg) { Write-Host $msg -ForegroundColor DarkGreen }
function debug($obj) { }
function abort($msg, [int] $exit_code = 1) { Write-Host $msg -ForegroundColor Red; exit $exit_code }
function coalesce($a, $b) { if ($a) { return $a } $b }
function is_admin { ([Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()).IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator) }

function basedir($global) { $scoopdir }
function appsdir($global) { "$scoopdir\apps" }
function shimdir($global) { "$scoopdir\shims" }
function modulesdir($global) { "$scoopdir\modules" }
function appdir($app, $global) { Split-Path $dir -Parent }
function versiondir($app, $version, $global) { $dir }
function currentdir($app, $global) { $dir }
function persistdir($app, $global) { $persist_dir }
function installed($app, $global) { $false }

function fname($path) { Split-Path $path -Leaf }
function strip_ext($fname) { $fname -replace '\.[^\.]*$', '' }
function url_filename($url) { (Split-Path $url -Leaf).split('?') | Select-Object -First 1 }
function ensure($dir) {
    if (!(Test-Path -Path $dir)) { New-Item -Path $dir -ItemType Directory | Out-Null }
    Convert-Path -Path $dir
}
function fullpath($path) { $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($path) }
function Get-AbsolutePath { param([string] $Path) fullpath $Path }
function friendly_path($path) {
    $h = (Get-PSProvider 'FileSystem').Home
    if (!$h.EndsWith('\')) { $h += '\' }
    if ($h -eq '\') { return $path }
    return "$path" -replace ([Regex]::Escape($h)), '~\'
}
function is_in_dir($dir, $check) {
    $dir = (fullpath $dir).TrimEnd('\') + '\'
    (fullpath $check).StartsWith($dir, [StringComparison]::OrdinalIgnoreCase) -or ((fullpath $check) -ieq $dir.TrimEnd('\'))
}
function get_config($name, $default) {
    $file = if ($env:XDG_CONFIG_HOME) { "$env:XDG_CONFIG_HOME\scoop\config.json" } else { "$env:USERPROFILE\.config\scoop\config.json" }
    if (Test-Path $file) {
        $value = (Get-Content -Raw $file | ConvertFrom-Json).$($name.ToLowerInvariant())
        if ($null -ne $value) { return $value }
    }
    $default
}
function substitute($entity, [Hashtable] $params, [Bool] $regexEscape = $false) {
    if ($entity -is [Array]) { return $entity | ForEach-Object { substitute $_ $params $regexEscape } }
    $out = $entity
    $params.Keys | Sort-Object Length -Descending | ForEach-Object {
        $value = $params[$_]
        if ($regexEscape -and $null -ne $value) { $value = [Regex]::Escape($value) }
        $out = $out.Replace($_, $value)
    }
    $out
}

function Get-HelperPath {
    param([Parameter(Mandatory = $true)] [String] $Helper)
    $v = [Environment]::GetEnvironmentVariable("OMM_HELPER_" + $Helper.ToUpperInvariant())
    if ($v -and (Test-Path -LiteralPath $v)) { return $v }
    if ($Helper -eq 'Git') { return (Get-Command git -CommandType Application -TotalCount 1 -ErrorAction Ignore).Source }
}
function Test-HelperInstalled { param([String] $Helper) ![String]::IsNullOrWhiteSpace((Get-HelperPath -Helper $Helper)) }

function Invoke-ExternalCommand {
    param(
        [Parameter(Mandatory = $true, Position = 0)] [Alias('Path')] [String] $FilePath,
        [Parameter(Position = 1)] [Alias('Args')] [String[]] $ArgumentList,
        [Switch] $RunAs,
        [Switch] $Quiet,
        [Alias('Msg')] [String] $Activity,
        [Alias('cec')] [Hashtable] $ContinueExitCodes,
        [Alias('Log')] [String] $LogPath
    )
    if ($Activity) { Write-Host "$Activity " -NoNewline }
    $resolved = $FilePath
    if (![System.IO.Path]::IsPathRooted($FilePath)) {
        $local = Join-Path $PWD.ProviderPath $FilePath
        if (Test-Path -LiteralPath $local -PathType Leaf) {
            $resolved = [System.IO.Path]::GetFullPath($local)
        } else {
            $cmd = Get-Command $FilePath -CommandType Application -TotalCount 1 -ErrorAction Ignore
            if ($cmd) { $resolved = $cmd.Source }
        }
    }
    $psi = [System.Diagnostics.ProcessStartInfo]::new($resolved)
    $psi.WorkingDirectory = $PWD.ProviderPath
    # Quote arguments containing spaces unless they already carry quotes (like TARGETDIR="...").
    $quoted = $ArgumentList | ForEach-Object { if ($_ -match '\s' -and $_ -notmatch '"') { "`"$_`"" } else { $_ } }
    if ($quoted) { $psi.Arguments = $quoted -join ' ' }
    $capture = ($LogPath -or $Quiet) -and !$RunAs
    if ($RunAs) {
        $psi.UseShellExecute = $true
        $psi.Verb = 'RunAs'
    } else {
        $psi.UseShellExecute = $false
        $psi.CreateNoWindow = $true
        if ($capture) {
            $psi.RedirectStandardOutput = $true
            $psi.RedirectStandardError = $true
        }
    }
    $process = [System.Diagnostics.Process]::new()
    $process.StartInfo = $psi
    $out = ''
    $err = ''
    try {
        try { [void] $process.Start() } catch { error $_.Exception.Message; return $false }
        # Reading Handle forces .NET Framework to keep the process handle open so ExitCode is
        # never null after WaitForExit (Windows PowerShell 5.1 quirk).
        try { [void] $process.Handle } catch {}
        if ($capture) {
            $outTask = $process.StandardOutput.ReadToEndAsync()
            $errTask = $process.StandardError.ReadToEndAsync()
        }
        $process.WaitForExit()
        $exitCode = $process.ExitCode
        if ($capture) {
            if ($outTask.Wait(5000)) { $out = $outTask.Result }
            if ($errTask.Wait(5000)) { $err = $errTask.Result }
        }
    } finally {
        $process.Dispose()
    }
    if ($LogPath -and !$RunAs) {
        $resolvedLog = if ([System.IO.Path]::IsPathRooted($LogPath)) {
            $LogPath
        } else {
            [System.IO.Path]::GetFullPath((Join-Path $PWD.ProviderPath $LogPath))
        }
        $combined = if ($out -and $err) {
            if ($out.EndsWith("`n")) { "$out$err" } else { "$out`r`n$err" }
        } elseif ($err) {
            $err
        } else {
            $out
        }
        [System.IO.File]::WriteAllText($resolvedLog, $combined, [System.Text.UTF8Encoding]::new($false))
    }
    if ($exitCode -ne 0) {
        if ($ContinueExitCodes -and $ContinueExitCodes.ContainsKey($exitCode)) {
            warn $ContinueExitCodes[$exitCode]
            return $true
        }
        error "Exit code was $exitCode!"
        return $false
    }
    if ($Activity) { Write-Host 'done.' -ForegroundColor Green }
    return $true
}
function run($exe, $arg, $msg, $continue_exit_codes) {
    Invoke-ExternalCommand -FilePath $exe -ArgumentList $arg -Activity $msg -ContinueExitCodes $continue_exit_codes
}

function movedir($from, $to) {
    $from = $from.TrimEnd('\')
    $to = $to.TrimEnd('\')
    $output = robocopy.exe "$from" "$to" /e /move /njh /njs /nfl /ndl
    if ($LASTEXITCODE -ge 8) { throw "Could not find '$(fname $from)'! (error $LASTEXITCODE)" }
}

# With omm, 7z/rar/xz/... archives are unpacked by omm's built-in extractor: no 7-Zip needed.
function Expand-7zipArchive {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [String] $ExtractDir,
        [Parameter(ValueFromRemainingArguments = $true)] [String] $Switches,
        [ValidateSet('All', 'Skip', 'Rename')] [String] $Overwrite,
        [Switch] $Removal
    )
    if (!$env:OMM_EXE) {
        Expand-7zipArchiveExternal -Path $Path -DestinationPath $DestinationPath -ExtractDir $ExtractDir -Switches $Switches -Overwrite $Overwrite -Removal:$Removal
        return
    }
    $args_ = @('extract', $Path, $DestinationPath.TrimEnd('\'))
    if ($ExtractDir) { $args_ += @('--extract-dir', $ExtractDir) }
    if (!(Invoke-ExternalCommand $env:OMM_EXE $args_)) { abort "Failed to extract files from $Path." }
    if ($Removal) {
        if (($Path -replace '.*\.([^\.]*)$', '$1') -eq '001') {
            Get-ChildItem "$($Path -replace '\.[^\.]*$', '').???" | Remove-Item -Force
        } else {
            Remove-Item $Path -Force
        }
    }
}

# Fallback when the plugin runs without omm: needs a 7-Zip helper (OMM_HELPER_7ZIP).
function Expand-7zipArchiveExternal {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [String] $ExtractDir,
        [Parameter(ValueFromRemainingArguments = $true)] [String] $Switches,
        [ValidateSet('All', 'Skip', 'Rename')] [String] $Overwrite,
        [Switch] $Removal
    )
    $7z = Get-HelperPath -Helper 7zip
    if (!$7z) { abort '7-Zip is needed: omm install scoop: 7zip' }
    $LogPath = "$(Split-Path $Path)\7zip.log"
    $DestinationPath = $DestinationPath.TrimEnd('\')
    $ArgList = @('x', $Path, "-o$DestinationPath", '-xr!*.nsis', '-y')
    $IsTar = ((strip_ext $Path) -match '\.tar$') -or ($Path -match '\.t[abgpx]z2?$')
    if (!$IsTar -and $ExtractDir) { $ArgList += "-ir!$ExtractDir\*" }
    if ($Switches) { $ArgList += (-split $Switches) }
    switch ($Overwrite) {
        'All' { $ArgList += '-aoa' }
        'Skip' { $ArgList += '-aos' }
        'Rename' { $ArgList += '-aou' }
    }
    if (!(Invoke-ExternalCommand $7z $ArgList -LogPath $LogPath)) {
        abort "Failed to extract files from $Path.`nLog file:`n  $(friendly_path $LogPath)"
    }
    if ($IsTar) {
        Invoke-ExternalCommand $7z @('l', $Path) -LogPath $LogPath | Out-Null
        $TarFile = (Select-String -Path $LogPath -Pattern '[^ ]*tar$').Matches.Value
        Expand-7zipArchiveExternal -Path "$DestinationPath\$TarFile" -DestinationPath $DestinationPath -ExtractDir $ExtractDir -Removal
    }
    if (!$IsTar -and $ExtractDir) {
        movedir "$DestinationPath\$ExtractDir" $DestinationPath | Out-Null
        $top = "$DestinationPath\$($ExtractDir -replace '[\\/].*')"
        if ((Get-ChildItem -Path $top -Force -ErrorAction Ignore).Count -eq 0) { Remove-Item -Path $top -Recurse -Force -ErrorAction Ignore }
    }
    if (Test-Path $LogPath) { Remove-Item $LogPath -Force }
    if ($Removal) {
        if (($Path -replace '.*\.([^\.]*)$', '$1') -eq '001') {
            Get-ChildItem "$($Path -replace '\.[^\.]*$', '').???" | Remove-Item -Force
        } else {
            Remove-Item $Path -Force
        }
    }
}

function Expand-MsiArchive {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [String] $ExtractDir,
        [Parameter(ValueFromRemainingArguments = $true)] [String] $Switches,
        [Switch] $Removal
    )
    $DestinationPath = $DestinationPath.TrimEnd('\')
    if ($ExtractDir) {
        $OriDestinationPath = $DestinationPath
        $DestinationPath = "$DestinationPath\_tmp"
    }
    $LogPath = "$(Split-Path $Path)\msi.log"
    $ArgList = @('/a', "`"$Path`"", '/qn', "TARGETDIR=`"$DestinationPath\SourceDir`"", '/lwe', "`"$LogPath`"")
    if ($Switches) { $ArgList += (-split $Switches) }
    if (!(Invoke-ExternalCommand 'msiexec.exe' $ArgList)) {
        abort "Failed to extract files from $Path.`nLog file:`n  $(friendly_path $LogPath)"
    }
    if ($ExtractDir -and (Test-Path "$DestinationPath\SourceDir")) {
        movedir "$DestinationPath\SourceDir\$ExtractDir" $OriDestinationPath | Out-Null
        Remove-Item $DestinationPath -Recurse -Force
    } elseif ($ExtractDir) {
        movedir "$DestinationPath\$ExtractDir" $OriDestinationPath | Out-Null
        Remove-Item $DestinationPath -Recurse -Force
    } elseif (Test-Path "$DestinationPath\SourceDir") {
        movedir "$DestinationPath\SourceDir" $DestinationPath | Out-Null
    }
    if (($DestinationPath -ne (Split-Path $Path)) -and (Test-Path "$DestinationPath\$(fname $Path)")) {
        Remove-Item "$DestinationPath\$(fname $Path)" -Force
    }
    if (Test-Path $LogPath) { Remove-Item $LogPath -Force }
    if ($Removal) { Remove-Item $Path -Force }
}

function Expand-InnoArchive {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [String] $ExtractDir,
        [Parameter(ValueFromRemainingArguments = $true)] [String] $Switches,
        [Switch] $Removal
    )
    $innounp = Get-HelperPath -Helper Innounp
    if (!$innounp) { abort 'innounp is needed: omm install scoop: innounp' }
    $LogPath = "$(Split-Path $Path)\innounp.log"
    $ArgList = @('-x', "-d$DestinationPath", $Path, '-y')
    switch -Regex ($ExtractDir) {
        '^[^{].*' { $ArgList += "-c{app}\$ExtractDir" }
        '^{.*' { $ArgList += "-c$ExtractDir" }
        Default { $ArgList += '-c{app}' }
    }
    if ($Switches) { $ArgList += (-split $Switches) }
    if (!(Invoke-ExternalCommand $innounp $ArgList -LogPath $LogPath)) {
        abort "Failed to extract files from $Path.`nLog file:`n  $(friendly_path $LogPath)"
    }
    if (Test-Path $LogPath) { Remove-Item $LogPath -Force }
    if ($Removal) { Remove-Item $Path -Force }
}

function Expand-ZipArchive {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [String] $ExtractDir,
        [Switch] $Removal
    )
    if ($ExtractDir) {
        $OriDestinationPath = $DestinationPath
        $DestinationPath = "$DestinationPath\_tmp"
    }
    $ProgressPreference = 'SilentlyContinue'
    Microsoft.PowerShell.Archive\Expand-Archive -Path $Path -DestinationPath $DestinationPath -Force
    if ($ExtractDir) {
        movedir "$DestinationPath\$ExtractDir" $OriDestinationPath | Out-Null
        Remove-Item $DestinationPath -Recurse -Force
    }
    if ($Removal) { Remove-Item $Path -Force }
}

function Expand-DarkArchive {
    param(
        [Parameter(Mandatory = $true, Position = 0, ValueFromPipeline = $true)] [String] $Path,
        [Parameter(Position = 1)] [String] $DestinationPath = (Split-Path $Path),
        [Parameter(ValueFromRemainingArguments = $true)] [String] $Switches,
        [Switch] $Removal
    )
    $DarkPath = Get-HelperPath -Helper Dark
    if (!$DarkPath) { abort 'dark is needed: omm install scoop: dark' }
    $LogPath = "$(Split-Path $Path)\dark.log"
    $ArgList = if ((Split-Path $DarkPath -Leaf) -eq 'wix.exe') {
        @('burn', 'extract', $Path, '-out', $DestinationPath, '-outba', "$DestinationPath\UX")
    } else {
        @('-nologo', '-x', $DestinationPath, $Path)
    }
    if ($Switches) { $ArgList += (-split $Switches) }
    if (!(Invoke-ExternalCommand $DarkPath $ArgList -LogPath $LogPath)) {
        abort "Failed to extract files from $Path.`nLog file:`n  $(friendly_path $LogPath)"
    }
    if (Test-Path "$DestinationPath\WixAttachedContainer") {
        Rename-Item "$DestinationPath\WixAttachedContainer" 'AttachedContainer' -ErrorAction Ignore
    } elseif (Test-Path "$DestinationPath\AttachedContainer\a0") {
        $Xml = [xml](Get-Content -Raw "$DestinationPath\UX\manifest.xml" -Encoding utf8)
        $Xml.BurnManifest.UX.Payload | ForEach-Object { Rename-Item "$DestinationPath\UX\$($_.SourcePath)" $_.FilePath -ErrorAction Ignore }
        $Xml.BurnManifest.Payload | ForEach-Object { Rename-Item "$DestinationPath\AttachedContainer\$($_.SourcePath)" $_.FilePath -ErrorAction Ignore }
    }
    if (Test-Path $LogPath) { Remove-Item $LogPath -Force }
    if ($Removal) { Remove-Item $Path -Force }
}

# Environment: mise manages PATH/env for the tool, so scripts' changes are recorded for mise to apply
# (one tab-separated record per line in $env:OMM_SIDE) and mirrored into this session.
function __omm_record($kind, $name, $value) {
    if ($env:OMM_SIDE) { Add-Content -LiteralPath $env:OMM_SIDE -Value ("$kind`t$name`t$value") -Encoding UTF8 }
}
function Get-EnvVar { param([string] $Name, [switch] $Global) [Environment]::GetEnvironmentVariable($Name) }
function Publish-EnvVar { }
function Set-EnvVar {
    param([string] $Name, [string] $Value, [switch] $Global)
    __omm_record 'ENV' $Name $Value
    [Environment]::SetEnvironmentVariable($Name, $Value, 'Process')
}
function Add-Path {
    param([string[]] $Path, [string] $TargetEnvVar = 'PATH', [switch] $Global, [switch] $Force, [switch] $Quiet)
    foreach ($p in $Path) {
        if ($TargetEnvVar -eq 'PATH') { __omm_record 'PATH' '' $p } else { __omm_record 'PATHVAR' $TargetEnvVar $p }
        $cur = [Environment]::GetEnvironmentVariable($TargetEnvVar)
        [Environment]::SetEnvironmentVariable($TargetEnvVar, ((@($p) + ($cur -split ';' | Where-Object { $_ })) -join ';'), 'Process')
    }
}
function Remove-Path {
    param([string[]] $Path, [string] $TargetEnvVar = 'PATH', [switch] $Global, [switch] $Quiet, [switch] $PassThru)
    # nothing was added system-wide by mise-scoop, so there is nothing to remove
}
function env($name, $global, $val) {
    if ($PSBoundParameters.ContainsKey('val')) { Set-EnvVar -Name $name -Value $val } else { Get-EnvVar -Name $name }
}
function add_first_in_path($dir, $global) { Add-Path -Path $dir -Force }
function remove_from_path($dir, $global) { Remove-Path -Path $dir }

# Shims and shortcuts, for scripts that make extra ones.
function shim($path, $global, $name, $arg) {
    # mise has no Scoop shims: put the target's directory on PATH instead.
    Add-Path -Path (Split-Path -Parent $path)
}
function rm_shim($name, $shimdir, $app) { }
function shortcut_folder($global) {
    ensure ([System.IO.Path]::Combine([Environment]::GetFolderPath('StartMenu'), 'Programs', 'Scoop Apps'))
}
function startmenu_shortcut([System.IO.FileInfo] $target, $shortcutName, $arguments, [System.IO.FileInfo] $icon, $global) {
    if (!$target.Exists) { error "Creating shortcut for $shortcutName failed: Couldn't find $target"; return }
    $folder = shortcut_folder $global
    $subdirectory = [System.IO.Path]::GetDirectoryName($shortcutName)
    if ($subdirectory) { ensure ([System.IO.Path]::Combine($folder, $subdirectory)) | Out-Null }
    $link = (New-Object -ComObject WScript.Shell).CreateShortcut("$folder\$shortcutName.lnk")
    $link.TargetPath = $target.FullName
    $link.WorkingDirectory = $target.DirectoryName
    if ($arguments) { $link.Arguments = $arguments }
    if ($icon -and $icon.Exists) { $link.IconLocation = $icon.FullName }
    $link.Save()
}

Set-Location -LiteralPath $env:OMM_CWD
