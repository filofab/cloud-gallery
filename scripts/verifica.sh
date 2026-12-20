#!/usr/bin/env bash
# Rilegge per intero le due copie e le confronta con checksum. Non modifica le foto.
# Esce con 0 solo se tutto ciò che sta su questa macchina ha una seconda copia identica.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

serve_root "$@"
leggi_conf
[[ -n $NOME ]] || errore "macchina non configurata: installa prima un ruolo"
montato "$CG_FOTO" || errore "il disco delle foto è staccato"
install -d -m 755 "$CG_STATO"

differenze=$(mktemp)
trap 'rm -f "$differenze"' EXIT
diversi=0
scoperti=0

conta() { find "$1" -type f ! -path '*/lost+found/*' 2>/dev/null | wc -l; }

confronta() { # etichetta origine destinazione [opzioni rsync]
  local etichetta=$1 origine=$2 destinazione=$3 n
  shift 3
  if ! rsync -rn --checksum --out-format='%i %n' "$@" "$origine" "$destinazione" >"$differenze"; then
    info "$etichetta: NON VERIFICABILE, origine non leggibile"
    diversi=$((diversi + 1))
    return 0
  fi
  n=$(grep -c '^[<>]f' "$differenze" || true)
  if ((n == 0)); then
    info "$etichetta: OK, $(conta "$destinazione") file nella seconda copia, nessuna differenza"
  else
    info "$etichetta: $n file mancanti o diversi nella seconda copia. I primi:"
    grep '^[<>]f' "$differenze" | head -n 10 | cut -d' ' -f2- | sed 's/^/    /'
    diversi=$((diversi + 1))
  fi
}

info "Rileggo tutti i file: su un Raspberry può richiedere ore."

if montato "$CG_COPIA" && [[ $(disco_fisico "$(dispositivo_di "$CG_FOTO")") != "$(disco_fisico "$(dispositivo_di "$CG_COPIA")")" ]]; then
  install -d "$CG_COPIA/$NOME"
  confronta "Disco foto e secondo disco" "$CG_FOTO/" "$CG_COPIA/$NOME/" "${CG_ESCLUSI[@]}"
else
  for cartella in telefono immich; do
    if [[ -d $CG_FOTO/$cartella && $(conta "$CG_FOTO/$cartella") -gt 0 ]]; then
      info "$cartella: UNA SOLA COPIA su questa macchina, manca il secondo disco."
      scoperti=1
    fi
  done
  ((scoperti == 0)) || info "Se un'altra macchina raccoglie queste foto, lancia la verifica su quella."
fi

if [[ -r $CG_SORGENTI ]]; then
  while read -r sorgente host; do
    [[ -n $sorgente && $sorgente != \#* ]] || continue
    install -d "$CG_FOTO/nodi/$sorgente"
    confronta "Foto raccolte da $sorgente" "raccolta@$host:/" "$CG_FOTO/nodi/$sorgente/" \
      -e "ssh -i $CG_CHIAVE -o BatchMode=yes -o ConnectTimeout=20" \
      --exclude=/thumbs/ --exclude=/encoded-video/ </dev/null
  done <"$CG_SORGENTI"
fi

quando=$(date '+%F %H:%M')
if ((diversi > 0)); then
  echo "$quando DIFFERENZE: lancia \"copia.sh a-fondo\" e poi verifica.sh" >"$CG_STATO/verifica"
  codice=1
elif ((scoperti > 0)); then
  echo "$quando UNA SOLA COPIA: non cancellare nulla dal telefono" >"$CG_STATO/verifica"
  codice=2
else
  echo "$quando OK: due copie identiche" >"$CG_STATO/verifica"
  codice=0
fi
cat "$CG_STATO/verifica"
exit "$codice"
