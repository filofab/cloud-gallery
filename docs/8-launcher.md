# 8. Il launcher sull'HD

Un file sull'HD che accende la galleria su qualunque PC: doppio clic, e il telefono riprende il backup appena è sulla stessa rete. È pensato per chi non è un tecnico: spiega ogni passo, controlla prima di cambiare qualcosa e chiede il permesso di Windows quando serve.

Il programma è in `launcher/`: un solo file per Windows e uno per Linux, senza installare nulla.

## Come si usa

1. Collega l'HD e fai doppio clic su **`Avvia Galleria.exe`** (su Linux `Avvia Galleria (Linux)`).
2. Si apre una pagina nel browser, visibile solo da quel PC, con questi passi.

| Passo | Cosa fa |
|---|---|
| **Controlli** | Guarda sistema, memoria, Docker, spazio, batteria, sospensione e salute dell'HD, senza cambiare nulla. Ogni voce è verde, gialla o rossa, con una spiegazione. Se Windows segna l'HD come da controllare si ferma e spiega `chkdsk`. |
| **Reti di casa** | Mostra la rete a cui è collegato il PC e la autorizza. Puoi autorizzarne più di una: quelle di prima restano valide. Una rete autorizzata diventa privata per Windows, che se serve chiede il permesso. La galleria si apre solo lì e annuncia l'indirizzo `galleria.local`. Sulle reti pubbliche resta chiusa. |
| **Cartelle** | Dove vanno le foto del telefono (di solito `immich` sull'HD) e quali cartelle dell'HD mostrare in galleria. Se togli una cartella già in galleria, avvisa: Immich mette quelle foto nel cestino. I file sull'HD non vengono toccati. |
| **Anteprima** | Spazio occupato da foto, video e altri file, e una linea del tempo. Scegli inizio e fine trascinando la barra in basso. Le colonne passano da giorni a mesi ad anni secondo il periodo. Un clic su una colonna ingrandisce quel periodo. |
| **Avvio** | Accende Immich e aspetta che risponda. |
| **Telefono** | QR per scaricare l'app (App Store e Google Play), QR per provare la rete, l'indirizzo da scrivere nell'app, cosa mettere se usi più di una Wi-Fi e i passi per iPhone e Android. |
| **Pannello** | Per le volte successive: accendi o spegni, **Stacca in sicurezza**, copia del database, avvio automatico su quel PC. Avvisa se il PC è su una rete non autorizzata. |
| **Dischi** | Tutti gli HD e SSD conosciuti, collegati o no: spazio, salute, quando si sono visti l'ultima volta. **Stacca** ne espelle uno solo; se non è quello della galleria, la galleria resta accesa. Un disco che torna viene riconosciuto da solo in pochi secondi. |
| **Copie** | Seconda copia, gemello e spostamenti da un disco a un altro. Ogni file viene riletto e confrontato. |
| **Cerca** | Dove sta un file, per nome, cartella, periodo, tipo e disco, anche su un disco staccato. Dice se ce n'è una copia altrove. |
| **Guida** | Come aprire la dashboard e Immich dal PC e dagli altri dispositivi, cosa fare con altri HD, cosa guardare se qualcosa non si apre. Si legge anche con l'HD staccato. |
| **Diagnosi** | Riconosce i problemi già incontrati e propone il rimedio. "Scrivi il rapporto" salva un riepilogo senza password in `_cloud-gallery\log`. |

L'avvio automatico si sceglie PC per PC. Se è attivo, il launcher parte all'accesso a Windows senza aprire nulla, aspetta l'HD e accende la galleria quando c'è.

## Più di una Wi-Fi

**Sul PC**: collegalo alla rete nuova, apri "Reti di casa" e premi "Autorizza". Basta una volta per rete. Quando il PC passa da una rete all'altra, il launcher se ne accorge da solo entro un paio di minuti. Per togliere una rete, collegati e scegli "Rete pubblica" in Impostazioni di Windows › Rete e Internet › Proprietà della rete.

**Sul telefono**: l'app Immich ricorda una sola Wi-Fi come "Rete locale", ma non serve cambiarla ogni volta. Su tutte le altre prova gli indirizzi della "Rete esterna", dal primo all'ultimo, e usa il primo che risponde.
1. Nell'app apri Impostazioni › Rete e attiva "Cambio automatico di URL".
2. In "Rete esterna" metti, in quest'ordine, `http://galleria.local:2284` e l'indirizzo Tailscale del PC. Li mostra la pagina "Telefono" del launcher.
3. L'app salva un indirizzo solo se in quel momento risponde: fallo sulla stessa Wi-Fi del PC, con Tailscale acceso sul telefono.

Questo comportamento è letto nel codice dell'app (Immich v4.0.0), non ancora provato su un telefono.

## Staccare un disco

Usa sempre **Dischi, "Stacca"** (per l'HD della galleria va bene anche **Pannello, "Stacca in sicurezza"**).

- **Un disco qualunque**: il launcher lo fa lasciare a Docker e alla parte Linux di Windows, poi chiede a Windows di espellerlo. La galleria resta accesa.
- **L'HD della galleria**: prima ferma Immich, salva sull'HD l'ultima versione del database e le anteprime nuove e spegne il resto.

Non forza mai: se un programma ha un file aperto, il disco resta collegato e la pagina dice quale programma è. Chiudilo e riprova.

Se a tenerlo è Windows stesso:
1. lancia `pc\stacca-hd.ps1`: con il tuo permesso chiude il disco e lo espelle. Se Windows rifiuta ancora, lo mette fuori linea fino al prossimo collegamento: nessuno può più scriverci e il cavo si può staccare. Vale per l'HD della galleria;
2. in alternativa salva i lavori aperti, spegni del tutto il PC con `shutdown /s /t 0` e stacca il cavo quando tutte le luci del PC sono spente. Con l'avvio rapido attivo, il normale "Arresta il sistema" non chiude davvero Windows.

Dopo uno stacco dell'HD della galleria non riuscito, Immich resta spento finché non lo ricolleghi o premi Accendi.

Se stacchi il cavo senza farlo, l'HD non ha le foto arrivate dopo l'ultima copia del database. L'app del telefono se ne accorge e le rimanda.

### Perché Windows rifiutava

Docker Desktop lavora in una macchina virtuale Linux (WSL), che all'accensione aggancia tutti i dischi: dentro Docker, in Ubuntu se c'è e nelle finestre Linux. Finché un disco è agganciato lì, Windows non lo espelle, anche se nessuno lo usa.

Il launcher aggancia da sé gli HD che servono, in una cartella condivisa con i contenitori (`/mnt/host/wsl/cloud-gallery/<progetto>/`), e prima di espellerne uno lo fa sganciare dappertutto. Per questo un HD collegato dopo l'accensione si vede subito, senza riavviare Docker. Se su un PC questo modo non funziona, torna da solo ai collegamenti diretti di Docker Desktop, con il riavvio quando serve. Il codice è in `launcher/vista.go`.

## Altri HD

Le istruzioni per la persona sono nella pagina **Guida**. I dischi si riconoscono dal numero di serie del volume. L'elenco sta sul PC (`%LOCALAPPDATA%\CloudGallery\gallerie\<progetto>\dischi.json`), con una copia sull'HD della galleria.

| Caso | Cosa fare |
|---|---|
| foto di un altro HD in galleria | Dischi, "Mostra le sue foto in galleria": restano su quell'HD, in sola lettura |
| HD della galleria quasi pieno, o da staccare senza spegnere tutto | Dischi, "Dove vanno le foto nuove": si aggiunge un altro HD e si sceglie l'ordine |
| un vecchio Immich | `pc\unisci-immich.py`: [9-unire-vecchio-immich.md](9-unire-vecchio-immich.md). Mostrare le sue cartelle non porta album, preferiti e volti |
| seconda copia | Copie, "Una seconda copia": in una cartella dell'altro disco |
| un HD nuovo al posto di quello della galleria | Copie, "Un gemello", poi "Usalo al posto dell'originale". Copiare i file a mano non basta: il launcher riconosce l'HD dal numero di serie |
| spostare solo certi anni o certe cartelle | Copie, "Spostare" |

### Le foto di un altro HD

- Ogni HD ha una raccolta sua in Immich, con le cartelle scelte. Nel contenitore sta sempre in `/mnt/archivi/<nome>`, in sola lettura: il nome non cambia mai, anche se si rinomina il disco nella pagina.
- **A HD staccato** restano le anteprime, che stanno sul PC. Se Immich rilegge le cartelle proprio allora, mette quelle foto nel cestino: il launcher se ne accorge e le rimette, senza perdere volti e nomi.
- **Staccarlo mentre Immich lo legge** si può: finisce il file che ha aperto e si ferma. Le foto rimaste indietro si rileggono quando l'HD torna.
- **La cartella protetta**: le copie di quelle foto che stanno su un altro HD restano fuori dalla raccolta, altrimenti si vedrebbero nella galleria normale. Non compaiono nemmeno in Cerca.
- Con più HD in galleria si spengono due controlli notturni di Immich, quelli sui file "mancanti" e "in più": con un HD staccato darebbero falsi allarmi, con un pulsante per cancellare. Quello sulle impronte resta acceso.
- Vale per Windows. Su Linux arriva con la fase 3 del piano.

### L'ordine in cui riempire gli HD

Le foto del telefono vanno sul primo HD dell'elenco che è collegato e ha più di 20 GB liberi (il limite si può cambiare). Il cambio ferma Immich per pochi secondi e aspetta che il telefono abbia finito, a meno che l'HD non stia per riempirsi del tutto.

- **Come funziona**: per Immich l'HD in uso è `/data`, gli altri sono `/mnt/dischi/<nome>`. Al cambio, a Immich fermo, il launcher salva il database e riscrive quei percorsi in una sola transazione, come fa Immich quando gli si cambia cartella. Quale HD sia `/data` è scritto nel database, insieme ai percorsi: se il PC si spegne a metà, alla riaccensione tutto si rimette in pari. Il codice è in `launcher/ordine.go`.
- **Se il nuovo HD non va**, la galleria torna su quello di prima e la pagina dice perché. Riprova dopo un'ora, quando lo si ricollega o quando si salva di nuovo l'ordine.
- **Cavo strappato**: dopo circa un minuto continua sul prossimo HD.
- **Ogni HD dell'elenco** ha la sua cartella `immich` e una copia di impostazioni, database e anteprime: anche da solo può accendere la galleria su un altro PC. Se la stessa galleria va avanti su due PC con HD diversi, il launcher si ferma: le due versioni non si possono unire da sole.
- **Foto cambiate**: quando cambi data o descrizione, Immich sposta la foto sull'HD in uso. Resta intera.
- **Cestino svuotato con un HD staccato**: i file delle foto cancellate restano su quell'HD, perché Immich non lo può raggiungere.
- **Formati**: non FAT32, che non accetta file sopra i 4 GB.

### Copie e spostamenti

Il codice è in `launcher/clona.go`, `sposta.go` e `copiafile.go`.

- **Un file conta come copiato solo dopo la rilettura**: si scrive in un file provvisorio, si rilegge dal disco saltando la memoria di Windows, e se è identico prende il suo nome. Le date restano quelle dell'originale.
- **Originali rovinati**: per le foto del telefono si conosce l'impronta di quando sono arrivate. Se l'originale non corrisponde più, la pagina lo segnala e non lo copia.
- **Seconda copia**: sta in "Copia di <disco>". I file che l'altro disco ha già, uguali nel contenuto, non si ricopiano. L'elenco di ciò che è copiato sta in `_cloud-gallery\copie\` del disco di arrivo.
- **Le volte dopo** si copia solo ciò che è nuovo o cambiato. Di una foto cambiata resta anche la versione di prima, con la data nel nome. Ciò che sparisce dall'originale non sparisce dalla copia.
- **Interruzioni**: si può fermare, staccare un disco o spegnere il PC. Mentre il telefono manda foto all'HD che si sta copiando, la copia aspetta.
- **"Rileggi tutta la copia"** ricontrolla ogni file e ricopia quelli rovinati. Conviene ogni qualche mese.
- **Gemello**: tutto l'HD, su un disco vuoto. Le sue impostazioni si chiamano `config.copia.json`, così il launcher non lo scambia per l'originale. Quando prende il suo posto eredita nome e ruolo, quindi nel database non cambia nulla. L'originale resta com'è, da parte.
- **Spostare**: dopo la copia, il launcher scrive nel database i percorsi nuovi, a gruppi e solo per le foto che nel frattempo non sono cambiate. Volti, album, preferiti e descrizioni restano. Gli originali si cancellano solo con "Libera" e una conferma, e solo se la copia c'è, l'originale è rimasto com'era e la galleria non lo usa più.
- **Non formatta mai**, e non accetta due partizioni dello stesso disco come seconda copia.
- **Se si rompe l'HD e la copia è "in una cartella"**, le foto si recuperano da lì, ma rimettere in piedi la galleria va fatto con Claude: il launcher lo fa da solo con un gemello.

### L'elenco dei file

Cerca lavora su un elenco di nomi, pesi e date, senza aprire i file. Per gli altri dischi si rilegge da solo quando tornano, se ha più di un giorno; per l'HD della galleria con "Aggiorna l'elenco". Ciò che arriva dal telefono si sa subito da Immich. Gli elenchi stanno solo sul PC: sugli altri dischi non si scrive nulla.

## Dove stanno i dati

| Dove | Cosa |
|---|---|
| HD, `immich\` | foto e video del telefono, originali |
| HD, resto del disco | le vecchie foto, lette in sola lettura |
| HD, `_cloud-gallery\` (nascosta) | impostazioni, copie del database (le ultime 3), anteprime in file `.tar`, elenco dei file per l'anteprima, registro |
| PC | database di Immich, anteprime, modelli dei volti: più veloce, e l'HD lavora meno. Occupa circa 18 GB di `C:` con una scheda NVIDIA (misurato con 10.900 file), circa 11 senza (stima) |

**La galleria segue il disco.** All'avvio il launcher confronta il database del PC con la copia sull'HD. Se l'ultima copia l'ha fatta quel PC, riparte subito. Altrimenti rimette quella dell'HD e controlla che i conti tornino. Su un PC nuovo copia anche le anteprime dall'HD. Se un ripristino non torna, si ferma e non perde nulla.

La copia del database si fa da sola quando il telefono ha finito di mandare foto da 15 minuti (al massimo 4 volte al giorno), e a ogni "Stacca in sicurezza". Copia e conti vengono dalla stessa fotografia del database, quindi coincidono anche se intanto arrivano foto.

## Per non affaticare l'HD

- L'anteprima legge solo nomi, pesi e date dei file, mai il contenuto. Lo fa una volta e salva l'elenco: le volte dopo riparte da lì.
- Le date di scatto vengono dal database sul PC, non dalle foto.
- Copie del database e delle anteprime sono un unico file scritto in sequenza. Se non è cambiato nulla, non si scrive niente.
- Le copie leggono e scrivono un file alla volta, in sequenza, e si fermano mentre il telefono manda foto.
- Le foto che arrivano dal telefono si scrivono una volta sola: Immich poi le sposta nella cartella del giorno, senza ricopiarle. Per questo serve Docker 26 o più recente.
- A riposo la sorveglianza chiede a Windows se il disco c'è, senza leggere file. Ogni 10 minuti controlla che Immich veda ancora l'HD (un solo file).
- Un avvio non riuscito non si ripete ogni minuto: riprova dopo 2, 4, 8 minuti e così via, fino a una volta all'ora.

## Problemi che riconosce da solo

- Docker Desktop bloccato da un file di collegamento rovinato: lo sistema e lo riaccende.
- Docker che non vede l'HD, dopo `chkdsk` o uno stacco brusco: lo riaggancia. Solo se non basta riavvia Docker Desktop, e allora si ferma un momento anche l'altro Immich del PC, se c'è.
- PC su una rete non autorizzata: lo dicono il pannello e la diagnosi, con il pulsante per andare alle reti.
- HD staccato e ricollegato in fretta: lo capisce dal nome interno che Windows dà al disco a ogni collegamento. Così non lo confonde con un'espulsione rifiutata, dopo la quale la galleria deve restare spenta.
- Servizio dei volti che non parte sulla scheda NVIDIA: si può passare al processore.
- HD da controllare, porta occupata, Immich che non risponde (con le ultime righe del suo registro).

## Sicurezza

- Non formatta, non cancella foto e non tocca un altro Immich: usa nomi, volumi e porta propri.
- Ogni modifica a Windows (rete privata, firewall, togliere la vecchia attività) chiede il permesso di Windows.
- La pagina risponde solo dal PC stesso. Immich resta chiuso sulle reti pubbliche.
- Le regole del firewall valgono per tutte le reti private, quindi si scrivono una volta sola. Windows le ricopia da solo nel firewall di WSL, con lo stesso nome: il launcher controlla e ne aggiunge una sua solo se mancano.
- Immich non si aggiorna da solo: la versione è scritta sull'HD.
- Un launcher più nuovo, avviato dall'HD, prende il posto di quello acceso. Se cambia la configurazione di Immich lo riaccende da solo (pochi secondi), quando il telefono è fermo da almeno 2 minuti.
- Foto aggiunte a mano nelle cartelle dell'HD: si vedono dopo "Fai leggere le cartelle a Immich", nella pagina Cartelle.

## Per chi sviluppa

| Comando | A cosa serve |
|---|---|
| `launcher\costruisci.ps1` | compila dentro Docker (Go non serve) e fa le prove automatiche |
| `launcher\costruisci.ps1 -SuHD D:\` | compila e copia sull'HD programma, versione Linux e LEGGIMI |
| `avvia-galleria.exe --controlla` | solo i controlli, nessuna modifica |
| `avvia-galleria.exe --prepara-prova C:\cartella` | prepara un finto HD con una copia del database, per provare un "PC nuovo" |
| `avvia-galleria.exe --progetto prova --qui --disco C:\cartella` | launcher di prova, con progetto Docker, porta e stato separati dalla galleria vera |
| `avvia-galleria.exe --passaggio <repo>\pc` | una volta sola: porta sul launcher la galleria accesa con `pc\analizza.ps1` |

Un launcher di prova (`--progetto`) lascia acceso quello vero.

Il programma va avviato dal terminale vero, non dall'app di Claude: l'app vede una copia separata di `%LOCALAPPDATA%` e del registro.

## Stato

Fase 1 (Windows, questo PC): provata su un "PC nuovo" simulato, poi passaggio vero il 22/12/2026 con conti identici. Il diario dice cosa manca.

Da fare:
- **Fase 2**: un PC Windows nuovo, con Docker installato dall'HD senza internet.
- **Fase 3**: Linux.
