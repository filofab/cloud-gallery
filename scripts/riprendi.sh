#!/usr/bin/env bash
# Porta su una centrale appena installata l'analisi fatta su un PC con pc/analizza.ps1:
# volti, luoghi, anteprime e account. Funziona solo prima di creare l'account in Immich.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

[[ $# -eq 1 ]] || errore "uso: sudo scripts/riprendi.sh <cartella analisi-nome-data>"
serve_root "$@"
leggi_conf
[[ $RUOLO == centrale ]] || errore "prima installa la centrale: sudo scripts/installa-centrale.sh <nome macchina>"

cartella=$(realpath -e -- "$1" 2>/dev/null) || errore "non trovo la cartella $1"
[[ $(basename "$cartella") =~ ^analisi-(.+)-[0-9]{8}-[0-9]{4}$ ]] ||
  errore "il nome della cartella deve essere quello creato da analizza.ps1: analisi-<nome>-<data>"
disco=${BASH_REMATCH[1]}
nome_valido "$disco" || errore "nome del disco non valido: $disco"

shopt -s nullglob
salvati=("$cartella"/immich-db-backup-*.sql.gz)
[[ ${#salvati[@]} -eq 1 && -s $cartella/anteprime.tar ]] || errore "in $cartella mancano il database o le anteprime"
gzip -t "${salvati[0]}" || errore "il file del database è rovinato: rifai \"esporta\" sul PC"

dotenv() { sed -n "s/^$1=//p" "$CG_REPO/centrale/.env"; }
versione=$(dotenv IMMICH_VERSION)
[[ $(basename "${salvati[0]}") == *"-$versione-"* ]] ||
  errore "qui c'è Immich $versione, l'analisi viene da un'altra versione: $(basename "${salvati[0]}")"

# Il percorso deve essere lo stesso visto dal PC, altrimenti Immich rifarebbe tutto da capo.
montato "$CG_ARCHIVI/$disco" ||
  errore "collega prima il disco con lo stesso nome: sudo scripts/disco.sh collega <UUID> archivio $disco"

stato=$(curl -fsS --max-time 20 http://127.0.0.1:2283/api/server/config) || errore "Immich non risponde"
[[ $(jq -r .isInitialized <<<"$stato") == false ]] ||
  errore "in Immich c'è già un account: riprendere l'analisi sostituirebbe tutto il suo contenuto"

anteprime=$(dotenv THUMBS_LOCATION)
serve=$(($(stat -c %s "$cartella/anteprime.tar") * 11 / 10 / 1024))
libero=$(df --output=avail -k "$anteprime" | tail -n1)
((libero > serve)) || errore "spazio insufficiente per le anteprime: servono $((serve / 1048576 + 1)) GB"

info "Copio le anteprime"
tar -xf "$cartella/anteprime.tar" -C "$anteprime" --no-same-owner
backup=$(dotenv UPLOAD_LOCATION)/backups
install -d -m 755 "$backup"
install -m 644 "${salvati[0]}" "$backup/"

info ""
info "Fatto. Adesso, senza creare l'account:"
info "1. apri http://$(indirizzo_tailscale || hostname -I | awk '{print $1}'):2283"
info "2. nella pagina di benvenuto scegli \"Ripristina da backup\" e prendi $(basename "${salvati[0]}")"
info "3. entra con l'account creato sul PC, poi: sudo scripts/scansiona.sh chiave"
