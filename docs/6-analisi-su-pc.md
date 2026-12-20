# Analizzare un disco su un PC

Un Raspberry impiega giorni a cercare i volti in un archivio grande, e un Pi 3 non può farlo. Un PC Windows con scheda NVIDIA fa il lavoro una volta sola, poi la centrale lo riprende: volti, nomi delle persone, mappa e anteprime.

Il disco si apre in **sola lettura**. Intanto può fare da disco `foto` su un nodo: le foto nuove finiscono in `telefono/`, che l'analisi ignora.

## Sul PC

Servono Docker Desktop acceso, la repo, e su C: circa 15 GB per i programmi più 1 GB ogni 2000 foto. Dalla cartella della repo:

```powershell
powershell -ExecutionPolicy Bypass -File pc\analizza.ps1 avvia -Disco D:\ -Nome francesco-1tb
```

Il nome resta quello del disco anche sulla centrale. Per saltare cartelle aggiungi per esempio `-Escludi 'giochi;filo/programmi'`. `?` sostituisce un carattere, e va usato al posto delle parentesi.

```powershell
powershell -ExecutionPolicy Bypass -File pc\analizza.ps1 account
```

Nome, email e password li scrive la persona. È l'account che poi userà sulla centrale. Da qui la lettura parte da sola; la galleria è su <http://localhost:2284>.

```powershell
powershell -ExecutionPolicy Bypass -File pc\analizza.ps1 stato
```

Quanto dura dipende dal disco, perché Immich legge ogni video per intero: un hard disk USB 2 fa circa 30 MB/s, cioè più di 4 ore per 450 GB di video. Il PC non deve andare in sospensione.

Per avere presto volti e mappa si possono lasciare i video alla centrale: quando tutte le foto hanno data e luogo, `solo-foto` toglie i video dalla coda. Restano in galleria, senza anteprima, finché la centrale non li legge.

Se dice che alcuni file non sono riusciti, lancia una volta `completa` al posto di `stato`: riprova solo quelli. Se restano gli stessi, sono file rovinati.

Quando dice "Analisi finita", in Esplora > Persone si possono dare i nomi ai volti e unire i doppioni: anche questo passa alla centrale. Poi:

```powershell
powershell -ExecutionPolicy Bypass -File pc\analizza.ps1 esporta -Dove C:\Users\<utente>\Documents
```

Crea `analisi-<nome>-<data>` con database e anteprime. **Contiene volti e luoghi di persone vere**: va tenuta su un disco proprio, mai su GitHub. Se cambi qualcosa in galleria, esporta di nuovo.

Prima di staccare il disco, e poi espellerlo da Windows:

```powershell
powershell -ExecutionPolicy Bypass -File pc\analizza.ps1 ferma
```

## Sulla centrale

Va fatto su una centrale **nuova**, prima di creare l'account: il ripristino sostituisce tutto il contenuto di Immich. La versione di Immich deve essere la stessa del PC.

```bash
sudo scripts/installa-centrale.sh pi5
scripts/disco.sh elenco
sudo scripts/disco.sh collega <UUID> archivio francesco-1tb
sudo scripts/riprendi.sh /percorso/analisi-francesco-1tb-<data>
```

Lo script controlla versione, nome del disco e spazio, poi dice cosa premere nella pagina di benvenuto.

Dopo il ripristino:

1. `sudo scripts/scansiona.sh chiave`, poi `sudo scripts/scansiona.sh`: legge solo ciò che è cambiato o che manca. Se il PC ha fatto solo le foto, i video partono qui e ogni notte la centrale prosegue da sola: con un disco USB 2 servono più di 4 ore per 450 GB.
2. In Impostazioni account > Chiavi API elimina `analisi-su-pc`.
3. Se il disco ha fatto da `foto` su un nodo, le foto in `telefono/` si importano: [3-collegare.md](3-collegare.md#c-dal-pi-3-al-pi-5), punto 3, con `/srv/cloud/archivi/<nome>/telefono` al posto di `/srv/cloud/dischi/foto/nodi/pi3`.

La centrale ha bisogno di un suo disco `foto` ext4: il disco analizzato resta un archivio.

## Se qualcosa non va

| Sintomo | Rimedio |
|---|---|
| "Docker Desktop non è acceso" | aprilo e aspetta che dica "running" |
| errore sulla GPU | in `pc/.env` scrivi `VARIANTE=` senza altro e rilancia `avvia`: usa il processore, più lento |
| numeri fermi per molto tempo | `docker logs --tail 50 cg_pc_server` e `docker logs --tail 50 cg_pc_volti` |
