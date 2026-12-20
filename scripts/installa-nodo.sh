#!/usr/bin/env bash
# Trasforma questa macchina in un nodo: riceve foto e video dal telefono via SFTP.
# Si può rilanciare senza danni.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

[[ $# -eq 1 ]] || errore "uso: sudo scripts/installa-nodo.sh <nome macchina>, per esempio pi3"
serve_root "$@"
nome=$1
nome_valido "$nome" || errore "nome non valido: solo lettere minuscole, numeri e trattini"
leggi_conf
[[ $RUOLO != centrale ]] || errore "questa macchina è già la centrale \"$NOME\""

montato "$CG_FOTO" || errore "manca il disco delle foto: scripts/disco.sh elenco, poi collega <UUID> foto"

installa_pacchetti openssh-server rsync python3 jq
crea_utente_galleria

# Cartella in cui scrive il telefono. Su exFAT i permessi li decide il mount; ntfs3 invece
# salva proprietario e permessi dei file nuovi, quindi va trattato come un file system Linux.
install -d "$CG_FOTO/telefono"
if [[ $(findmnt -n -o FSTYPE --mountpoint "$CG_FOTO") =~ ^(ext4|xfs|btrfs|ntfs3)$ ]]; then
  chown galleria:galleria "$CG_FOTO/telefono"
  chmod 2750 "$CG_FOTO/telefono"
fi
runuser -u galleria -- test -w "$CG_FOTO/telefono" ||
  errore "l'utente galleria non può scrivere in $CG_FOTO/telefono"

# L'utente "galleria" può solo trasferire file e vede solo i dischi di cloud-gallery.
regole=/etc/ssh/sshd_config.d/50-cloud-gallery.conf
install -d -m 755 /etc/ssh/sshd_config.d
grep -qE '^\s*Include\s+/etc/ssh/sshd_config.d/' /etc/ssh/sshd_config ||
  errore "/etc/ssh/sshd_config non include sshd_config.d: aggiungi in cima \"Include /etc/ssh/sshd_config.d/*.conf\""
precedente=$(cat "$regole" 2>/dev/null || true)
cat >"$regole" <<EOF
# Scritto da cloud-gallery/scripts/installa-nodo.sh
Match User galleria
    ChrootDirectory $CG_DISCHI
    ForceCommand internal-sftp -d /foto/telefono -u 0027
    PasswordAuthentication yes
    AllowTcpForwarding no
    AllowAgentForwarding no
    X11Forwarding no
    PermitTunnel no
Match all
EOF
install -d -m 755 /run/sshd
if ! sshd -t; then
  if [[ -n $precedente ]]; then printf '%s\n' "$precedente" >"$regole"; else rm -f "$regole"; fi
  errore "configurazione SSH non valida: ho rimesso quella di prima"
fi
systemctl enable ssh >/dev/null 2>&1 || true
systemctl reload-or-restart ssh

install -d -m 755 "$CG_STATO"
installa_timer cloud-copia "cloud-gallery: copia notturna delle foto" copia.sh 03:00:00
scrivi_conf "$nome" nodo

info "Nodo \"$nome\" pronto."
if [[ $(passwd -S galleria | awk '{print $2}') != P ]]; then
  info ""
  info "Manca la password che userà il telefono. Scegline una lunga e impostala tu, dal terminale:"
  info "  sudo passwd galleria"
fi
montato "$CG_COPIA" || avviso "c'è un solo disco: le foto avranno una sola copia. Non cancellarle dal telefono."
info ""
info "Dati per l'app sul telefono: SFTP, porta 22, utente galleria, cartella /foto/telefono"
info "  server: $(indirizzo_tailscale || echo 'Tailscale non è collegato: vedi docs/1-nodo.md, punto 2')"
info "Ultimo passo: scripts/claude-remoto.sh, e aggiorna MACCHINE.md"
