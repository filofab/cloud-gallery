# Diario

Dove siamo, cosa è stato deciso e cosa è stato fatto. Ogni sessione Claude aperta in questa cartella lo carica da sola e lo aggiorna: le regole sono in `CLAUDE.md`, sezione "Diario".

## Adesso

Aggiornato il 26/12/2026.

- **Disco da 1 TB** (WD Elements, NTFS): collegato al PC come `D:`, 322 GB liberi. Ricontrollato il 25/12: sano per Windows, nessun errore di lettura registrato. I contatori interni del disco (SMART) non sono ancora stati letti, perché serve il permesso di Windows.
- **PC = galleria di casa, gestita dal launcher** (`docs/8-launcher.md`): **accesa**. Il launcher parte da solo quando si accende il PC. La sua dashboard (`http://127.0.0.1:2290`, solo dal PC) ha una pagina **Guida** con tutte le spiegazioni d'uso e, dal 26/12, le pagine **Dischi**, con tutti gli HD e SSD conosciuti e lo stacco uno per uno, **Cerca**, che trova un file per nome, periodo e tipo anche su un disco staccato, e **Copie**, per seconde copie, gemelli e spostamenti. La porta della galleria è aperta solo sulle reti private. Indirizzi: `http://galleria.local:2284` sulle Wi-Fi autorizzate, `http://100.116.163.31:2284` con Tailscale. L'indirizzo numerico cambia con la Wi-Fi: lo mostra il pannello del launcher.
- **Backup del telefono**: 1.740 file al 25/12, compresi i video delle Live Photo, tutti sull'HD in `D:\immich`, dove dal 25/12 ci sono anche i 5.327 file del vecchio Immich. La "Rete esterna" dell'app è impostata: a casa il telefono passa dall'indirizzo della Wi-Fi.
- **Reti autorizzate sul PC: due**, la prima Wi-Fi di casa e una seconda, a cui il PC è collegato dal 24/12. Il telefono è arrivato alla galleria anche dalla seconda.
- **Secondo disco sul PC, `E:`** (SSD USB, 489 GB, 104 liberi): il vecchio Immich (`E:\immich-upload`) e `7_FOTO` sono **uniti alla galleria su `D:`**. Il vecchio Immich è stato riletto tutto dall'HD ed è uguale agli originali; di `7_FOTO` sono uguali nome, peso e data, e il contenuto di un campione. Su `E:` restano tutti gli originali, come seconda copia. Anteprime e video convertiti del vecchio Immich sono stati tolti il 25/12, su richiesta della persona.
- **Sull'HD, in `_cloud-gallery\`**: copia del database (riletta e controllata) e tutte le anteprime (3,7 GB, confrontate con le originali).
- **Risultato dell'analisi**: nella galleria (volumi Docker `cloud-gallery-pc_*`, **da non cancellare**) e sull'HD. In `Documenti\cloud-gallery-analisi` resta solo il database del 20/12 (65 MB). Video da leggere: 1.134 su 1.170.
- **Spazio su C del PC**: 78 GB liberi dopo la pulizia del 24/12, erano 50. Il progetto ne occupa circa 18, dentro Docker, di cui 7 per il solo programma dei volti con la scheda NVIDIA.
- **Link pubblici per chi è fuori casa: costruiti ma NON ancora in funzione.** Il codice è nella repo; il launcher acceso sull'HD è ancora quello di prima e da internet non si apre nulla. Dal 26/12 il PC in Tailscale si chiama `galleria` (prima `msi`), l'indirizzo numerico è lo stesso.
- **pi3**: nodo installato ma senza disco. Il telefono non gli invia nulla.
- **Copie**: le foto del vecchio Immich e di `7_FOTO` stanno su tutti e due i dischi. Tutto il resto del disco da 1 TB è probabilmente in copia unica. Il launcher ora sa fare la seconda copia: quella della galleria sull'SSD è da 116 GB, ma 99 ci sono già e ne resterebbero 17 da copiare. **Non è ancora partita**: lo decide la persona.

## Prossimi passi

| # | Cosa | Chi | Dove |
|---|---|---|---|
| 0 | **finire i link pubblici**: guardare la pagina Link nel browser (chiaro, scuro, schermo stretto); provare su una galleria finta spegnimento e riaccensione dei link, HD staccato e riavvio del launcher; poi `costruisci.ps1 -SuHD D:\`, avvio dal terminale vero, conti prima e dopo. La persona preme "Accendi i link pubblici" e apre i suoi link; prova dal telefono con i dati mobili e Tailscale spento. Mancano anche `docs/8-launcher.md`, `README.md` e la regola in `CLAUDE.md` | Claude, persona | PC |
| 1 | ridurre a una volta al mese il controllo notturno di Immich, che oggi rilegge l'HD ogni notte fino a un'ora: va messo nelle impostazioni del launcher. Proposto alla persona | Claude, persona | PC |
| 2 | leggere i contatori interni dell'HD (settori rovinati, ore di uso, temperatura), con il permesso di Windows | persona, Claude | PC |
| 3 | provare la galleria fuori casa: Wi-Fi del telefono spenta e Tailscale acceso | persona | telefono |
| 4 | provare dalla pagina Dischi lo stacco vero dell'SSD e poi dell'HD della galleria, togliendo e rimettendo i cavi. Per `D:` la galleria resta spenta finché non lo si ricollega | persona | PC |
| 5 | far partire la seconda copia della galleria sull'SSD: pagina Copie, "Una seconda copia", "Solo la galleria". 17 GB da copiare, lo spazio c'è. Proposto alla persona | persona | PC |
| 6 | facoltativo: recuperare altri 6 GB su C, con i volti sul processore invece della scheda NVIDIA e il disco virtuale di Docker compattato | persona | PC |
| 7 | launcher fase 2 (PC Windows nuovo, Docker dall'HD senza internet) e fase 3 (Linux) | Claude, persona | |
| 8 | per una seconda copia di tutto `D:` (680 GB) serve un HD da almeno 1 TB, meglio un gemello: se `D:` si rompe prende il suo posto. Fino ad allora non cancellare nulla dal telefono | persona | |
| 9 | decidere se far leggere a questo PC i 1.134 video rimasti: più di 4 ore | persona | PC |
| 10 | quando arriva il Pi 5: spostare la galleria, comprese le foto arrivate dal telefono (da preparare; l'esportazione va rifatta) | tutti | pi5 |

## Decisioni prese

- **Pi 3 = nodo, futuro Pi 5 da 8 GB = centrale.** Immich non gira con 1 GB di RAM, quindi sul Pi 3 volti e mappa non si vedono.
- **Analisi dei volti sul PC**, che ha una scheda NVIDIA. Il risultato passa poi alla centrale senza rifare il lavoro.
- **Sul PC si analizzano solo le foto; i video li leggerà la futura centrale da 8 GB.** Insieme si rallentavano a vicenda. La centrale li riprende da sola con `scansiona.sh`. Fino ad allora sono in galleria senza anteprima.
- **Nome del disco: `francesco-1tb`.** Sulla centrale va collegato come archivio con questo nome, altrimenti Immich rifà tutto.
- **Sul Pi 3 lo stesso disco fa da `foto`**, così com'è, senza formattare. Le foto nuove vanno in `telefono/`.
- **Cartelle saltate dall'analisi**: `filo/Dishonored*` e `filo/Nuova cartella (2)`, che contengono giochi.
- **Doppioni sul disco** (circa 750 gruppi, 25 GB): non si toccano senza una richiesta esplicita.
- **Il disco resta sul PC e il PC fa da galleria di casa** (21/12), per scelta della persona. Il telefono salva sulla Wi-Fi di casa, anche senza internet. Il Pi 3 resta senza disco.
- **Tutto passa da Tailscale o dalla rete di casa**, nessuna porta aperta sul router. Sul PC Immich è chiuso alle reti pubbliche.
- **Più Wi-Fi autorizzate sul PC** (24/12), per scelta della persona. L'app del telefono ne ricorda una sola: per le altre si usa la sua "Rete esterna", così non va cambiata a mano.
- **Unione del vecchio Immich** (24/12), scelte della persona: portare **tutto** su `D:`, compresi screenshot e WhatsApp. Le foto e i video originali restano anche su `E:`, come seconda copia: da `E:` si tolgono solo anteprime e video convertiti (36 GB), a unione controllata. `3_FPV ed altro` (207 GB) resta su `E:` e non si tocca. Il lavoro parte appena lo script è provato.
- **Le spiegazioni d'uso stanno nella dashboard**, pagina Guida (25/12), per scelta della persona. Su GitHub solo gli screenshot e due righe per aprirla.
- **Più HD** (25/12), scelte della persona: le foto di un HD staccato restano visibili in galleria. Si sceglie l'ordine in cui riempire gli HD: pieno uno, le foto nuove vanno sul successivo. Si devono poter clonare e spostare i dati da un HD all'altro, e cercare dove sta un file per nome, data e tipo.
- **Il launcher non cancella mai da solo** (26/12, nel piano approvato): dopo uno spostamento gli originali restano finché la persona non preme Libera e conferma. Ciò che si cancella sull'originale resta nella copia.
- **Link pubblici** (26/12), scelte della persona: passano da Tailscale (Funnel), senza porte sul router. Chi li apre può vedere, scaricare e caricare come dice ogni link; caricamenti solo di foto e video, 5 GB al giorno in tutto, mai se l'HD si riempie. Da fuori funzionano solo i link accesi uno per uno nella dashboard. Immich non va mai pubblicato direttamente: davanti c'è sempre l'ingresso del launcher.
- **Una sessione Claude a ogni accensione** su ogni macchina, di nome `claude-gallery-<macchina>`.
- **Disco sul Pi 3 senza hub alimentato**: scelta della persona, dopo l'avviso sul rischio di cali di tensione.
- **Niente PhotoSync e niente invio dal telefono al Pi 3**: la persona userà l'app Immich quando ci sarà la centrale. Immich sul Pi 3 escluso: 904 MB di RAM contro 4 GB minimi, database non su NTFS, e l'analisi del PC si riprende solo su un Immich nuovo. Nessuna app SFTP gratuita per iPhone verificata come capace di mantenere gli originali. Fino ad allora le foto restano sul telefono.

## Da sapere

- **Sul PC c'è un altro Immich della persona**, in `%USERPROFILE%\immich` (contenitore `immich_postgres`, volume `immich_model-cache`): non toccarlo. Il suo database è vuoto. Le sue foto sono quelle di `E:`.
- **Vecchio Immich su `E:`** (v3.1.0, agosto-settembre 2026): 5.685 file, 100 GB. 4 video erano nel cestino e non sono stati portati. Le 39 foto della cartella protetta sono protette anche nella galleria: non devono comparire in quella normale. Dov'era e dov'è adesso ogni file: `D:\_cloud-gallery\unione`. I 44 file che il suo database non conosceva sono doppioni o caricamenti interrotti, dei quali c'è la versione completa.
- **Due foto hanno nella galleria la data dell'8/09/2026**, ma nel vecchio Immich erano del 13/08/2024 e del 29/10/2024. Dentro la foto la data non è scritta, e la galleria ha tenuto quella mandata dal telefono.
- **`7_FOTO` di `E:` è tutta su `D:`**: c'erano già 6.867 file su 6.938, le 71 foto mancanti sono state copiate il 24/12.
- **Immich e le cartelle dell'HD**: se `upload` e `library` hanno ognuna il suo collegamento, Immich non può spostare una foto da una all'altra e la ricopia, quindi l'HD scrive due volte. Serve un collegamento solo per tutta la cartella `immich`: lo fa il launcher dal 24/12, con Docker 26 o più recente.
- `pc/.env`, `pc/.chiave` e `pc/.escludi` esistono solo sul PC e non vanno su GitHub. Account, volti e anteprime stanno nei volumi Docker `cloud-gallery-pc_*` e nella cartella esportata. Dal 22/12 la galleria del PC la accende il launcher: `analizza.ps1` serve ancora solo per `stato` ed `esporta`, che va rifatto dopo altre modifiche, ad esempio nuovi nomi.
- Docker Desktop non partiva per un file bloccato: la cartella `%LOCALAPPDATA%\Docker\run` è stata rinominata in `run.bloccata-20261220`. Nulla è stato cancellato.
- Immich prova a cercare i volti una volta sola: se il servizio non risponde, quelle foto restano senza. Rimediano `scansiona.sh` sulla centrale e `completa` sul PC.
- Immich legge ogni video **per intero**. Su un hard disk va fatto un file alla volta: con cinque insieme la lettura era scesa da 31 MB/s a meno di 1. Il disco da 1 TB è USB 2, quindi i suoi 450 GB di video richiedono più di 4 ore. Anche leggere un video mentre si elaborano le foto rallenta molto entrambi.
- Immich salta le cartelle nascoste: sul disco sono 378 miniature di servizio, non foto vere.
- **Una o due schede SD da 64 GB danno errori su Windows** (11/10, 1/11 e 20/12). Non è il disco da 1 TB: controllato nel registro di Windows quale disco era collegato in quei momenti. Da non usare per un Raspberry.
- **Un disco da 2 TB, collegato il 25 e 26/08 con un adattatore JMicron, ha dato 12.164 errori di lettura**: non usarlo per le copie.
- **Immich v4 fa un controllo suo ogni notte alle 3**: rilegge i file arrivati dal telefono e dal vecchio Immich (101 GB), al massimo per un'ora, e cerca file mancanti o in più. Legge soltanto e non tocca l'archivio. Il launcher non lo limita ancora, quindi l'HD lavora ogni notte, contro quanto deciso nel piano.
- **Se l'app è lenta, guardare prima il collegamento del telefono**: il server può essere velocissimo. L'app può restare su Tailscale anche a casa: si spegne Tailscale, si chiude l'app e si riapre.
- Con un disco staccato, la scansione di Immich ne mette tutte le foto nel cestino: usare sempre gli script, che controllano prima.

- **Docker Desktop sul PC** si blocca se resta un file di collegamento rovinato in `%LOCALAPPDATA%\Docker\run`: `pc\sblocca-docker.ps1` lo sistema, e la sorveglianza lo usa da sola. Avviato dall'app Claude, Docker vede una copia separata di quella cartella: va acceso dal terminale vero.
- Sul PC WSL è in modalità `mirrored` e ha un firewall suo (Hyper-V). Windows ci ricopia da solo le proprie regole, con lo stesso nome: crearne lì una uguale dà "il file esiste già". Il launcher controlla e ne aggiunge una sua solo se manca.
- **`chkdsk /spotfix` stacca il disco a forza**: Docker Desktop e WSL restano bloccati (`mkdir /run/desktop/mnt/host/d: file exists`, poi neanche `wsl -l -v` risponde). Serve riavviare il PC.
- **Dal PC stesso** l'indirizzo Wi-Fi e quello Tailscale di Immich non rispondono mai (WSL `mirrored`): dal PC si usa `localhost`, la prova va fatta dal telefono. Negli script meglio `127.0.0.1`: con `localhost` PowerShell prova prima IPv6, che non risponde, e sembra che Immich sia bloccato.
- **Fuori dalle Wi-Fi autorizzate** il telefono arriva alla galleria solo con Tailscale acceso, sul telefono e sul PC: `http://100.116.163.31:2284`.
- **L'app Immich usa la "Rete locale" solo se il nome della Wi-Fi è quello salvato.** Altrimenti prova gli indirizzi della "Rete esterna", dal primo all'ultimo (letto nel codice della v4.0.0).
- **Il nome interno che Windows dà all'HD** cambia a ogni collegamento vero e resta uguale dopo un'espulsione rifiutata: il launcher li distingue così.
- **Le anteprime in uso (3,4 GB) conviene tenerle sul PC**: una lettura sparsa richiede 12,6 ms dall'HD e 0,18 dal PC, e l'HD lavorerebbe a ogni pagina sfogliata. Le piccole e le grandi stanno nella stessa cartella, quindi non si possono dividere.
- Dopo il riavvio Docker Desktop può non partire da solo: il launcher lo accende quando c'è l'HD.
- **Se l'HD si collega con Docker già acceso, Docker non lo vede** ("bind source path does not exist"). Dal 26/12 il launcher lo aggancia da sé, senza riavviare Docker Desktop: lo riavvia solo se non ci riesce.
- **Il 22/12 Windows non ha lasciato espellere l'HD nemmeno con Immich e Docker spenti**: conserva un riferimento al disco, senza dire chi lo tiene. La causa è da trovare. Non è il driver di EaseUS, sospettato all'inizio: il 20/12 questo PC aveva espulso l'HD senza problemi. Per staccare: "Stacca in sicurezza", poi PC spento del tutto con `shutdown /s /t 0` e cavo tolto a PC spento, oppure `pc\stacca-hd.ps1`. Il normale "Arresta il sistema" non basta, perché l'avvio rapido è attivo: tra il 22 e il 24/12 è andata bene, ma alla riaccensione Windows cercava ancora di scrivere sul disco che non c'era più.
- **Windows rifiuta di espellere un HD perché lo tiene la sua parte Linux (WSL)**, anche se nessuno lo usa: all'accensione lo aggancia in Docker, in Ubuntu e nelle finestre Linux. Tolto da tutti questi posti, `E:` si è staccato subito, con la galleria accesa. Per `D:` il 22/12 WSL era già spento, quindi lì può esserci anche un'altra causa.
- **Un HD collegato dopo l'accensione si può far vedere a Docker senza riavviarlo**: si aggancia a mano nella sua macchina virtuale, in una cartella condivisa con i contenitori (`/mnt/host/wsl`). Provato con l'SSD vero: due decimi di secondo.
- **Nel database di Immich c'è una riga del launcher** (`system_metadata`, chiave `cloud-gallery`): dice quale HD è `/data`. Senza, con più HD le foto verrebbero attribuite al disco sbagliato.
- **Immich e i link condivisi** (letto nel codice della v4.0.0 e provato): la password si controlla solo all'apertura della pagina, non sulle foto; e se chi ha il link ricarica una foto identica a una protetta, Immich la aggancia all'album e la lascia aprire. L'ingresso del launcher (`launcher/portale.go`) impedisce tutte e due le cose.
- **Foto caricate dal PC senza miniatura**: la pagina di Immich la chiede prima che sia pronta e non riprova. I file sono a posto, basta F5.
- **Funnel è lento**: circa 2 Mbit/s nella prova. Bene per le foto, poco per i video pesanti.
- **Immich sposta un file quando ne cambi data o descrizione**, sempre nella cartella in uso. Con più HD, quella foto passerebbe sull'HD che riceve le foto nuove, intera.
- Nel firewall di Windows ci sono due regole di nome `avvia-galleria.exe`, nate dalle prove con `launcher\dist`: solo reti private, non servono e si possono togliere (Windows chiede il permesso).
- **Il 22/12 alle 9:03 lo spegnimento chiesto dal menu Start non è arrivato in fondo**, senza un errore di Windows che dica perché. Prima di staccare l'HD controllare che il PC sia davvero spento. Il database si è recuperato da solo e i 792 file arrivati nell'ultima ora erano integri.
- **Lo spazio libero su C va su e giù di 15-30 GB** per qualche ora: sono i punti di ripristino di Windows, che poi cancella da sé i più vecchi. Succedeva anche prima del progetto.
- **Docker non restituisce a Windows lo spazio che libera**: dopo aver tolto immagini o volumi va compattato il suo disco virtuale (`docker_data.vhdx`), con Docker spento e il permesso di Windows.
- **Sul PC il modello di cartelle di Immich era già impostato** su anno/mese/giorno: va lasciato così.

**Mai provato dal vero**: dischi exFAT, la sessione remota a ogni accensione, e con dischi veri invece che finti il cambio di HD per le foto nuove, le copie e gli spostamenti.

## Attività svolte

### 26/12/2026

- **Launcher, parte 1: pagina Dischi**, provata con il launcher vero su una galleria finta con due HD finti (41 controlli riusciti, compreso il cavo strappato a galleria accesa; altri 2 erano sbagliati nella prova stessa e sono stati rifatti) e poi messa in funzione. Aggancia da sé gli HD a Docker: uno collegato dopo si vede subito, senza riavvii. Prima di espellerne uno lo fa lasciare alla parte Linux di Windows, senza mai forzare.
- **Passaggio della galleria vera**: ferma per circa 5 secondi, conti identici prima e dopo (13.120 foto, 3.479 video, 492 persone). Riletti dal collegamento nuovo 60 originali del telefono, impronte giuste, e controllato il peso di 200 vecchie foto.
- **Launcher, parte 2: Cerca e foto degli altri HD**, provata su una galleria finta (49 controlli riusciti) e messa in funzione senza fermare quella vera. Cerca in 58.475 file tra i due dischi. Verificato sui dati veri che le 62 foto protette non si trovino, nemmeno le loro copie sull'SSD.
- **Difetto trovato dalle prove e corretto**: subito dopo uno stacco la sorveglianza riagganciava il disco appena tolto. Provati anche lo stacco mentre Immich sta leggendo, che non perde nulla, e una rilettura delle cartelle a disco assente.
- **Launcher, parte 3: ordine in cui riempire gli HD**, provata su una galleria finta con due HD (45 controlli riusciti) e messa in funzione: galleria vera ferma circa 4 secondi, conti identici. Provati il primo HD pieno, staccato, strappato, il ritorno, l'interruzione a metà cambio e un secondo HD inutilizzabile: nessuna foto persa o mescolata. **Sulla galleria vera riceve foto solo `D:`**, finché la persona non aggiunge un altro HD.
- **Difetto trovato dalle prove e corretto**: se il secondo HD non andava, il launcher riprovava di continuo, fermando la galleria ogni mezzo minuto. Ora aspetta un'ora, o che lo si ricolleghi.
- **Launcher, parte 4: Copie**, provata su una galleria finta con quattro dischi (73 controlli riusciti) e messa in funzione senza fermare quella vera. Ogni file si rilegge dal disco prima di contarlo come copiato. Provati: disco staccato a metà copia, foto rovinata, gemello che prende il posto dell'originale anche quando l'originale non c'è più, spostamento di anni e di cartelle con album, preferiti e descrizioni. Sui dischi veri è stata fatta solo la stima, senza copiare nulla.
- **SSD aggiunto ai dischi conosciuti** da Claude, per poterci cercare dentro. Le sue foto non sono state messe in galleria: lo sceglie la persona, dalla pagina Dischi.
- **Non ancora provato**: lo stacco vero di un disco dal pulsante della pagina.
- **Miniature mancanti segnalate dalla persona**: riprodotto su una galleria finta, è un difetto della pagina di Immich. Le due foto e le loro miniature sono integre.
- **Link pubblici, costruiti e provati su una galleria finta**, poi tolta: 64 controlli con un Immich vero, da estraneo onesto e da malintenzionato, più le prove automatiche. Tre risultati negativi erano errori della prova, rifatti e riusciti. L'indirizzo di Tailscale è stato provato davvero da internet con una paginetta vuota, poi spenta. **Non provati**: la pagina Link nel browser, spegnere e riaccendere, HD staccato, uso sulla galleria vera.

### 25/12/2026

- **Vecchio Immich portato su `D:`**: dalle 23:09 alle 00:39, 5.327 file (96,5 GB), nessuno fallito. Altri 354 c'erano già, arrivati dal telefono. I conti tornano: 13.069 foto e 3.443 video, prima 9.293 e 1.821. Ai 13 album sono state aggiunte 10.288 foto e video, i preferiti sono 241 e le 39 foto protette sono nella cartella protetta.
- **Verifica riuscita** alle 1:21: riletti dall'HD tutti i 5.681 file (99,6 GB) in 41 minuti, identici agli originali. Album, preferiti, Live Photo e foto protette a posto. 46 video hanno l'ora corretta di 1 o 2 ore, perché Immich ora legge il fuso orario giusto. Chiave temporanea tolta, elenco dei file salvato sull'HD.
- **Analisi non riuscite ripetute**: 2 video senza volti, 2 foto senza ricerca e una senza lettura del testo, tre delle quali dal 22/12. Ora non ne manca nessuna, a parte i 1.134 video vecchi mai letti.
- **Stato controllato su richiesta della persona** (dalle 3:16 alle 3:30), senza cambiare nulla. Galleria accesa e veloce, database senza errori, un campione di 600 file tutto a posto, rete e firewall giusti. Il controllo notturno di Immich non aveva trovato problemi nei primi 4.200 file.
- **App del telefono lenta: la causa è il collegamento del telefono, non il server.** Stava mandando tre video insieme a 1-9 Mbit/s, contro punte di 40-60 nei giorni scorsi, e passava da Tailscale pur essendo sulla Wi-Fi di casa. Consigliato alla persona di avvicinarsi al router e, se non bastava, di spegnere Tailscale e riaprire l'app. **Si è ripreso**: tra le 3:29 e le 3:32 sono arrivati 23 file (1,5 GB), uguali all'impronta registrata, e dalle 3:32 l'app è tornata alla Wi-Fi di casa.
- **Disco `E:`**: alle 22:28 del 24/12 Windows ha registrato una sola interruzione del collegamento USB. I file riletti quella sera erano tutti integri. Se si ripete, cambiare cavo o porta.
- **Liberati 36 GB su `E:`**, su richiesta della persona: tolti i 25.036 file di anteprime e video convertiti del vecchio Immich. Elenco confrontato prima e dopo: nessun altro file toccato, i 5.681 originali ci sono tutti con lo stesso peso, e 200 riletti a campione sono uguali.
- **Spegnimento improvviso del PC** nel pomeriggio, riacceso alle 16:41. **Primo riavvio completo con il launcher: è ripartito tutto da solo**, galleria accesa alle 16:46. Database senza errori e i 30 file arrivati dopo sono integri.
- **Guida nella dashboard**, su richiesta della persona: come aprire la dashboard e Immich dal PC e dagli altri dispositivi, cosa fare con altri HD, cosa guardare se qualcosa non si apre. Si legge anche con l'HD staccato. Superate 24 prove su 24 con dati di esempio, poi aperta sulla dashboard vera. Il launcher nuovo è sull'HD e acceso, e Immich non si è fermato.
- **Più HD, cosa sa fare oggi il launcher** (letto nel codice, non provato con due HD): ne segue uno solo. Non mostra insieme le foto di due HD e non fa la seconda copia. Se si copiano i file su un HD nuovo, continua ad aspettare quello vecchio. La Guida lo dice e spiega cosa fare intanto.
- **Screenshot su GitHub**, nella pagina principale: dati e foto di esempio, presi da una galleria finta poi tolta.
- **SSD `E:` staccato davvero e rimesso**, con il permesso della persona e la galleria sempre accesa. Al primo tentativo Windows ha rifiutato, perché lo teneva la sua parte Linux; dopo averglielo fatto lasciare, espulso. Ricollegato dalla persona alle 20:51: sano e riconosciuto.
- **Provata una galleria con due HD**, finta e poi tolta: 21 prove su 21. HD tolto e rimesso a galleria accesa, foto nuove sull'altro HD, foto con lo stesso nome, date cambiate, cancellazioni, ritorno al primo HD: tutti gli originali identici. Se Immich rilegge le cartelle con un HD staccato, ne mette le foto nel cestino, ma si possono rimettere subito.

### 24/12/2026

- **HD ricollegato dalla persona** alle 18:54: Docker e galleria ripartiti da soli in 4 minuti, con gli stessi conti di prima (9.094 foto, 1.774 video). Era stato staccato a PC spento, tra il 22 sera e il 24. Disco integro, i 1.470 file del telefono ci sono tutti e gli ultimi 14 hanno l'impronta registrata da Immich. Ripartito anche il database dell'altro Immich.
- **Avvio automatico provato**: dopo l'accensione del PC il launcher è partito da solo. Era un avvio rapido, non un riavvio completo.
- **Altro difetto del launcher**: il 22/12 alle 23:42 una prova di espulsione fatta da Claude, rifiutata da Windows, ha fatto sparire `D:` per qualche secondo. Il launcher l'ha presa per un ricollegamento e ha riacceso Docker e la galleria, quindi l'HD è stato poi staccato senza "Stacca in sicurezza". Non era arrivato nulla di nuovo, quindi non manca niente.
- **Spazio su C spiegato** con la cronologia di Windows, in sola lettura: il calo è del 20/12, quando sono arrivate le immagini di Immich. Oltre ai 21 GB del progetto, una decina sono aggiornamenti di altri programmi e punti di ripristino (stima per differenza). Nulla è stato cancellato.
- **Pulizia di C chiesta e confermata dalla persona**, da 50 a 78 GB liberi: tolti il modello di Ollama (16,5 GB), la cache di DaVinci (8,9 GB) e il doppione delle anteprime in Documenti (3,1 GB), dopo aver controllato che fosse identico a quelle in uso.
- **Il telefono non si sincronizzava**: il PC era su un'altra Wi-Fi e Tailscale sul telefono era spento. Acceso Tailscale, sono arrivati 8 file, tutti con l'impronta giusta: provato così anche l'indirizzo Tailscale.
- **Seconda Wi-Fi autorizzata**, su richiesta della persona. Il primo tentativo si fermava con "il file esiste già", perché Windows aveva già ricopiato la regola nel firewall di WSL. Con la versione corretta non è servito il permesso di Windows: rete e firewall erano già a posto. Dal PC, `galleria.local` risponde con l'indirizzo giusto.
- **Launcher nuovo sull'HD**: più reti autorizzate, avviso quando il PC è su una rete non autorizzata, indirizzi da mettere nell'app. Corretti anche la cartella dell'HD tenuta aperta dopo il doppio clic, l'espulsione rifiutata scambiata per un ricollegamento, l'HD tolto e rimesso in meno di un minuto, i clic persi, il testo fuori dal riquadro e lo spazio richiesto su C. 17 prove automatiche su 17, e pagina provata con un finto HD.
- **Errore di Claude**: il primo launcher di prova ha chiuso quello vero per 52 secondi. La galleria è rimasta accesa e non si è perso nulla. Corretto e riprovato: ora una prova lascia acceso quello vero.
- **Telefono dalla seconda Wi-Fi: funziona.** Collegato dalla persona, che ha aperto l'app tre volte. Alle 20:29 la galleria ha ricevuto un collegamento dalla Wi-Fi e sono arrivate 8 foto, tutte sull'HD con l'impronta giusta. L'app ha usato anche l'indirizzo Tailscale, che sulla stessa Wi-Fi ora va diretto (55 ms) invece che da un server intermedio. Bastano quindi le regole normali del firewall di Windows.
- **"Rete esterna" impostata dalla persona**: dalle 22:14 l'app si sincronizza, e i collegamenti registrati dalle 22:22 arrivano tutti all'indirizzo di casa del PC. 212 file nuovi rispetto alle 20:31, tutti con l'impronta giusta. L'altro indirizzo, quello di Tailscale, serve fuori casa: il passaggio automatico non è ancora stato provato.
- **Preparata l'unione del vecchio Immich**, solo leggendo `E:`: 353 dei suoi 5.685 file sono già arrivati dal telefono, ne restano 5.332 (97 GB). Riletti tutti da `E:` in 5 minuti, nessuno è rovinato. Un campione di 94 file di `7_FOTO` è identico sui due dischi.
- **Trovato e corretto un difetto del launcher**: ogni foto arrivata dal telefono veniva scritta due volte sull'HD e riletta altre due. Ora Immich la sposta e basta (nella prova 333 spostamenti e nessuna ricopia). Il launcher nuovo si è messo al posto di quello vecchio e ha riacceso Immich da solo: galleria ferma 6 secondi, conti identici prima e dopo. Prima, una copia del database sull'HD, riletta.
- **Scritto e provato `pc/unisci-immich.py`** su una galleria finta, con 551 file veri del vecchio Immich: Live Photo, preferiti, album, foto protette, un file da 746 MB. Fermato a metà due volte e con la galleria riavviata durante la copia, è ripartito da solo. Alla fine tutti i file sono uguali agli originali. Con sei guasti messi apposta (file rovinato, sparito, nel cestino, fuori dall'album, non più preferito, Live Photo senza video) la verifica li ha trovati tutti. Galleria finta poi tolta.
- **Copiate su `D:` le 71 foto che mancavano a `7_FOTO`**, rilette e uguali agli originali. Immich le ha lette: 9.469 file nell'archivio, nessuno finito nel cestino.
- **Copia vera partita alle 23:09**, dopo che la persona ha creato la chiave: i primi 141 file sono tutti a posto, con l'impronta e il peso giusti.
- **Non provati**: app fuori casa con la "Rete esterna", passaggio vero del PC da una Wi-Fi all'altra, richiesta del permesso di Windows con la versione nuova, HD vero staccato e ricollegato.

### 22/12/2026

- **`chkdsk D: /scan`** sul PC: un descrittore di sicurezza rovinato in `$Secure`, 0 KB in settori danneggiati. Da riparare con `/spotfix` prima di scrivere sul disco.
- **`casa-admin.ps1`** lanciato dalla persona: Wi-Fi di casa privata, regola del firewall per la porta 2284, attività "Cloud Gallery" in esecuzione. Raggiungibilità dal telefono non ancora provata.
- **`chkdsk D: /spotfix`**: errore corretto, il nuovo `/scan` non trova problemi. Nessun file delle foto cambiato negli ultimi due giorni.
- **`analizza.ps1 casa` non riuscito**: dopo il distacco forzato Docker non vede più D: e poi si blocca anche WSL. Corretto negli script il controllo di Docker, che lo credeva acceso anche quando rispondeva con un errore. Serve riavviare il PC.
- **PC riavviato**: la sorveglianza è partita da sola, Docker Desktop no (acceso con `sblocca-docker.ps1`). **`analizza.ps1 casa` riuscito**: `D:\immich` contiene i file `.immich` e la copia del database, Immich risponde su `localhost:2284` e il disco con le vecchie foto resta in sola lettura. Da Wi-Fi e Tailscale non si può provare dal PC stesso, e il Pi 3 è spento: manca la prova dal telefono. I 21 GB in più visti da `chkdsk` erano temporanei: di nuovo 404 GB liberi.
- **Primo backup dal telefono riuscito**: 465 file in `D:\immich\library\admin\<anno>\<mese>\<giorno>`, arrivati tra le 6:17 e le 6:33. Sono per ora solo nel database di questo PC: la prossima copia del database sull'HD li comprenderà.
- **Piano del launcher approvato**: un file sull'HD che avvia la galleria su qualunque PC Windows o Linux, con controlli, rete, cartelle, anteprima dello spazio con linea del tempo, telefono con QR. Il database viaggia sull'HD come copia, le anteprime restano sul PC, e l'HD lavora poco e solo in sequenza.
- **Launcher scritto** (`launcher/`, Go, un file per Windows e uno per Linux, compilato dentro Docker con `launcher\costruisci.ps1`). `--controlla` sul PC vero: tutto a posto, solo l'avviso della batteria.
- **Provato su un "PC nuovo" simulato**, con progetto Docker, porta 2286 e cartella separati: la galleria vera non è stata toccata. Il ripristino dal finto HD ha dato conti identici (8.787 foto, 1.614 video, 332 persone, 6 con nome), con le anteprime copiate dall'HD. Poi Immich acceso in 8 secondi, "Stacca in sicurezza" (nessuna scrittura sull'HD perché non era cambiato nulla), anteprima con linea del tempo, QR, pannello, diagnosi e rapporto senza password. La prova è stata poi rimossa del tutto.
- **Problemi trovati dalle prove e corretti**: copia del database fatta mentre il telefono mandava foto, con conti diversi dalla copia (ora copia e conti vengono dalla stessa fotografia del database); Immich che su un PC nuovo non partiva per i file `.immich` mancanti nelle sue cartelle sul PC; un avvio fallito ritentato ogni minuto (ora sempre più di rado); Immich riacceso dopo uno stacco con espulsione rifiutata.
- **Link dell'app nei QR** controllati con la guida ufficiale di Immich: App Store e Google Play corrispondono. La pagina di Google Play non si è lasciata leggere direttamente.
- `pc\analizza.ps1` ora si fa da parte quando il launcher gestisce il PC.
- **Passaggio riletto prima di farlo, due correzioni**: le anteprime ora si salvano sull'HD anche con Immich acceso, senza lasciare file a metà (provato in un volume Docker a parte, quattro casi). Se il passaggio non riesce, `analizza.ps1` torna a gestire il PC anche dopo un riavvio. La protezione di `analizza.ps1` è stata provata da sola, senza toccare la galleria.
- **Spegnimento improvviso del PC** dopo le 9:03, riacceso alle 21:27 e HD collegato alle 22:42. Il database si è recuperato da solo. I 792 file arrivati dal telefono dalle 8:00 allo spegnimento sono integri: impronta uguale a quella registrata da Immich. Docker, partito prima dell'HD, non lo vedeva: la vecchia sorveglianza l'ha riavviato, e Immich era di nuovo acceso 5 minuti e mezzo dopo.
- **Difetti del launcher trovati così e corretti**: perdeva il testo degli errori di Docker, quindi nessuna correzione automatica poteva scattare; non riconosceva Docker che non vede l'HD; in quel caso le anteprime sarebbero finite in una cartella finta, sembrando salvate sull'HD. Ora prima di accendere Immich controlla che Docker legga l'HD. Prove automatiche con gli errori veri.
- **Passaggio al launcher riuscito** in meno di 6 minuti, con Immich spento meno di uno: conti identici prima e dopo (9.086 foto, 1.768 video, 343 persone di cui 6 con nome, 13 album). Launcher copiato sull'HD e aperto da lì. Avvio automatico attivo e scritto nel registro vero di Windows.
- **Anteprima con i dati veri**: 537 GB in 24.353 file, dal 2001 a oggi, elenco letto in 13 secondi. Zoom da anni a mesi a giorni provato.
- **Rete di casa e vecchia attività confermate dalla persona** nella pagina, con il permesso di Windows. Controllato: attività tolta, Wi-Fi privata, porta 2284 aperta solo sulle reti private e bloccata sulle pubbliche, sia nel firewall di Windows sia in quello di WSL. `galleria.local` risponde sulla rete con l'indirizzo giusto.
- **Telefono provato dalla persona**: `galleria.local` si apre. Il backup è ripreso da solo dopo il passaggio: 14 file nuovi tra le 23:12 e le 23:13.
- **Primo stacco vero dell'HD non riuscito**: galleria salvata e riletta (9.094 foto, 1.774 video), ma Windows ha rifiutato più volte di espellere il disco. All'inizio lo tenevano aperto Docker e Windows, poi, spento Docker, solo Windows. Il messaggio del launcher ("richiesta non valida") nascondeva il motivo vero.
- **Creato `pc/stacca-hd.ps1`**: dice chi usa l'HD e, se è solo Windows, scrive i dati rimasti in memoria, chiude il volume come fa `chkdsk` e lo fa espellere. Provati i controlli, i rifiuti e il riconoscimento di chi lo usa.
- **Primo tentativo con `stacca-hd.ps1` non riuscito** (23:34): la chiusura del volume funziona, e dopo ogni riapertura l'HD risulta integro, ma Windows rifiuta ancora l'espulsione. Aggiunte la ricerca della causa tra i programmi di sistema e, come ultima risorsa, il disco messo fuori linea fino al prossimo collegamento. Questa parte non è ancora provata: serve il permesso della persona.
- **Non provati**: espulsione vera dell'HD e ricollegamento, avvio automatico dopo un riavvio.

### 21/12/2026

- **Disco riportato sul PC** dalla persona. Windows lo segna da controllare, perché è stato staccato dal Pi 3 senza smontarlo. Il disco fisico risulta sano, e dal 20/12 non è cambiato nessun file.
- **PC come galleria di casa**: aggiunti `analizza.ps1 casa` e `sorveglia`, `pc/casa.yml`, `pc/casa-admin.ps1`, `pc/sblocca-docker.ps1` e `docs/7-pc-in-casa.md`. Provati con una cartella finta al posto del disco. Senza i file `.immich` Immich si rifiuta di partire. Togliendo e rimettendo il "disco", la sorveglianza ferma e riaccende Immich. Da casa non è ancora raggiungibile: serve la regola del firewall di `casa-admin.ps1`, che non è stata provata. Nessun telefono ancora collegato.

Le attività fino al 20/12 sono in [docs/storico.md](docs/storico.md).
