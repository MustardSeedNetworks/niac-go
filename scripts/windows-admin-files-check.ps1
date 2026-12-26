# Runs an administrator's commands from an elevated PowerShell and from Git Bash
# against the installed service (ci.yml), then starts the service, which refuses
# a data directory holding a file another account owns or can open. The first
# install finds what a release up to 0.161.0 left in the system profile.
param([Parameter(Mandatory)][string]$Msi)
$ErrorActionPreference = "Stop"
$name = "niac"
$exe = "$env:ProgramFiles\NiAC\$name.exe"
$dir = Join-Path $env:ProgramData "NiAC"
$service = "NiACSimulator"
$archive = "$dir/library-by-hand.tar.gz".Replace("\", "/") # Git Bash takes a backslash for an escape
$commands = @("setup --generate-password --updates off", "update --mode check", "backup $archive", "restore --force $archive")
$me = [Security.Principal.WindowsIdentity]::GetCurrent()
if ($me.IsSystem) { throw "this check proves nothing as SYSTEM" }

function Test-Files([string]$shell) {
    $sid = [Security.Principal.SecurityIdentifier]
    $refused = @(Get-ChildItem $dir -Recurse -Force | Where-Object {
        $acl = Get-Acl $_.FullName
        $acl.GetOwner($sid) -eq $me.User -or $acl.GetAccessRules($true, $true, $sid).IdentityReference -contains $me.User
    })
    & sc.exe start $service | Out-Null
    Start-Sleep -Seconds 5
    $state = (Get-Service $service).Status
    Write-Host "${shell}: service $state; files of the console's own account: $($refused.FullName -join ', ')"
    Stop-Service $service -ErrorAction SilentlyContinue
    return $refused.Count -eq 0 -and $state -eq "Running"
}

# Files with the profile's own permissions, which the copies must not keep.
$profileDir = Join-Path $env:SystemRoot "System32\config\systemprofile"
$old = @{
    ".niac\library\networks\kept.yaml"              = "include_path: $profileDir\.niac\library\walks`ndevices: []`n"
    "AppData\Roaming\niac\ssh-host-keys\kept.key" = "k" * 32
}
foreach ($file in $old.Keys) {
    New-Item -ItemType File -Force -Path (Join-Path $profileDir $file) -Value $old[$file] | Out-Null
}

function Test-Copy {
    $kept = Join-Path $dir "library\networks\kept.yaml"
    $want = "include_path: $($dir.Replace('\', '/'))/library\walks`ndevices: []`n"
    if (-not (Test-Path $kept) -or (Get-Content -Raw $kept) -cne $want) { throw "the saved scenario did not arrive: $kept" }
    if (-not (Test-Path (Join-Path $dir "ssh-host-keys\kept.key"))) { throw "the SSH host key did not arrive" }
    foreach ($file in $old.Keys) {
        if ((Get-Content -Raw (Join-Path $profileDir $file)) -cne $old[$file]) { throw "the old $file is not as it was" }
        Remove-Item (Join-Path $profileDir $file)
    }
    Write-Host "The files of an earlier release arrived, and the old ones stayed."
}

# The listing of a folder can show an old time for a folder in it, so each is asked itself.
function Get-DataTree {
    (Get-ChildItem -LiteralPath $dir -Recurse -Force | Sort-Object FullName | ForEach-Object {
        "$($_.FullName) $($_.Length) $([IO.File]::GetLastWriteTimeUtc($_.FullName).Ticks) $((Get-Acl -LiteralPath $_.FullName).Sddl)"
    }) -join "`n"
}

function Test-Refused([string]$case, [string[]]$arguments, [hashtable]$settings) {
    $said = Join-Path $env:RUNNER_TEMP "by-hand.txt"
    $run = Start-Process $exe (@("daemon") + $arguments) -PassThru -NoNewWindow -Environment $settings -RedirectStandardError $said
    $null = $run.Handle # or the exit code is lost
    if (-not $run.WaitForExit(30000)) { $run.Kill(); throw "${case}: $name daemon runs beside the service" }
    $text = Get-Content -Raw $said
    if ($run.ExitCode -eq 0 -or $text -notlike "*belongs to the installed service $service*Start-Service $service*") {
        throw "${case}: exit $($run.ExitCode), $text"
    }
}

# Run by hand on the service's directories, the daemon would leave files there that
# the service refuses. Without the service nothing stops it, so setup reset, which the
# MSI runs, repairs that and keeps the certificate. The service is stopped before and after.
function Test-ByHand {
    $certs = Join-Path $dir "certs"
    $certificate = Join-Path $certs "server.crt"
    $own = Join-Path $env:RUNNER_TEMP "niac-own"
    # The checks before stop the service as soon as it runs, and it makes its certificate a moment later.
    Start-Service $service
    foreach ($i in 1..60) { if (Test-Path $certificate) { break }; Start-Sleep -Milliseconds 500 }
    Stop-Service $service
    $before = Get-DataTree
    Test-Refused "no settings" @() @{}
    Test-Refused "the service's library" @("--cert-dir", $own) @{ NIAC_LIBRARY_ROOT = (Join-Path $dir "library") }
    Test-Refused "the service's run history" @("--cert-dir", $own, "--storage", (Join-Path $dir "niac.db")) @{}
    $after = Get-DataTree
    if ($after -cne $before) { Compare-Object ($before -split "`n") ($after -split "`n") -CaseSensitive | Format-Table -Wrap | Out-Host; throw "a refused start changed $dir" }
    if (Test-Path $own) { throw "a refused start made $own" }

    $served = (Get-FileHash $certificate).Hash
    foreach ($path in $certs, $certificate) {
        & icacls.exe $path /grant "*$($me.User):F" | Out-Null
        if ($LASTEXITCODE -ne 0) { throw "icacls exited $LASTEXITCODE on $path" }
    }
    Start-Service $service -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 5
    if ((Get-Service $service).Status -eq "Running") { throw "the service runs on a certificate that somebody else can change, so this proves nothing" }
    & $exe setup reset
    if ($LASTEXITCODE -ne 0) { throw "$name setup reset exited $LASTEXITCODE" }
    Start-Service $service
    Start-Sleep -Seconds 5
    if ((Get-Service $service).Status -ne "Running") { throw "the service did not start after setup reset" }
    if ((Get-FileHash $certificate).Hash -ne $served) { throw "the certificate was replaced" }
    Stop-Service $service
    Write-Host "A daemon run by hand is refused, and setup reset repairs what one left."
}

$ok = $true
foreach ($shell in "PowerShell", "Git Bash") {
    Start-Process msiexec.exe -Wait -ArgumentList "/i", "`"$Msi`"", "/qn", "/norestart", "FIREWALL=0", "TRUSTCERT=0"
    Stop-Service $service
    foreach ($command in $commands) {
        # Setup prints the generated password once; it stays out of the log.
        if ($shell -eq "PowerShell") {
            & $exe @($command.Split(" ")) *> $null
        } else {
            & "$env:ProgramFiles\Git\bin\bash.exe" -c "`"`$PROGRAMFILES/NiAC/$name.exe`" $command >/dev/null 2>&1"
        }
        if ($LASTEXITCODE -ne 0) { throw "${shell}: $name $command exited $LASTEXITCODE" }
    }
    $ok = (Test-Files $shell) -and $ok
    if ($shell -eq "PowerShell") { Test-Copy; Test-ByHand }
    Start-Process msiexec.exe -Wait -ArgumentList "/x", "`"$Msi`"", "/qn", "/norestart", "PURGE=1"
}
if (-not $ok) { throw "the service would refuse files an administrator's command left" }
exit 0
