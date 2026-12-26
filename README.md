# Cloud Gallery

Foto e video del telefono sui tuoi dischi, con Raspberry Pi.

- **Nodo** (Pi 3): riceve le foto dal telefono e le salva su un disco.
- **Centrale** (Pi 5 da 8 GB): [Immich](https://immich.app), cioè galleria, riconoscimento dei volti, mappa e ricerca.

Telefono, Raspberry e galleria si parlano attraverso [Tailscale](https://tailscale.com), in casa e fuori, senza aprire porte sul router.

Qui ci sono solo istruzioni, script e configurazione. Foto, password e chiavi non vanno mai su GitHub.

## Aprire la galleria dal PC

1. Fai doppio clic su **Avvia Galleria.exe**, sull'HD: si apre la dashboard. Se il launcher è già acceso, basta scrivere nel browser `http://127.0.0.1:2290`.
2. Nella dashboard premi **Apri Immich** ed entra con il tuo account.

![La dashboard, pagina Pannello](docs/immagini/dashboard.png)

| L'accesso a Immich | La libreria |
|---|---|
| ![Pagina di accesso di Immich](docs/immagini/accesso.png) | ![La libreria di Immich](docs/immagini/immich.png) |

Tutte le spiegazioni sono nella dashboard, alla voce **Guida**: indirizzi da tenere a portata di mano, altri computer e telefoni, altri HD, cosa fare se qualcosa non si apre.

![La dashboard, pagina Guida](docs/immagini/guida.png)

## Più dischi

Dalla dashboard si vedono tutti gli HD e SSD usati, anche quando non sono collegati, e si staccano uno per uno. Si possono mostrare in galleria le foto di un altro HD senza copiarle, scegliere in che ordine riempirli, cercare su quale disco sta un file, fare una seconda copia riletta e confrontata, e passare a un HD più grande.

![Pagina Dischi](docs/immagini/dischi.png)

| Cercare un file | Fare una copia |
|---|---|
| ![Pagina Cerca](docs/immagini/cerca.png) | ![Pagina Copie](docs/immagini/copie.png) |

Dati e foto delle immagini sono di esempio.

## Su una macchina nuova

1. Installa Raspberry Pi OS Lite **a 64 bit** con Raspberry Pi Imager, attivando SSH.
2. Dai alla macchina l'accesso a questa repo e clonala: [docs/1-nodo.md](docs/1-nodo.md#1-scaricare-la-repo).
3. Apri `claude` nella cartella e scrivi "installa questa macchina". Le istruzioni sono in [CLAUDE.md](CLAUDE.md).

Senza Claude: lancia `scripts/controlla.sh` e segui la guida del ruolo consigliato.

## Guide

1. [Installare un nodo](docs/1-nodo.md)
2. [Installare la centrale con Immich](docs/2-centrale.md)
3. [Collegare dischi e macchine](docs/3-collegare.md)
4. [Configurare il telefono e liberare spazio](docs/4-telefono.md)
5. [Copie di sicurezza e ripristino](docs/5-backup-ripristino.md)
6. [Analizzare un disco su un PC](docs/6-analisi-su-pc.md)
7. [Il PC come galleria di casa](docs/7-pc-in-casa.md)
8. [Il launcher sull'HD: la galleria su qualunque PC](docs/8-launcher.md)
9. [Unire un vecchio Immich, o una cartella di foto](docs/9-unire-vecchio-immich.md)

Macchine e dischi in uso: [MACCHINE.md](MACCHINE.md)

A che punto siamo e cosa è stato fatto: [DIARIO.md](DIARIO.md). Le sessioni Claude lo leggono da sole, purché aperte **dentro la cartella della repo**.

## Prima di cancellare foto dal telefono

Servono due copie su due dischi diversi, e `sudo scripts/verifica.sh` deve rispondere `OK: due copie identiche`.
