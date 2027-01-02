param(
    [string]$Server,
    [string]$Name,
    [string]$RegistrationKey,
    [string]$InstallDir = "C:\Konnect",
    [string]$AgentExe,
    [switch]$Uninstall
)

$ErrorActionPreference = "Stop"

$runKey = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
$runName = "KonnectAgent"
$exe = Join-Path $InstallDir "konnect-agent.exe"
$launcher = Join-Path $InstallDir "start-agent.vbs"
$log = Join-Path $env:APPDATA "konnect\agent.log"

function Stop-Agent {
    Get-Process -Name konnect-agent -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
    Start-Sleep -Seconds 1
}

if ($Uninstall) {
    Stop-Agent
    Remove-ItemProperty -Path $runKey -Name $runName -ErrorAction SilentlyContinue
    Remove-Item $launcher -ErrorAction SilentlyContinue
    Write-Host ""
    Write-Host "The hidden agent was stopped and will no longer start when you sign in."
    Write-Host "Your saved login ($env:APPDATA\konnect\agent.json) and $exe were left in place."
    return
}

if (-not $Server) {
    $Server = Read-Host "Server address (for example https://my-server.onrender.com)"
}
$Server = $Server.Trim()
if (-not $Server) {
    throw "A server address is required."
}

if (-not $Name) {
    $suggested = ($env:COMPUTERNAME.ToLower() -replace '[^a-z0-9._-]', '-').Trim('-._')
    if ($suggested.Length -lt 3) {
        $suggested = "my-pc"
    }
    $Name = Read-Host "PC name you will sign in with on the phone [$suggested]"
    if (-not $Name) {
        $Name = $suggested
    }
}
$Name = $Name.Trim().ToLower()

if (-not $PSBoundParameters.ContainsKey("RegistrationKey")) {
    $RegistrationKey = Read-Host "Registration key (press Enter if your server has none)"
}
$RegistrationKey = "$RegistrationKey".Trim()

New-Item -ItemType Directory -Path $InstallDir -Force | Out-Null
New-Item -ItemType Directory -Path (Split-Path $log -Parent) -Force | Out-Null
Stop-Agent

if ($AgentExe) {
    if (-not (Test-Path $AgentExe)) {
        throw "Agent file not found: $AgentExe"
    }
    Copy-Item $AgentExe $exe -Force
}
else {
    $repo = Split-Path $PSScriptRoot -Parent
    $haveSource = Test-Path (Join-Path $repo "cmd\agent")
    $haveGo = Get-Command go -ErrorAction SilentlyContinue
    if (-not ($haveSource -and $haveGo)) {
        throw "Could not build the agent. Install Go and run this script from the project's scripts folder, or pass -AgentExe with a prebuilt konnect-agent.exe."
    }

    Write-Host "Building the agent..."
    Push-Location $repo
    try {
        & go build -o $exe ./cmd/agent
        if ($LASTEXITCODE -ne 0) {
            throw "The build failed. Fix the errors above and run the script again."
        }
    }
    finally {
        Pop-Location
    }
}

$registerArgs = @("-server", $Server, "-name", $Name, "-register-only")
if ($RegistrationKey) {
    $registerArgs += @("-registration-key", $RegistrationKey)
}

Write-Host ""
Write-Host "Registering this PC. If it asks, choose a password (8 to 72 characters)."
Write-Host "Nothing shows while you type the password, which is normal."
& $exe @registerArgs
if ($LASTEXITCODE -ne 0) {
    throw "Registration failed. Read the message above, fix the cause and run the script again."
}

$command = '"' + $exe + '" -server "' + $Server + '" -name "' + $Name + '"'
if ($RegistrationKey) {
    $command += ' -registration-key "' + $RegistrationKey + '"'
}
$command += ' -logfile "' + $log + '"'

$vbs = 'CreateObject("Wscript.Shell").Run "' + $command.Replace('"', '""') + '", 0, False'
Set-Content -Path $launcher -Value $vbs -Encoding ASCII
Set-ItemProperty -Path $runKey -Name $runName -Value ('wscript.exe "' + $launcher + '"')

$before = 0
if (Test-Path $log) {
    $before = (Get-Item $log).Length
}

Write-Host ""
Write-Host "Starting the hidden agent..."
Start-Process -FilePath "wscript.exe" -ArgumentList ('"' + $launcher + '"')

$connected = $false
for ($i = 0; $i -lt 40; $i++) {
    Start-Sleep -Seconds 1
    if (-not (Test-Path $log)) {
        continue
    }
    $text = Get-Content $log -Raw -ErrorAction SilentlyContinue
    if (-not $text) {
        continue
    }
    if ($text.Length -ge $before) {
        $fresh = $text.Substring($before)
    }
    else {
        $fresh = $text
    }
    if ($fresh -match "connected to relay") {
        $connected = $true
        break
    }
}

Write-Host ""
if ($connected) {
    Write-Host "Done. The agent now runs hidden and starts every time you sign in to Windows."
    Write-Host ""
    Write-Host "On the phone, sign in with:"
    Write-Host "  PC name:   $Name"
    Write-Host "  Password:  the one you chose"
    Write-Host "  Server:    $Server  (set it in the app menu under Server if it is not the default)"
    Write-Host ""
    Write-Host "The PC must be on, signed in, awake and not locked for the phone to reach it."
}
else {
    Write-Host "The agent did not report that it connected."
    if (Test-Path $log) {
        Write-Host "Last lines of the log ($log):"
        Get-Content $log -Tail 10
    }
    Write-Host ""
    Write-Host "To see the error on screen, run the agent in a visible window:"
    Write-Host "  & `"$exe`" -server `"$Server`" -name `"$Name`""
    exit 1
}