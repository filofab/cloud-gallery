# Modello, tipo e salute dei dischi collegati, per il launcher di Cloud Gallery: sola lettura, non cambia nulla.
# Scrive un JSON nel file indicato da -Uscita (UTF-8 senza BOM): un elemento per ogni lettera.
param([Parameter(Mandatory = $true)][string]$Uscita)
$ErrorActionPreference = 'SilentlyContinue'
$pnp = @{}; Get-CimInstance Win32_DiskDrive | ForEach-Object { $pnp[[int]$_.Index] = [string]$_.PNPDeviceID }
$tipo = @{}; Get-PhysicalDisk | ForEach-Object { $tipo[[string]$_.DeviceId] = [string]$_.MediaType }
$dischi = @{}; Get-Disk | ForEach-Object { $dischi[[int]$_.Number] = $_ }
$volumi = @{}; Get-Volume | Where-Object DriveLetter | ForEach-Object { $volumi[[string]$_.DriveLetter] = $_ }
$r = @(Get-Partition | Where-Object { $_.DriveLetter -and [int]$_.DriveLetter -ne 0 } | ForEach-Object {
        $l = [string]$_.DriveLetter; $n = [int]$_.DiskNumber; $k = $dischi[$n]; $v = $volumi[$l]
        [ordered]@{
            lettera = $l; numero = $n; grandezza = [int64]$k.Size; modello = ([string]$k.FriendlyName).Trim(); tipo = [string]$tipo["$n"]
            attacco = [string]$k.BusType; avvio = [bool]($k.IsBoot -or $k.IsSystem); fisica = [string]$k.HealthStatus
            salute = [string]$v.HealthStatus; stato = [string](@($v.OperationalStatus) -join ', '); pnp = [string]$pnp[$n]
        }
    })
[IO.File]::WriteAllText($Uscita, (ConvertTo-Json -InputObject $r -Depth 4 -Compress), (New-Object Text.UTF8Encoding $false))
