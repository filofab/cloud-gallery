package main

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Link pubblici: gli album condivisi che si aprono anche da fuori casa, senza account. I link si creano in Immich; da
// internet funzionano solo quelli che la persona accende nella pagina Link. Le scelte stanno solo su questo PC: su un altro
// PC l'indirizzo sarebbe diverso, quindi lì si riparte da tutto chiuso.

type SceltaLink struct {
	Attivo    bool                 `json:"attivo"`
	Indirizzo string               `json:"indirizzo,omitempty"` // https://galleria.tail1234.ts.net
	Porta     int                  `json:"porta_pubblica,omitempty"`
	Aperti    map[string]time.Time `json:"aperti,omitempty"` // codice del link in Immich, e da quando
	LimiteGB  int                  `json:"limite_gb,omitempty"`
}

const (
	limiteGBPredefinito = 5    // quanto si può caricare da fuori in un giorno, in tutto
	massimiFileGiorno   = 2000 // migliaia di file minuscoli darebbero lo stesso fastidio
	liberoSulPC         = int64(10e9)
)

// UsoLink: quanto è stato usato un link. Solo numeri e orari, mai chi l'ha aperto.
type UsoLink struct {
	Visite        int       `json:"visite"`
	Ultima        time.Time `json:"ultima"`
	Scaricati     int       `json:"scaricati"`
	ByteScaricati int64     `json:"byte_scaricati"`
	Caricati      int       `json:"caricati"`
	ByteCaricati  int64     `json:"byte_caricati"`
	UltimoCarico  time.Time `json:"ultimo_carico"`
}

type usoSalvato struct {
	Link     map[string]*UsoLink `json:"link"`
	Giorno   string              `json:"giorno"`
	ByteOggi int64               `json:"byte_oggi"`
	FileOggi int                 `json:"file_oggi"`
}

// Ingresso: il portale acceso, con le scelte della persona.
type Ingresso struct {
	a *App
	p *Portale

	mu         sync.Mutex
	dir        string // cartella della galleria a cui appartengono le scelte
	scelta     SceltaLink
	uso        usoSalvato
	daSalvare  bool
	nuovi      int // caricamenti da scrivere nel registro
	nuoviByte  int64
	prenotati  int64 // caricamenti in corso
	inArrivo   int
	srv        *http.Server
	porta      int
	controllo  time.Time // ultima volta che si è guardato se Tailscale pubblica ancora l'indirizzo
	ts         StatoTailscale
	tsOra      time.Time
	provaOra   time.Time
	provaCorre bool
	provaErr   error
	provaOK    time.Time
}

func nuovoIngresso(a *App) *Ingresso {
	i := &Ingresso{a: a}
	i.p = (&Portale{Nome: i.nome, Immich: a.immichPerPortale, Elenco: a.leggiLink, Aperto: i.aperto, Prenota: i.prenota, GiaMia: a.giaMia, Segna: i.segna, Prova: casuale(16)}).prepara()
	i.carica()
	return i
}

// carica legge le scelte di questa galleria. Senza file, tutto chiuso.
func (i *Ingresso) carica() {
	dir := i.a.dirProgetto()
	i.mu.Lock()
	defer i.mu.Unlock()
	i.dir, i.scelta, i.uso = dir, SceltaLink{}, usoSalvato{}
	_ = leggiJSON(filepath.Join(dir, "link.json"), &i.scelta)
	_ = leggiJSON(filepath.Join(dir, "link-uso.json"), &i.uso)
	if i.scelta.Aperti == nil {
		i.scelta.Aperti = map[string]time.Time{}
	}
	if i.uso.Link == nil {
		i.uso.Link = map[string]*UsoLink{}
	}
	i.p.Arrivi = filepath.Join(dir, "arrivi")
	_ = os.RemoveAll(i.p.Arrivi) // file rimasti a metà da un'accensione precedente
}

// salva scrive le scelte. Va chiamata con i.mu preso.
func (i *Ingresso) salva() error {
	return scriviJSON(filepath.Join(i.dir, "link.json"), i.scelta)
}

// ---------- ciò che serve al portale ----------

func (i *Ingresso) nome() string {
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.scelta.Attivo {
		return ""
	}
	_, n, _ := strings.Cut(i.scelta.Indirizzo, "://")
	return n
}

func (i *Ingresso) aperto(id string) bool {
	i.mu.Lock()
	defer i.mu.Unlock()
	_, ok := i.scelta.Aperti[id]
	return ok && i.scelta.Attivo
}

func (i *Ingresso) segna(id string, f func(u *UsoLink)) {
	i.mu.Lock()
	defer i.mu.Unlock()
	u := i.uso.Link[id]
	if u == nil {
		u = &UsoLink{}
		i.uso.Link[id] = u
	}
	prima, byte := u.Caricati, u.ByteCaricati
	f(u)
	i.nuovi += u.Caricati - prima
	i.nuoviByte += u.ByteCaricati - byte
	i.daSalvare = true
}

func (i *Ingresso) limite() int64 {
	if i.scelta.LimiteGB > 0 {
		return int64(i.scelta.LimiteGB) * 1e9
	}
	return limiteGBPredefinito * 1e9
}

// prenota tiene il posto per un caricamento: nel limite di oggi, sull'HD e sul PC, dove il file si appoggia. Alla fine si
// dice quanti byte sono entrati davvero.
func (i *Ingresso) prenota(n int64) (func(int64), error) {
	a := i.a
	a.mu.Lock()
	radice, seriale, soglia, presente := a.p.Radice, a.serialeInUso(), a.sogliaLibera(), a.presente
	a.mu.Unlock()
	if !presente {
		return nil, errVisita{http.StatusServiceUnavailable, "spenta"}
	}
	hd := a.liberoAdesso(seriale, radice)
	_, pc, err := spazioDisco(a.p.Locale)
	if err != nil {
		return nil, err
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.oggi()
	if i.uso.ByteOggi+i.prenotati+n > i.limite() || i.uso.FileOggi+i.inArrivo >= massimiFileGiorno {
		return nil, errLimite
	}
	if hd-i.prenotati-n < soglia || pc-i.prenotati-n < liberoSulPC {
		return nil, errPosto
	}
	i.prenotati += n
	i.inArrivo++
	return func(usati int64) {
		i.mu.Lock()
		defer i.mu.Unlock()
		i.prenotati -= n
		i.inArrivo--
		if usati > 0 {
			i.oggi()
			i.uso.ByteOggi += usati
			i.uso.FileOggi++
			i.daSalvare = true
		}
	}, nil
}

// oggi azzera i conti quando cambia il giorno. Va chiamata con i.mu preso.
func (i *Ingresso) oggi() {
	if g := time.Now().Format("2006-01-02"); i.uso.Giorno != g {
		i.uso.Giorno, i.uso.ByteOggi, i.uso.FileOggi = g, 0, 0
	}
}

func (a *App) immichPerPortale() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.immich != "acceso" || a.cfg == nil {
		return ""
	}
	return fmt.Sprintf("http://127.0.0.1:%d", a.cfg.Porta)
}

// leggiLink chiede al database i link condivisi. La password non esce da lì: al suo posto arriva l'impronta che Immich mette
// nel cookie di chi l'ha scritta giusta (SharedLinkService.asToken).
func (a *App) leggiLink(ctx context.Context) ([]LinkImmich, error) {
	ctx, annulla := context.WithTimeout(ctx, 20*time.Second)
	defer annulla()
	righe, err := a.psql(ctx, `select s.id, encode(s.key, 'hex'), coalesce(s.slug, ''), s.type,
 case when coalesce(s.password, '') = '' then '' else encode(sha256(convert_to(s.id::text || '-' || s.password, 'UTF8')), 'base64') end,
 coalesce(s."albumId"::text, ''), encode(convert_to(coalesce(nullif(a."albumName", ''), s.description, ''), 'UTF8'), 'base64'),
 case when s."albumId" is null then (select count(*) from shared_link_asset x join asset t on t.id = x."assetId" where x."sharedLinkId" = s.id and t."deletedAt" is null)
  else (select count(*) from album_asset x join asset t on t.id = x."assetId" where x."albumId" = s."albumId" and t."deletedAt" is null and t.visibility in ('timeline', 'archive')) end,
 s."allowUpload", s."allowDownload", s."showExif", floor(extract(epoch from s."createdAt"))::bigint, coalesce(floor(extract(epoch from s."expiresAt"))::bigint::text, ''), s."userId"
 from shared_link s left join album a on a.id = s."albumId" where s."albumId" is null or a."deletedAt" is null order by s."createdAt" desc`)
	if err != nil {
		return nil, err
	}
	out := make([]LinkImmich, 0, len(righe))
	for _, r := range unisciRighe(righe, 14) {
		l := LinkImmich{ID: r[0], Chiave: r[1], Slug: r[2], Singole: r[3] == "INDIVIDUAL", Gettone: r[4], Album: r[5], Carica: r[8] == "t", Scarica: r[9] == "t", Dati: r[10] == "t", Utente: r[13]}
		if b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(r[6], "\n", "")); err == nil {
			l.Titolo = strings.TrimSpace(string(b))
		}
		l.Foto, _ = strconv.Atoi(r[7])
		if n, err := strconv.ParseInt(r[11], 10, 64); err == nil {
			l.Creato = time.Unix(n, 0)
		}
		if n, err := strconv.ParseInt(r[12], 10, 64); err == nil {
			l.Scadenza = time.Unix(n, 0)
		}
		out = append(out, l)
	}
	return out, nil
}

// unisciRighe: il database va a capo dentro i testi lunghi in base64. Si rimettono insieme le righe spezzate.
func unisciRighe(righe [][]string, colonne int) [][]string {
	var out [][]string
	var ora []string
	for _, r := range righe {
		if len(ora) == 0 {
			ora = append([]string(nil), r...)
		} else {
			ora[len(ora)-1] += "\n" + r[0]
			ora = append(ora, r[1:]...)
		}
		if len(ora) >= colonne {
			out, ora = append(out, ora[:colonne]), nil
		}
	}
	return out
}

// giaMia: la persona ha già questa foto? "nascosta" se è nella cartella protetta, nel cestino o fuori dalla vista.
func (a *App) giaMia(ctx context.Context, l *LinkImmich, sha1 string) (string, error) {
	if len(sha1) != 40 || strings.Trim(sha1, "0123456789abcdef") != "" || !reUUID.MatchString(l.Utente) {
		return "", errors.New("impronta non valida")
	}
	r, err := a.psql(ctx, fmt.Sprintf(`select visibility in ('timeline', 'archive') and "deletedAt" is null from asset where checksum = decode('%s', 'hex') and "ownerId" = '%s' and "libraryId" is null`, sha1, l.Utente))
	if err != nil {
		return "", err
	}
	stato := ""
	for _, x := range r {
		if x[0] != "t" {
			return "nascosta", nil
		}
		stato = "visibile"
	}
	return stato, nil
}

// ---------- accendere e spegnere ----------

// indirizzoPerImmich: con i link accesi, Immich scrive l'indirizzo pubblico nei link che si copiano.
func (i *Ingresso) indirizzoPerImmich() string {
	if i == nil {
		return ""
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if !i.scelta.Attivo {
		return ""
	}
	return i.scelta.Indirizzo
}

// ascolta apre il portale su questo PC. Da solo non è raggiungibile da nessun altro.
func (i *Ingresso) ascolta() error {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.srv != nil {
		return nil
	}
	var l net.Listener
	var err error
	for p := portaPortaleBase; p < portaPortaleBase+portePortale; p++ {
		if l, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
			i.porta = p
			break
		}
	}
	if l == nil {
		return fmt.Errorf("non riesco ad aprire l'ingresso dei link: %v", err)
	}
	srv := &http.Server{Handler: i.p, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, MaxHeaderBytes: 32 << 10, ErrorLog: log.New(io.Discard, "", 0)}
	i.srv = srv
	go func() {
		if err := srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erroref("ingresso dei link: %v", err)
		}
	}()
	return nil
}

func (i *Ingresso) smetti() {
	i.mu.Lock()
	srv := i.srv
	i.srv, i.porta = nil, 0
	i.mu.Unlock()
	if srv != nil {
		_ = srv.Close()
	}
}

// pubblica chiede a Tailscale di portare qui le richieste da internet. Nelle prove non si pubblica mai nulla.
func (i *Ingresso) pubblica(ctx context.Context) (string, int, error) {
	if i.a.inProva() {
		if u := os.Getenv("CG_INDIRIZZO_PUBBLICO"); u != "" {
			return u, 443, nil
		}
		return "", 0, errors.New("nelle prove non si pubblica nulla su internet")
	}
	st := statoTailscale(ctx)
	i.mu.Lock()
	i.ts, i.tsOra = st, time.Now()
	preferita, porta := i.scelta.Porta, i.porta
	i.mu.Unlock()
	if st.Problema != "" {
		return "", 0, errors.New(st.Problema)
	}
	return accendiFunnel(ctx, st.Nome, preferita, porta)
}

func (i *Ingresso) apri(ctx context.Context, passo func(string)) error {
	passo("Accendo l'ingresso dei link su questo PC")
	if err := i.ascolta(); err != nil {
		return err
	}
	passo("Chiedo a Tailscale l'indirizzo pubblico")
	indirizzo, porta, err := i.pubblica(ctx)
	if err != nil {
		if i.nome() == "" {
			i.smetti()
		}
		return err
	}
	i.mu.Lock()
	i.scelta.Attivo, i.scelta.Indirizzo, i.scelta.Porta = true, indirizzo, porta
	i.controllo, i.provaOra, i.provaOK, i.provaErr = time.Now(), time.Time{}, time.Time{}, nil
	err = i.salva()
	i.mu.Unlock()
	if err != nil {
		return err
	}
	logf("link pubblici accesi: %s", indirizzo)
	if err := i.dilloAImmich(ctx, passo); err != nil {
		return err
	}
	passo("Fatto: adesso scegli quali link aprire")
	return nil
}

func (i *Ingresso) chiudi(ctx context.Context, passo func(string)) error {
	i.mu.Lock()
	porta := i.scelta.Porta
	i.scelta.Attivo = false // da questo momento il portale rifiuta tutto, anche se Tailscale non risponde
	err := i.salva()
	i.mu.Unlock()
	if err != nil {
		return err
	}
	i.smetti()
	passo("Tolgo l'indirizzo da internet")
	if !i.a.inProva() {
		if err := spegniFunnel(ctx, porta); err != nil {
			avvisof("Tailscale non ha tolto l'indirizzo: %v", err)
			passo("Tailscale non risponde, ma i link sono già chiusi: dietro quell'indirizzo non c'è più nulla")
		}
	}
	logf("link pubblici spenti")
	return i.dilloAImmich(ctx, passo)
}

// dilloAImmich: l'indirizzo pubblico va nelle impostazioni di Immich, così i link copiati da lì sono già giusti. Si
// riaccende solo Immich, per qualche secondo; database e volti restano accesi.
func (i *Ingresso) dilloAImmich(ctx context.Context, passo func(string)) error {
	a := i.a
	if a.immichPerPortale() == "" || !a.composeCambiato() {
		return nil // a galleria spenta lo saprà alla prossima accensione
	}
	passo("Lo scrivo nelle impostazioni di Immich: la galleria si ferma qualche secondo")
	return a.riaccendiServer(ctx)
}

// riaccendiServer riavvia solo Immich, con le impostazioni nuove.
func (a *App) riaccendiServer(ctx context.Context) error {
	if err := a.scriviCompose(); err != nil {
		return err
	}
	a.impostaImmich("in avvio")
	if _, err := a.compose(ctx, 10*time.Minute, "up", "-d", "--no-deps", "immich-server"); err != nil {
		a.impostaImmich("errore")
		return spiegaErroreDocker(err)
	}
	for fine := time.Now().Add(3 * time.Minute); !a.pingImmich(ctx); {
		if time.Now().After(fine) {
			a.impostaImmich("errore")
			return errors.New("Immich non risponde dopo il cambio di impostazioni: vedi Diagnosi")
		}
		if !aspetta(ctx, time.Second) {
			return ctx.Err()
		}
	}
	a.impostaImmich("acceso")
	return nil
}

// scegli apre o chiude un link per chi è fuori casa.
func (i *Ingresso) scegli(ctx context.Context, id string, aperto bool) error {
	if !reUUID.MatchString(id) {
		return errors.New("link sconosciuto")
	}
	if aperto {
		l, err := i.a.leggiLink(ctx)
		if err != nil {
			return errors.New("per accendere un link serve la galleria accesa")
		}
		trovato := false
		for _, x := range l {
			trovato = trovato || (x.ID == id && !x.scaduto())
		}
		if !trovato {
			return errors.New("questo link non c'è più, o è scaduto")
		}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	if aperto {
		i.scelta.Aperti[id] = time.Now()
	} else {
		delete(i.scelta.Aperti, id)
	}
	logf("link %s: %s da fuori casa", id[:8], map[bool]string{true: "aperto", false: "chiuso"}[aperto])
	i.p.dimenticaElenco()
	return i.salva()
}

func (i *Ingresso) impostaLimite(gb int) error {
	if gb < 1 || gb > 200 {
		return errors.New("il limite deve stare tra 1 e 200 GB")
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.scelta.LimiteGB = gb
	return i.salva()
}

// segui: a ogni giro della sorveglianza. Tiene acceso l'ingresso, controlla ogni tanto che Tailscale lo pubblichi ancora e
// scrive i conti sul PC.
func (i *Ingresso) segui(ctx context.Context) {
	if i.a.dirProgetto() != i.dir {
		i.smetti()
		i.carica() // un'altra galleria, con le sue scelte
	}
	i.salvaUso()
	i.mu.Lock()
	attivo, guarda := i.scelta.Attivo, time.Since(i.controllo) > 10*time.Minute
	i.mu.Unlock()
	if !attivo {
		return
	}
	if err := i.ascolta(); err != nil {
		reg.cambio(err.Error())
		return
	}
	if !guarda {
		return
	}
	indirizzo, porta, err := i.pubblica(ctx)
	i.mu.Lock()
	defer i.mu.Unlock()
	i.controllo = time.Now()
	if err != nil {
		i.controllo = time.Now().Add(-9 * time.Minute) // si riprova tra un minuto
		return
	}
	if indirizzo != i.scelta.Indirizzo {
		avvisof("l'indirizzo dei link pubblici è cambiato: ora è %s. Quelli già mandati non funzionano più", indirizzo)
		i.scelta.Indirizzo, i.scelta.Porta, i.provaOK = indirizzo, porta, time.Time{}
		_ = i.salva()
		i.a.composeVisto = false // Immich lo saprà quando il telefono è fermo
	}
}

func (i *Ingresso) salvaUso() {
	i.mu.Lock()
	defer i.mu.Unlock()
	if i.nuovi > 0 {
		logf("dai link pubblici: %d foto o video caricati (%s)", i.nuovi, dimensione(i.nuoviByte))
		i.nuovi, i.nuoviByte = 0, 0
	}
	if i.daSalvare && scriviJSON(filepath.Join(i.dir, "link-uso.json"), i.uso) == nil {
		i.daSalvare = false
	}
}

// ---------- la pagina Link ----------

type VistaLink struct {
	Attivo    bool       `json:"attivo"`
	Indirizzo string     `json:"indirizzo"`
	Problema  string     `json:"problema"` // perché da fuori non si può
	DaFuori   string     `json:"daFuori"`  // "si", "attesa", "no": provato davvero, passando da internet
	Accesa    bool       `json:"accesa"`
	Link      []UnLink   `json:"link"`
	LimiteGB  int        `json:"limiteGB"`
	ByteOggi  int64      `json:"byteOggi"`
	Gestisci  string     `json:"gestisci"` // la pagina di Immich con tutti i link
	Aggiorno  *time.Time `json:"-"`
}

type UnLink struct {
	ID        string    `json:"id"`
	Titolo    string    `json:"titolo"`
	Singole   bool      `json:"singole"`
	Foto      int       `json:"foto"`
	Password  bool      `json:"password"`
	Nome      string    `json:"nome"` // quello scelto dalla persona
	Carica    bool      `json:"carica"`
	Scarica   bool      `json:"scarica"`
	Dati      bool      `json:"dati"`
	Creato    time.Time `json:"creato"`
	Scadenza  time.Time `json:"scadenza"`
	Scaduto   bool      `json:"scaduto"`
	Aperto    bool      `json:"aperto"`
	Indirizzo string    `json:"indirizzo"`
	QR        string    `json:"qr"`
	Uso       *UsoLink  `json:"uso"`
}

func (i *Ingresso) vista(ctx context.Context) VistaLink {
	a := i.a
	v := VistaLink{Link: []UnLink{}, Accesa: a.immichPerPortale() != ""}
	if v.Accesa {
		v.Gestisci = strings.Replace(a.immichPerPortale(), "127.0.0.1", "localhost", 1) + "/shared-links"
		if err := i.p.rileggi(ctx, 15*time.Second); err != nil {
			avvisof("non leggo i link condivisi: %v", err)
		}
	}
	i.p.mu.Lock()
	noti := append([]LinkImmich(nil), i.p.noti...)
	i.p.mu.Unlock()
	if !a.inProva() {
		i.mu.Lock()
		vecchio := time.Since(i.tsOra) > 15*time.Second
		i.mu.Unlock()
		if vecchio {
			st := statoTailscale(ctx)
			i.mu.Lock()
			i.ts, i.tsOra = st, time.Now()
			i.mu.Unlock()
		}
	}
	i.mu.Lock()
	defer i.mu.Unlock()
	i.oggi()
	v.Attivo, v.Problema, v.ByteOggi, v.LimiteGB = i.scelta.Attivo, i.ts.Problema, i.uso.ByteOggi, int(i.limite()/1e9)
	if v.Attivo {
		v.Indirizzo = i.scelta.Indirizzo
		v.DaFuori = "attesa"
		switch {
		case v.Problema != "":
			v.DaFuori = "no"
		case !i.provaOK.IsZero():
			v.DaFuori = "si"
		}
		i.controllaDaFuori()
	}
	for _, l := range noti {
		_, aperto := i.scelta.Aperti[l.ID]
		x := UnLink{ID: l.ID, Titolo: l.Titolo, Singole: l.Singole, Foto: l.Foto, Password: l.Gettone != "", Nome: l.Slug, Carica: l.Carica, Scarica: l.Scarica, Dati: l.Dati,
			Creato: l.Creato, Scadenza: l.Scadenza, Scaduto: l.scaduto(), Aperto: aperto}
		if u := i.uso.Link[l.ID]; u != nil {
			c := *u
			x.Uso = &c
		}
		if aperto && v.Attivo && !x.Scaduto {
			x.Indirizzo = v.Indirizzo + l.percorso()
			x.QR, _ = svgQR(x.Indirizzo)
		}
		v.Link = append(v.Link, x)
	}
	return v
}

// controllaDaFuori prova l'indirizzo passando da internet, in sottofondo. La prima volta il nome può metterci qualche minuto
// ad arrivare dappertutto. Va chiamata con i.mu preso.
func (i *Ingresso) controllaDaFuori() {
	attesa := 15 * time.Second
	if !i.provaOK.IsZero() {
		attesa = 30 * time.Minute
	}
	if i.a.inProva() || i.provaCorre || time.Since(i.provaOra) < attesa || i.srv == nil {
		return
	}
	i.provaCorre = true
	indirizzo := i.scelta.Indirizzo
	go func() {
		err := provaDaFuori(context.Background(), indirizzo, percorsoProva+i.p.Prova, i.p.Prova)
		i.mu.Lock()
		defer i.mu.Unlock()
		i.provaCorre, i.provaOra = false, time.Now()
		if err == nil {
			if i.provaOK.IsZero() {
				logf("i link pubblici rispondono da internet")
			}
			i.provaOK = time.Now()
			return
		}
		if !i.provaOK.IsZero() {
			avvisof("i link pubblici non rispondono più da internet: %v", err)
		}
		i.provaOK, i.provaErr = time.Time{}, err
	}()
}
