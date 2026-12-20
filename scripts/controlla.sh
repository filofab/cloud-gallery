#!/usr/bin/env bash
# Descrive questa macchina e consiglia il ruolo. Sola lettura: non modifica nulla.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

leggi_conf
modello=$({ tr -d '\0' </proc/device-tree/model; } 2>/dev/null || true)
[[ -n $modello ]] || modello=$(cat /sys/class/dmi/id/product_name 2>/dev/null || echo sconosciuto)
ram=$(ram_mb)
arch=$(uname -m)
sistema=$(. /etc/os-release && echo "$PRETTY_NAME")

info "Macchina:  $modello"
info "Sistema:   $sistema, $arch, pagine di memoria da $(getconf PAGESIZE) byte"
info "RAM:       $ram MB"
info "Nome host: $(hostname)"
info "Tailscale: $(indirizzo_tailscale || echo 'non collegato')"
if [[ -n $RUOLO ]]; then
  info "Stato:     già configurata come \"$NOME\", ruolo $RUOLO"
else
  info "Stato:     non ancora configurata"
fi

info ""
if [[ $arch != aarch64 && $arch != x86_64 ]]; then
  info "Ruolo consigliato: nodo. Il sistema non è a 64 bit: Immich e Claude Code non funzionano."
elif ((ram >= 7000)); then
  info "Ruolo consigliato: centrale (Immich completo, con volti e mappa)."
elif ((ram >= 3500)); then
  info "Ruolo consigliato: nodo, oppure centrale senza riconoscimento dei volti."
else
  info "Ruolo consigliato: nodo. La RAM non basta per Immich."
fi
((ram >= 3500)) || info "Claude Code chiede almeno 4 GB di RAM: qui la sessione remota potrebbe non reggere."

info ""
info "Programmi:"
for p in docker tailscale rsync claude; do
  if command -v "$p" >/dev/null 2>&1; then info "  $p: presente"; else info "  $p: assente"; fi
done

info ""
info "Dischi visti dal sistema:"
lsblk -o NAME,SIZE,FSTYPE,LABEL,UUID,MOUNTPOINTS,MODEL | sed 's/^/  /'

info ""
info "Dischi di cloud-gallery:"
trovati=0
while read -r punto; do
  trovati=1
  if mountpoint -q "$punto"; then
    info "  $punto: collegato, liberi $(df -h --output=avail "$punto" | tail -n1 | tr -d ' ') su $(df -h --output=size "$punto" | tail -n1 | tr -d ' ')"
  else
    info "  $punto: STACCATO"
  fi
done < <(awk '$2 ~ /^\/srv\/cloud\// {print $2}' /etc/fstab)
((trovati)) || info "  nessuno: vedi scripts/disco.sh"

info ""
info "Ultima copia:    $(cat "$CG_STATO/copia" 2>/dev/null || echo mai)"
info "Ultima verifica: $(cat "$CG_STATO/verifica" 2>/dev/null || echo mai)"
