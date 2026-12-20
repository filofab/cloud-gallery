#!/usr/bin/env bash
# Collega due macchine di cloud-gallery: una RACCOGLIE le foto dell'altra, in sola lettura.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

uso() {
  cat <<'EOF'
Uso, nell'ordine:
  1. su chi raccoglie:  sudo scripts/collega.sh chiave
  2. su chi offre:      sudo scripts/collega.sh autorizza <nome di chi raccoglie> '<chiave del punto 1>'
  3. su chi raccoglie:  sudo scripts/collega.sh aggiungi <nome di chi offre> <indirizzo Tailscale>
Altro:
  collega.sh elenco | togli <nome> | revoca <nome>
EOF
  exit "${1:-1}"
}

autorizzate=/etc/ssh/cloud-gallery/raccolta

scrivi_senza() { # file, filtro awk: toglie le righe che corrispondono
  local nuovo
  nuovo=$(mktemp)
  [[ -f $1 ]] && awk -v n="$3" "$2" "$1" >"$nuovo"
  cat "$nuovo" >"$1"
  rm -f "$nuovo"
}

chiave() {
  if [[ ! -f $CG_CHIAVE ]]; then
    install -d -m 700 /root/.ssh
    ssh-keygen -q -t ed25519 -N '' -C "cloud-gallery-$(hostname)" -f "$CG_CHIAVE"
  fi
  cat "$CG_CHIAVE.pub"
}

autorizza() {
  local nome=$1 pubblica=$2 cartella
  nome_valido "$nome" || errore "nome non valido: $nome"
  [[ $pubblica != *$'\n'* && $pubblica =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+(\ .*)?$ ]] || errore "chiave non valida: incolla la riga intera che inizia con ssh-ed25519"
  pubblica=$(cut -d' ' -f1,2 <<<"$pubblica")
  ssh-keygen -l -f /dev/stdin <<<"$pubblica" >/dev/null || errore "chiave non valida"
  case $RUOLO in
    nodo) cartella=$CG_FOTO/telefono ;;
    centrale) cartella=$CG_FOTO/immich ;;
    *) errore "macchina non configurata: installa prima un ruolo" ;;
  esac

  installa_pacchetti rsync python3 openssh-server
  crea_utente_galleria
  id raccolta >/dev/null 2>&1 ||
    useradd --system --gid galleria --home-dir / --no-create-home --shell /bin/sh raccolta
  usermod -p '*' raccolta # nessuna password: si entra solo con la chiave

  install -d -m 755 "$(dirname "$autorizzate")"
  touch "$autorizzate"
  # shellcheck disable=SC2016
  scrivi_senza "$autorizzate" '$NF != "cloud-gallery:" n' "$nome"
  printf 'restrict,command="/usr/bin/rrsync -ro %s" %s cloud-gallery:%s\n' "$cartella" "$pubblica" "$nome" >>"$autorizzate"
  chmod 644 "$autorizzate"

  cat >/etc/ssh/sshd_config.d/51-cloud-gallery-raccolta.conf <<EOF
# Scritto da cloud-gallery/scripts/collega.sh
Match User raccolta
    AuthorizedKeysFile $autorizzate
    PasswordAuthentication no
Match all
EOF
  install -d -m 755 /run/sshd
  if ! sshd -t; then
    rm -f /etc/ssh/sshd_config.d/51-cloud-gallery-raccolta.conf
    errore "configurazione SSH non valida: l'ho tolta"
  fi
  systemctl reload-or-restart ssh
  info "\"$nome\" può leggere $cartella, senza poter modificare nulla."
}

aggiungi() {
  local nome=$1 host=$2
  nome_valido "$nome" || errore "nome non valido: $nome"
  [[ $host =~ ^[A-Za-z0-9.:-]+$ && $host != -* ]] || errore "indirizzo non valido: $host"
  montato "$CG_FOTO" || errore "manca il disco delle foto su questa macchina"
  installa_pacchetti rsync openssh-client
  chiave >/dev/null
  info "Provo a leggere da $host..."
  rsync --list-only -e "ssh -i $CG_CHIAVE -o BatchMode=yes -o ConnectTimeout=20 -o StrictHostKeyChecking=accept-new" \
    "raccolta@$host:/" >/dev/null || errore "non riesco a leggere da $host: hai fatto il punto 2 sull'altra macchina?"
  touch "$CG_SORGENTI"
  # shellcheck disable=SC2016
  scrivi_senza "$CG_SORGENTI" '$1 != n' "$nome"
  printf '%s %s\n' "$nome" "$host" >>"$CG_SORGENTI"
  install -d -m 755 "$CG_FOTO/nodi" "$CG_FOTO/nodi/$nome"
  info "Collegata \"$nome\". Le sue foto arriveranno ogni notte in $CG_FOTO/nodi/$nome"
  info "Per la prima copia subito: sudo scripts/copia.sh"
}

[[ $# -ge 1 ]] || uso
[[ $1 == -h || $1 == --help ]] && uso 0
serve_root "$@"
leggi_conf
case $1 in
  chiave) chiave ;;
  autorizza) [[ $# -eq 3 ]] || uso; autorizza "$2" "$3" ;;
  aggiungi) [[ $# -eq 3 ]] || uso; aggiungi "$2" "$3" ;;
  elenco)
    info "Raccolgo da:"; sed 's/^/  /' "$CG_SORGENTI" 2>/dev/null || true
    info "Possono leggere da qui:"; sed -n 's/.*cloud-gallery:/  /p' "$autorizzate" 2>/dev/null || true
    ;;
  togli)
    [[ $# -eq 2 && -f $CG_SORGENTI ]] || uso
    # shellcheck disable=SC2016
    scrivi_senza "$CG_SORGENTI" '$1 != n' "$2"
    info "Non raccolgo più da \"$2\". Le foto già copiate restano in $CG_FOTO/nodi/$2"
    ;;
  revoca)
    [[ $# -eq 2 && -f $autorizzate ]] || uso
    # shellcheck disable=SC2016
    scrivi_senza "$autorizzate" '$NF != "cloud-gallery:" n' "$2"
    info "\"$2\" non può più leggere da qui."
    ;;
  *) uso ;;
esac
