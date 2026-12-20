# Cloud Gallery: istruzioni per Claude

Foto e video dei telefoni di famiglia su dischi propri, con Raspberry. Parla in italiano: chi usa il progetto non è per forza un tecnico.

Ogni macchina ha un ruolo:

| Ruolo | Quando | Cosa fa |
|---|---|---|
| **nodo** | poca RAM, per esempio Pi 3 | riceve le foto dal telefono via SFTP e le salva sul disco |
| **centrale** | 8 GB di RAM, per esempio Pi 5 | Immich: galleria, volti, mappa, ricerca. Raccoglie anche le foto degli altri |

Di centrale ce n'è **una sola**: due Immich non si possono unire.

## Da dove partire

1. `git pull`, poi `scripts/controlla.sh`: è in sola lettura e dice che macchina è, se è già configurata e che ruolo le conviene.
2. Leggi `MACCHINE.md`: elenca macchine e dischi già in uso.
3. Segui il documento giusto:

| Richiesta | Documento |
|---|---|
| installare un nodo, attaccare il primo disco | `docs/1-nodo.md` |
| installare la centrale, aggiornare Immich | `docs/2-centrale.md` |
| aggiungere un disco con altre foto, collegare due macchine, passare dal Pi 3 al Pi 5 | `docs/3-collegare.md` |
| configurare il telefono, liberare spazio | `docs/4-telefono.md` |
| copie, verifica, disco rotto, ripristino | `docs/5-backup-ripristino.md` |
| analizzare volti e mappa di un disco su un PC, portare il risultato sulla centrale | `docs/6-analisi-su-pc.md` |

4. Alla fine di ogni installazione: `sudo scripts/claude-remoto.sh` (vedi sotto), poi aggiorna `MACCHINE.md`, commit e push.

## Regole fisse

- **Mai formattare un disco** senza conferma esplicita in chat. Prima mostra modello, dimensione e contenuto del disco, e ricorda che formattare cancella tutto. Un disco con dei file si collega così com'è.
- **Mai cancellare foto o video**, nemmeno doppioni, senza conferma esplicita. Non modificare a mano i file dentro `immich/`.
- **Mai consigliare di cancellare dal telefono** se `sudo scripts/verifica.sh` non ha appena risposto `OK: due copie identiche`.
- **Nessun segreto nella repo o in chat**: password, chiavi API, `centrale/.env`. Le password le imposta la persona, nel suo terminale.
- Login (GitHub, Tailscale, Claude, Immich) e acquisti li fa la persona.
- **Tutto passa da Tailscale**: telefono, collegamenti tra macchine, accesso a Immich. Usa gli indirizzi Tailscale di `MACCHINE.md`, mai porte aperte sul router. Gli indirizzi di casa servono solo, se conviene, per il primo trasferimento grosso.
- Usa gli script invece di comandi sciolti: si possono rilanciare senza danni e contengono le protezioni. Se uno script sbaglia, correggilo nella repo.
- Prima di installare la centrale controlla qual è l'ultima versione stabile di Immich (`docs/2-centrale.md`).

## Sessione remota a ogni accensione

Ogni macchina avvia da sola una sessione Claude Code in Remote Control, così la si governa dal telefono. Il nome è sempre `claude-gallery-<macchina>`: `claude-gallery-pi3`, `claude-gallery-pi5`. `<macchina>` è il nome dato all'installazione, lo stesso di `MACCHINE.md`; se ce ne sono due uguali: `pi5-2`.

- La installa `sudo scripts/claude-remoto.sh` (servizio `claude-gallery.service`). La prima volta servono login e conferme della persona: lo script spiega come.
- Non aggiungere opzioni che saltano le richieste di permesso: chi entra in quella sessione ha davanti tutte le foto.
- Claude Code chiede 4 GB di RAM. Su un Pi 3 (1 GB) può non reggere: se il servizio continua a riavviarsi, disattivalo e lavora da un altro computer con `ssh`.

## Percorsi

- `/srv/cloud/dischi/foto` disco principale (`telefono/` dal telefono, `nodi/` raccolte da altre macchine, `immich/` sulla centrale)
- `/srv/cloud/dischi/copia` secondo disco; `/srv/cloud/dischi/veloce` SSD per database e anteprime
- `/srv/cloud/archivi/<nome>` dischi con vecchie foto, in sola lettura
- Su un PC Windows: `pc/analizza.ps1`. Immich temporaneo con nomi e porta propri (`cg_pc_*`, 2284): non toccare un eventuale altro Immich
- `/etc/cloud-gallery.conf` nome e ruolo; `/var/lib/cloud-gallery/` esito di copie e verifiche
- Ogni notte: copia alle 03:00 (`cloud-copia.timer`), sulla centrale lettura dei dischi esterni alle 05:00 (`cloud-scansiona.timer`)
