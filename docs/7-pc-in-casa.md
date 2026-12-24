# 7. Il PC come galleria di casa

Per chi tiene il disco attaccato a un PC Windows invece che a un Raspberry. Il telefono salva le foto con l'app Immich quando è sulla Wi-Fi di casa, anche senza internet. Volti, mappa e ricerca sono quelli già calcolati con `pc/analizza.ps1` (`docs/6-analisi-su-pc.md`).

> **Dopo il passaggio al launcher** (`docs/8-launcher.md`) questa guida serve solo come storia: la galleria la gestisce `Avvia Galleria.exe` sull'HD. `analizza.ps1` allora si rifiuta di accendere o fermare Immich, e la vecchia sorveglianza si ferma da sola.

## Come funziona

- Le foto del telefono vanno sul disco, in `D:\immich\library\<persona>\anno\mese\giorno`, con il loro nome originale. Si leggono anche senza Immich.
- Database e anteprime restano sul PC, nei volumi Docker `cloud-gallery-pc_*`. Ogni notte Immich salva una copia del database in `D:\immich\backups`.
- Le vecchie foto del disco restano dove sono, in sola lettura.
- **Senza il disco Immich non parte**: in `D:\immich` mancherebbero i file `.immich`. Così nessuna foto finisce in una cartella vuota al posto del disco.
- La sorveglianza (`analizza.ps1 sorveglia`) gira di nascosto da quando si entra in Windows. Accende Immich quando il disco c'è e lo ferma quando manca. Se Docker Desktop si blocca, lo sblocca con `pc/sblocca-docker.ps1`. Scrive cosa fa in `pc/sorveglia.log`.
- Immich è raggiungibile dalle reti private, cioè la Wi-Fi di casa e Tailscale. Sulle reti pubbliche resta chiuso.
- Senza internet funziona tutto tranne lo sfondo della mappa: i punti ci sono, la cartina no.

## Installare

1. Prima l'analisi del disco: `docs/6-analisi-su-pc.md`, fino a "Analisi finita".
2. Se Windows segnala il disco da controllare: in PowerShell come amministratore, `chkdsk D: /scan`. Prima di scriverci sopra deve rispondere che non ci sono problemi.
3. `pc\analizza.ps1 casa`: crea `D:\immich`, sposta lì le cartelle delle foto caricate, apre Immich alla rete e mostra gli indirizzi.
4. In PowerShell come amministratore, una volta: `pc\casa-admin.ps1`. Chiede se la Wi-Fi è quella di casa e la segna come privata, apre la porta 2284 solo alle reti private e attiva la sorveglianza. Per annullare: `pc\casa-admin.ps1 -Togli`.
5. Sul telefono: app Immich, indirizzo `http://<indirizzo Wi-Fi del PC>:2284`, poi lo stesso account del PC. In "Backup" scegli gli album e attiva il backup in background.

`analizza.ps1 stato` mostra di nuovo gli indirizzi. Se un giorno l'app non si collega, l'indirizzo del PC è probabilmente cambiato: conviene fissarlo nel router (prenotazione DHCP).

## Da sapere

- Il PC deve essere acceso, collegato alla corrente e con l'utente entrato in Windows. A batteria va in sospensione dopo 20 minuti e il backup si ferma.
- Su iPhone il backup in background parte quando lo decide iOS. Aprire l'app Immich sulla Wi-Fi di casa lo fa partire subito.
- Prima di staccare il disco: `analizza.ps1 ferma`, poi "Rimozione sicura". Per riaccendere: `analizza.ps1 avvia`. Se lo stacchi senza fermare, la sorveglianza ferma Immich entro un minuto e lo riaccende quando torna.
- **Non cancellare dal telefono** finché le foto non sono anche su un secondo disco.
- Docker Desktop su questo PC usa WSL in modalità `mirrored`, che ha un firewall suo (Hyper-V). Windows ci ricopia da solo le proprie regole, con lo stesso nome. Con questa modalità il PC non raggiunge Immich dal proprio indirizzo Wi-Fi o Tailscale (dal PC usa `http://localhost:2284`): la prova va fatta dal telefono.
