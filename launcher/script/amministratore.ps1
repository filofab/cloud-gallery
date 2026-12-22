# Azioni del launcher di Cloud Gallery che chiedono il permesso di Windows.
# Le lancia il launcher, dopo che la persona ha premuto il pulsante e ha detto sì alla finestra di Windows.
# Legge la richiesta da un file JSON e scrive l'esito in un altro: nessun parametro tra virgolette.
#   rete            rende privata la rete di casa scelta e apre la porta di Immich solo sulle reti private
#   togli-rete      toglie le regole del firewall di Cloud Gallery (la rete resta com'è)
#   togli-attivita  toglie la vecchia operazione pianificata "Cloud Gallery" (pc\analizza.ps1 sorveglia)
param([Parameter(Mandatory = $true)][string]$Richiesta)
$ErrorActionPreference = 'Stop'
$q = Get-Content -Raw -Encoding UTF8 $Richiesta | ConvertFrom-Json
$esito = [ordered]@{ azione = $q.azione; fatto = @(); errore = '' }
$wsl = '{40E0AC32-46A5-438A-A0B2-2B479E8F2E90}'   # Docker Desktop gira dentro WSL: il suo firewall è questo

try {
    switch ($q.azione) {
        'rete' {
            $porta = [int]$q.porta
            $nome = "CloudGallery-Immich-$porta"
            $profilo = Get-NetConnectionProfile -InterfaceIndex ([int]$q.indice)
            if (-not $profilo) { throw "la rete scelta non è più collegata" }
            if ($profilo.NetworkCategory -ne 'Private') {
                Set-NetConnectionProfile -InterfaceIndex ([int]$q.indice) -NetworkCategory Private
                $esito.fatto += "rete '$($profilo.Name)' resa privata"
            } else { $esito.fatto += "rete '$($profilo.Name)' già privata" }
            if ($q.mirrored) {
                Remove-NetFirewallHyperVRule -Name $nome -ErrorAction SilentlyContinue
                $null = New-NetFirewallHyperVRule -Name $nome -DisplayName "Cloud Gallery: Immich (porta $porta), solo reti private" `
                    -Direction Inbound -VMCreatorId $wsl -Protocol TCP -LocalPorts $porta -Action Allow -Profiles Private
                $esito.fatto += "firewall di WSL: porta $porta aperta solo sulle reti private"
            }
            Remove-NetFirewallRule -Name $nome -ErrorAction SilentlyContinue
            $null = New-NetFirewallRule -Name $nome -DisplayName "Cloud Gallery: Immich (porta $porta), solo reti private" `
                -Direction Inbound -Protocol TCP -LocalPort $porta -Action Allow -Profile Private
            # Docker Desktop di suo apre tutte le porte anche sulle reti pubbliche: qui la si chiude (il blocco vince).
            Remove-NetFirewallRule -Name "CloudGallery-Blocca-$porta" -ErrorAction SilentlyContinue
            $null = New-NetFirewallRule -Name "CloudGallery-Blocca-$porta" -DisplayName "Cloud Gallery: Immich (porta $porta) chiuso sulle reti pubbliche" `
                -Direction Inbound -Protocol TCP -LocalPort $porta -Action Block -Profile Public
            $esito.fatto += "firewall di Windows: porta $porta aperta solo sulle reti private, chiusa sulle pubbliche"
            if ($q.programma) {
                # galleria.local: il launcher risponde alle domande del telefono (mDNS), solo sulle reti private
                Remove-NetFirewallRule -Name 'CloudGallery-mDNS' -ErrorAction SilentlyContinue
                $null = New-NetFirewallRule -Name 'CloudGallery-mDNS' -DisplayName 'Cloud Gallery: nome galleria.local, solo reti private' `
                    -Direction Inbound -Program ([string]$q.programma) -Protocol UDP -LocalPort 5353 -Action Allow -Profile Private
                $esito.fatto += 'nome galleria.local permesso sulle reti private'
            }
        }
        'togli-rete' {
            Get-NetFirewallHyperVRule -Name 'CloudGallery-*' -ErrorAction SilentlyContinue | Remove-NetFirewallHyperVRule
            Get-NetFirewallRule -Name 'CloudGallery-*' -ErrorAction SilentlyContinue | Remove-NetFirewallRule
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
