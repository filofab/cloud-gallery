# Configurare il telefono

Sul telefono serve l'app Tailscale, collegata allo stesso account e **attiva**: gli indirizzi qui sotto funzionano così sia in casa sia fuori.

## Con un nodo (Pi 3): PhotoSync

L'app [PhotoSync](https://www.photosync-app.com) esiste per iPhone e Android. Serve la versione a pagamento: quella gratuita converte gli HEIC in JPEG e perde qualità. L'invio automatico in background è nella versione Premium.

Crea una destinazione **SFTP**:

| Campo | Valore |
|---|---|
| Server | l'indirizzo Tailscale in `MACCHINE.md`: per `pi3` è `100.77.107.2` |
| Porta | 22 |
| Utente | `galleria` |
| Password | quella scelta con `sudo passwd galleria` |
| Cartella | `/foto/telefono/` più un nome per il telefono, per esempio `/foto/telefono/iphone` |

Nelle impostazioni di trasferimento (i nomi cambiano un po' tra versioni):

- formato **originale** per foto e video, nessuna conversione;
- Live Photo: foto **e** video;
- sottocartelle per data, se vuoi;
- **eliminazione dopo il trasferimento: spenta**, sempre.

Prova con poche foto prima di mandare tutto. Per il primo trasferimento: telefono in casa e in Wi-Fi, Pi collegato con il cavo, telefono in carica, app aperta. Se è troppo lento si può usare, solo per quella volta, l'indirizzo di casa del Pi (`hostname -I`) al posto di quello Tailscale.

## Con la centrale (Pi 5): Immich

Installa l'app Immich e inserisci l'indirizzo Tailscale della centrale: `http://<indirizzo>:2283`, oppure quello `https://` creato con `tailscale serve`. Attiva il backup e scegli gli album.

Su iPhone attiva "Aggiorna app in background" e apri l'app ogni tanto: è iOS a decidere quando lavora in background.

## Se usi Foto di iCloud

Controlla in Impostazioni > il tuo nome > iCloud > Foto.

- **Cancellare una foto dall'iPhone la cancella anche da iCloud** e dagli altri dispositivi Apple.
- Con "Ottimizza spazio iPhone" sul telefono ci sono solo versioni ridotte: l'app deve prima scaricare gli originali. Serve Wi-Fi e un po' di spazio libero.

## Liberare spazio

Solo quando sono vere **tutte** queste condizioni:

1. le foto sono su due dischi fisici diversi;
2. `sudo scripts/verifica.sh` ha appena risposto `OK: due copie identiche`;
3. hai aperto dal disco qualche foto e qualche video, anche vecchi, e si vedono bene;
4. sai cosa succede a iCloud (sopra).

Poi:

- **con Immich**: profilo > Libera spazio. L'app propone solo ciò che è già sul server. Su Android tieni sul telefono gli album di WhatsApp, o le immagini spariscono dalle chat;
- **con il solo nodo**: cancella a mano dall'app Foto, partendo dai periodi più vecchi.

Lo spazio si libera davvero quando svuoti "Eliminati di recente". Aspetta qualche giorno prima di farlo: è l'ultima rete di sicurezza.
