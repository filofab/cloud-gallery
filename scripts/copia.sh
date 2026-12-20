#!/usr/bin/env bash
# Copia notturna. 1) raccoglie le foto dalle altre macchine, 2) copia il disco foto sul secondo disco.
# Non propaga mai le cancellazioni; se un file cambia, la versione precedente resta in "versioni".
# Con "a-fondo" confronta il contenuto e non solo data e dimensione: ripara anche i file rovinati, ma è lenta.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

contenuto=()
case ${1:-} in
  '') ;;
  a-fondo) contenuto=(--checksum) ;;
  *) errore "uso: sudo scripts/copia.sh [a-fondo]" ;;
esac
serve_root "$@"
leggi_conf
[[ -n $NOME ]] || errore "macchina non configurata: installa prima un ruolo"

install -d -m 755 "$CG_STATO"
exec 9>"$CG_STATO/copia.lock"
flock -n 9 || errore "un'altra copia è già in corso"

oggi=$(date +%F)
problemi=()
fatte=0

# Data e contenuto bastano: i permessi non esistono su NTFS ed exFAT.
sincronizza() { # origine destinazione versioni [opzioni rsync]
  local origine=$1 destinazione=$2 versioni=$3 esito=0
  shift 3
  install -d "$destinazione"
  rsync -rt --modify-window=2 --partial --backup --backup-dir="$versioni" --stats "${contenuto[@]}" "$@" \
    "$origine" "$destinazione" | grep -E '^(Number of regular files transferred|Total transferred file size)' || esito=${PIPESTATUS[0]}
  [[ $esito -eq 0 || $esito -eq 24 ]] # 24: un file è sparito durante la copia, capita
}

montato "$CG_FOTO" || errore "il disco delle foto è staccato: non copio nulla"

if [[ -r $CG_SORGENTI ]]; then
  while read -r sorgente host; do
    [[ -n $sorgente && $sorgente != \#* ]] || continue
    info "Raccolgo da $sorgente ($host)"
    if sincronizza "raccolta@$host:/" "$CG_FOTO/nodi/$sorgente/" "$CG_FOTO/versioni/$sorgente/$oggi" \
      -e "ssh -i $CG_CHIAVE -o BatchMode=yes -o ConnectTimeout=20" \
      --exclude=/thumbs/ --exclude=/encoded-video/ </dev/null; then
      fatte=$((fatte + 1))
    else
      problemi+=("$sorgente non raggiungibile o copia incompleta")
    fi
  done <"$CG_SORGENTI"
fi

if [[ -n $(uuid_previsto "$CG_COPIA") ]]; then
  if ! montato "$CG_COPIA"; then
    problemi+=("il secondo disco è staccato")
  elif [[ $(disco_fisico "$(dispositivo_di "$CG_FOTO")") == "$(disco_fisico "$(dispositivo_di "$CG_COPIA")")" ]]; then
    problemi+=("foto e copia sono sullo stesso disco fisico")
  else
    info "Copio il disco foto sul secondo disco"
    if sincronizza "$CG_FOTO/" "$CG_COPIA/$NOME/" "$CG_COPIA/versioni/$NOME/$oggi" "${CG_ESCLUSI[@]}"; then
      fatte=$((fatte + 1))
    else
      problemi+=("copia sul secondo disco incompleta: controlla lo spazio libero")
    fi
  fi
fi

if [[ ${#problemi[@]} -gt 0 ]]; then
  printf '%s NON RIUSCITA: %s\n' "$(date '+%F %H:%M')" "$(IFS=';'; echo "${problemi[*]}")" >"$CG_STATO/copia"
  errore "$(cat "$CG_STATO/copia")"
fi
if ((fatte == 0)); then
  printf '%s nessun secondo disco e nessuna macchina collegata: le foto hanno una sola copia\n' "$(date '+%F %H:%M')" >"$CG_STATO/copia"
else
  printf '%s riuscita\n' "$(date '+%F %H:%M')" >"$CG_STATO/copia"
fi
cat "$CG_STATO/copia"
