# Unire un vecchio Immich alla galleria di casa

Per portare nella galleria le foto di un Immich usato in passato: file, date, album, preferiti, Live Photo e cartella protetta. Il vecchio Immich non serve acceso: bastano la sua cartella (con `library` e `backups`) e la galleria accesa dal launcher.

Lo fa `pc/unisci-immich.py`, sul PC. Serve solo Python 3, senza altri programmi.

## Cosa garantisce

- **Dal vecchio disco legge soltanto.** L'unico comando che cancella qualcosa è `superfluo --cancella`, e solo dopo una verifica riuscita.
- **Niente doppioni con il telefono**: ogni file si riconosce dal contenuto, non dal nome. Quelli che la galleria ha già non si copiano.
- **Si può fermare e rilanciare** in ogni momento: riparte da dove era. Se la galleria si riavvia, aspetta e riprova. Un file interrotto a metà lo butta Immich da solo.
- **Le foto della cartella protetta restano protette**: vanno direttamente lì e non passano dalla galleria normale.
- **Un file alla volta**, aspettando che Immich abbia letto quello prima: l'HD non salta da un punto all'altro.
- Si ferma se sull'HD resterebbero meno di 60 GB liberi (`--margine`).

Volti e ricerca non si importano: li rifà Immich, con la scheda NVIDIA in poco tempo. I nomi già dati valgono anche per le foto nuove.

## Passi

1. **Guardare cosa c'è**, senza cambiare nulla:
   ```powershell
   python pc\unisci-immich.py esamina E:\immich-upload
   ```
   Usa l'ultima copia del vecchio database che contiene davvero delle foto. Dice quanti file porterà, quanti ci sono già e quanto spazio resta. Il cestino e le raccolte esterne non si portano.
2. **Chiave**: la crea la persona, nel suo terminale. Lo script chiede email e password della galleria, crea una chiave che può caricare e riempire gli album ma non cancellare, e la salva solo su quel PC.
   ```powershell
   python pc\unisci-immich.py chiave
   ```
3. **Copia**. Su un HD USB 2 circa un'ora ogni 50 GB. PC acceso e con la corrente, dischi collegati. La galleria si può usare, ma va più piano.
   ```powershell
   python pc\unisci-immich.py copia
   ```
4. **Verifica**: rilegge ogni file dall'HD e lo confronta con l'originale, poi controlla date, album, preferiti, Live Photo e foto protette. Dura quanto la lettura dei file.
   ```powershell
   python pc\unisci-immich.py verifica
   ```
5. **Fine**: toglie la chiave e salva in `_cloud-gallery\unione` l'elenco di dov'era e dov'è adesso ogni file.
   ```powershell
   python pc\unisci-immich.py fine
   ```

**Solo dopo `OK` nella verifica**, e con la conferma della persona in chat, si possono togliere dal vecchio disco le anteprime e i video convertiti (`thumbs` ed `encoded-video`): Immich li rifà da sé. Senza `--cancella` dice solo quanto pesano.
```powershell
python pc\unisci-immich.py superfluo --cancella
```

## Una cartella normale, senza Immich

`cartella DA A` copia solo i file che mancano, li rilegge e ne mantiene la data. Non sovrascrive mai. Poi, nella pagina "Cartelle" del launcher, "Fai leggere le cartelle a Immich".
```powershell
python pc\unisci-immich.py cartella "E:\Vecchie foto" "D:\Vecchie foto"
```

## Da sapere

- Alcuni video possono avere un'ora diversa da prima: Immich recente legge meglio il fuso orario. La verifica li elenca.
- Un video di Live Photo rimasto senza la sua foto resta nascosto anche nella galleria, in `immich\upload`: è al sicuro e non dà fastidio.
- Lo stato del lavoro sta in `pc\.unione`, che non va su GitHub.
- Provato con le copie di Immich 3.1.0 verso la 4.0.0. Con versioni in cui le tabelle sono diverse si ferma e lo dice.
