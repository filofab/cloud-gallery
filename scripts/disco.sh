#!/usr/bin/env bash
# Collega un disco a cloud-gallery in modo permanente. Non formatta e non cancella mai.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

uso() {
  cat <<'EOF'
Uso:
  disco.sh elenco                           dischi presenti, con il loro UUID
  disco.sh collega <UUID> foto              disco principale delle foto
  disco.sh collega <UUID> copia             secondo disco, per la copia notturna
  disco.sh collega <UUID> veloce            SSD per database e anteprime (solo centrale)
  disco.sh collega <UUID> archivio <nome>   disco con vecchie foto, in sola lettura
  disco.sh scollega foto|copia|veloce
  disco.sh scollega archivio <nome>
EOF
  exit "${1:-1}"
}

punto_di_mount() { # uso, nome
  case $1 in
    foto | copia | veloce) printf '%s/%s\n' "$CG_DISCHI" "$1" ;;
    archivio)
      nome_valido "${2:-}" || errore "dai un nome all'archivio: solo lettere minuscole, numeri e trattini"
      printf '%s/%s\n' "$CG_ARCHIVI" "$2"
      ;;
    *) uso ;;
  esac
}

# Finché il disco è staccato la cartella vuota non è scrivibile: così nulla finisce sulla microSD.
prepara_punto() {
  [[ -d $1 ]] || install -d -m 755 "$1"
  mountpoint -q "$1" && return 0
  [[ -z $(ls -A "$1") ]] || errore "$1 contiene già dei file sul disco di sistema: spostali prima di continuare"
  chattr +i "$1" 2>/dev/null || avviso "non riesco a bloccare $1 in scrittura quando il disco è staccato"
}

tipo_ntfs() { if modinfo ntfs3 >/dev/null 2>&1 || grep -qw ntfs3 /proc/filesystems; then echo ntfs3; else echo ntfs-3g; fi; }

collega() {
  local uuid=$1 scopo=$2 nome=${3:-} punto dispositivo fs tipo opzioni altrove gia permessi=''
  punto=$(punto_di_mount "$scopo" "$nome")
  dispositivo=$(blkid -U "$uuid") || errore "nessun disco con UUID $uuid: controlla con disco.sh elenco"
  fs=$(blkid -s TYPE -o value "$dispositivo")

  altrove=$(findmnt -n -o TARGET --source "$dispositivo" | grep -vxF "$punto" | head -n1 || true)
  [[ -z $altrove ]] || errore "il disco è già montato in $altrove. Se non è il disco di sistema: sudo umount $altrove"

  gia=$(uuid_previsto "$punto")
  [[ -z $gia || $gia == "$uuid" ]] || errore "$punto è già assegnato al disco $gia: prima disco.sh scollega"

  crea_utente_galleria
  case $scopo in
    foto) permessi="uid=$(id -u galleria),gid=$(getent group galleria | cut -d: -f3),umask=0027" ;;
    copia) permessi='uid=0,gid=0,umask=0077' ;;
    archivio) permessi='uid=0,gid=0,umask=0022' ;;
  esac

  case $fs in
    ext4 | xfs | btrfs) tipo=$fs opzioni=defaults ;;
    ntfs) tipo=$(tipo_ntfs) opzioni="defaults,$permessi" ;;
    exfat | vfat) tipo=$fs opzioni="defaults,$permessi" ;;
    '') errore "il disco non ha un file system: va formattato, vedi docs/1-nodo.md" ;;
    *) errore "file system $fs non gestito" ;;
  esac
  if [[ $scopo == veloce && ! $fs =~ ^(ext4|xfs|btrfs)$ ]]; then
    errore "il database di Immich non funziona su $fs: questo disco deve essere ext4"
  fi
  if [[ $fs == vfat && $scopo != archivio ]]; then
    errore "FAT32 non accetta file oltre 4 GB: va bene solo come archivio"
  fi
  [[ $tipo != ntfs-3g ]] || installa_pacchetti ntfs-3g
  [[ $scopo != archivio ]] || opzioni="ro,$opzioni"
  opzioni="$opzioni,noatime,nofail,x-systemd.device-timeout=30s"

  # Due partizioni dello stesso disco si rompono insieme: non valgono come due copie.
  local altro
  case $scopo in foto) altro=$CG_COPIA ;; copia) altro=$CG_FOTO ;; *) altro='' ;; esac
  if [[ -n $altro ]] && montato "$altro" &&
    [[ $(disco_fisico "$(dispositivo_di "$altro")") == "$(disco_fisico "$dispositivo")" ]]; then
    errore "foto e copia devono stare su due dischi fisici diversi"
  fi

  prepara_punto "$punto"
  if [[ -z $gia ]]; then
    cp -p /etc/fstab /etc/fstab.cloud-gallery.bak
    printf 'UUID=%s %s %s %s 0 %s\n' "$uuid" "$punto" "$tipo" "$opzioni" \
      "$([[ $fs == ext4 ]] && echo 2 || echo 0)" >>/etc/fstab
  fi
  systemctl daemon-reload
  if ! mountpoint -q "$punto" && ! mount "$punto"; then
    [[ -n $gia ]] || cp -p /etc/fstab.cloud-gallery.bak /etc/fstab
    systemctl daemon-reload
    errore "montaggio non riuscito. Un disco NTFS va prima chiuso bene da Windows (\"Rimozione sicura\")"
  fi

  if [[ $fs =~ ^(ext4|xfs|btrfs)$ ]]; then
    case $scopo in
      foto | veloce) chown root:root "$punto" && chmod 755 "$punto" ;;
      copia) chown root:root "$punto" && chmod 700 "$punto" ;;
    esac
  fi
  info "Collegato: $punto ($fs, $(df -h --output=avail "$punto" | tail -n1 | tr -d ' ') liberi)"
  info "Aggiorna MACCHINE.md con: $scopo${nome:+ $nome}, UUID $uuid"
}

scollega() {
  local punto
  punto=$(punto_di_mount "$1" "${2:-}")
  if mountpoint -q "$punto"; then
    umount "$punto" || errore "$punto è in uso: ferma prima Immich o la copia in corso"
  fi
  cp -p /etc/fstab /etc/fstab.cloud-gallery.bak
  awk -v p="$punto" '!($1 ~ /^UUID=/ && $2 == p)' /etc/fstab.cloud-gallery.bak >/etc/fstab
  systemctl daemon-reload
  info "Scollegato: $punto. I file sul disco sono intatti."
}

case ${1:-} in
  elenco) lsblk -o NAME,SIZE,FSTYPE,LABEL,UUID,MOUNTPOINTS,MODEL ;;
  collega)
    [[ $# -ge 3 ]] || uso
    serve_root "$@"
    collega "$2" "$3" "${4:-}"
    ;;
  scollega)
    [[ $# -ge 2 ]] || uso
    serve_root "$@"
    scollega "$2" "${3:-}"
    ;;
  -h | --help) uso 0 ;;
  *) uso ;;
esac
