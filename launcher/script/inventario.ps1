# Inventario del PC per il launcher di Cloud Gallery: sola lettura, non cambia nulla.
# Scrive un JSON nel file indicato da -Uscita (UTF-8 senza BOM). Con -SoloReti dice solo a quali reti è collegato: è molto più veloce.
param([string]$Disco = '', [switch]$SoloReti, [Parameter(Mandatory = $true)][string]$Uscita)
$ErrorActionPreference = 'SilentlyContinue'
$r = [ordered]@{}

$wslconfig = Join-Path $env:USERPROFILE '.wslconfig'
$r.wslMirrored = [bool]((Test-Path $wslconfig) -and ((Get-Content $wslconfig -Raw) -match '(?im)^\s*networkingMode\s*=\s*mirrored'))
$r.reti = @(Get-NetConnectionProfile | ForEach-Object {
        $ip = @(Get-NetIPAddress -InterfaceIndex $_.InterfaceIndex -AddressFamily IPv4 |
                Where-Object { $_.PrefixOrigin -ne 'WellKnown' -and $_.IPAddress -notlike '169.254.*' } | ForEach-Object { [string]$_.IPAddress })
        [ordered]@{ nome = [string]$_.Name; interfaccia = [string]$_.InterfaceAlias; indice = [int]$_.InterfaceIndex
            categoria = [string]$_.NetworkCategory; ipv4 = $ip; internet = [string]$_.IPv4Connectivity }
    })
if ($SoloReti) {
    [IO.File]::WriteAllText($Uscita, ($r | ConvertTo-Json -Depth 5 -Compress), (New-Object Text.UTF8Encoding $false))
    exit
}

$os = Get-CimInstance Win32_OperatingSystem
$r.sistema = [string]$os.Caption
$r.versione = [string]$os.Version
$r.build = [string]$os.BuildNumber
$r.arch = [string]$env:PROCESSOR_ARCHITECTURE
$cs = Get-CimInstance Win32_ComputerSystem
$r.ram = [int64]$cs.TotalPhysicalMemory
$r.hypervisor = [bool]$cs.HypervisorPresent
$cpu = Get-CimInstance Win32_Processor | Select-Object -First 1
$r.processore = [string]$cpu.Name
$r.virtFirmware = [bool]$cpu.VirtualizationFirmwareEnabled
$r.batteria = [bool](Get-CimInstance Win32_Battery)

# Sospensione con il PC alla corrente: secondi, 0 = mai. Letta dal piano attivo, senza dipendere dalla lingua.
$r.sospensioneAC = -1
# il piano attivo da powercfg (Win32_PowerPlan a volte è negato agli utenti normali)
$guid = [regex]::Match([string](& powercfg.exe /getactivescheme), '[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}').Value
if ($guid) {
    $idx = Get-CimInstance -Namespace root\cimv2\power -ClassName Win32_PowerSettingDataIndex |
        Where-Object { $_.InstanceID -like "*{$guid}\AC\{29f6c1db-86da-48c5-9fdb-f2b67b1f44da}" } | Select-Object -First 1
    if ($idx) { $r.sospensioneAC = [int]$idx.SettingIndexValue }
    else {
        # ultime due cifre esadecimali della risposta: prima alla corrente, poi a batteria
        $hex = [regex]::Matches([string](& powercfg.exe /query $guid SUB_SLEEP STANDBYIDLE), '0x([0-9a-fA-F]{8})')
        if ($hex.Count -ge 2) { $r.sospensioneAC = [Convert]::ToInt32($hex[$hex.Count - 2].Groups[1].Value, 16) }
    }
}

$sys = Get-Volume -DriveLetter ($env:SystemDrive.Substring(0, 1))
$r.liberoSistema = [int64]$sys.SizeRemaining
$r.nvidia = [bool](Get-CimInstance Win32_VideoController | Where-Object { $_.Name -match 'NVIDIA' })

if ($Disco) {
    $lettera = $Disco.Substring(0, 1)
    $v = Get-Volume -DriveLetter $lettera
    $d = [ordered]@{ etichetta = [string]$v.FileSystemLabel; fs = [string]$v.FileSystem; totale = [int64]$v.Size; libero = [int64]$v.SizeRemaining
        salute = [string]$v.HealthStatus; stato = [string](@($v.OperationalStatus) -join ', ') }
    $p = Get-Partition -DriveLetter $lettera
    if ($p) {
        $dk = Get-Disk -Number $p.DiskNumber
        $d.modello = [string]$dk.FriendlyName; $d.bus = [string]$dk.BusType; $d.saluteFisica = [string]$dk.HealthStatus
        $dd = Get-CimInstance Win32_DiskDrive -Filter "Index=$($p.DiskNumber)"
        $d.pnp = [string]$dd.PNPDeviceID
        try {
            $c = Get-PhysicalDisk | Where-Object { $_.DeviceId -eq [string]$p.DiskNumber } | Get-StorageReliabilityCounter -ErrorAction Stop
            if ($c) { $d.affidabilita = [ordered]@{ temperatura = [int]$c.Temperature; erroriLettura = [int64]$c.ReadErrorsUncorrected
                    erroriScrittura = [int64]$c.WriteErrorsUncorrected; oreAccensione = [int64]$c.PowerOnHours } }
        } catch { }
    }
    $r.disco = $d
}

$r.regoleHyperV = @(Get-NetFirewallHyperVRule -Name 'CloudGallery-*' | ForEach-Object {
        [ordered]@{ nome = [string]$_.Name; abilitata = [string]$_.Enabled; profili = [string]$_.Profiles; porte = [string](@($_.LocalPorts) -join ',') } })
$r.regoleFirewall = @(Get-NetFirewallRule -Name 'CloudGallery-*' | ForEach-Object {
        $f = $_ | Get-NetFirewallPortFilter
        [ordered]@{ nome = [string]$_.Name; abilitata = [string]$_.Enabled; profili = [string]$_.Profile; porte = [string](@($f.LocalPort) -join ',') } })
$t = Get-ScheduledTask -TaskName 'Cloud Gallery'
if ($t) { $r.vecchiaAttivita = [string](@($t.Actions | ForEach-Object { "$($_.Execute) $($_.Arguments)" }) -join '; ') }

[IO.File]::WriteAllText($Uscita, ($r | ConvertTo-Json -Depth 6 -Compress), (New-Object Text.UTF8Encoding $false))
