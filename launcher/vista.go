package main

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Gli HD dentro Docker. Su Windows i contenitori girano in una macchina virtuale Linux (WSL), che aggancia i dischi
// solo quando si accende: un HD collegato dopo non lo vede, e finché un disco resta agganciato Windows non lo lascia
// espellere, anche se nessuno lo usa. Il launcher aggancia e sgancia gli HD da sé, in una cartella condivisa con i
// contenitori: così un HD va e viene senza riavviare né Docker né Immich.
//
//	archivi/<nome>   tutto l'HD in sola lettura: le vecchie foto da mostrare in galleria
//	dischi/<nome>    la sua cartella "immich", dove arrivano le foto del telefono
//	servizio/<nome>  la sua cartella "_cloud-gallery", per le copie delle anteprime
//
// Se questo modo non funziona (un Docker diverso, Linux) si torna ai collegamenti diretti, con il riavvio di Docker
// quando serve: in StatoLocale.Vista c'è scritto quale dei due è in uso.

const (
	vistaWSL            = "wsl"
	vistaDiretta        = "diretta"
	cartellaVista       = "/mnt/host/wsl/cloud-gallery"  // come la chiama la distribuzione docker-desktop
	cartellaVistaMotore = "/run/desktop" + cartellaVista // la stessa, come la chiama il motore di Docker
)

var errVistaAssente = errors.New("la macchina virtuale di Docker non è raggiungibile")

// apici mette un testo tra apici per la shell: percorsi con spazi, apostrofi e barre di Windows restano come sono.
func apici(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// ---------- agganciare ----------

// scriptAggancia collega le cartelle dell'HD nella cartella condivisa. RIFAI=1: l'HD è appena arrivato, quindi un
// collegamento rimasto da prima punta a un disco che non c'è più.
const scriptAggancia = `
nuovi=0
collega() { # cartella di Windows, punto, opzioni, opzioni per i dischi non NTFS
  [ -z "$1" ] && return 0
  mkdir -p "$2" || return 1
  if grep -qF " $2 " /proc/self/mountinfo; then
    if [ "$RIFAI" = 0 ] && ls "$2" >/dev/null 2>&1; then return 0; fi
    umount "$2" 2>/dev/null || umount -l "$2" || return 1
  fi
  mount -t drvfs "$1" "$2" -o "$3" 2>/tmp/cg-errore || mount -t drvfs "$1" "$2" -o "$4" 2>/tmp/cg-errore || return 1
  nuovi=1
}
mkdir -p "$B/archivi" "$B/dischi" "$B/servizio"
if collega "$RADICE" "$B/archivi/$N" ro,noatime ro &&
   collega "$CASA" "$B/dischi/$N" metadata,uid=0,gid=0,noatime uid=0,gid=0 &&
   collega "$CG" "$B/servizio/$N" metadata,uid=0,gid=0,noatime uid=0,gid=0; then
  echo "nuovi=$nuovi"
else
  echo "non agganciato: $(cat /tmp/cg-errore 2>/dev/null)" >&2; exit 1
fi`

// scriptSgancia toglie un HD dalla cartella condivisa. Se un file è ancora aperto rifiuta, a meno che l'HD non sia
// già sparito (SPARITO=1): allora il collegamento è morto e va tolto comunque.
const scriptSgancia = `
e=0
for t in dischi servizio archivi; do
  p="$B/$t/$N"
  while grep -qF " $p " /proc/self/mountinfo; do
    umount "$p" 2>/dev/null || { [ "$SPARITO" = 1 ] && umount -l "$p"; } || { echo "$t/$N è ancora in uso" >&2; e=1; break; }
  done
  rmdir "$p" 2>/dev/null
done
exit $e`

func (a *App) baseVista() string { return cartellaVista + "/" + a.prog.Nome }

// Aggancio: cosa collegare di un HD. Casa e CG restano vuote se l'HD serve solo a mostrare vecchie foto.
type Aggancio struct {
	Nome, Radice, Casa, CG string
}

// aggancia rende visibile un HD ai contenitori. Vero se ha creato collegamenti nuovi: chi usava i vecchi va riacceso.
func (a *App) aggancia(ctx context.Context, x Aggancio, rifai bool) (bool, error) {
	valori := fmt.Sprintf("B=%s; N=%s; RADICE=%s; CASA=%s; CG=%s; RIFAI=%s\n", apici(a.baseVista()), apici(x.Nome),
		apici(x.Radice), apici(x.Casa), apici(x.CG), map[bool]string{true: "1", false: "0"}[rifai])
	out, err := eseguiWSL(ctx, "docker-desktop", false, valori+scriptAggancia)
	if err != nil {
		return false, err
	}
	return strings.Contains(out, "nuovi=1"), nil
}

func (a *App) sgancia(ctx context.Context, nome string, sparito bool) error {
	valori := fmt.Sprintf("B=%s; N=%s; SPARITO=%s\n", apici(a.baseVista()), apici(nome), map[bool]string{true: "1", false: "0"}[sparito])
	_, err := eseguiWSL(ctx, "docker-desktop", false, valori+scriptSgancia)
	return err
}

// agganciaGalleria aggancia l'HD in uso. Se non si può, si passa ai collegamenti diretti di Docker Desktop.
func (a *App) agganciaGalleria(ctx context.Context) (nuovi bool) {
	x := Aggancio{Nome: a.cfg.NomeDisco, Radice: a.p.Radice, Casa: a.p.Destinazione(a.cfg), CG: a.p.CG()}
	a.mu.Lock()
	if a.agganciati == nil {
		a.agganciati = map[string]string{}
	}
	arrivo := a.arrivo
	rifai := a.agganciati[x.Nome] != "" && a.agganciati[x.Nome] != arrivo
	a.mu.Unlock()
	nuovi, err := a.aggancia(ctx, x, rifai)
	modo := vistaWSL
	if err != nil {
		modo = vistaDiretta
		logf("collego l'HD a Docker nel modo diretto: %v", err)
	}
	a.mu.Lock()
	if err == nil {
		a.agganciati[x.Nome] = arrivo + " " // mai vuoto, anche dove il nome interno non c'è
		if arrivo != "" {
			a.agganciati[x.Nome] = arrivo
		}
	}
	cambiato := a.locale.Vista != modo
	a.locale.Vista = modo
	a.mu.Unlock()
	if cambiato {
		a.salvaLocale()
	}
	return nuovi || cambiato
}

func (a *App) conVista() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.locale != nil && a.locale.Vista == vistaWSL
}

// sorgenteCasa: la cartella delle foto del telefono, come la deve chiamare Docker.
func (a *App) sorgenteCasa() string {
	if a.conVista() {
		return cartellaVistaMotore + "/" + a.prog.Nome + "/dischi/" + a.cfg.NomeDisco
	}
	return sorgenteDocker(a.p.Destinazione(a.cfg))
}

// montaDaHD collega a un contenitore di servizio una cartella dentro _cloud-gallery.
func (a *App) montaDaHD(cartella, dentro string, solaLettura bool) string {
	if a.conVista() && a.cfg != nil {
		if rel, err := filepath.Rel(a.p.CG(), cartella); err == nil && !strings.HasPrefix(rel, "..") {
			m := "type=bind,source=" + cartellaVistaMotore + "/" + a.prog.Nome + "/servizio/" + a.cfg.NomeDisco
			if rel != "." {
				m += "/" + filepath.ToSlash(rel)
			}
			m += ",target=" + dentro
			if solaLettura {
				m += ",readonly"
			}
			return m
		}
	}
	return montaHD(cartella, dentro, solaLettura)
}

// ---------- far lasciare un HD alla parte Linux di Windows ----------

// scriptSpazi elenca i collegamenti di ogni "spazio" (mount namespace): un disco può restare agganciato anche solo in
// quello di un servizio di Ubuntu o delle finestre Linux.
const scriptSpazi = `
visti=" "
for d in /proc/[0-9]*; do
  ns=$(readlink "$d/ns/mnt" 2>/dev/null) || continue
  case "$visti" in *" $ns "*) continue;; esac
  visti="$visti$ns "
  echo "@ ${d#/proc/} $ns"
  cat "$d/mountinfo" 2>/dev/null
done
echo "= $(readlink /proc/self/ns/mnt)"`

type collegamento struct {
	id, padre int
	punto     string
	percorso  string // cartella di Windows, per i dischi: "E:\"
}

type spazio struct {
	pid          int
	ns           string
	mio          bool
	collegamenti []collegamento
}

var percorsoDrvfs = regexp.MustCompile(`(?:^|[;,])path=([^;]*)`)

func leggiSpazi(testo string) []spazio {
	var s []spazio
	mio := ""
	for _, r := range strings.Split(strings.ReplaceAll(testo, "\r", ""), "\n") {
		c := strings.Fields(r)
		switch {
		case len(c) == 3 && c[0] == "@":
			pid, _ := strconv.Atoi(c[1])
			s = append(s, spazio{pid: pid, ns: c[2]})
		case len(c) == 2 && c[0] == "=":
			mio = c[1]
		case len(c) >= 7 && len(s) > 0:
			id, e1 := strconv.Atoi(c[0])
			padre, e2 := strconv.Atoi(c[1])
			if e1 != nil || e2 != nil {
				continue
			}
			k := collegamento{id: id, padre: padre, punto: strings.ReplaceAll(c[4], `\040`, " ")}
			if m := percorsoDrvfs.FindStringSubmatch(c[len(c)-1]); m != nil {
				k.percorso = strings.ReplaceAll(m[1], `\134`, `\`)
			}
			u := &s[len(s)-1]
			u.collegamenti = append(u.collegamenti, k)
		}
	}
	for i := range s {
		s[i].mio = s[i].ns == mio
	}
	return s
}

// mossa: un collegamento da togliere. Se è coperto da un altro (Docker Desktop ne nasconde due per disco), quello che
// lo copre si sposta per un istante e si rimette subito a posto.
type mossa struct {
	pid              int
	mio              bool
	punto, copertura string
}

// mosse decide cosa togliere, in ogni spazio, perché Windows possa espellere il disco con quella lettera.
func mosse(spazi []spazio, lettera string) []mossa {
	inizio := strings.ToUpper(lettera) + ":"
	var out []mossa
	for _, s := range spazi {
		posto := map[int]int{}
		for i, k := range s.collegamenti {
			posto[k.id] = i
		}
		for i := len(s.collegamenti) - 1; i >= 0; i-- { // dal più recente
			k := s.collegamenti[i]
			if !strings.HasPrefix(strings.ToUpper(k.percorso), inizio) {
				continue
			}
			antenati := map[int]bool{}
			for p, ok := posto[k.padre]; ok && !antenati[s.collegamenti[p].id]; p, ok = posto[s.collegamenti[p].padre] {
				antenati[s.collegamenti[p].id] = true
			}
			m := mossa{pid: s.pid, mio: s.mio, punto: k.punto}
			for _, x := range s.collegamenti[i+1:] {
				if !antenati[x.id] && x.punto != "/" && strings.HasPrefix(k.punto, strings.TrimSuffix(x.punto, "/")+"/") {
					m.copertura = x.punto
				}
			}
			out = append(out, m)
		}
	}
	return out
}

func scriptMosse(ms []mossa) string {
	var b strings.Builder
	for _, m := range ms {
		dentro := ""
		if !m.mio {
			dentro = fmt.Sprintf("nsenter -t %d -m -p ", m.pid)
		}
		if m.copertura == "" {
			fmt.Fprintf(&b, "%sumount %s 2>/dev/null\n", dentro, apici(m.punto))
			continue
		}
		sposta := `T=/tmp/cg-sposta; mkdir -p $T && mount --move "$1" $T && { umount "$2"; mount --move $T "$1" || echo "NON RIMESSO $1"; }`
		fmt.Fprintf(&b, "%ssh -c %s x %s %s 2>/dev/null\n", dentro, apici(sposta), apici(m.copertura), apici(m.punto))
	}
	return b.String()
}

// ErroreInUso: un disco che non si può staccare perché qualcuno ha un file aperto. Non si forza mai.
type ErroreInUso struct{ Chi string }

func (e *ErroreInUso) Error() string {
	return "l'HD è ancora in uso: ha un file aperto " + e.Chi + ". Chiudilo e riprova"
}

// liberaDisco fa lasciare il disco a tutte le parti Linux di Windows accese in questo momento.
func (a *App) liberaDisco(ctx context.Context, lettera string) error {
	for _, d := range distribuzioniAccese(ctx) {
		for _, finestre := range []bool{false, true} {
			if err := liberaIn(ctx, d, finestre, lettera); err != nil {
				return err
			}
		}
	}
	return nil
}

func liberaIn(ctx context.Context, distro string, finestre bool, lettera string) error {
	prima := -1
	for giro := 0; giro < 8; giro++ {
		out, err := eseguiWSL(ctx, distro, finestre, scriptSpazi)
		if err != nil {
			if finestre {
				return nil // le finestre Linux possono essere spente: non c'è nulla da togliere
			}
			return fmt.Errorf("non riesco a chiedere a %s di lasciare l'HD: %v", distro, err)
		}
		m := mosse(leggiSpazi(out), lettera)
		if len(m) == 0 {
			return nil
		}
		if len(m) == prima {
			chi := "in " + distro
			if distro == "docker-desktop" {
				chi = "in Docker"
			}
			return &ErroreInUso{Chi: chi}
		}
		prima = len(m)
		if out, err := eseguiWSL(ctx, distro, finestre, scriptMosse(m)); strings.Contains(out, "NON RIMESSO") {
			erroref("Docker: un collegamento non è tornato al suo posto (%v). Se un contenitore non parte, riavvia Docker Desktop", err)
		}
		if !aspetta(ctx, 100*time.Millisecond) {
			return ctx.Err()
		}
	}
	return nil
}

// rimettiInUbuntu ricollega un disco nelle distribuzioni della persona da cui era stato tolto per espellerlo.
func rimettiInUbuntu(ctx context.Context, lettera string) {
	l := strings.ToLower(lettera)
	for _, d := range distribuzioniAccese(ctx) {
		if d == "docker-desktop" {
			continue
		}
		s := fmt.Sprintf("p=/mnt/%s; [ -d $p ] && ! grep -q \" $p \" /proc/self/mountinfo && mount -t drvfs %s $p -o metadata 2>/dev/null; true", l, apici(strings.ToUpper(l)+":"))
		_, _ = eseguiWSL(ctx, d, false, s)
	}
}

var nomeDistribuzione = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// leggiDistribuzioni: un nome per riga. Se non ce n'è nessuna accesa, wsl risponde con una frase: si scarta.
func leggiDistribuzioni(testo string) []string {
	var out []string
	for _, r := range strings.Split(strings.ReplaceAll(testo, "\x00", ""), "\n") {
		r = strings.TrimSpace(strings.TrimPrefix(r, "\ufeff"))
		if nomeDistribuzione.MatchString(r) {
			out = append(out, r)
		}
	}
	return out
}
