# Collegare dischi e macchine

| Situazione | Sezione |
|---|---|
| ho un disco con altre foto e lo attacco alla centrale | [A](#a-un-disco-con-altre-foto) |
| ho un altro Raspberry, qui o in un'altra casa, con il suo disco | [B](#b-un-altro-raspberry) |
| passo dal Pi 3 al Pi 5 con Immich | [C](#c-dal-pi-3-al-pi-5) |
| ho già due Immich | [D](#d-due-centrali) |
| il disco del nodo contiene anche vecchie foto | [E](#e-il-disco-del-nodo-contiene-anche-vecchie-foto) |

**Regola sui doppioni.** Immich riconosce le foto *caricate o importate* dal contenuto, quindi scarta i doppioni. Quelle sui dischi esterni e raccolte da altre macchine le riconosce solo dal percorso: se la stessa foto è anche sul telefono, compare due volte. Perciò l'archivio del telefono si importa (C), i vecchi archivi si collegano (A, B).

## A. Un disco con altre foto

Le foto restano sul disco, che viene aperto in sola lettura. Va bene anche NTFS o exFAT.

```bash
scripts/disco.sh elenco
sudo scripts/disco.sh collega <UUID> archivio vacanze
sudo scripts/scansiona.sh mostra archivio vacanze
```

Compaiono nella galleria, nei volti e sulla mappa. Per toglierlo senza sorprese: elimina prima la raccolta in Immich (Amministrazione > Librerie esterne), poi `sudo scripts/disco.sh scollega archivio vacanze`. I file sul disco restano.

Un archivio è **una sola copia**: la copia notturna non lo include.

## B. Un altro Raspberry

La macchina nuova si installa come nodo ([1-nodo.md](1-nodo.md)), poi la centrale ne raccoglie le foto ogni notte via Tailscale, senza poterle modificare. Così esistono su due macchine.

Esempio: `pi5` raccoglie da `casa-mare`.

```bash
# 1. su pi5: stampa la chiave pubblica (si può copiare in chat)
sudo scripts/collega.sh chiave

# 2. su casa-mare: autorizza pi5
sudo scripts/collega.sh autorizza pi5 'ssh-ed25519 AAAA...'

# 3. su pi5: collega, copia e mostra
sudo scripts/collega.sh aggiungi casa-mare <indirizzo Tailscale di casa-mare>
sudo scripts/copia.sh
sudo scripts/scansiona.sh mostra nodo casa-mare
```

Controlla che sul disco `foto` della centrale ci sia spazio per le foto dell'altra macchina. Le due macchine devono essere nella stessa rete Tailscale, oppure condivise tra i due account.

Aggiorna la tabella "Collegamenti" in `MACCHINE.md`.

## C. Dal Pi 3 al Pi 5

Obiettivo: il telefono usa l'app Immich, il Pi 3 diventa il posto della seconda copia.

1. Installa la centrale ([2-centrale.md](2-centrale.md)) e crea l'account.
2. Porta sul Pi 5 l'archivio del Pi 3: punti 1, 2 e 3 della sezione B con `pi5` e `pi3`, **senza** l'ultimo comando (`mostra nodo`), altrimenti le foto comparirebbero due volte.
3. Importalo in Immich. La chiave API si crea in Immich, con permesso "tutti"; si può eliminare subito dopo.

```bash
read -rsp 'Chiave API: ' IMMICH_API_KEY; export IMMICH_API_KEY
sudo --preserve-env=IMMICH_API_KEY docker run --rm -it --network host \
  -v /srv/cloud/dischi/foto/nodi/pi3:/import:ro \
  -e IMMICH_INSTANCE_URL=http://127.0.0.1:2283/api -e IMMICH_API_KEY \
  ghcr.io/immich-app/immich-cli:latest upload --recursive /import
```

4. Controlla in Immich che il numero di foto e video torni.
5. Sul telefono installa Immich e attiva il backup: le foto già importate vengono riconosciute e non ricaricate. Poi spegni l'invio automatico di PhotoSync.
6. Inverti il verso, così il Pi 3 raccoglie gli originali e i backup del database dal Pi 5:

```bash
sudo scripts/collega.sh togli pi3                                  # su pi5
sudo scripts/collega.sh chiave                                     # su pi3
sudo scripts/collega.sh autorizza pi3 'ssh-ed25519 AAAA...'        # su pi5
sudo scripts/collega.sh aggiungi pi5 <indirizzo Tailscale di pi5>  # su pi3
sudo scripts/copia.sh && sudo scripts/verifica.sh                  # su pi3
```

7. La cartella `nodi/pi3` sul Pi 5 ora è un doppione dentro la stessa macchina. Si può eliminare **solo** dopo una verifica riuscita e con conferma esplicita della persona.

## D. Due centrali

Due Immich non si possono unire. Scegli quella da tenere e tratta l'altra come una fonte di foto: scarica i suoi originali o collega il suo disco, poi importa come al punto C3. Album e nomi dei volti dell'altra vanno rifatti. Più persone usano la stessa centrale con un account ciascuna.

## E. Il disco del nodo contiene anche vecchie foto

Un disco già pieno può fare da `foto` su un nodo: si collega così com'è e le foto nuove finiscono in `telefono/`, accanto al resto. La raccolta della sezione B prende solo `telefono/`, quindi quando arriva la centrale il disco si sposta lì come archivio:

1. Prima fai una copia completa del disco su un altro: vedi [5-backup-ripristino.md](5-backup-ripristino.md).
2. Sul nodo: `sudo scripts/disco.sh scollega foto`.
3. Sulla centrale, che ha un suo disco `foto` ext4: sezione A, con il nome scritto in `MACCHINE.md`.
4. Se il disco è stato analizzato su un PC, prima di creare l'account segui [6-analisi-su-pc.md](6-analisi-su-pc.md#sulla-centrale): volti e mappa sono già pronti.
5. Le foto in `telefono/` si importano come al punto C3, da `/srv/cloud/archivi/<nome>/telefono`.
