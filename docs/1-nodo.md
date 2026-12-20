# Installare un nodo

Un nodo riceve foto e video dal telefono e li salva su un disco. Va bene anche un Pi 3.

Serve: Raspberry Pi OS Lite a 64 bit con SSH attivo, un disco, cavo di rete per il primo trasferimento. Gli hard disk da 3,5" vogliono la propria alimentazione; quelli da 2,5" su un Pi 3 possono richiedere un hub USB alimentato.

## 1. Scaricare la repo

La repo è privata: ogni macchina ha la sua chiave di accesso.

```bash
sudo apt update && sudo apt install -y git
ssh-keygen -t ed25519 -N '' -C "$(hostname)" -f ~/.ssh/cloud-gallery-repo
printf 'Host github.com\n  IdentityFile ~/.ssh/cloud-gallery-repo\n  IdentitiesOnly yes\n' >> ~/.ssh/config
chmod 600 ~/.ssh/config
cat ~/.ssh/cloud-gallery-repo.pub
```

La riga stampata è la chiave pubblica: si può copiare in chat. Su GitHub la aggiunge il proprietario: repo `cloud-gallery` > Settings > Deploy keys > Add deploy key. Spunta "Allow write access": serve alle sessioni Claude su quella macchina per aggiornare il diario. Senza, possono solo leggerlo. Per cambiare idea dopo, su GitHub la chiave va eliminata e aggiunta di nuovo.

```bash
git clone git@github.com:filofab/cloud-gallery.git ~/cloud-gallery
cd ~/cloud-gallery && scripts/controlla.sh
```

Alla prima connessione `git` mostra l'impronta di GitHub: deve essere una di quelle pubblicate su [docs.github.com](https://docs.github.com/en/authentication/keeping-your-account-and-data-secure/githubs-ssh-key-fingerprints).

## 2. Tailscale

Tutto il progetto passa da Tailscale. Controlla se c'è già: se questo comando stampa un indirizzo `100.x.y.z`, scrivilo in `MACCHINE.md` e vai al punto 3.

```bash
tailscale ip -4
```

Altrimenti:

```bash
curl -fsSL https://tailscale.com/install.sh | sh
sudo tailscale up
```

Il secondo comando mostra un link: lo apre la persona e fa il login. Poi, nella [console di Tailscale](https://login.tailscale.com/admin/machines), conviene disattivare la scadenza della chiave per questa macchina (menu > Disable key expiry), altrimenti dopo qualche mese esce dalla rete da sola.

## 3. Attaccare il disco

```bash
scripts/disco.sh elenco
```

Riconosci il disco da modello e dimensione, **non** dalla lettera (`sda`, `sdb` possono cambiare). `mmcblk0` è la microSD di sistema: non si tocca. Poi scegli:

**Il disco contiene già dei file.** Non si formatta. Se è NTFS o exFAT si può usare così com'è: le foto nuove finiscono nella cartella `telefono`, accanto ai file che ci sono già.

**Il disco è nuovo o vuoto.** Conviene ext4: resiste meglio se salta la corrente. Attenzione: Windows non legge ext4 senza programmi aggiuntivi.

> Formattare cancella tutto, per sempre. Claude: mostra modello, dimensione e contenuto del disco e procedi solo dopo una conferma esplicita che nomina quel disco.

```bash
# sostituisci sdX con il disco giusto, per esempio sda
sudo parted -s /dev/sdX mklabel gpt mkpart foto ext4 0% 100%
sudo mkfs.ext4 -L foto /dev/sdX1
```

**Collegarlo.** L'UUID è nell'elenco:

```bash
sudo scripts/disco.sh collega <UUID> foto
```

Se hai già un secondo disco, di un altro modello o comunque un altro oggetto fisico:

```bash
sudo scripts/disco.sh collega <UUID> copia
```

Con due dischi la copia notturna parte da sola. Con uno solo il nodo funziona, ma le foto non vanno cancellate dal telefono.

## 4. Installare il nodo

```bash
sudo scripts/installa-nodo.sh pi3
sudo passwd galleria        # la persona sceglie la password che userà il telefono
```

Lo script crea l'utente `galleria`, che può solo trasferire file e non vede il resto del sistema.

## 5. Provare

1. Configura il telefono ([4-telefono.md](4-telefono.md)) e manda **poche** foto e un video.
2. `ls -lR /srv/cloud/dischi/foto/telefono` (con `sudo`): devono esserci, con estensione HEIC e MOV se arrivano da un iPhone.
3. Con due dischi: `sudo scripts/copia.sh && sudo scripts/verifica.sh`.
4. Solo dopo, trasferisci tutto l'archivio, con il cavo di rete e il telefono in carica.

## 6. Chiudere

```bash
curl -fsSL https://claude.ai/install.sh | bash   # se Claude Code non c'è ancora
sudo scripts/claude-remoto.sh                    # sessione claude-gallery-pi3 a ogni accensione
```

Aggiorna `MACCHINE.md` con macchina e disco, poi commit e push.

## Problemi

| Sintomo | Cosa guardare |
|---|---|
| il disco sparisce o si riavvia | alimentazione: `vcgencmd get_throttled` deve dare `0x0` |
| il telefono non si collega | Tailscale è attivo sul telefono e sul Raspberry (`tailscale status`)? `systemctl status ssh`; la password di `galleria` è stata impostata? |
| "Permission denied" mentre carica | disco staccato: `scripts/controlla.sh` |
| un disco NTFS non si monta | su Windows usa "Rimozione sicura" e disattiva l'avvio rapido |
