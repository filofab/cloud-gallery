# Copie di sicurezza e ripristino

## Cosa succede da solo

Ogni notte alle 03:00 `scripts/copia.sh`:

1. raccoglie le foto dalle macchine collegate in `foto/nodi/<nome>`;
2. copia il disco `foto` sul disco `copia`, in `copia/<nome macchina>`.

Le cancellazioni non si propagano: una foto tolta dal disco principale resta nella copia. Se un file cambia o si rovina, la versione precedente finisce in `versioni/<macchina>/<data>`. Di conseguenza la copia cresce nel tempo: ogni tanto controlla lo spazio con `scripts/controlla.sh`.

Non vengono copiati i dischi `archivio`, le anteprime (si rigenerano) e il database a caldo. Di quest'ultimo Immich salva da sé una copia ogni notte alle 02:00 in `immich/backups`, e quella viene copiata.

## Controllare

```bash
scripts/controlla.sh            # in fondo: ultima copia e ultima verifica
sudo scripts/copia.sh           # copia adesso
sudo scripts/copia.sh a-fondo   # copia confrontando il contenuto: ripara i file rovinati, può durare ore
sudo scripts/verifica.sh        # rilegge tutto e confronta: può durare ore
```

Risposte di `verifica.sh`:

| Risposta | Significato |
|---|---|
| `OK: due copie identiche` | si può liberare spazio sul telefono |
| `UNA SOLA COPIA` | manca il secondo disco, o la seconda copia è su un'altra macchina: lancia la verifica lì |
| `DIFFERENZE` | apri i file elencati, sia dal disco `foto` sia da `copia`, per capire quale è buono. Se è buono quello in `foto`: `copia.sh a-fondo`, poi `verifica.sh`. La versione sostituita resta in `versioni`. Se i file rovinati ricompaiono, un disco sta cedendo: non cancellare nulla e cambialo |

Due dischi nella stessa stanza non proteggono da furto, incendio o fulmini. La protezione migliore è un Raspberry in un'altra casa ([3-collegare.md](3-collegare.md#b-un-altro-raspberry)).

## Disco `foto` rotto, su un nodo

1. `sudo scripts/disco.sh scollega foto` e `sudo scripts/disco.sh scollega copia`.
2. Collega il disco della copia in sola lettura: `sudo scripts/disco.sh collega <UUID> archivio salvataggio`.
3. Prepara un disco nuovo e collegalo come `foto` ([1-nodo.md](1-nodo.md)).
4. Riporta indietro i file:

```bash
sudo rsync -rt --info=progress2 /srv/cloud/archivi/salvataggio/pi3/ /srv/cloud/dischi/foto/
sudo scripts/installa-nodo.sh pi3
sudo chown -R galleria:galleria /srv/cloud/dischi/foto/telefono   # solo se il disco è ext4
```

5. `sudo scripts/disco.sh scollega archivio salvataggio`, ricollegalo come `copia`, poi `copia.sh` e `verifica.sh`.

Ricompaiono anche le foto cancellate prima del guasto, perché la copia le aveva conservate.

## Centrale da ricostruire

1. Riporta la cartella `immich` sul nuovo disco `foto`, come sopra. Non creare l'account.
2. `sudo scripts/installa-centrale.sh pi5` con la **stessa versione** di Immich che aveva fatto il backup.
3. Apri Immich: nella pagina di benvenuto scegli "Ripristina da backup" e prendi il file più recente.
4. Le anteprime si rigenerano da Amministrazione > Code di lavoro.

Così tornano anche album, nomi dei volti e utenti.

## Provare il ripristino

Una copia mai provata è solo una speranza. Ogni tanto apri qualche foto direttamente dal disco `copia`.
