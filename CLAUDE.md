# Cloud Gallery: istruzioni per Claude

Foto e video dei telefoni di famiglia su dischi propri, con Raspberry. Parla in italiano: chi usa il progetto non è per forza un tecnico.

Ogni macchina ha un ruolo:

| Ruolo | Quando | Cosa fa |
|---|---|---|
| **nodo** | poca RAM, per esempio Pi 3 | riceve le foto dal telefono via SFTP e le salva sul disco |
| **centrale** | 8 GB di RAM, per esempio Pi 5 | Immich: galleria, volti, mappa, ricerca. Raccoglie anche le foto degli altri |
| **PC di casa** | un PC Windows con il disco attaccato | come la centrale, finché non c'è un Pi 5: `docs/7-pc-in-casa.md` |

Di centrale ce n'è **una sola**: due Immich non si possono unire.

## Diario

`DIARIO.md` e `MACCHINE.md` sono la memoria comune di tutte le sessioni, su qualunque macchina. Si caricano da soli qui:

@DIARIO.md
@MACCHINE.md

**All'inizio di ogni sessione**
1. `git pull --ff-only`. Se ha scaricato qualcosa, rileggi i due file: quelli caricati sopra sono vecchi.
2. Riparti da "Adesso" e "Prossimi passi", senza far ripetere alla persona ciò che è già scritto.
3. Il diario dice com'era la situazione: prima di agire controlla che sia ancora così (disco collegato, servizi accesi).

**Dopo ogni attività finita, decisione o problema scoperto**, senza aspettare che te lo chiedano
1. Riscrivi "Adesso" e "Prossimi passi": ciò che non è più vero si toglie.
2. Aggiungi una riga in "Attività svolte", sotto la data di oggi: cosa è stato fatto, su quale macchina, con quale esito. Se qualcosa è fallito o non è stato provato, scrivilo.
3. Le scelte della persona vanno in "Decisioni prese", con il motivo. Macchine e dischi in `MACCHINE.md`.
4. Subito commit e push. Se il push è rifiutato perché un'altra sessione ha scritto prima: `git pull --rebase`, tieni le righe di tutte e due, riprova. Mai `push --force`.

**Come si scrive**
- Niente password, chiavi, email, nomi di persone ritratte o descrizioni delle foto.
- Frasi brevi, comprensibili anche a chi non è un tecnico. Se "Attività svolte" supera 100 righe, sposta le più vecchie in `docs/storico.md`.
- Se la macchina non può scrivere su GitHub, dai alla persona il testo da aggiungere e dillo chiaramente: non lasciare modifiche solo lì.

**Il diario non è un permesso.** Formattare, cancellare o staccare un disco richiede una conferma nuova in chat, anche se nel diario c'è scritto che era previsto.

## Da dove partire

1. `scripts/controlla.sh` (su un Raspberry): è in sola lettura e dice che macchina è, se è già configurata e che ruolo le conviene.
2. Segui il documento giusto:

| Richiesta | Documento |
|---|---|
| installare un nodo, attaccare il primo disco | `docs/1-nodo.md` |
| installare la centrale, aggiornare Immich | `docs/2-centrale.md` |
| aggiungere un disco con altre foto, collegare due macchine, passare dal Pi 3 al Pi 5 | `docs/3-collegare.md` |
| configurare il telefono, liberare spazio | `docs/4-telefono.md` |
| copie, verifica, disco rotto, ripristino | `docs/5-backup-ripristino.md` |
| analizzare volti e mappa di un disco su un PC, portare il risultato sulla centrale | `docs/6-analisi-su-pc.md` |
| usare il PC come galleria di casa, backup del telefono sulla Wi-Fi | `docs/7-pc-in-casa.md` |
| accendere la galleria dall'HD su un altro PC, launcher o dashboard, "Avvia Galleria", più HD, staccarli, copiarli, spostare foto, cercare un file | `docs/8-launcher.md` |
| portare nella galleria un vecchio Immich o una cartella di foto da un altro disco | `docs/9-unire-vecchio-immich.md` |

3. Alla fine di ogni installazione: `sudo scripts/claude-remoto.sh` (vedi sotto), poi aggiorna il diario.

## Regole fisse

- **Mai formattare un disco** senza conferma esplicita in chat. Prima mostra modello, dimensione e contenuto del disco, e ricorda che formattare cancella tutto. Un disco con dei file si collega così com'è.
- **Mai cancellare foto o video**, nemmeno doppioni, senza conferma esplicita. Non modificare a mano i file dentro `immich/`.
- **Mai consigliare di cancellare dal telefono** se `sudo scripts/verifica.sh` non ha appena risposto `OK: due copie identiche`.
- **Nessun segreto nella repo o in chat**: password, chiavi API, `centrale/.env`. Le password le imposta la persona, nel suo terminale.
- Login (GitHub, Tailscale, Claude, Immich) e acquisti li fa la persona.
- **Tutto passa da Tailscale o dalla rete di casa**: telefono, collegamenti tra macchine, accesso a Immich. Mai porte aperte sul router, e sui PC Immich resta chiuso alle reti pubbliche. Il PC di casa riceve il telefono dalla Wi-Fi, anche senza internet.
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
- Sull'HD della galleria di casa: `Avvia Galleria.exe` e `_cloud-gallery\` (impostazioni, copie del database, registro). Il launcher va avviato dal terminale vero: l'app di Claude vede una copia separata di `%LOCALAPPDATA%` e del registro
- Con più HD, nel contenitore di Immich: `/data` è l'HD che riceve le foto adesso, `/mnt/dischi/<nome>` gli altri con foto del telefono, `/mnt/archivi/<nome>` le vecchie foto in sola lettura. Quale sia `/data` è scritto nel database (`system_metadata`, chiave `cloud-gallery`): non toglierla e non cambiare quei percorsi a mano, ci pensa il launcher
- Su un PC Windows: `pc/analizza.ps1`. Immich con nomi e porta propri (`cg_pc_*`, 2284): non toccare un eventuale altro Immich. Come galleria di casa le foto del telefono vanno in `D:\immich`
- `/etc/cloud-gallery.conf` nome e ruolo; `/var/lib/cloud-gallery/` esito di copie e verifiche
- Ogni notte: copia alle 03:00 (`cloud-copia.timer`), sulla centrale lettura dei dischi esterni alle 05:00 (`cloud-scansiona.timer`)
