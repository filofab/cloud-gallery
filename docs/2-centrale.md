# Installare la centrale con Immich

Serve una macchina a 64 bit con 8 GB di RAM (minimo 6; con 4 i volti restano spenti), per esempio un Pi 5. Di centrale ce n'è una sola.

## Dischi

| Hai | Colleghi |
|---|---|
| un solo disco | `foto`, meglio se SSD |
| un SSD e un hard disk | SSD come `veloce` (database e anteprime), hard disk come `foto` (originali) |
| un disco in più | `copia`: senza, non si cancella nulla dal telefono |

`foto` e `veloce` devono essere ext4. I dischi NTFS o exFAT con vecchie foto si collegano come `archivio` ([3-collegare.md](3-collegare.md)). Anche con un SSD, lascia il sistema sulla microSD (almeno 32 GB: i programmi di Immich ne occupano diversi) e usa l'SSD per i dati.

## Installazione

1. Repo, Tailscale e dischi: come ai punti 1, 2 e 3 di [1-nodo.md](1-nodo.md).
2. Controlla se c'è una versione stabile più nuova di Immich e, se serve, aggiorna i file (sotto, "Versione di Immich").
3. Installa:

```bash
sudo scripts/installa-centrale.sh pi5
```

Lo script installa Docker, crea `centrale/.env` con una password casuale, avvia Immich e programma le operazioni notturne.

4. Apri l'indirizzo che lo script stampa e crea il tuo account: il primo è l'amministratore. Per gli altri di casa: Amministrazione > Utenti.
5. Crea una chiave API e salvala, così le foto dei dischi esterni si aggiornano da sole:

```bash
sudo scripts/scansiona.sh chiave
```

6. Per avere un indirizzo `https://` dentro Tailscale: `sudo tailscale serve --bg 2283`. Lo vedono solo i tuoi dispositivi. In alternativa va bene anche `http://<indirizzo Tailscale>:2283`.
7. `sudo scripts/claude-remoto.sh`, poi aggiorna `MACCHINE.md`.

La prima analisi di un archivio grande su un Raspberry dura a lungo, anche giorni: la galleria si può usare intanto. I volti compaiono in Esplora > Persone, e si dà loro un nome a mano.

## Impostazioni bloccate

Alcune voci nelle impostazioni di Immich appaiono bloccate perché arrivano da `centrale/.env`. La più importante è la scansione automatica delle librerie, spenta apposta: con un disco staccato Immich metterebbe tutte le sue foto nel cestino. Ci pensa `scripts/scansiona.sh`, che salta i dischi staccati. Non avviare la scansione dall'interfaccia se un disco è scollegato.

## Versione di Immich

`centrale/docker-compose.yml` è il file ufficiale, senza modifiche. Le nostre aggiunte stanno in `docker-compose.override.yml`.

Per aggiornare, leggi prima le note su <https://github.com/immich-app/immich/releases> (le versioni x.0.0 possono chiedere passaggi in più), fai `sudo scripts/copia.sh`, poi:

```bash
cd centrale
V=v4.0.0   # la versione nuova
curl -fLo docker-compose.yml https://github.com/immich-app/immich/releases/download/$V/docker-compose.yml
sed -i "s/^IMMICH_VERSION=.*/IMMICH_VERSION=$V/" esempio.env
sudo sed -i "s/^IMMICH_VERSION=.*/IMMICH_VERSION=$V/" .env
sudo docker compose pull && sudo docker compose up -d
```

Aggiorna anche l'app sul telefono, poi commit e push dei due file.

## Problemi

| Sintomo | Rimedio |
|---|---|
| il database non parte e parla di "page size" | il Pi 5 usa pagine da 16 KB: aggiungi `kernel=kernel8.img` in fondo a `/boot/firmware/config.txt` e riavvia |
| Docker non parte dopo un riavvio | un disco è staccato: è voluto. Ricollegalo, poi `sudo systemctl start docker` |
| alcune foto non hanno volti, nei log c'è "Machine learning request failed" | il servizio dei volti non rispondeva, di solito perché scaricava i modelli. Ogni notte `scansiona.sh` riprova; per farlo subito: `sudo scripts/scansiona.sh` |
| tutto è lento durante la prima analisi | normale. Amministrazione > Code di lavoro mostra a che punto è |
| log | `cd centrale && sudo docker compose logs --tail 50` |
