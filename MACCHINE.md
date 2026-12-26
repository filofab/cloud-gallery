# Macchine e dischi

Da aggiornare dopo ogni installazione o cambio di disco. Niente password e niente chiavi.

## Macchine

| Nome | Modello | Ruolo | Indirizzo Tailscale | Sessione Claude | Note |
|---|---|---|---|---|---|
| pi3 | Raspberry Pi 3 Model B, 1 GB, Debian 13 | nodo | 100.77.107.2 | claude-gallery-pi3 | nodo installato, ora senza disco (il disco è tornato sul PC il 21/12) |
| pc | PC Windows 11 portatile, NVIDIA RTX 3050 | galleria di casa (Immich, porta 2284) | 100.116.163.31 | | Due Wi-Fi autorizzate: l'indirizzo numerico cambia con la rete e lo mostra il launcher, `galleria.local` vale su tutte e due. Gestita dal launcher dal 22/12, con avvio automatico: `docs/8-launcher.md` |

## Dischi

| Macchina | Uso | Disco (modello, capacità) | File system | UUID | Note |
|---|---|---|---|---|---|
| pc | foto (`D:`) | WD Elements, 1 TB, USB 2 | NTFS | 6E1EF80E1EF7CD59 | **già pieno di foto e video, mai formattare**. Sul Pi 3 dal 20/12, di nuovo sul PC dal 21/12. Foto del telefono in `D:\immich`, launcher e copie in `D:\_cloud-gallery`. Su una centrale: archivio `francesco-1tb` |
| pc | seconda copia delle vecchie foto (`E:`) | SSD USB, 512 GB, il nome letto è incompleto | NTFS | 04FC014EFC013C04 | **pieno di file della persona, mai formattare**. Vecchio Immich in `E:\immich-upload` e copia di un OneDrive non più collegato, con `7_FOTO`: tutti e due uniti a `D:` il 25/12 e lasciati anche qui, senza anteprime e video convertiti. `3_FPV ed altro` è solo qui. Collegato dal 24/12. Per il launcher si chiama `ssd-512gb`; per ora non riceve foto e non è in galleria. Il 13/09 Windows ne ha riparato il file system (cartella `found.000`) |

Uso: `foto`, `copia`, `veloce` oppure `archivio <nome>`.

## Collegamenti

| Chi raccoglie | Da chi | Dal |
|---|---|---|
