#!/usr/bin/env bash
# Trasforma questa macchina nella centrale: installa Docker e avvia Immich.
# Si può rilanciare senza danni: password e dati esistenti non vengono toccati.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

[[ $# -eq 1 ]] || errore "uso: sudo scripts/installa-centrale.sh <nome macchina>, per esempio pi5"
serve_root "$@"
nome=$1
nome_valido "$nome" || errore "nome non valido: solo lettere minuscole, numeri e trattini"
leggi_conf
[[ $RUOLO != nodo ]] || errore "questa macchina è già il nodo \"$NOME\""

[[ $(uname -m) =~ ^(aarch64|x86_64)$ ]] || errore "Immich richiede un sistema a 64 bit"
ram=$(ram_mb)
((ram >= 3500)) || errore "Immich richiede almeno 4 GB di RAM, qui ce ne sono $ram MB: usa installa-nodo.sh"
volti=true
if ((ram < 5800)); then
  volti=false
  avviso "con meno di 6 GB di RAM riconoscimento dei volti e ricerca intelligente restano spenti"
fi

fs_linux() { [[ $(findmnt -n -o FSTYPE --mountpoint "$1") =~ ^(ext4|xfs|btrfs)$ ]]; }
montato "$CG_FOTO" || errore "manca il disco delle foto: scripts/disco.sh elenco, poi collega <UUID> foto"
fs_linux "$CG_FOTO" || errore "sulla centrale il disco foto deve essere ext4. I dischi NTFS o exFAT si collegano come archivio"

# Con un SSD "veloce" database e anteprime vanno lì, altrimenti sul disco foto.
if [[ -n $(uuid_previsto "$CG_VELOCE") ]]; then
  montato "$CG_VELOCE" || errore "il disco veloce è registrato ma staccato"
  veloce=$CG_VELOCE
else
  veloce=$CG_FOTO
fi
tipo=SSD
if [[ $(lsblk -n -d -o ROTA "$(disco_fisico "$(dispositivo_di "$veloce")")" | tr -d ' ') == 1 ]]; then tipo=HDD; fi

installa_pacchetti ca-certificates curl jq rsync openssl

if ! docker compose version >/dev/null 2>&1; then
  info "Installo Docker dal suo archivio ufficiale"
  distribuzione=$(. /etc/os-release && echo "$ID")
  [[ $distribuzione == ubuntu ]] || distribuzione=debian # Raspberry Pi OS a 64 bit usa l'archivio Debian
  install -d -m 755 /etc/apt/keyrings
  curl -fsSL "https://download.docker.com/linux/$distribuzione/gpg" -o /etc/apt/keyrings/docker.asc
  chmod 644 /etc/apt/keyrings/docker.asc
  printf 'deb [arch=%s signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/%s %s stable\n' \
    "$(dpkg --print-architecture)" "$distribuzione" "$(. /etc/os-release && echo "$VERSION_CODENAME")" \
    >/etc/apt/sources.list.d/docker.list
  installa_pacchetti docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
fi

# Docker parte solo se i dischi sono montati: Immich non deve mai ripartire vuoto sulla microSD.
install -d -m 755 /etc/systemd/system/docker.service.d
printf '# Scritto da cloud-gallery\n[Unit]\nRequiresMountsFor=%s\n' "$CG_FOTO${veloce:+ $veloce}" \
  >/etc/systemd/system/docker.service.d/cloud-gallery.conf
systemctl daemon-reload
systemctl enable --now docker >/dev/null 2>&1

install -d -m 755 "$CG_ARCHIVI" "$CG_FOTO/nodi" "$CG_FOTO/immich" "$veloce/anteprime" "$veloce/cache" "$CG_STATO"

env=$CG_REPO/centrale/.env
if [[ ! -f $env ]]; then
  fuso=$(timedatectl show -p Timezone --value 2>/dev/null || cat /etc/timezone 2>/dev/null || true)
  (
    umask 077
    sed -e "s|@TZ@|${fuso:-Europe/Rome}|" -e "s|@VELOCE@|$veloce|" -e "s|@TIPO@|$tipo|" \
      -e "s|@VOLTI@|$volti|" -e "s|@PASSWORD@|$(openssl rand -hex 24)|" \
      "$CG_REPO/centrale/esempio.env" >"$env"
  )
  info "Creato centrale/.env con una password casuale per il database"
else
  info "centrale/.env esiste già: lo lascio com'è"
fi

cd "$CG_REPO/centrale"
docker compose config -q
info "Scarico Immich: la prima volta sono alcuni GB"
docker compose pull -q
docker compose up -d --quiet-pull

info "Attendo che Immich risponda"
pronto=0
for ((i = 0; i < 300; i++)); do
  if curl -fsS --max-time 5 http://127.0.0.1:2283/api/server/ping >/dev/null 2>&1; then pronto=1; break; fi
  # Un database che si riavvia di continuo non si riprende da solo: inutile aspettare.
  if (($(docker inspect -f '{{.RestartCount}}' immich_postgres 2>/dev/null || echo 0) >= 5)); then break; fi
  sleep 2
done
if ((pronto == 0)); then
  docker compose ps
  docker compose logs --tail 20 database immich-server
  [[ $(getconf PAGESIZE) -le 4096 ]] ||
    avviso "questo kernel usa pagine da $(getconf PAGESIZE) byte. Se il database parla di \"page size\", vedi docs/2-centrale.md"
  errore "Immich non risponde"
fi

installa_timer cloud-copia "cloud-gallery: copia notturna delle foto" copia.sh 03:00:00
installa_timer cloud-scansiona "cloud-gallery: lettura dei dischi esterni in Immich" scansiona.sh 05:00:00
scrivi_conf "$nome" centrale

info ""
info "Centrale \"$nome\" pronta: http://$(indirizzo_tailscale || hostname -I | awk '{print $1}'):2283"
indirizzo_tailscale >/dev/null || avviso "Tailscale non è collegato: fuori casa la galleria non si raggiunge"
info "Database su $tipo, volti $([[ $volti == true ]] && echo attivi || echo spenti)"
info "Adesso apri l'indirizzo e crea il tuo account: il primo è l'amministratore."
montato "$CG_COPIA" || avviso "manca il secondo disco: le foto avranno una sola copia. Non cancellarle dal telefono."
info "Poi: scripts/scansiona.sh chiave, scripts/claude-remoto.sh, e aggiorna MACCHINE.md"
