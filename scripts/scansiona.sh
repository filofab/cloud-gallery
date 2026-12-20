#!/usr/bin/env bash
# Fa rileggere a Immich i dischi esterni e le foto raccolte, saltando i dischi staccati:
# altrimenti Immich ne metterebbe tutte le foto nel cestino e dopo 30 giorni perderebbe album e volti.
# Poi completa ciò che manca: video mai letti, anteprime, volti.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

uso() {
  cat <<'EOF'
Uso:
  sudo scripts/scansiona.sh                     rilegge tutto ciò che è collegato (lo fa ogni notte)
  sudo scripts/scansiona.sh chiave              salva la chiave API di Immich
  sudo scripts/scansiona.sh mostra archivio <nome>   aggiunge alla galleria un disco di vecchie foto
  sudo scripts/scansiona.sh mostra nodo <nome>       aggiunge le foto raccolte da un'altra macchina
EOF
  exit "${1:-1}"
}

segreto=/etc/cloud-gallery.api
url=${CG_IMMICH_URL:-http://127.0.0.1:2283/api}

api() { # metodo percorso [json]
  local dati=()
  [[ $# -lt 3 ]] || dati=(-H 'Content-Type: application/json' --data "$3")
  # la chiave passa da un descrittore, così non compare nell'elenco dei processi
  curl -fsS --max-time 60 -X "$1" -H @<(printf 'x-api-key: %s\n' "$(cat "$segreto")") \
    -H 'Accept: application/json' "${dati[@]}" "$url$2"
}

# Percorso visto da Immich -> vero se il disco che lo contiene è davvero collegato.
disponibile() {
  local nome
  case $1 in
    /mnt/archivi/*)
      nome=${1#/mnt/archivi/}
      montato "$CG_ARCHIVI/${nome%%/*}"
      ;;
    /mnt/nodi/*)
      nome=${1#/mnt/nodi/}
      montato "$CG_FOTO" && [[ -n $(ls -A "$CG_FOTO/nodi/${nome%%/*}" 2>/dev/null) ]]
      ;;
    *) return 1 ;;
  esac
}

salva_chiave() {
  local valore
  info "In Immich: icona del profilo > Impostazioni account > Chiavi API > Nuova."
  info "Permessi: library.read, library.create, library.update, user.read, job.create, queue.read"
  read -rsp "Incolla la chiave (non viene mostrata): " valore
  echo
  [[ $valore =~ ^[A-Za-z0-9_-]{20,}$ ]] || errore "non sembra una chiave API"
  (umask 077; printf '%s\n' "$valore" >"$segreto")
  api GET /libraries >/dev/null || errore "Immich ha rifiutato la chiave: controlla i permessi"
  info "Chiave salvata."
}

mostra() {
  local tipo=$1 nome=$2 percorso utente id corpo
  nome_valido "$nome" || errore "nome non valido: $nome"
  case $tipo in
    archivio) percorso=/mnt/archivi/$nome ;;
    nodo) percorso=/mnt/nodi/$nome ;;
    *) uso ;;
  esac
  disponibile "$percorso" || errore "\"$nome\" non è collegato o è vuoto"
  id=$(api GET /libraries | jq -r --arg p "$percorso" '[.[] | select(.importPaths | index($p))][0].id // empty')
  if [[ -z $id ]]; then
    utente=$(api GET /users/me | jq -r .id)
    corpo=$(jq -n --arg u "$utente" --arg n "$nome" --arg p "$percorso" '{
      ownerId: $u, name: $n, importPaths: [$p],
      exclusionPatterns: ["**/$RECYCLE.BIN/**", "**/System Volume Information/**", "**/lost+found/**", "**/Thumbs.db"]
    }')
    id=$(api POST /libraries "$corpo" | jq -r .id)
    info "Creata in Immich la raccolta \"$nome\""
  fi
  api POST "/libraries/$id/scan" >/dev/null
  info "Immich sta leggendo \"$nome\": anteprime, mappa e volti arrivano un po' alla volta."
}

in_coda() { # quanti lavori restano nelle code indicate, escluse quelle messe in pausa a mano
  api GET /queues | jq --arg nomi "$1" '[.[] | select((.isPaused | not) and (.name as $n | $nomi | split(" ") | index($n)))
    | .statistics | .active + .waiting + .delayed] | add // 0'
}

# Rimette in coda solo ciò che manca: i video che il PC ha lasciato alla centrale e le foto saltate
# mentre il servizio dei volti non rispondeva. Immich da solo non le riprende.
# Un gruppo alla volta: letture contemporanee paralizzano un hard disk.
completa() {
  local gruppo coda restano
  for gruppo in metadataExtraction thumbnailGeneration "faceDetection smartSearch ocr"; do
    for coda in $gruppo; do
      # fallisce se la coda sta già lavorando: in quel caso va bene così
      api PUT "/jobs/$coda" '{"command":"start","force":false}' >/dev/null 2>&1 || true
    done
    sleep 3
    restano=$(in_coda "$gruppo") || { avviso "la chiave API non può leggere le code: ricreala con scansiona.sh chiave"; return 0; }
    ((restano > 0)) || continue
    # Di notte, avviato da systemd, aspetta e prosegue. A mano restituisce subito il terminale.
    if [[ ${SYSTEMD_EXEC_PID:-} != "$$" ]]; then
      info "Immich sta completando $restano file. I passi successivi partono stanotte, o rilanciando questo comando."
      return 0
    fi
    while ((restano > 0)); do
      sleep "${CG_ATTESA:-60}"
      restano=$(in_coda "$gruppo") || return 0
    done
  done
}

scansiona_tutto() {
  local elenco id nome percorsi p ok saltati=0
  [[ -s $segreto ]] || { info "Nessuna chiave API salvata: nulla da fare (scansiona.sh chiave)"; return 0; }
  elenco=$(api GET /libraries)
  while IFS=$'\t' read -r id nome percorsi; do
    [[ -n $id ]] || continue
    ok=1
    while read -r p; do disponibile "$p" || ok=0; done < <(jq -r '.[]' <<<"$percorsi")
    if ((ok)); then
      api POST "/libraries/$id/scan" >/dev/null
      info "$nome: lettura avviata"
    else
      avviso "$nome: disco staccato, salto la lettura"
      saltati=$((saltati + 1))
    fi
  done < <(jq -r '.[] | [.id, .name, (.importPaths | tojson)] | join("\t")' <<<"$elenco")
  ((saltati == 0)) || info "Raccolte saltate: $saltati. Ricollega i dischi e rilancia."
  completa
}

[[ ${1:-} != -h && ${1:-} != --help ]] || uso 0
serve_root "$@"
case ${1:-} in
  '') scansiona_tutto ;;
  chiave) salva_chiave ;;
  mostra) [[ $# -eq 3 ]] || uso; mostra "$2" "$3" ;;
  *) uso ;;
esac
