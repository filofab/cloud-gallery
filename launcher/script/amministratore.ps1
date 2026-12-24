# Azioni del launcher di Cloud Gallery sulla rete e su Windows.
# Legge la richiesta da un file JSON e scrive l'esito in un altro: nessun parametro tra virgolette.
#   controlla-rete  dice cosa manca perché la galleria sia raggiungibile dalla rete scelta: sola lettura, senza permessi
#   rete            rende privata la rete scelta e apre la porta di Immich solo sulle reti private
#   togli-rete      toglie le regole del firewall di Cloud Gallery (le reti restano come sono)
#   togli-attivita  toglie la vecchia operazione pianificata "Cloud Gallery" (pc\analizza.ps1 sorveglia)
# Le ultime tre chiedono il permesso di Windows: il launcher le lancia dopo che la persona ha premuto il pulsante.
param([Parameter(Mandatory = $true)][string]$Richiesta)
$ErrorActionPreference = 'Stop'
$q = Get-Content -Raw -Encoding UTF8 $Richiesta | ConvertFrom-Json
$esito = [ordered]@{ azione = $q.azione; fatto = @(); manca = @(); errore = '' }
$wsl = '{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}'   # Docker Desktop gira dentro WSL: il suo firewall è questo

# Le regole della galleria nel firewall di Windows. Valgono per tipo di rete, quindi bastano una volta sola:
# ogni rete segnata come privata si aggiunge a quelle di prima.
function Regole {
    $porta = "$([int]$q.porta)"
    @{ nome = "CloudGallery-Immich-$porta"; titolo = "Cloud Gallery: Immich (porta $porta), solo reti private"
        azione = 'Allow'; profilo = 'Private'; protocollo = 'TCP'; porta = $porta; programma = 'Any' }
    # Docker Desktop di suo apre tutte le porte anche sulle reti pubbliche: qui la si chiude (il blocco vince).
    @{ nome = "CloudGallery-Blocca-$porta"; titolo = "Cloud Gallery: Immich (porta $porta) chiuso sulle reti pubbliche"
        azione = 'Block'; profilo = 'Public'; protocollo = 'TCP'; porta = $porta; programma = 'Any' }
    # galleria.local: il launcher risponde alle domande del telefono (mDNS), solo sulle reti private
    if ($q.programma) {
        @{ nome = 'CloudGallery-mDNS'; titolo = 'Cloud Gallery: nome galleria.local, solo reti private'
            azione = 'Allow'; profilo = 'Private'; protocollo = 'UDP'; porta = '5353'; programma = [string]$q.programma }
    }
}

# Confronta una regola con quella registrata in Windows. Si legge il registro perché è immediato:
# Get-NetFirewallRule con i suoi filtri richiede qualche secondo per ogni regola.
$registrate = 'HKLM:\SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters\FirewallPolicy\FirewallRules'
function Regola-Giusta($v) {
    $testo = [string](Get-ItemProperty -LiteralPath $registrate -Name $v.nome -ErrorAction SilentlyContinue).($v.nome)
    if (-not $testo) { return $false }
    $c = @{}   # v2.33|Action=Allow|Active=TRUE|Dir=In|Protocol=6|Profile=Private|LPort=2284|Name=...|
    foreach ($pezzo in $testo.Split('|')) {
        $k, $w = $pezzo.Split('=', 2)
        if ($null -ne $w) { $c[$k] = (@($c[$k], $w) | Where-Object { $_ }) -join ',' }
    }
    $protocollo = @{ TCP = '6'; UDP = '17' }[$v.protocollo]
    $programma = $(if ($c.App) { [Environment]::ExpandEnvironmentVariables($c.App) } else { 'Any' })
    return ($c.Active -eq 'TRUE' -and $c.Dir -eq 'In' -and $c.Action -eq $v.azione -and $c.Profile -eq $v.profilo -and
        $c.Protocol -eq $protocollo -and $c.LPort -eq $v.porta -and $programma -eq $v.programma)
}

function Scrivi-Regola($v) {
    $c = @{ Name = $v.nome; Enabled = 'True'; Direction = 'Inbound'; Protocol = $v.protocollo; LocalPort = $v.porta
        Program = $v.programma; Action = $v.azione; Profile = $v.profilo }
    if (Get-NetFirewallRule -Name $v.nome -ErrorAction SilentlyContinue) { $null = Set-NetFirewallRule @c -NewDisplayName $v.titolo }
    else { $null = New-NetFirewallRule @c -DisplayName $v.titolo }
}

# Con WSL in modalità mirrored le regole di Windows arrivano da sole anche nel firewall di WSL, con lo stesso nome:
# là non se ne può creare un'altra che si chiami così ("il file esiste già"). Se non arrivano, ne serve una a parte.
function Wsl-Aperto {
    foreach ($r in @(Get-NetFirewallHyperVRule -Name 'CloudGallery-*' -ErrorAction SilentlyContinue)) {
        if ("$($r.Enabled)" -eq 'True' -and "$($r.Direction)" -eq 'Inbound' -and "$($r.Action)" -eq 'Allow' -and "$($r.Profiles)" -match 'Private|Any' -and
            (@($r.LocalPorts) -contains "$([int]$q.porta)") -and ("$($r.VMCreatorId)" -eq 'Any' -or "$($r.VMCreatorId)" -eq $wsl)) { return $true }
    }
    return $false
}

function Manca {
    $profilo = Get-NetConnectionProfile -InterfaceIndex ([int]$q.indice) -ErrorAction SilentlyContinue
    if (-not $profilo) { 'la rete scelta non è più collegata' }
    elseif ("$($profilo.NetworkCategory)" -ne 'Private') { "la rete '$($profilo.Name)' non è privata" }
    foreach ($v in Regole) { if (-not (Regola-Giusta $v)) { "regola del firewall: $($v.titolo)" } }
    if ($q.mirrored -and -not (Wsl-Aperto)) { "il firewall di WSL è chiuso sulla porta $([int]$q.porta)" }
}

try {
    switch ($q.azione) {
        'controlla-rete' { $esito.manca = @(Manca) }
        'rete' {
            $profilo = Get-NetConnectionProfile -InterfaceIndex ([int]$q.indice) -ErrorAction SilentlyContinue
            if (-not $profilo) { throw 'la rete scelta non è più collegata' }
            if ("$($profilo.NetworkCategory)" -ne 'Private') {
                Set-NetConnectionProfile -InterfaceIndex ([int]$q.indice) -NetworkCategory Private
                $esito.fatto += "rete '$($profilo.Name)' resa privata"
            }
            foreach ($v in Regole) {
                if (Regola-Giusta $v) { continue }
                Scrivi-Regola $v
                $esito.fatto += "firewall: $($v.titolo)"
            }
            if ($q.mirrored -and -not (Wsl-Aperto)) {
                $porta = [int]$q.porta
                $null = New-NetFirewallHyperVRule -Name "CloudGallery-WSL-$porta" -DisplayName "Cloud Gallery: Immich (porta $porta) dentro WSL, solo reti private" `
                    -Direction Inbound -VMCreatorId $wsl -Protocol TCP -LocalPorts $porta -Action Allow -Profiles Private
                $esito.fatto += "firewall di WSL: porta $porta aperta solo sulle reti private"
            }
            # si rilegge tutto: Windows può metterci un attimo a registrare una regola
            for ($i = 0; $i -lt 10; $i++) { $esito.manca = @(Manca); if (-not $esito.manca.Count) { break }; Start-Sleep -Milliseconds 500 }
            if ($esito.manca.Count) { throw "non tutto è a posto: $($esito.manca -join '; ')" }
        }
        'togli-rete' {
            Get-NetFirewallRule -Name 'CloudGallery-*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
            Get-NetFirewallHyperVRule -Name 'CloudGallery-*' -ErrorAction SilentlyContinue | Where-Object { "$($_.VMCreatorId)" -eq $wsl } | Remove-NetFirewallHyperVRule
            $esito.fatto += 'regole del firewall di Cloud Gallery tolte'
        }
        'togli-attivita' {
            $t = Get-ScheduledTask -TaskName 'Cloud Gallery' -ErrorAction SilentlyContinue
            if (-not $t) { $esito.fatto += 'nessuna vecchia operazione pianificata' }
            elseif ((@($t.Actions | ForEach-Object { $_.Arguments }) -join ' ') -notmatch 'analizza\.ps1') {
                throw "l'operazione 'Cloud Gallery' non è quella di analizza.ps1: la lascio stare"
            } else {
                Stop-ScheduledTask -TaskName 'Cloud Gallery' -ErrorAction SilentlyContinue
                Unregister-ScheduledTask -TaskName 'Cloud Gallery' -Confirm:$false
                # ferma anche la sorveglianza vecchia ancora accesa
                Get-CimInstance Win32_Process -Filter "Name='powershell.exe'" |
                    Where-Object { $_.CommandLine -match 'analizza\.ps1.+sorveglia' } |
                    ForEach-Object { Stop-Process -Id $_.ProcessId -Force }
                $esito.fatto += "vecchia operazione 'Cloud Gallery' tolta"
            }
        }
        default { throw "azione sconosciuta: $($q.azione)" }
    }
} catch { $esito.errore = $_.Exception.Message }

[IO.File]::WriteAllText($q.esito, ($esito | ConvertTo-Json -Depth 4 -Compress), (New-Object Text.UTF8Encoding $false))
