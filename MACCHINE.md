# Macchine e dischi

Da aggiornare dopo ogni installazione o cambio di disco. Niente password e niente chiavi.

## Macchine

| Nome | Modello | Ruolo | Indirizzo Tailscale | Sessione Claude | Note |
|---|---|---|---|---|---|
| pi3 | Raspberry Pi 3 Model B, 1 GB, Debian 13 | nodo | 100.77.107.2 | claude-gallery-pi3 | nodo installato, telefono non collegato: si aspetta la centrale |
| pc | PC Windows 11, NVIDIA RTX 3050 | analisi temporanea | | | non è un server: serve solo per `pc/analizza.ps1` |

## Dischi

| Macchina | Uso | Disco (modello, capacità) | File system | UUID | Note |
|---|---|---|---|---|---|
| pi3 | foto | WD Elements, 1 TB, USB | NTFS | 6E1EF80E1EF7CD59 | **già pieno di foto e video, mai formattare**. Foto analizzate sul PC, collegato al Pi 3 il 20/12/2026, senza hub alimentato. Sulla centrale: archivio `francesco-1tb` |

Uso: `foto`, `copia`, `veloce` oppure `archivio <nome>`.

## Collegamenti

| Chi raccoglie | Da chi | Dal |
|---|---|---|
