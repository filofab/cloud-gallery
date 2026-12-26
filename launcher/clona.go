package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Copie: da un disco a un altro, un file alla volta, ognuno riletto e confrontato. Tre usi:
//
//	copia    una seconda copia in una cartella "Copia di ..." di un disco che ha anche altro
//	gemello  tutto l'HD, uguale, su un disco vuoto: può prendere il posto dell'originale
//	sposta   foto del telefono di certi anni, o cartelle: la galleria passa ai file nuovi (sposta.go)
//
// Sul disco di arrivo resta un elenco di ciò che è stato copiato e riletto: la volta dopo si copia solo il nuovo, e una
// copia interrotta riprende da dov'era. Ciò che sparisce dall'originale non sparisce mai dalla copia.

const (
	tipoCopia    = "copia"
	tipoGemello  = "gemello"
	tipoSpostaT  = "sposta-telefono"
	tipoSpostaC  = "sposta-cartelle"
	margineCopia = int64(2e9) // spazio che si lascia comunque libero
)

// Lavoro: una copia da tenere, o uno spostamento.
type Lavoro struct {
	ID       string    `json:"id"`
	Tipo     string    `json:"tipo"`
	Da       string    `json:"da"` // numeri di serie
	A        string    `json:"a"`
	Cartelle []string  `json:"cartelle,omitempty"` // vuoto = tutto il disco
	Anni     []string  `json:"anni,omitempty"`
	Dove     string    `json:"dove,omitempty"` // cartella sul disco di arrivo; vuota per un gemello
	Auto     bool      `json:"auto"`           // si aggiorna da solo quando i due dischi sono collegati
	Creato   time.Time `json:"creato"`
	Ultima   time.Time `json:"ultima"` // l'ultima volta che è finito bene
	Provato  time.Time `json:"provato"`
	InCorso  bool      `json:"inCorso"` // iniziato e non finito: riprende da solo
	Pausa    bool      `json:"pausa"`   // fermato dalla persona
	Errore   string    `json:"errore,omitempty"`

	File        int       `json:"file"` // quanti ce ne sono nella copia
	Byte        int64     `json:"byte"`
	GiaLi       int       `json:"giaLi"`     // di questi, quanti c'erano già sul disco in un'altra cartella
	Tolti       int       `json:"tolti"`     // nella copia ma non più sull'originale
	NonLetti    []string  `json:"nonLetti"`  // file dell'originale che non si leggono, i primi
	NonLettiN   int       `json:"nonLettiN"` // quanti sono
	Rovinati    int       `json:"rovinati"`  // trovati diversi all'ultima rilettura della copia
	Riletta     time.Time `json:"riletta"`   // ultima rilettura completa
	Liberabili  int       `json:"liberabili"`
	LiberaByte  int64     `json:"liberaByte"`
	Ricontrolla bool      `json:"ricontrolla,omitempty"` // la prossima volta rileggere tutta la copia
}

// VoceCopia: un file già nella copia.
type VoceCopia struct {
	P string `json:"p"`           // percorso sull'originale
	D string `json:"d,omitempty"` // percorso sul disco di arrivo
	B int64  `json:"b"`
	M int64  `json:"m"`
	H string `json:"h"`           // impronta SHA-1
	V int64  `json:"v"`           // quando è stato riletto
	I string `json:"i,omitempty"` // asset di Immich, per gli spostamenti
	G bool   `json:"g,omitempty"` // c'era già: non l'ha scritto il launcher
	S bool   `json:"s,omitempty"` // la galleria usa ormai questo: l'originale si può togliere
	L bool   `json:"l,omitempty"` // originale tolto
}

type Manifesto struct {
	Lavoro Lavoro      `json:"lavoro"`
	Voci   []VoceCopia `json:"voci"`
}

// Avanzamento di ciò che si sta copiando adesso.
type Avanzamento struct {
	ID       string    `json:"id"`
	Fase     string    `json:"fase"`
	File     int       `json:"file"`
	FileTot  int       `json:"fileTot"`
	Byte     int64     `json:"byte"`
	ByteTot  int64     `json:"byteTot"`
	Corrente string    `json:"corrente"`
	Inizio   time.Time `json:"inizio"`
	Secondi  int       `json:"secondi"` // stima di quanto manca, 0 = non si sa ancora
	Attesa   string    `json:"attesa,omitempty"`
}

type lavoroInCorso struct {
	l       *Lavoro
	ferma   context.CancelFunc
	finito  chan struct{}
	av      Avanzamento
	copiati int64 // byte copiati davvero, per la velocità
	tempo   time.Duration
}

// ---------- registro dei lavori ----------

func (a *App) fileLavori() string { return a.dirProgetto("copie.json") }

func (a *App) caricaLavori() {
	var l []*Lavoro
	_ = leggiJSON(a.fileLavori(), &l)
	a.mu.Lock()
	a.lavori = l
	a.mu.Unlock()
}

func (a *App) salvaLavori() {
	a.mu.Lock()
	l := make([]Lavoro, len(a.lavori))
	for i := range a.lavori {
		l[i] = *a.lavori[i]
	}
	a.mu.Unlock()
	if err := scriviJSON(a.fileLavori(), l); err != nil {
		avvisof("elenco delle copie non salvato: %v", err)
	}
}

func (a *App) lavoro(id string) *Lavoro {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, l := range a.lavori {
		if l.ID == id {
			return l
		}
	}
	return nil
}

func fileManifesto(radiceA, id string) string {
	return filepath.Join(radiceA, "_cloud-gallery", "copie", id+".json.gz")
}

// ---------- cosa copiare ----------

type pezzo struct {
	rel, src  string
	byte, mod int64
	atteso    string // impronta che Immich conosce
	asset     string
	dst       string // percorso sul disco di arrivo, relativo
}

// daNonCopiare: file di sistema, provvisori e ciò che appartiene solo a quell'HD.
func daNonCopiare(rel string) bool {
	basso := strings.ToLower(rel)
	primo, _, _ := strings.Cut(basso, "/")
	if cartelleSistema[primo] || strings.HasSuffix(basso, ".tmp") || strings.HasSuffix(basso, suffissoProvvisorio) || basso == ".finto-disco.json" || basso == ".scollegato" {
		return true
	}
	for _, p := range []string{"_cloud-gallery/log/", "_cloud-gallery/copie/", "immich/thumbs/", "immich/encoded-video/"} {
		if strings.HasPrefix(basso, p) {
			return true
		}
	}
	return false
}

// doveCopiare: il percorso sul disco di arrivo. In un gemello le impostazioni della galleria cambiano nome: finché
// l'originale funziona, il launcher non deve scambiare la copia per lui.
func doveCopiare(l *Lavoro, rel string) string {
	if strings.EqualFold(rel, "_cloud-gallery/config.json") {
		rel = "_cloud-gallery/config.copia.json"
	}
	if l.Dove == "" {
		return rel
	}
	return l.Dove + "/" + rel
}

// elencoDaCopiare legge nomi e pesi delle cartelle da copiare, senza aprire i file.
func elencoDaCopiare(ctx context.Context, radice string, cartelle []string) ([]pezzo, error) {
	inizi := cartelle
	if len(inizi) == 0 {
		inizi = []string{""}
	}
	var out []pezzo
	for _, c := range inizi {
		base := filepath.Join(radice, filepath.FromSlash(c))
		if !esiste(base) {
			continue // una cartella tolta dall'originale: nella copia resta
		}
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err != nil {
				if d != nil && d.IsDir() && p != base {
					return fs.SkipDir
				}
				if p == base {
					return err
				}
				return nil
			}
			rel, _ := filepath.Rel(radice, p)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				if rel != "." && daNonCopiare(rel+"/") {
					return fs.SkipDir
				}
				return nil
			}
			if !d.Type().IsRegular() || daNonCopiare(rel) {
				return nil
			}
			i, err := d.Info()
			if err != nil {
				return nil
			}
			out = append(out, pezzo{rel: rel, src: p, byte: i.Size(), mod: i.ModTime().Unix()})
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// impronteNote: quelle che Immich ha registrato quando ha ricevuto le foto. Dicono se un originale si è rovinato.
func (a *App) impronteNote(ctx context.Context, nome string) map[string]string {
	r, err := a.psql(ctx, `select "originalPath", encode(checksum, 'hex') from asset where "libraryId" is null and "deletedAt" is null`)
	if err != nil {
		return nil
	}
	m := map[string]string{}
	for _, x := range r {
		if len(x) == 2 {
			if disco, rel, ok := a.doveSta(x[0]); ok && disco == nome {
				m[rel] = x[1]
			}
		}
	}
	return m
}

// giaPresenti: file dello stesso nome e peso che il disco di arrivo ha già, fuori dalle copie fatte dal launcher.
func giaPresenti(idx *Indice, cartelleCopie []string) map[string][]string {
	m := map[string][]string{}
	if idx == nil {
		return m
	}
	for _, x := range idx.Voci {
		fuori := true
		for _, c := range cartelleCopie {
			if c != "" && strings.HasPrefix(x.P, c+"/") {
				fuori = false
			}
		}
		if fuori && x.B > 0 {
			k := chiaveCopia(path.Base(x.P), x.B)
			m[k] = append(m[k], x.P)
		}
	}
	return m
}

func (a *App) cartelleCopieSu(seriale string) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	var c []string
	for _, l := range a.lavori {
		if l.A == seriale && l.Dove != "" {
			c = append(c, l.Dove)
		}
	}
	return c
}

// cartelleDaCopiare: le cartelle di un disco con il loro peso, dall'elenco dei file. Qui contano tutti i file.
func (a *App) cartelleDaCopiare(seriale, dentro string) (map[string]any, error) {
	d, ok := a.disco(seriale)
	if !ok {
		return nil, errors.New("non conosco questo disco")
	}
	idx := a.indiceDi(d.Nome)
	if idx == nil {
		return map[string]any{"pronto": false}, nil
	}
	type voce struct {
		Nome string `json:"nome"`
		Rel  string `json:"rel"`
		Byte int64  `json:"byte"`
		File int    `json:"file"`
		Dir  bool   `json:"dir"` // ha sottocartelle
	}
	prefisso := ""
	if dentro != "" {
		prefisso = dentro + "/"
	}
	m := map[string]*voce{}
	for _, x := range idx.Voci {
		resto, c := strings.CutPrefix(x.P, prefisso)
		nome, sotto, dir := strings.Cut(resto, "/")
		if !c || !dir || cartelleSistema[strings.ToLower(nome)] {
			continue
		}
		v := m[nome]
		if v == nil {
			v = &voce{Nome: nome, Rel: prefisso + nome}
			m[nome] = v
		}
		v.Byte += x.B
		v.File++
		v.Dir = v.Dir || strings.Contains(sotto, "/")
	}
	out := []voce{}
	for _, v := range m {
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Byte > out[j].Byte })
	return map[string]any{"pronto": true, "voci": out}, nil
}

// ---------- stima ----------

type Stima struct {
	File     int    `json:"file"`
	Byte     int64  `json:"byte"`
	GiaLi    int    `json:"giaLi"` // file che sul disco di arrivo ci sono già
	GiaByte  int64  `json:"giaByte"`
	DaFare   int64  `json:"daFare"`
	Libero   int64  `json:"libero"`
	Basta    bool   `json:"basta"`
	Vuoto    bool   `json:"vuoto"` // il disco di arrivo è vuoto: può diventare un gemello
	Problema string `json:"problema,omitempty"`
}

func discoVuoto(radice string) bool {
	voci, err := os.ReadDir(radice)
	if err != nil {
		return false
	}
	for _, v := range voci {
		n := strings.ToLower(v.Name())
		if !cartelleSistema[n] && n != "_cloud-gallery" && n != "desktop.ini" && !strings.HasPrefix(n, ".finto") && !strings.HasPrefix(n, ".scollegato") {
			return false
		}
	}
	return true
}

// controllaLavoro: i due dischi ci sono, sono diversi e quello di arrivo può ricevere la copia.
func (a *App) controllaLavoro(l *Lavoro) (da, su Volume, err error) {
	da, ok1 := a.volume(l.Da)
	su, ok2 := a.volume(l.A)
	switch {
	case l.Da == l.A:
		return da, su, errors.New("scegli due dischi diversi")
	case !ok1:
		return da, su, errors.New("il disco di partenza non è collegato")
	case !ok2:
		return da, su, errors.New("il disco di arrivo non è collegato")
	}
	if da.Letti && su.Letti && da.Numero == su.Numero {
		return da, su, errors.New("sono due parti dello stesso disco: se si rompe, si perdono tutte e due")
	}
	if fs := strings.ToUpper(su.FS); fs == "FAT32" || fs == "FAT" {
		return da, su, errors.New("il disco di arrivo è in FAT32, che non accetta file sopra i 4 GB")
	}
	if su.Avvio {
		return da, su, errors.New("il disco del PC non va bene come copia")
	}
	return da, su, nil
}

func (a *App) stima(ctx context.Context, l *Lavoro) (*Stima, error) {
	da, su, err := a.controllaLavoro(l)
	if err != nil {
		return nil, err
	}
	s := &Stima{Libero: a.liberoAdesso(l.A, su.Radice), Vuoto: discoVuoto(su.Radice)}
	pezzi, err := a.pezziDi(ctx, l, da)
	if err != nil {
		return nil, err
	}
	gia := map[string][]string{}
	if l.Tipo == tipoCopia {
		d, _ := a.disco(l.A)
		gia = giaPresenti(a.indiceDi(d.Nome), a.cartelleCopieSu(l.A))
	}
	var m Manifesto
	fatti := map[string]VoceCopia{}
	if l.ID != "" && leggiGzipJSON(fileManifesto(su.Radice, l.ID), &m) == nil {
		for _, v := range m.Voci {
			fatti[v.P] = v
		}
	}
	for _, p := range pezzi {
		s.File++
		s.Byte += p.byte
		if v, ok := fatti[p.rel]; ok && v.B == p.byte && v.M == p.mod {
			s.GiaLi++
			s.GiaByte += p.byte
		} else if len(gia[chiaveCopia(path.Base(p.rel), p.byte)]) > 0 {
			s.GiaLi++
			s.GiaByte += p.byte
		}
	}
	s.DaFare = s.Byte - s.GiaByte
	s.Basta = s.DaFare+margineCopia < s.Libero
	if s.File == 0 {
		s.Problema = "non c'è nulla da copiare"
	} else if !s.Basta {
		s.Problema = fmt.Sprintf("servono %s e sul disco di arrivo ce ne sono %s liberi", dimensione(s.DaFare+margineCopia), dimensione(s.Libero))
	}
	if l.Tipo == tipoGemello && !s.Vuoto && l.ID == "" {
		s.Problema = "per un gemello il disco di arrivo deve essere vuoto: scegli una copia in una cartella"
	}
	return s, nil
}

// pezziDi: i file che riguardano un lavoro.
func (a *App) pezziDi(ctx context.Context, l *Lavoro, da Volume) ([]pezzo, error) {
	if l.Tipo == tipoSpostaT {
		return a.pezziTelefono(ctx, l, da)
	}
	pezzi, err := elencoDaCopiare(ctx, da.Radice, l.Cartelle)
	if err != nil {
		return nil, fmt.Errorf("non riesco a leggere il disco di partenza: %v", err)
	}
	for i := range pezzi {
		pezzi[i].dst = doveCopiare(l, pezzi[i].rel)
	}
	return pezzi, nil
}

// ---------- avviare, fermare, riprendere ----------

var tipiLavoro = map[string]bool{tipoCopia: true, tipoGemello: true, tipoSpostaT: true, tipoSpostaC: true}

func (a *App) nuovoLavoro(ctx context.Context, l Lavoro) (*Lavoro, error) {
	if !tipiLavoro[l.Tipo] {
		return nil, errors.New("scelta non valida")
	}
	l.Cartelle = soloCartelleAlte(l.Cartelle)
	if (l.Tipo == tipoSpostaC && len(l.Cartelle) == 0) || (l.Tipo == tipoSpostaT && len(l.Anni) == 0) {
		return nil, errors.New("scegli che cosa spostare")
	}
	if l.Tipo == tipoGemello {
		l.Cartelle = nil
	}
	da, ok := a.disco(l.Da)
	su, ok2 := a.disco(l.A)
	if !ok || !ok2 {
		return nil, errors.New("non conosco uno dei due dischi")
	}
	a.mu.Lock()
	for _, x := range a.lavori {
		if x.Da == l.Da && x.A == l.A && x.Tipo == l.Tipo && l.Tipo != tipoSpostaT && l.Tipo != tipoSpostaC && strings.Join(x.Cartelle, "|") == strings.Join(l.Cartelle, "|") {
			a.mu.Unlock()
			return nil, errors.New("questa copia c'è già: aggiornala da lì")
		}
		if x.A == l.Da && x.Tipo == tipoGemello {
			a.mu.Unlock()
			return nil, fmt.Errorf("%s è a sua volta una copia", da.Titolo)
		}
		if (x.A == l.A && x.Tipo == tipoGemello) || (l.Tipo == tipoGemello && x.A == l.A) {
			a.mu.Unlock()
			return nil, fmt.Errorf("%s contiene già un'altra copia", su.Titolo)
		}
	}
	a.mu.Unlock()
	if l.Tipo == tipoGemello && su.Casa {
		return nil, fmt.Errorf("su %s ci sono già foto della galleria", su.Titolo)
	}
	if err := a.controllaSpostamento(ctx, &l); err != nil {
		return nil, err
	}
	s, err := a.stima(ctx, &l)
	if err != nil {
		return nil, err
	}
	if s.Problema != "" {
		return nil, errors.New(s.Problema)
	}
	l.ID, l.Creato = casuale(6), time.Now()
	if l.Tipo == tipoCopia {
		l.Dove = cartellaCopia(da.Titolo)
		for i := 2; contiene(a.cartelleCopieSu(l.A), l.Dove); i++ {
			l.Dove = cartellaCopia(da.Titolo) + " " + strconv.Itoa(i)
		}
	}
	nuovo := l
	a.mu.Lock()
	a.lavori = append(a.lavori, &nuovo)
	if d := a.dischi[l.A]; d != nil {
		d.Noto, d.Ignorato = true, false
	}
	a.mu.Unlock()
	a.salvaLavori()
	return &nuovo, a.avviaLavoro(nuovo.ID)
}

func contiene(l []string, s string) bool {
	for _, x := range l {
		if strings.EqualFold(x, s) {
			return true
		}
	}
	return false
}

// cartellaCopia: un nome di cartella che Windows accetta.
func cartellaCopia(titolo string) string {
	return strings.TrimRight("Copia di "+strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return '-'
		}
		return r
	}, titolo), " .")
}

func (a *App) avviaLavoro(id string) error {
	l := a.lavoro(id)
	if l == nil {
		return errors.New("non trovo questa copia")
	}
	if _, _, err := a.controllaLavoro(l); err != nil {
		return err
	}
	ctx, ferma := context.WithCancel(context.Background())
	c := &lavoroInCorso{l: l, ferma: ferma, finito: make(chan struct{}), av: Avanzamento{ID: id, Fase: "preparo", Inizio: time.Now()}}
	a.mu.Lock()
	if a.copiaOra != nil {
		a.mu.Unlock()
		ferma()
		return errors.New("c'è già una copia in corso: aspetta che finisca, o fermala")
	}
	a.copiaOra = c
	l.InCorso, l.Pausa, l.Errore, l.Provato = true, false, "", time.Now()
	a.mu.Unlock()
	a.salvaLavori()
	logf("copia %s da %s a %s: inizio", l.Tipo, a.titoloDi(l.Da), a.titoloDi(l.A))
	go func() {
		defer func() {
			if r := recover(); r != nil {
				a.finisciLavoro(c, fmt.Errorf("errore inatteso: %v", r))
			}
		}()
		a.finisciLavoro(c, a.eseguiLavoro(ctx, c))
	}()
	return nil
}

func (a *App) finisciLavoro(c *lavoroInCorso, err error) {
	a.mu.Lock()
	l := c.l
	switch {
	case err == nil:
		l.InCorso, l.Errore, l.Ultima = false, "", time.Now()
	case errors.Is(err, context.Canceled):
		l.InCorso = !l.Pausa // fermato per staccare un disco: riprende quando torna
	default:
		l.InCorso, l.Errore = false, err.Error()
	}
	a.copiaOra = nil
	a.ricercaOra = time.Time{}
	a.mu.Unlock()
	a.salvaLavori()
	close(c.finito)
	switch {
	case err == nil:
		logf("copia %s: finita, %d file (%s) riletti", l.Tipo, l.File, dimensione(l.Byte))
	case errors.Is(err, context.Canceled):
		logf("copia %s: fermata, riprende da dov'era", l.Tipo)
	default:
		erroref("copia %s: %v", l.Tipo, err)
	}
	a.svegliati()
}

// fermaLavoro ferma la copia in corso, se riguarda uno di quei dischi (o qualunque, senza dischi), e aspetta che abbia
// chiuso i file.
func (a *App) fermaLavoro(pausa bool, dischi ...string) bool {
	a.mu.Lock()
	c := a.copiaOra
	if c != nil && len(dischi) > 0 {
		riguarda := false
		for _, s := range dischi {
			riguarda = riguarda || c.l.Da == s || c.l.A == s
		}
		if !riguarda {
			c = nil
		}
	}
	if c == nil {
		a.mu.Unlock()
		return false
	}
	c.l.Pausa = pausa
	a.mu.Unlock()
	c.ferma()
	select {
	case <-c.finito:
	case <-time.After(time.Minute):
		avvisof("la copia non si ferma: aspetto il disco")
	}
	return true
}

// seguiLavori riprende le copie interrotte e aggiorna quelle automatiche, quando i due dischi ci sono.
func (a *App) seguiLavori() {
	a.mu.Lock()
	var pronto string
	if a.copiaOra == nil {
		for _, l := range a.lavori {
			if l.Pausa {
				continue
			}
			daFare := l.InCorso || (l.Auto && (l.Tipo == tipoCopia || l.Tipo == tipoGemello) && time.Since(l.Ultima) > a.ogniQuanto() && time.Since(l.Provato) > a.ogniQuanto()/4)
			if daFare && a.collegatiTutti(l.Da, l.A) {
				pronto = l.ID
				break
			}
		}
	}
	a.mu.Unlock()
	if pronto != "" {
		if err := a.avviaLavoro(pronto); err != nil {
			reg.cambio("copia non ripresa: " + err.Error())
		}
	}
}

func (a *App) ogniQuanto() time.Duration {
	if a.inProva() {
		if n, err := strconv.Atoi(os.Getenv("CG_OGNI")); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return 24 * time.Hour
}

// gemelloDi: il disco è la copia gemella di un altro. Va chiamata con a.mu preso.
func (a *App) gemelloDi(seriale string) string {
	for _, l := range a.lavori {
		if l.Tipo == tipoGemello && l.A == seriale {
			return l.Da
		}
	}
	return ""
}

// ---------- per la pagina ----------

type VistaCopie struct {
	Lavori []Lavoro     `json:"lavori"`
	Ora    *Avanzamento `json:"ora,omitempty"`
}

func (a *App) vistaCopie() VistaCopie {
	a.mu.Lock()
	defer a.mu.Unlock()
	v := VistaCopie{Lavori: []Lavoro{}}
	for _, l := range a.lavori {
		v.Lavori = append(v.Lavori, *l)
	}
	if a.copiaOra != nil {
		av := a.copiaOra.av
		v.Ora = &av
	}
	return v
}

// azioneCopia: i pulsanti della pagina Copie.
func (a *App) azioneCopia(azione, id string) error {
	l := a.lavoro(id)
	if l == nil {
		return errors.New("non trovo questa copia")
	}
	switch azione {
	case "aggiorna":
		return a.avviaLavoro(id)
	case "ricontrolla":
		a.mu.Lock()
		l.Ricontrolla = true
		a.mu.Unlock()
		return a.avviaLavoro(id)
	case "ferma":
		if !a.fermaLavoro(true) {
			return errors.New("non c'è nessuna copia in corso")
		}
		return nil
	case "auto":
		a.mu.Lock()
		l.Auto = !l.Auto
		a.mu.Unlock()
		a.salvaLavori()
		return nil
	case "togli": // dall'elenco: i file copiati restano dove sono
		a.mu.Lock()
		if a.copiaOra != nil && a.copiaOra.l == l {
			a.mu.Unlock()
			return errors.New("prima fermala")
		}
		var resto []*Lavoro
		for _, x := range a.lavori {
			if x != l {
				resto = append(resto, x)
			}
		}
		a.lavori = resto
		a.ricercaOra = time.Time{}
		a.mu.Unlock()
		a.salvaLavori()
		return nil
	}
	return errors.New("richiesta sconosciuta")
}

// collegatiTutti va chiamata con a.mu preso.
func (a *App) collegatiTutti(seriali ...string) bool {
	for _, s := range seriali {
		trovato := false
		for _, v := range a.volumi {
			trovato = trovato || v.Seriale == s
		}
		if !trovato {
			return false
		}
	}
	return true
}

// ---------- copiare ----------

func (a *App) fase(c *lavoroInCorso, f func(av *Avanzamento)) {
	a.mu.Lock()
	f(&c.av)
	a.mu.Unlock()
}

func (a *App) eseguiLavoro(ctx context.Context, c *lavoroInCorso) error {
	l := c.l
	da, su, err := a.controllaLavoro(l)
	if err != nil {
		return err
	}
	a.fase(c, func(av *Avanzamento) { av.Fase = "guardo cosa c'è da copiare" })
	if l.Tipo == tipoSpostaT || l.Tipo == tipoSpostaC {
		if err := a.preparaSpostamento(ctx, l, su); err != nil {
			return err
		}
	}
	d, _ := a.disco(l.Da)
	arrivo, _ := a.disco(l.A)
	pezzi, err := a.pezziDi(ctx, l, da)
	if err != nil {
		return a.discoSparito(l, err)
	}
	if l.Tipo != tipoSpostaT {
		if note := a.impronteNote(ctx, d.Nome); note != nil {
			for i := range pezzi {
				pezzi[i].atteso = note[pezzi[i].rel]
			}
		}
	}
	var m Manifesto
	fm := fileManifesto(su.Radice, l.ID)
	_ = leggiGzipJSON(fm, &m)
	fatti := map[string]VoceCopia{}
	for _, v := range m.Voci {
		fatti[v.P] = v
	}
	var gia map[string][]string
	if l.Tipo == tipoCopia {
		if a.indiceDi(arrivo.Nome) == nil { // serve per non ricopiare ciò che c'è già
			if idx, err := a.leggiElenco(ctx, su.Radice, func(string) {}); err == nil {
				a.salvaIndice(arrivo.Nome, idx)
			}
		}
		gia = giaPresenti(a.indiceDi(arrivo.Nome), a.cartelleCopieSu(l.A))
	}
	ricontrolla := l.Ricontrolla
	a.mu.Lock()
	l.NonLetti, l.NonLettiN, l.Rovinati = nil, 0, 0
	a.mu.Unlock()

	// prima i conti: così l'avanzamento dice il vero
	var daFare []pezzo
	var tot int64
	qui := map[string]bool{}
	for _, p := range pezzi {
		qui[p.rel] = true
		v, c := fatti[p.rel]
		if c && v.B == p.byte && v.M == p.mod && esisteCon(filepath.Join(su.Radice, filepath.FromSlash(v.D)), p.byte) && !ricontrolla {
			continue
		}
		daFare = append(daFare, p)
		tot += p.byte
	}
	a.fase(c, func(av *Avanzamento) { av.Fase, av.FileTot, av.ByteTot = "copio", len(daFare), tot })
	salvato := time.Now()
	salva := func() error {
		salvato = time.Now()
		n := Manifesto{Voci: make([]VoceCopia, 0, len(fatti))}
		for _, v := range fatti {
			n.Voci = append(n.Voci, v)
		}
		sort.Slice(n.Voci, func(i, j int) bool { return n.Voci[i].P < n.Voci[j].P })
		a.mu.Lock()
		n.Lavoro = *l
		a.mu.Unlock()
		err := scriviGzipJSON(fm, n)
		nascondiFile(filepath.Join(su.Radice, "_cloud-gallery"))
		return err
	}
	defer func() { _ = salva() }()

	diFila, sveglio := 0, time.Time{}
	for _, p := range daFare {
		if time.Since(sveglio) > 30*time.Second {
			tieniSveglio()
			sveglio = time.Now()
			if err := a.lasciaSpazioAlTelefono(ctx, c); err != nil {
				return err
			}
		}
		a.fase(c, func(av *Avanzamento) { av.Corrente = p.rel })
		inizio, prima := time.Now(), c.copiati
		var prec *VoceCopia
		if v, c := fatti[p.rel]; c {
			prec = &v
		}
		v, err := a.copiaPezzo(ctx, c, l, p, su.Radice, prec, gia, ricontrolla)
		c.tempo += time.Since(inizio)
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			if e := a.discoSparito(l, err); errors.Is(e, context.Canceled) {
				return e
			}
			if !esiste(p.src) { // Immich l'ha appena spostato, o qualcuno l'ha tolto: non è un file che non si legge
				a.fase(c, func(av *Avanzamento) { av.File++; av.Byte += p.byte })
				continue
			}
			if spazioFinito(err) {
				return fmt.Errorf("il disco di arrivo è pieno: ho copiato fin qui, quando c'è spazio riprendo")
			}
			diFila++
			a.mu.Lock()
			l.NonLettiN++
			if len(l.NonLetti) < 50 {
				l.NonLetti = append(l.NonLetti, p.rel+": "+err.Error())
			}
			a.mu.Unlock()
			avvisof("copia: %s: %v", p.rel, err)
			if diFila >= 25 {
				return fmt.Errorf("25 file di fila non riusciti, l'ultimo errore è: %v. Mi fermo: uno dei due dischi può avere un problema", err)
			}
		} else {
			diFila = 0
			fatti[p.rel] = *v
		}
		a.fase(c, func(av *Avanzamento) {
			av.File++
			av.Byte += p.byte
			if c.tempo > 5*time.Second && c.copiati > prima {
				av.Secondi = int(float64(av.ByteTot-av.Byte) / (float64(c.copiati) / c.tempo.Seconds()))
			}
		})
		if time.Since(salvato) > time.Minute {
			if err := salva(); err != nil {
				return a.discoSparito(l, err)
			}
		}
	}

	// i conti finali, e ciò che sull'originale non c'è più
	a.mu.Lock()
	l.File, l.Byte, l.GiaLi, l.Tolti = 0, 0, 0, 0
	for rel, v := range fatti {
		l.File++
		l.Byte += v.B
		if v.G {
			l.GiaLi++
		}
		if !qui[rel] && l.Tipo != tipoSpostaT && l.Tipo != tipoSpostaC {
			l.Tolti++
		}
	}
	if ricontrolla {
		l.Riletta, l.Ricontrolla = time.Now(), false
	}
	a.mu.Unlock()
	if err := salva(); err != nil {
		return a.discoSparito(l, fmt.Errorf("elenco della copia non salvato: %v", err))
	}
	if len(daFare) > 0 && l.Tipo != tipoSpostaT { // Cerca deve sapere dei file nuovi, anche quando il disco sarà staccato
		if idx, err := a.leggiElenco(ctx, su.Radice, func(string) {}); err == nil {
			a.salvaIndice(arrivo.Nome, idx)
		}
	}
	if l.Tipo == tipoSpostaT || l.Tipo == tipoSpostaC {
		a.fase(c, func(av *Avanzamento) { av.Fase = "passo la galleria ai file nuovi" })
		if err := a.concludiSpostamento(ctx, l, fatti); err != nil {
			return err
		}
		return salva()
	}
	return nil
}

// copiaPezzo mette al sicuro un file. Non ricopia ciò che sul disco di arrivo c'è già, uguale nel contenuto.
func (a *App) copiaPezzo(ctx context.Context, c *lavoroInCorso, l *Lavoro, p pezzo, radice string, v *VoceCopia, gia map[string][]string, ricontrolla bool) (*VoceCopia, error) {
	conta := func(n int64) { c.copiati += n }
	uguale := v != nil && v.B == p.byte && v.M == p.mod
	if uguale {
		dst := filepath.Join(radice, filepath.FromSlash(v.D))
		if esisteCon(dst, p.byte) {
			if !ricontrolla {
				return v, nil
			}
			h, err := improntaDalDisco(ctx, dst, conta)
			if err == nil && h == v.H {
				n := *v
				n.V = time.Now().Unix()
				return &n, nil
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			a.mu.Lock()
			l.Rovinati++
			a.mu.Unlock()
			avvisof("nella copia %s è rovinato: lo ricopio dall'originale", p.rel)
			if v.G { // non è un file del launcher: si lascia dov'è e se ne fa una copia nuova
				v, uguale = nil, false
			}
		}
	}
	if gia != nil && v == nil {
		for _, altro := range gia[chiaveCopia(path.Base(p.rel), p.byte)] {
			dst := filepath.Join(radice, filepath.FromSlash(altro))
			if !esisteCon(dst, p.byte) {
				continue
			}
			h, err := improntaDalDisco(ctx, dst, conta)
			if err != nil {
				continue
			}
			mia := p.atteso
			if mia == "" {
				if mia, err = improntaDalDisco(ctx, p.src, nil); err != nil {
					return nil, err
				}
			}
			if h == mia {
				return &VoceCopia{P: p.rel, D: altro, B: p.byte, M: p.mod, H: h, V: time.Now().Unix(), I: p.asset, G: true}, nil
			}
		}
	}
	dstRel := p.dst
	if v != nil && !v.G && v.D != "" {
		dstRel = v.D
	}
	dst := filepath.Join(radice, filepath.FromSlash(dstRel))
	switch {
	case v == nil && esiste(dst):
		// sul disco di arrivo c'è già un file con quel nome che non è nell'elenco: una copia interrotta, o un file diverso
		if h, err := improntaDalDisco(ctx, dst, nil); err == nil && esisteCon(dst, p.byte) {
			if mia, err := improntaDalDisco(ctx, p.src, conta); err == nil && mia == h && (p.atteso == "" || p.atteso == mia) {
				return &VoceCopia{P: p.rel, D: dstRel, B: p.byte, M: p.mod, H: h, V: time.Now().Unix(), I: p.asset}, nil
			}
		}
		if l.Tipo == tipoSpostaT || l.Tipo == tipoSpostaC {
			dst = nomeLibero(dst)
			r, _ := filepath.Rel(radice, dst)
			dstRel = filepath.ToSlash(r)
		} else if err := mettiDaParte(dst); err != nil {
			return nil, err
		}
	case v != nil && !uguale && esiste(dst) && tipoFile(p.rel) != TipoAltro:
		// l'originale è cambiato: la versione di prima resta nella copia, con la data nel nome
		if err := mettiDaParte(dst); err != nil {
			return nil, err
		}
	}
	h, err := copiaVerificata(ctx, p.src, dst, p.atteso, conta)
	if err != nil {
		return nil, err
	}
	return &VoceCopia{P: p.rel, D: dstRel, B: p.byte, M: p.mod, H: h, V: time.Now().Unix(), I: p.asset}, nil
}

// mettiDaParte rinomina un file della copia invece di sovrascriverlo: "foto (prima del 2026-12-26).jpg".
func mettiDaParte(p string) error {
	est := filepath.Ext(p)
	return os.Rename(p, nomeLibero(strings.TrimSuffix(p, est)+" (prima del "+dataBreve(time.Now())+")"+est))
}

func spazioFinito(err error) bool {
	m := strings.ToLower(err.Error())
	return strings.Contains(m, "no space left") || strings.Contains(m, "not enough space") || strings.Contains(m, "spazio su disco insufficiente") || strings.Contains(m, "spazio insufficiente")
}

// discoSparito: se un errore nasce da un disco tolto, la copia non è fallita: riprende quando torna.
func (a *App) discoSparito(l *Lavoro, err error) error {
	for _, s := range []string{l.Da, l.A} {
		if a.trovaVolume(s) == "" {
			logf("copia: %s non è più collegato, riprendo quando torna", a.titoloDi(s))
			return context.Canceled
		}
	}
	return err
}

// lasciaSpazioAlTelefono: mentre arrivano foto la copia aspetta, se usa l'HD che le riceve. Un hard disk che fa due cose
// insieme va lentissimo.
func (a *App) lasciaSpazioAlTelefono(ctx context.Context, c *lavoroInCorso) error {
	a.mu.Lock()
	inUso, acceso := a.serialeInUso(), a.immich == "acceso"
	a.mu.Unlock()
	if !acceso || (c.l.Da != inUso && c.l.A != inUso) {
		return nil
	}
	detto := false
	for {
		r, err := a.psql(ctx, `select count(*) from asset where "libraryId" is null and "createdAt" > now() - interval '40 seconds'`)
		if err != nil || len(r) != 1 || r[0][0] == "0" {
			break
		}
		if !detto {
			detto = true
			a.fase(c, func(av *Avanzamento) { av.Attesa = "Il telefono sta mandando foto: aspetto che finisca" })
		}
		if !aspetta(ctx, 10*time.Second) {
			return ctx.Err()
		}
	}
	if detto {
		a.fase(c, func(av *Avanzamento) { av.Attesa = "" })
	}
	return ctx.Err()
}
