#!/usr/bin/env bash
# Avvia a ogni accensione una sessione Claude Code in Remote Control, con nome claude-gallery-<macchina>.
# La ritrovi nell'app Claude (Code) e su claude.ai/code. Si può rilanciare senza danni.
set -euo pipefail
# shellcheck source=scripts/comune.sh
. "$(dirname "${BASH_SOURCE[0]}")/comune.sh"

serve_root "$@"
leggi_conf
[[ -n $NOME ]] || errore "macchina senza nome: prima installa-nodo.sh o installa-centrale.sh"
utente=${SUDO_USER:-}
[[ -n $utente && $utente != root ]] || errore "lancialo con sudo dal tuo utente normale, non da root"
casa=$(getent passwd "$utente" | cut -d: -f6)
sessione=claude-gallery-$NOME
servizio=claude-gallery.service
programma=$casa/.local/bin/claude
[[ -x $programma ]] || programma=$(sudo -u "$utente" -H bash -lc 'command -v claude' || true)

if [[ -z $programma ]]; then
  info "Claude Code non è installato. Dal tuo utente, senza sudo:"
  info "  curl -fsSL https://claude.ai/install.sh | bash"
  info "Poi rilancia questo script."
  exit 1
fi

primo_avvio() {
  info ""
  info "Serve un primo avvio a mano, da fare una volta sola (login e conferme sono personali):"
  info "  cd \"$CG_REPO\""
  info "  claude auth login          # scegli l'account claude.ai, non una chiave API"
  info "  claude remote-control --name $sessione --spawn same-dir"
  info "Rispondi y alle domande. Quando vedi l'indirizzo della sessione premi Ctrl+C e rilancia questo script."
}

((  $(ram_mb) >= 3500 )) || avviso "Claude Code chiede almeno 4 GB di RAM e qui ce ne sono $(ram_mb) MB: \
potrebbe non partire. In quel caso: sudo systemctl disable --now $servizio, e si lavora da un altro computer via SSH."

# Il processo esce da solo dopo circa 10 minuti senza rete: per questo riparte sempre,
# con attese via via più lunghe. Se manca memoria il sistema sacrifica Claude, non le foto.
cat >"/etc/systemd/system/$servizio" <<EOF
[Unit]
Description=Claude Code Remote Control ($sessione)
After=network-online.target
Wants=network-online.target
StartLimitIntervalSec=0

[Service]
User=$utente
WorkingDirectory=$CG_REPO
Environment="PATH=$(dirname "$programma"):/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"
ExecStart="$programma" remote-control --name $sessione --remote-control-session-name-prefix $sessione --spawn same-dir
Restart=always
RestartSec=30
RestartSteps=5
RestartMaxDelaySec=15min
OOMScoreAdjust=500
Nice=5

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable "$servizio" >/dev/null 2>&1

if [[ ! -s $casa/.claude/.credentials.json ]]; then
  info "Servizio installato ma non ancora avviato: manca il login."
  primo_avvio
  exit 1
fi

systemctl restart "$servizio"
# Se mancano login o conferme il processo esce subito: lo si vede in pochi secondi.
for ((i = 0; i < 15; i++)); do
  sleep 1
  if [[ $(systemctl show -p SubState --value "$servizio") != running ]]; then
    avviso "la sessione si è chiusa subito. Ultimi messaggi:"
    journalctl -u "$servizio" -n 8 --no-pager -o cat | sed 's/^/  /'
    primo_avvio
    exit 1
  fi
done
info "Sessione \"$sessione\" attiva: cercala nell'app Claude, sezione Code, o su claude.ai/code"
info "Ripartirà da sola a ogni accensione. Stato: systemctl status $servizio"
