package main

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Il portale: l'ingresso per chi apre un link pubblico da fuori casa. Sta davanti a Immich e lascia passare solo ciò che
// serve a guardare quell'album. Regole:
//
//   - passa solo un elenco preciso di richieste, tutte legate a un link che la persona ha acceso. Il resto non esiste:
//     niente pagina di accesso, niente account, niente ricerca;
//   - ogni richiesta verso Immich si riscrive da zero con i soli dati previsti. Chiavi, cookie di accesso e parametri in
//     più, che Immich accetterebbe, non arrivano mai fino a lui;
//   - la password del link si controlla a ogni richiesta: Immich lo fa solo quando si apre la pagina;
//   - chi non ha un link valido non scopre nulla, nemmeno se un link è esistito.
//
// Ascolta solo su questo PC (127.0.0.1): verso internet lo pubblica Tailscale (tailscale.go).

const (
	portaPortaleBase = 2285
	portePortale     = 5
	cookieLink       = "immich_shared_link_token"
	percorsoProva    = "/.ingresso/" // con un codice casuale: serve al launcher per controllare che l'indirizzo arrivi qui
)

// LinkImmich: un link condiviso, come lo conosce il database di Immich.
type LinkImmich struct {
	ID       string
	Chiave   string // il codice lungo dell'indirizzo, in esadecimale
	Slug     string // il nome scelto dalla persona, se c'è
	Singole  bool   // foto scelte una per una, senza un album
	Gettone  string // ciò che Immich mette nel cookie di chi ha scritto la password; vuoto se il link non ne ha
	Album    string
	Titolo   string
	Foto     int
	Carica   bool
	Scarica  bool
	Dati     bool // chi lo apre vede data, luogo e fotocamera
	Creato   time.Time
	Scadenza time.Time
	Utente   string // di chi è
}

func (l *LinkImmich) scaduto() bool { return !l.Scadenza.IsZero() && time.Now().After(l.Scadenza) }

// chiaveIndirizzo: come Immich scrive il codice negli indirizzi.
func (l *LinkImmich) chiaveIndirizzo() string {
	b, _ := hex.DecodeString(l.Chiave)
	return base64.RawURLEncoding.EncodeToString(b)
}

func (l *LinkImmich) percorso() string {
	if l.Slug != "" {
		return "/s/" + url.PathEscape(l.Slug)
	}
	return "/share/" + l.chiaveIndirizzo()
}

// Portale: tutto ciò che gli serve dal launcher arriva da queste funzioni, così si prova anche da solo.
type Portale struct {
	Nome    func() string                                                         // il nome pubblico: le richieste per altri nomi si rifiutano
	Immich  func() string                                                         // http://127.0.0.1:2284, vuoto se la galleria è spenta
	Elenco  func(ctx context.Context) ([]LinkImmich, error)                       // i link, dal database
	Aperto  func(id string) bool                                                  // la persona l'ha acceso?
	Prenota func(n int64) (func(usati int64), error)                              // posto per un caricamento: sul PC, sull'HD e nel limite di oggi
	GiaMia  func(ctx context.Context, l *LinkImmich, sha1 string) (string, error) // "" se la foto è nuova, altrimenti com'è quella che c'è già
	Segna   func(id string, f func(u *UsoLink))
	Arrivi  string // cartella del PC dove si appoggiano i file che arrivano da fuori
	Prova   string // codice casuale di questo launcher

	mu       sync.Mutex
	noti     []LinkImmich
	letti    time.Time
	lettura  sync.Mutex
	freni    map[string]*freno
	viste    map[string]time.Time // visite già contate
	recenti  map[string]time.Time // foto appena arrivate da qui, con la miniatura ancora da fare
	risposte map[string]fissa     // risposte di Immich uguali per tutti
	tutte    chan struct{}
	pesanti  chan struct{}
	carichi  chan struct{}
	inoltri  chan struct{}
	cliente  *http.Client
}

type fissa struct {
	quando time.Time
	corpo  []byte
}

func (p *Portale) prepara() *Portale {
	p.freni, p.viste, p.recenti, p.risposte = map[string]*freno{}, map[string]time.Time{}, map[string]time.Time{}, map[string]fissa{}
	p.tutte = make(chan struct{}, 64)
	p.pesanti = make(chan struct{}, 6) // originali, video e archivi si leggono dall'HD: pochi insieme
	p.carichi = make(chan struct{}, 8)
	p.inoltri = make(chan struct{}, 2)
	p.cliente = &http.Client{
		Transport: &http.Transport{MaxIdleConnsPerHost: 32, IdleConnTimeout: 60 * time.Second, DisableCompression: true,
			DialContext: (&net.Dialer{Timeout: 5 * time.Second}).DialContext},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return p
}

// ---------- quali richieste passano ----------

const uuid = `[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`

var (
	rePagina  = regexp.MustCompile(`^/(share|s)/([^/]{1,200})(?:/photos(?:/` + uuid + `)?)?/?$`)
	reStatici = regexp.MustCompile(`^/(?:_app/immutable/(?:[A-Za-z0-9_-]+/){0,4}[A-Za-z0-9_-][A-Za-z0-9_.-]{0,120}|_app/version\.json|service-worker\.js|custom\.css|favicon\.ico|icon\.svg|apple-icon-180\.png|(?:dark|light)_skeleton\.png|feature-panel\.png)$`)
	reFisse   = regexp.MustCompile(`^/api/(?:server/(?:config|features|media-types)|public/config)$`)
	reAlbum   = regexp.MustCompile(`^/api/albums/(` + uuid + `)(/map-markers)?$`)
	reTempo   = regexp.MustCompile(`^/api/timeline/buckets?$`)
	reFoto    = regexp.MustCompile(`^/api/assets/(` + uuid + `)(/thumbnail|/original|/video/playback)?$`)
	reUUID    = regexp.MustCompile(`^` + uuid + `$`)

	// parametri ammessi, con la loro forma: gli altri si lasciano cadere
	parametri = map[string]*regexp.Regexp{
		"order":       regexp.MustCompile(`^(asc|desc)$`),
		"orderBy":     regexp.MustCompile(`^[A-Za-z]{1,20}$`),
		"withStacked": regexp.MustCompile(`^(true|false)$`),
		"timeBucket":  regexp.MustCompile(`^\d{4}-\d{2}-\d{2}(T00:00:00(\.000)?Z?)?$`),
		"size":        regexp.MustCompile(`^(thumbnail|preview|fullsize)$`),
		"edited":      regexp.MustCompile(`^(true|false)$`),
		"c":           regexp.MustCompile(`^[A-Za-z0-9+/=_-]{1,200}$`),
	}
)

func (p *Portale) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	defer func() {
		if x := recover(); x != nil {
			if x == http.ErrAbortHandler {
				panic(x)
			}
			erroref("errore inatteso nell'ingresso dei link: %v", x)
			http.Error(w, "", http.StatusInternalServerError)
		}
	}()
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	if !p.perMe(r) || r.URL.RawPath != "" || !pulito(r.URL.Path) {
		p.avviso(w, r, http.StatusNotFound, "chiuso")
		return
	}
	select {
	case p.tutte <- struct{}{}:
		defer func() { <-p.tutte }()
	case <-r.Context().Done():
		return
	case <-time.After(20 * time.Second):
		p.avviso(w, r, http.StatusServiceUnavailable, "occupato")
		return
	}
	lettura := r.Method == http.MethodGet || r.Method == http.MethodHead
	dove := r.URL.Path
	switch {
	case lettura && p.Prova != "" && dove == percorsoProva+p.Prova:
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, p.Prova)
	case lettura && dove == "/robots.txt":
		w.Header().Set("Content-Type", "text/plain")
		_, _ = io.WriteString(w, "User-agent: *\nDisallow: /\n")
	case lettura && reStatici.MatchString(dove):
		p.inoltra(w, r, inoltro{percorso: dove, compresso: true})
	case lettura && reFisse.MatchString(dove):
		p.fisse(w, r, dove)
	case lettura && rePagina.MatchString(dove):
		p.paginaLink(w, r)
	case strings.HasPrefix(dove, "/api/"):
		p.api(w, r, lettura)
	default:
		p.avviso(w, r, http.StatusNotFound, "chiuso")
	}
}

// perMe: si risponde solo al nome pubblicato, non a chi prova l'indirizzo numerico o un nome inventato.
func (p *Portale) perMe(r *http.Request) bool {
	nome := p.Nome()
	return nome != "" && strings.EqualFold(r.Host, nome)
}

func pulito(s string) bool {
	if !strings.HasPrefix(s, "/") || strings.ContainsAny(s, "\\\x00\r\n") {
		return false
	}
	return path.Clean(s) == strings.TrimSuffix(s, "/") || s == "/"
}

// ---------- riconoscere il link ----------

// credenziali: la chiave o il nome del link, una volta sola e in un modo solo. Se sono ripetuti, Immich potrebbe leggerne
// uno e noi un altro: si rifiuta.
func credenziali(q url.Values) (chiave, slug string, ok bool) {
	k, s := q["key"], q["slug"]
	if len(k)+len(s) != 1 {
		return "", "", false
	}
	if len(k) == 1 {
		return k[0], "", k[0] != ""
	}
	return "", s[0], s[0] != "" && len(s[0]) <= 200
}

func chiaveEsadecimale(s string) string {
	if len(s) == 100 {
		if b, err := hex.DecodeString(s); err == nil {
			return hex.EncodeToString(b)
		}
		return ""
	}
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil || len(b) != 50 {
		return ""
	}
	return hex.EncodeToString(b)
}

var errGalleriaSpenta = errors.New("la galleria è spenta")

// trova cerca un link acceso dalla persona e non scaduto. Per tutti gli altri casi la risposta è la stessa: nil.
func (p *Portale) trova(ctx context.Context, chiave, slug string) (*LinkImmich, error) {
	if chiave != "" {
		if chiave = chiaveEsadecimale(chiave); chiave == "" {
			return nil, nil
		}
	}
	cerca := func() *LinkImmich {
		p.mu.Lock()
		defer p.mu.Unlock()
		for i := range p.noti {
			l := p.noti[i]
			if (chiave != "" && l.Chiave == chiave) || (chiave == "" && l.Slug == slug) {
				return &l
			}
		}
		return nil
	}
	if err := p.rileggi(ctx, 10*time.Second); err != nil {
		return nil, err
	}
	l := cerca()
	if l == nil { // forse è stato creato adesso
		if err := p.rileggi(ctx, 2*time.Second); err != nil {
			return nil, err
		}
		l = cerca()
	}
	if l == nil || !p.Aperto(l.ID) || l.scaduto() {
		return nil, nil
	}
	return l, nil
}

// rileggi chiede i link al database, ma non più spesso di così: chi tempesta l'ingresso di richieste non tocca il PC.
func (p *Portale) rileggi(ctx context.Context, vecchi time.Duration) error {
	p.lettura.Lock()
	defer p.lettura.Unlock()
	p.mu.Lock()
	freschi := time.Since(p.letti) < vecchi
	p.mu.Unlock()
	if freschi {
		return nil
	}
	if p.Immich() == "" {
		return errGalleriaSpenta
	}
	l, err := p.Elenco(ctx)
	if err != nil {
		return err
	}
	p.mu.Lock()
	p.noti, p.letti = l, time.Now()
	p.mu.Unlock()
	return nil
}

// dimenticaElenco: dopo una scelta della persona si rilegge tutto subito.
func (p *Portale) dimenticaElenco() {
	p.mu.Lock()
	p.letti = time.Time{}
	p.mu.Unlock()
}

// haPassword: il link non ne ha, oppure chi visita l'ha già scritta.
func haPassword(r *http.Request, l *LinkImmich) bool {
	if l.Gettone == "" {
		return true
	}
	c, err := r.Cookie(cookieLink)
	if err != nil {
		return false
	}
	v, err := url.PathUnescape(c.Value)
	if err != nil {
		return false
	}
	trovato := 0
	for _, g := range strings.Split(v, ",") {
		trovato |= subtle.ConstantTimeCompare([]byte(g), []byte(l.Gettone))
	}
	return trovato == 1
}

// ---------- freni ----------

// freno conta i tentativi sbagliati in una finestra di tempo.
type freno struct {
	da time.Time
	n  int
}

func (p *Portale) troppi(chi string, massimo int, finestra time.Duration) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	f := p.freni[chi]
	return f != nil && time.Since(f.da) < finestra && f.n >= massimo
}

func (p *Portale) sbaglio(chi string, finestra time.Duration) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.freni) > 5000 {
		for k, f := range p.freni {
			if time.Since(f.da) > time.Hour {
				delete(p.freni, k)
			}
		}
		if len(p.freni) > 5000 {
			p.freni = map[string]*freno{}
		}
	}
	f := p.freni[chi]
	if f == nil || time.Since(f.da) >= finestra {
		f = &freno{da: time.Now()}
		p.freni[chi] = f
	}
	f.n++
}

// visitatore: l'indirizzo di chi arriva, scritto da Tailscale. Serve solo ai freni e ai conti: non si salva da nessuna parte.
func visitatore(r *http.Request) string {
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Forwarded-For"))); ip != nil {
		if v6 := ip.To16(); ip.To4() == nil && v6 != nil {
			return hex.EncodeToString(v6[:8]) // con IPv6 una persona ha miliardi di indirizzi: conta la sua rete
		}
		return ip.String()
	}
	return "sconosciuto"
}

const (
	finestraFreni   = 10 * time.Minute
	massimoIgnoti   = 30  // link inesistenti provati da un indirizzo
	massimoPassword = 10  // password sbagliate da un indirizzo su un link
	massimoLink     = 100 // password sbagliate su un link, da chiunque
)

// linkDi riconosce il link di una richiesta e, se non va bene, risponde. chiave e slug arrivano dal percorso o dai parametri.
func (p *Portale) linkDi(w http.ResponseWriter, r *http.Request, chiave, slug string) *LinkImmich {
	chi := "ignoti " + visitatore(r)
	if p.troppi(chi, massimoIgnoti, finestraFreni) {
		p.avviso(w, r, http.StatusTooManyRequests, "troppi")
		return nil
	}
	l, err := p.trova(r.Context(), chiave, slug)
	switch {
	case err != nil:
		if !errors.Is(err, errGalleriaSpenta) && r.Context().Err() == nil {
			avvisof("ingresso dei link: non leggo i link dal database: %v", err)
		}
		p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
	case l == nil:
		p.sbaglio(chi, finestraFreni)
		p.avviso(w, r, http.StatusNotFound, "chiuso")
	case p.Immich() == "":
		p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
	default:
		return l
	}
	return nil
}

// ---------- la pagina ----------

func (p *Portale) paginaLink(w http.ResponseWriter, r *http.Request) {
	m := rePagina.FindStringSubmatch(r.URL.Path)
	chiave, slug := m[2], ""
	if m[1] == "s" {
		chiave, slug = "", m[2]
	}
	l := p.linkDi(w, r, chiave, slug)
	if l == nil {
		return
	}
	if r.Method == http.MethodGet {
		p.contaVisita(r, l)
	}
	// l'anteprima per WhatsApp e simili (titolo e copertina) la prepara Immich, solo per i link senza password
	p.inoltra(w, r, inoltro{percorso: "/share/" + l.chiaveIndirizzo(), accetta: "text/html"})
}

var reAutomatico = regexp.MustCompile(`(?i)bot|crawl|spider|preview|facebookexternalhit|whatsapp|telegram|slack|discord|curl|wget|python`)

// contaVisita: chi apre lo stesso link più volte in mezz'ora conta una volta. Le anteprime dei messaggi non contano.
func (p *Portale) contaVisita(r *http.Request, l *LinkImmich) {
	if ua := r.UserAgent(); ua == "" || reAutomatico.MatchString(ua) {
		return
	}
	k := l.ID + " " + visitatore(r)
	p.mu.Lock()
	if len(p.viste) > 5000 {
		p.viste = map[string]time.Time{}
	}
	vista := time.Since(p.viste[k]) < 30*time.Minute
	p.viste[k] = time.Now()
	p.mu.Unlock()
	if !vista {
		p.Segna(l.ID, func(u *UsoLink) { u.Visite++; u.Ultima = time.Now() })
	}
}

// ---------- le richieste della pagina ----------

func (p *Portale) api(w http.ResponseWriter, r *http.Request, lettura bool) {
	dove, q := r.URL.Path, r.URL.Query()
	album, foto := reAlbum.FindStringSubmatch(dove), reFoto.FindStringSubmatch(dove)
	posta := r.Method == http.MethodPost
	nota := (lettura && (dove == "/api/shared-links/me" || album != nil || foto != nil || reTempo.MatchString(dove))) ||
		(posta && (dove == "/api/shared-links/login" || dove == "/api/download/info" || dove == "/api/download/archive" || dove == "/api/assets"))
	chiave, slug, ok := credenziali(q)
	if !nota || !ok {
		p.avviso(w, r, http.StatusNotFound, "chiuso")
		return
	}
	l := p.linkDi(w, r, chiave, slug)
	if l == nil {
		return
	}
	if dove == "/api/shared-links/me" {
		p.inoltra(w, r, inoltro{link: l, percorso: dove, ripulisci: true, cookie: true})
		return
	}
	if dove == "/api/shared-links/login" {
		p.password(w, r, l)
		return
	}
	if !haPassword(r, l) { // Immich qui non la chiederebbe
		p.avviso(w, r, http.StatusUnauthorized, "password")
		return
	}
	switch {
	case album != nil:
		if l.Album == "" || album[1] != l.Album {
			p.avviso(w, r, http.StatusNotFound, "chiuso")
			return
		}
		if album[2] != "" && !l.Dati {
			rispondi(w, []any{})
			return
		}
		p.inoltra(w, r, inoltro{link: l, percorso: dove, ripulisci: album[2] == ""})
	case reTempo.MatchString(dove):
		if v := q["albumId"]; l.Album == "" || len(v) != 1 || v[0] != l.Album {
			p.avviso(w, r, http.StatusNotFound, "chiuso")
			return
		}
		usa := ammessi(q, "order", "orderBy", "withStacked", "timeBucket")
		usa.Set("albumId", l.Album)
		p.inoltra(w, r, inoltro{link: l, percorso: dove, parametri: usa, compresso: true})
	case foto != nil:
		p.foto(w, r, l, foto[1], foto[2], q)
	case dove == "/api/download/info", dove == "/api/download/archive":
		p.scarica(w, r, l, dove)
	case dove == "/api/assets":
		p.carica(w, r, l)
	}
}

func ammessi(q url.Values, nomi ...string) url.Values {
	out := url.Values{}
	for _, n := range nomi {
		if v := q[n]; len(v) == 1 && parametri[n].MatchString(v[0]) {
			out.Set(n, v[0])
		}
	}
	return out
}

func (p *Portale) password(w http.ResponseWriter, r *http.Request, l *LinkImmich) {
	uno, tutti := "password "+l.ID+" "+visitatore(r), "password "+l.ID
	if p.troppi(uno, massimoPassword, finestraFreni) || p.troppi(tutti, massimoLink, time.Hour) {
		p.avviso(w, r, http.StatusTooManyRequests, "troppi")
		return
	}
	var c struct {
		Password string `json:"password"`
	}
	if leggiPoco(w, r, 4<<10, func() error { return json.NewDecoder(r.Body).Decode(&c) }) != nil || len(c.Password) > 500 {
		p.avviso(w, r, http.StatusBadRequest, "richiesta")
		return
	}
	b, _ := json.Marshal(c)
	codice := p.inoltra(w, r, inoltro{link: l, metodo: "POST", percorso: "/api/shared-links/login", ripulisci: true, cookie: true, json: b})
	if codice == http.StatusUnauthorized || codice == http.StatusBadRequest {
		p.sbaglio(uno, finestraFreni)
		p.sbaglio(tutti, time.Hour)
	}
}

// leggiPoco legge una richiesta breve, che deve arrivare in fretta e non superare un certo peso. Il limite di tempo va tolto
// appena letta: varrebbe anche per la risposta, e un video si fermerebbe a metà.
func leggiPoco(w http.ResponseWriter, r *http.Request, massimo int64, leggi func() error) error {
	c := http.NewResponseController(w)
	_ = c.SetReadDeadline(time.Now().Add(30 * time.Second))
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	r.Body = http.MaxBytesReader(w, r.Body, massimo)
	return leggi()
}

func (p *Portale) foto(w http.ResponseWriter, r *http.Request, l *LinkImmich, id, cosa string, q url.Values) {
	in := inoltro{link: l, percorso: r.URL.Path}
	switch cosa {
	case "":
		in.ripulisci = true
	case "/thumbnail":
		in.parametri = ammessi(q, "size", "c", "edited")
		p.mu.Lock()
		in.aspetta = time.Since(p.recenti[id]) < 3*time.Minute
		p.mu.Unlock()
	default: // originali e video si leggono dall'HD
		if cosa == "/original" && !l.Scarica {
			p.avviso(w, r, http.StatusForbidden, "chiuso")
			return
		}
		in.parametri = ammessi(q, "c", "edited")
		in.pesante = true
		if cosa == "/original" && (r.Header.Get("Range") == "" || strings.HasPrefix(r.Header.Get("Range"), "bytes=0-")) {
			in.finita = func(n int64) {
				p.Segna(l.ID, func(u *UsoLink) { u.Scaricati++; u.ByteScaricati += n })
			}
		}
	}
	p.inoltra(w, r, in)
}

// scarica: l'album intero o le foto scelte. Prima la pagina chiede quanto pesano, poi arriva l'archivio.
func (p *Portale) scarica(w http.ResponseWriter, r *http.Request, l *LinkImmich, dove string) {
	if !l.Scarica {
		p.avviso(w, r, http.StatusForbidden, "chiuso")
		return
	}
	var c struct {
		AlbumID string   `json:"albumId,omitempty"`
		Foto    []string `json:"assetIds,omitempty"`
		Peso    int64    `json:"archiveSize,omitempty"`
		Nome    string   `json:"archiveName,omitempty"`
		Edited  any      `json:"edited,omitempty"`
	}
	tipo, _, _ := strings.Cut(r.Header.Get("Content-Type"), ";")
	err := leggiPoco(w, r, 4<<20, func() error {
		if strings.TrimSpace(tipo) != "application/x-www-form-urlencoded" {
			return json.NewDecoder(r.Body).Decode(&c)
		}
		err := r.ParseForm() // l'archivio lo chiede il modulo della pagina
		if err == nil {
			c.Foto, c.Nome, c.Edited = strings.Split(r.PostForm.Get("assetIds"), ","), r.PostForm.Get("archiveName"), r.PostForm.Get("edited")
		}
		return err
	})
	buono := err == nil && len(c.Foto) <= 20000 && (c.AlbumID == "" || c.AlbumID == l.Album) && (c.AlbumID != "" || len(c.Foto) > 0)
	for _, f := range c.Foto {
		buono = buono && reUUID.MatchString(f)
	}
	if !buono {
		p.avviso(w, r, http.StatusBadRequest, "richiesta")
		return
	}
	c.Edited = fmt.Sprint(c.Edited) == "true"
	if len(c.Nome) > 150 {
		c.Nome = c.Nome[:150]
	}
	in := inoltro{link: l, metodo: "POST", percorso: dove}
	if dove == "/api/download/info" {
		c.Nome, c.Edited = "", nil
	} else {
		c.AlbumID, c.Peso, in.pesante = "", 0, true
		quante := len(c.Foto)
		in.finita = func(n int64) { p.Segna(l.ID, func(u *UsoLink) { u.Scaricati += quante; u.ByteScaricati += n }) }
	}
	in.json, _ = json.Marshal(c)
	p.inoltra(w, r, in)
}

// ---------- parlare con Immich ----------

type inoltro struct {
	link      *LinkImmich
	metodo    string // vuoto: come la richiesta
	percorso  string
	parametri url.Values
	accetta   string
	json      []byte
	compresso bool // Immich può rispondere compresso
	ripulisci bool // risposta JSON da cui togliere ciò che non riguarda chi visita
	cookie    bool // porta il cookie del link, e lo riceve
	pesante   bool // si legge dall'HD
	aspetta   bool // la miniatura potrebbe non essere ancora pronta
	finita    func(byte int64)
}

// intestazioni che passano dalla pagina a Immich, e da Immich alla pagina
var (
	versoImmich = []string{"Range", "If-Range", "If-None-Match", "If-Modified-Since"}
	daImmich    = []string{"Accept-Ranges", "Cache-Control", "Content-Disposition", "Content-Encoding", "Content-Language", "Content-Length",
		"Content-Range", "Content-Security-Policy", "Content-Type", "Cross-Origin-Opener-Policy", "Etag", "Last-Modified", "Origin-Agent-Cluster",
		"Referrer-Policy", "Strict-Transport-Security", "Vary", "X-Dns-Prefetch-Control", "X-Frame-Options"}
	reRinvio = regexp.MustCompile(`^(?:original|thumbnail)\?[A-Za-z0-9%&=+_./-]*$`)
)

// inoltra chiede a Immich e passa la risposta. Restituisce il codice con cui ha risposto.
func (p *Portale) inoltra(w http.ResponseWriter, r *http.Request, in inoltro) int {
	base := p.Immich()
	if base == "" {
		p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
		return http.StatusServiceUnavailable
	}
	if in.pesante {
		select {
		case p.pesanti <- struct{}{}:
			defer func() { <-p.pesanti }()
		case <-r.Context().Done():
			return 0
		case <-time.After(45 * time.Second):
			p.avviso(w, r, http.StatusServiceUnavailable, "occupato")
			return http.StatusServiceUnavailable
		}
	}
	metodo := in.metodo
	if metodo == "" {
		metodo = r.Method
	}
	q := url.Values{}
	for k, v := range in.parametri {
		q[k] = v
	}
	if in.link != nil {
		q.Set("key", in.link.chiaveIndirizzo())
	}
	indirizzo := base + in.percorso
	if len(q) > 0 {
		indirizzo += "?" + q.Encode()
	}
	chiedi := func() (*http.Response, error) {
		var corpo io.Reader
		if in.json != nil {
			corpo = bytes.NewReader(in.json)
		}
		req, err := http.NewRequestWithContext(r.Context(), metodo, indirizzo, corpo)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "cloud-gallery")
		req.Header.Set("Accept", "*/*")
		if in.accetta != "" {
			req.Header.Set("Accept", in.accetta)
		}
		if in.json != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if !in.ripulisci && in.json == nil {
			for _, h := range versoImmich {
				if v := r.Header.Get(h); v != "" && len(v) < 200 {
					req.Header.Set(h, v)
				}
			}
		}
		if in.compresso {
			if c := codifiche(r.Header.Get("Accept-Encoding")); c != "" {
				req.Header.Set("Accept-Encoding", c)
			}
		}
		if in.cookie {
			if c, err := r.Cookie(cookieLink); err == nil && len(c.Value) < 4000 {
				req.Header.Set("Cookie", cookieLink+"="+c.Value)
			}
		}
		return p.cliente.Do(req)
	}
	risposta, err := chiedi()
	// appena caricata una foto, la sua miniatura arriva dopo un attimo. La pagina di Immich non riprova: aspetta l'ingresso
	for i := 0; i < 25 && in.aspetta && err == nil && risposta.StatusCode == http.StatusNotFound; i++ {
		risposta.Body.Close()
		if !aspetta(r.Context(), 600*time.Millisecond) {
			return 0
		}
		risposta, err = chiedi()
	}
	if err != nil {
		if r.Context().Err() != nil {
			return 0
		}
		p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
		return http.StatusServiceUnavailable
	}
	defer risposta.Body.Close()
	for _, h := range daImmich {
		if v := risposta.Header.Get(h); v != "" {
			w.Header().Set(h, v)
		}
	}
	if in.cookie {
		for _, c := range risposta.Cookies() {
			if c.Name == cookieLink {
				http.SetCookie(w, &http.Cookie{Name: c.Name, Value: c.Value, Path: "/", Expires: c.Expires, MaxAge: c.MaxAge, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
			}
		}
	}
	codice := risposta.StatusCode
	switch {
	case codice >= 500: // i messaggi interni di Immich non riguardano chi visita
		for _, h := range daImmich {
			w.Header().Del(h)
		}
		p.avviso(w, r, http.StatusBadGateway, "guasto")
		return codice
	case codice >= 300 && codice < 400 && codice != http.StatusNotModified:
		dove := risposta.Header.Get("Location")
		if !reRinvio.MatchString(dove) {
			p.avviso(w, r, http.StatusNotFound, "chiuso")
			return http.StatusNotFound
		}
		w.Header().Set("Location", dove)
	}
	if in.ripulisci {
		w.Header().Del("Content-Length")
		w.Header().Del("Etag")
		b, err := io.ReadAll(io.LimitReader(risposta.Body, 64<<20))
		if err != nil {
			p.avviso(w, r, http.StatusBadGateway, "guasto")
			return http.StatusBadGateway
		}
		b = ripulisci(b)
		w.Header().Set("Content-Length", itoa(len(b)))
		w.WriteHeader(codice)
		if r.Method != http.MethodHead {
			_, _ = w.Write(b)
		}
		return codice
	}
	w.WriteHeader(codice)
	n, err := io.CopyBuffer(&senzaBlocchi{w: w, c: http.NewResponseController(w)}, risposta.Body, make([]byte, 128<<10))
	if err == nil && codice < 300 && in.finita != nil && r.Method != http.MethodHead {
		in.finita(n)
	}
	return codice
}

func codifiche(s string) string {
	var out []string
	for _, c := range []string{"br", "gzip"} {
		if strings.Contains(s, c) {
			out = append(out, c)
		}
	}
	return strings.Join(out, ", ")
}

// senzaBlocchi scrive verso chi visita, ma se per due minuti non riceve più nulla smette: un collegamento morto non deve
// tenere occupato l'HD. Il tempo ricomincia a ogni pezzo, quindi chi è lento riceve tutto.
type senzaBlocchi struct {
	w io.Writer
	c *http.ResponseController
}

func (s *senzaBlocchi) Write(b []byte) (int, error) {
	_ = s.c.SetWriteDeadline(time.Now().Add(2 * time.Minute))
	return s.w.Write(b)
}

// ripulisci toglie dalle risposte ciò che non serve a guardare le foto: i percorsi sui dischi (con i nomi delle cartelle),
// la password del link, le persone riconosciute e le etichette.
func ripulisci(b []byte) []byte {
	var v any
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	if d.Decode(&v) != nil {
		return []byte("{}")
	}
	var gira func(v any)
	gira = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, y := range x {
				switch k {
				case "originalPath":
					x[k] = ""
				case "password":
					if s, ok := y.(string); ok && s != "" {
						x[k] = "*"
					}
				case "people", "tags", "unassignedFaces", "albumUsers":
					x[k] = []any{}
				case "owner":
					delete(x, k)
				default:
					gira(y)
				}
			}
		case []any:
			for _, y := range x {
				gira(y)
			}
		}
	}
	gira(v)
	out, err := json.Marshal(v)
	if err != nil {
		return []byte("{}")
	}
	return out
}

// fisse: poche risposte uguali per tutti (lingua, mappa, tipi di file). Si chiedono a Immich una volta al minuto.
func (p *Portale) fisse(w http.ResponseWriter, r *http.Request, dove string) {
	p.mu.Lock()
	f, ok := p.risposte[dove]
	p.mu.Unlock()
	if !ok || time.Since(f.quando) > time.Minute {
		base := p.Immich()
		if base == "" {
			p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
			return
		}
		ctx, annulla := context.WithTimeout(r.Context(), 15*time.Second)
		defer annulla()
		req, _ := http.NewRequestWithContext(ctx, "GET", base+dove, nil)
		ris, err := p.cliente.Do(req)
		if err != nil {
			p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
			return
		}
		defer ris.Body.Close()
		b, err := io.ReadAll(io.LimitReader(ris.Body, 1<<20))
		if err != nil || ris.StatusCode != http.StatusOK || !json.Valid(b) {
			p.avviso(w, r, http.StatusServiceUnavailable, "spenta")
			return
		}
		if dove == "/api/server/media-types" {
			b = tipiAmmessi()
		}
		f = fissa{quando: time.Now(), corpo: b}
		p.mu.Lock()
		p.risposte[dove] = f
		p.mu.Unlock()
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "private, max-age=60")
	_, _ = w.Write(f.corpo)
}

// ---------- ciò che si dice a chi visita ----------

// frasiVisita: ciò che legge chi visita: italiano e inglese. Non dicono mai se un link è esistito.
var frasiVisita = map[string][2]string{
	"chiuso":    {"Questo link non è attivo. Se te l'ha mandato qualcuno, chiedigli di controllarlo.", "This link is not active. If someone sent it to you, please ask them to check it."},
	"spenta":    {"La galleria in questo momento è spenta. Riprova più tardi: il link resta valido.", "The gallery is offline right now. Please try again later: the link is still valid."},
	"occupato":  {"In questo momento ci sono troppe richieste. Riprova tra un minuto.", "Too many requests right now. Please try again in a minute."},
	"troppi":    {"Troppi tentativi. Riprova tra qualche minuto.", "Too many attempts. Please try again in a few minutes."},
	"password":  {"Serve la password di questo link.", "This link needs a password."},
	"richiesta": {"Richiesta non valida.", "Invalid request."},
	"guasto":    {"Qualcosa non ha funzionato. Riprova.", "Something went wrong. Please try again."},
	"file":      {"Qui si possono caricare solo foto e video.", "Only photos and videos can be uploaded here."},
	"rifiutato": {"Questo file non si può caricare qui.", "This file cannot be uploaded here."},
	"grande":    {"Il file è troppo grande.", "The file is too large."},
	"limite":    {"Per oggi sono arrivate abbastanza foto. Riprova domani.", "The daily upload limit has been reached. Please try again tomorrow."},
	"posto":     {"In questo momento non c'è posto per altre foto.", "There is no room for more photos right now."},
}

func frase(r *http.Request, quale string) string {
	f := frasiVisita[quale]
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Accept-Language"))), "it") {
		return f[0]
	}
	return f[1]
}

// avviso risponde a chi visita: una paginetta a chi apre un indirizzo, JSON alla pagina di Immich.
func (p *Portale) avviso(w http.ResponseWriter, r *http.Request, codice int, quale string) {
	testo := frase(r, quale)
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	if codice == http.StatusServiceUnavailable || codice == http.StatusTooManyRequests {
		h.Set("Retry-After", "60")
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		h.Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(codice)
		_ = json.NewEncoder(w).Encode(map[string]any{"message": testo, "error": http.StatusText(codice), "statusCode": codice})
		return
	}
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
	h.Set("Referrer-Policy", "no-referrer")
	w.WriteHeader(codice)
	_, _ = fmt.Fprintf(w, paginaAvviso, htmlSicuro(testo))
}

const paginaAvviso = `<!DOCTYPE html>
<html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><meta name="robots" content="noindex">
<title>Galleria</title><style>
:root{color-scheme:light dark}
body{margin:0;min-height:100vh;display:grid;place-items:center;font:18px/1.5 system-ui,-apple-system,"Segoe UI",sans-serif;background:Canvas;color:CanvasText}
p{max-width:26em;margin:0;padding:24px;text-align:center}
</style></head><body><p>%s</p></body></html>
`
