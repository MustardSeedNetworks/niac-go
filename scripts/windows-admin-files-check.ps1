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
$commands = @("setup --generate-password --updates off", "update --mode check")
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
    if ($shell -eq "PowerShell") { Test-Copy }
    Start-Process msiexec.exe -Wait -ArgumentList "/x", "`"$Msi`"", "/qn", "/norestart", "PURGE=1"
}
if (-not $ok) { throw "the service would refuse files an administrator's command left" }
exit 0
