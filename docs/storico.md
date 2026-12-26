# Storico

Le attività più vecchie, spostate dal [diario](../DIARIO.md).

## 20/12/2026

- **Progetto creato**: script, guide e configurazione per nodo e centrale (Immich v4.0.0).
- **Nodo provato** su un Raspberry simulato: 45 prove su 45, più il ripristino dopo un disco rotto. Corretto: un file rovinato nella seconda copia veniva segnalato ma mai riparato, ora c'è `copia.sh a-fondo`.
- **Centrale provata** su un Raspberry simulato: 43 prove su 46. Le 3 fallite avevano una sola causa, i volti persi mentre si scaricavano i modelli. Corretto in `scansiona.sh` e riprovato con successo.
- **Pi 3 preparato** dalla sessione PI3: chiave di accesso alla repo, repo scaricata, controllo in sola lettura.
- **Disco da 1 TB esaminato** sul PC: file system integro, circa 8.800 immagini e 1.170 video, 404 GB liberi.
- **Analisi su PC creata e provata** (`pc/analizza.ps1`, `scripts/riprendi.sh`): account, volti, luoghi e anteprime trasferiti su una centrale vuota simulata, e la rilettura non ha rifatto nulla.
- **Immich temporaneo avviato** sul PC con il disco vero in sola lettura. Macchine di prova rimosse.
- **Scansione del disco avviata** sul PC, dopo che la persona ha creato l'account. All'inizio era quasi ferma: limitata la lettura a un file alla volta (anche per la centrale, in `centrale/esempio.env`) e messe le foto prima dei video.
- **Risultato salvato e verificato**: il database, ripristinato in un contenitore temporaneo, è identico all'originale, e le anteprime ci sono tutte (16.857).
- **Analisi delle foto completata** sul PC in circa un'ora e mezza. Due foto non riuscite al primo giro, recuperate con `completa`.
- **Video lasciati alla centrale**: tolti dalla coda sul PC (`analizza.ps1 solo-foto`) e insegnato a `scansiona.sh` a riprendere video, anteprime e volti mancanti, un gruppo alla volta. Provato con un finto Immich, non ancora su una centrale vera.
- **Diario e regole** aggiunti alla repo. Verificato sul PC che una sessione nuova li carichi da sola, e sul Pi 3 che possa scrivere su GitHub.
- **Tensione del Pi 3**: un calo di 6 secondi alle 21:04, prima che il disco fosse rilevato, mentre si spostavano dispositivi USB. Poi 2 minuti di lettura dal disco (4,2 GB) senza altri cali. La scrittura prolungata non è stata provata.
- **Disco da 1 TB collegato e nodo `pi3` installato** sul Raspberry vero. Trovato un errore: la cartella `telefono` è di root con permessi 755, quindi `galleria` non può scriverci. Da correggere prima di usare il telefono.
- **Errore dei permessi corretto** in `installa-nodo.sh`: con `ntfs3` la cartella `telefono` ora appartiene a `galleria`, e lo script controlla che possa scriverci. Rilanciato sul pi3 con successo. Password di `galleria` impostata dalla persona.
- **Telefono**: deciso di aspettare il Pi 5 e usare l'app Immich. Il Pi 3 resta pronto via SFTP ma non riceve nulla.
