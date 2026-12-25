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

## Staccare l'HD

Usa sempre **Pannello, "Stacca in sicurezza"**. Il launcher:
1. ferma Immich;
2. salva sull'HD l'ultima versione del database e le anteprime nuove;
3. spegne il resto ed espelle il disco come "Rimozione sicura".

Se Windows rifiuta di espellerlo, la pagina lo dice e Immich resta spento finché non lo ricolleghi o premi Accendi. In ordine:
1. chiudi finestre e programmi aperti sull'HD e riprova;
2. premi "Spegni Docker Desktop" e riprova;
3. lancia `pc\stacca-hd.ps1`: dice chi sta usando l'HD. Se non è un programma ma Windows stesso, con il tuo permesso chiude il disco e lo espelle. Se Windows rifiuta ancora, lo mette fuori linea fino al prossimo collegamento: nessuno può più scriverci e il cavo si può staccare;
4. in alternativa salva i lavori aperti, spegni del tutto il PC con `shutdown /s /t 0` e stacca il cavo quando tutte le luci del PC sono spente. Con l'avvio rapido attivo, il normale "Arresta il sistema" non chiude davvero Windows.

Se stacchi il cavo senza farlo, l'HD non ha le foto arrivate dopo l'ultima copia del database. L'app del telefono se ne accorge e le rimanda.

## Altri HD

Le istruzioni per la persona sono nella pagina **Guida**. Il launcher segue un HD solo per volta e lo riconosce dal numero di serie del volume (`seriale_volume` in `_cloud-gallery\config.json`).

| Caso | Oggi |
|---|---|
| foto di un altro HD | si copiano sull'HD della galleria, in una cartella nuova, poi "Fai leggere le cartelle a Immich". `pc\unisci-immich.py cartella` copia solo i file che mancano e li rilegge: [9-unire-vecchio-immich.md](9-unire-vecchio-immich.md) |
| un vecchio Immich | `pc\unisci-immich.py`, stessa guida |
| seconda copia | solo a mano, a galleria spenta, senza verifica |
| un HD nuovo al posto di quello della galleria | non ancora: con i soli file copiati `seriale_volume` resta quello vecchio, e il launcher continua ad aspettare l'HD di prima |

Da fare, se serve: un secondo HD in sola lettura nella stessa galleria, la seconda copia automatica con verifica, il passaggio a un HD nuovo.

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
- Le foto che arrivano dal telefono si scrivono una volta sola: Immich poi le sposta nella cartella del giorno, senza ricopiarle. Per questo serve Docker 26 o più recente.
- A riposo la sorveglianza chiede a Windows se il disco c'è, senza leggere file. Ogni 10 minuti controlla che Immich veda ancora l'HD (un solo file).
- Un avvio non riuscito non si ripete ogni minuto: riprova dopo 2, 4, 8 minuti e così via, fino a una volta all'ora.

## Problemi che riconosce da solo

- Docker Desktop bloccato da un file di collegamento rovinato: lo sistema e lo riaccende.
- Docker che non vede l'HD, perché collegato dopo l'accensione, dopo `chkdsk` o uno stacco brusco: prima di accendere Immich lo controlla, riavvia Docker Desktop e riprova. Si ferma un momento anche l'altro Immich del PC, se c'è.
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
