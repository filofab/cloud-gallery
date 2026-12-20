# shellcheck shell=bash
# shellcheck disable=SC2034  # le variabili servono agli script che caricano questo file
# Percorsi e funzioni condivise. Non si esegue da solo.

CG_REPO=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CG_CONF=/etc/cloud-gallery.conf            # nome e ruolo di questa macchina
CG_SORGENTI=/etc/cloud-gallery.sorgenti    # altre macchine da cui raccogliere le foto
CG_STATO=/var/lib/cloud-gallery            # esito delle ultime copie e verifiche
CG_DISCHI=/srv/cloud/dischi                # foto, copia, veloce
CG_ARCHIVI=/srv/cloud/archivi              # dischi con vecchie foto, sempre in sola lettura
CG_FOTO=$CG_DISCHI/foto
CG_COPIA=$CG_DISCHI/copia
CG_VELOCE=$CG_DISCHI/veloce
CG_CHIAVE=/root/.ssh/cloud-gallery         # chiave usata per raccogliere dalle altre macchine

# Contenuti che si rigenerano da soli o che non vanno copiati a caldo (database).
# shellcheck disable=SC2016  # $RECYCLE.BIN è il nome di una cartella, non una variabile
CG_ESCLUSI=(
  --exclude=/immich/thumbs/ --exclude=/immich/encoded-video/
  --exclude=/postgres/ --exclude=/cache/ --exclude=/anteprime/
  --exclude=/lost+found/ --exclude='/System Volume Information/' --exclude='/$RECYCLE.BIN/'
)

info()   { printf '%s\n' "$*"; }
avviso() { printf 'ATTENZIONE: %s\n' "$*" >&2; }
errore() { printf 'ERRORE: %s\n' "$*" >&2; exit 1; }

serve_root() { [[ $EUID -eq 0 ]] || errore "serve sudo: sudo $0 $*"; }

nome_valido() { [[ $1 =~ ^[a-z0-9][a-z0-9-]{0,30}$ ]]; }

leggi_conf() {
  NOME='' RUOLO=''
  [[ -r $CG_CONF ]] || return 0
  NOME=$(sed -n 's/^NOME=//p' "$CG_CONF")
  RUOLO=$(sed -n 's/^RUOLO=//p' "$CG_CONF")
}

scrivi_conf() { # nome ruolo
  printf '# Scritto dagli script di cloud-gallery\nNOME=%s\nRUOLO=%s\n' "$1" "$2" >"$CG_CONF"
  chmod 644 "$CG_CONF"
}

indirizzo_tailscale() { # stampa 100.x.y.z, fallisce se Tailscale manca o è spento
  local ip
  ip=$(tailscale ip -4 2>/dev/null | head -n1) || true
  [[ -n $ip ]] && printf '%s\n' "$ip"
}

ram_mb() { awk '/^MemTotal:/ {print int($2/1024)}' /proc/meminfo; }

uuid_previsto() { # punto di mount -> UUID scritto in fstab
  awk -v p="$1" '$1 ~ /^UUID=/ && $2 == p {sub(/^UUID=/, "", $1); print $1; exit}' /etc/fstab
}

dispositivo_di() { findmnt -n -o SOURCE --mountpoint "$1" 2>/dev/null; }

# Vero solo se sul punto di mount c'è proprio il disco registrato e il dispositivo esiste ancora.
montato() {
  local previsto dispositivo
  previsto=$(uuid_previsto "$1")
  [[ -n $previsto ]] || return 1
  dispositivo=$(dispositivo_di "$1") || return 1
  [[ -b $dispositivo ]] || return 1
  [[ $(blkid -s UUID -o value "$dispositivo") == "$previsto" ]]
}

# Disco fisico che contiene una partizione (due partizioni dello stesso disco non sono due copie).
disco_fisico() {
  local padre
  padre=$(lsblk -n -o PKNAME "$1" 2>/dev/null | head -n1)
  if [[ -n $padre ]]; then printf '/dev/%s\n' "$padre"; else printf '%s\n' "$1"; fi
}

crea_utente_galleria() {
  getent group galleria >/dev/null || groupadd --system galleria
  id galleria >/dev/null 2>&1 ||
    useradd --system --gid galleria --home-dir / --no-create-home --shell /usr/sbin/nologin galleria
}

installa_pacchetti() {
  local mancanti=() p
  for p in "$@"; do dpkg -s "$p" >/dev/null 2>&1 || mancanti+=("$p"); done
  [[ ${#mancanti[@]} -eq 0 ]] && return 0
  info "Installo: ${mancanti[*]}"
  apt-get update -qq
  DEBIAN_FRONTEND=noninteractive apt-get install -y -qq "${mancanti[@]}" >/dev/null
}

installa_timer() { # nome, descrizione, script, orario
  cat >"/etc/systemd/system/$1.service" <<EOF
[Unit]
Description=$2
After=network-online.target cloud-copia.service
Wants=network-online.target

[Service]
Type=oneshot
ExecStart="$CG_REPO/scripts/$3"
Nice=10
IOSchedulingClass=idle
EOF
  cat >"/etc/systemd/system/$1.timer" <<EOF
[Unit]
Description=$2 (orario)

[Timer]
OnCalendar=*-*-* $4
Persistent=true

[Install]
WantedBy=timers.target
EOF
  # un servizio non può aspettare se stesso
  [[ $1 != cloud-copia ]] || sed -i 's/ cloud-copia.service$//' "/etc/systemd/system/$1.service"
  systemctl daemon-reload
  systemctl enable --now "$1.timer" >/dev/null 2>&1
}
