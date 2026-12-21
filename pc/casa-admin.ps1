#Requires -RunAsAdministrator
# Da lanciare una volta, in PowerShell aperto come amministratore, dopo "analizza.ps1 casa".
# Fa tre cose, e le spiega mentre le fa:
#   1. segna la rete Wi-Fi di casa come "privata" (lo chiede prima)
#   2. lascia entrare il telefono su Immich (porta 2284) solo dalle reti private: casa e Tailscale
#   3. avvia la sorveglianza a ogni accesso a Windows: Immich parte da solo quando c'è il disco
#
#   casa-admin.ps1          prepara
#   casa-admin.ps1 -Togli   toglie regola e avvio automatico
param([switch]$Togli)
$ErrorActionPreference = 'Stop'
$compito = 'Cloud Gallery'
$regola = 'CloudGallery-Immich-2284'
$wsl = '{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}'   # Docker Desktop gira dentro WSL: il suo firewall è questo

if ($Togli) {
    Unregister-ScheduledTask -TaskName $compito -Confirm:$false -ErrorAction SilentlyContinue
    Remove-NetFirewallHyperVRule -Name $regola -ErrorAction SilentlyContinue
    Write-Host 'Tolti avvio automatico e regola del firewall. La rete resta com''era.'
    exit 0
}

Write-Host "`n1. Rete di casa" -ForegroundColor Cyan
$reti = Get-NetConnectionProfile | Where-Object { $_.InterfaceAlias -notmatch 'Tailscale|vEthernet|Loopback' }
foreach ($r in $reti) {
    if ($r.NetworkCategory -eq 'Private') { Write-Host "   '$($r.Name)' è già privata."; continue }
    $si = Read-Host "   '$($r.Name)' ($($r.InterfaceAlias)) è la rete di casa tua? Diventa privata: il telefono potrà raggiungere il PC. (s/n)"
    if ($si -match '^[sS]') { Set-NetConnectionProfile -InterfaceIndex $r.InterfaceIndex -NetworkCategory Private; Write-Host '   Fatto.' }
    else { Write-Host '   Lasciata pubblica: da questa rete Immich non sarà raggiungibile.' }
}

Write-Host "`n2. Firewall: Immich raggiungibile solo dalle reti private" -ForegroundColor Cyan
Remove-NetFirewallHyperVRule -Name $regola -ErrorAction SilentlyContinue
$null = New-NetFirewallHyperVRule -Name $regola -DisplayName 'Cloud Gallery: Immich (porta 2284), solo reti private' `
    -Direction Inbound -VMCreatorId $wsl -Protocol TCP -LocalPorts 2284 -Action Allow -Profiles Private
Write-Host '   Fatto. Sulle reti pubbliche (bar, hotel) resta chiuso.'

Write-Host "`n3. Avvio automatico" -ForegroundColor Cyan
$utente = "$env:USERDOMAIN\$env:USERNAME"
$script = Join-Path $PSScriptRoot 'analizza.ps1'
$azione = New-ScheduledTaskAction -Execute 'powershell.exe' -Argument "-NoProfile -WindowStyle Hidden -ExecutionPolicy Bypass -File `"$script`" sorveglia"
$quando = New-ScheduledTaskTrigger -AtLogOn -User $utente
$chi = New-ScheduledTaskPrincipal -UserId $utente -LogonType Interactive -RunLevel Limited
$come = New-ScheduledTaskSettingsSet -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit ([TimeSpan]::Zero) -MultipleInstances IgnoreNew -StartWhenAvailable
$null = Register-ScheduledTask -TaskName $compito -Action $azione -Trigger $quando -Principal $chi -Settings $come `
    -Description 'Tiene acceso Immich di Cloud Gallery quando il disco è collegato (pc\analizza.ps1 sorveglia)' -Force
Start-ScheduledTask -TaskName $compito
Write-Host "   Fatto: a ogni accesso di $utente. Cosa succede: pc\sorveglia.log"
Write-Host "`nPronto. Ricorda: il PC deve restare acceso e collegato alla corrente perché il telefono possa salvare le foto." -ForegroundColor Green
