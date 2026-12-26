package main

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Cerca: dove sta un file, su qualunque disco conosciuto, anche staccato. L'elenco dei file di ogni disco resta sul PC;
// per ciò che è in galleria valgono la data di scatto e il nome che conosce Immich.

// AssetImmich: ciò che Immich sa di una foto o di un video.
type AssetImmich struct {
	ID string `json:"i"`
	P  string `json:"p"`           // percorso dentro il contenitore
	N  string `json:"n,omitempty"` // nome originale, quando è diverso da quello del file
	T  int64  `json:"t"`           // scatto: secondi, con l'ora dell'orologio di quel posto
	B  int64  `json:"b"`
	V  bool   `json:"v,omitempty"` // video
	S  string `json:"s,omitempty"` // visibilità, quando non è quella normale
}

type DatiImmich struct {
	Impronta Impronta      `json:"impronta"`
	Asset    []AssetImmich `json:"asset"`
}

// leggiImmich chiede al database del PC che cosa c'è in galleria. A galleria spenta usa l'ultima risposta.
func (a *App) leggiImmich(ctx context.Context) (*DatiImmich, error) {
	a.mu.Lock()
	in := a.immichDati
	a.mu.Unlock()
	file := a.dirProgetto("immich.json.gz")
	if in == nil {
		var d DatiImmich
		if leggiGzipJSON(file, &d) == nil {
			in = &d
		}
	}
	tieni := func(d *DatiImmich) *DatiImmich {
		a.mu.Lock()
		a.immichDati = d
		a.mu.Unlock()
		return d
	}
	if s, _ := statoContenitore(ctx, a.prog.Database()); s != "running" {
		if in == nil {
			return nil, errors.New("database spento")
		}
		return tieni(in), nil
	}
	imp, err := a.leggiImpronta(ctx)
	if err != nil {
		if in == nil {
			return nil, err
		}
		return tieni(in), nil
	}
	if in != nil && in.Impronta == imp {
		return tieni(in), nil
	}
	righe, err := a.psql(ctx, `select a.id, a."originalPath", a."originalFileName", floor(extract(epoch from a."localDateTime"))::bigint,
 coalesce(e."fileSizeInByte", 0), a.type, a.visibility from asset a left join asset_exif e on e."assetId" = a.id where a."deletedAt" is null`)
	if err != nil {
		return nil, err
	}
	d := &DatiImmich{Impronta: imp, Asset: make([]AssetImmich, 0, len(righe))}
	for _, r := range righe {
		if len(r) < 7 {
			continue
		}
		x := AssetImmich{ID: r[0], P: r[1], V: r[5] == "VIDEO"}
		if r[2] != path.Base(r[1]) {
			x.N = r[2]
		}
		x.T, _ = strconv.ParseInt(r[3], 10, 64)
		x.B, _ = strconv.ParseInt(r[4], 10, 64)
		if r[6] != "timeline" {
			x.S = r[6]
		}
		d.Asset = append(d.Asset, x)
	}
	_ = scriviGzipJSON(file, d)
	return tieni(d), nil
}

// rinfrescaImmich aggiorna i conti in sottofondo mentre si guarda la pagina, al massimo ogni 20 secondi.
func (a *App) rinfrescaImmich() {
	a.mu.Lock()
	fare := time.Since(a.immichOra) > 20*time.Second
	if fare {
		a.immichOra = time.Now()
	}
	a.mu.Unlock()
	if fare {
		go func() { _, _ = a.leggiImmich(context.Background()) }()
	}
}

// immichInMente: l'ultima risposta del database, senza chiedere di nuovo.
func (a *App) immichInMente() (*DatiImmich, bool) {
	a.mu.Lock()
	im := a.immichDati
	a.mu.Unlock()
	if im == nil {
		var d DatiImmich
		if leggiGzipJSON(a.dirProgetto("immich.json.gz"), &d) != nil {
			return nil, false
		}
		im = &d
		a.mu.Lock()
		a.immichDati = im
		a.mu.Unlock()
	}
	return im, true
}

// doveSta traduce un percorso di Immich: su quale disco è il file, e dove.
func (a *App) doveSta(p string) (disco, rel string, ok bool) {
	if r, trovato := strings.CutPrefix(p, "/mnt/archivi/"); trovato {
		return strings.Cut(r, "/")
	}
	if r, trovato := strings.CutPrefix(p, "/mnt/dischi/"); trovato { // foto del telefono su un HD che ora non è in uso
		disco, rel, ok = strings.Cut(r, "/")
		return disco, "immich/" + rel, ok
	}
	if a.cfg != nil && (strings.HasPrefix(p, "/data/library/") || strings.HasPrefix(p, "/data/upload/")) {
		if d := a.destRelativa(); d != "" {
			return a.cfg.NomeDisco, d + "/" + strings.TrimPrefix(p, "/data/"), true
		}
	}
	return "", "", false
}

// ---------- elenchi dei file ----------

func (a *App) salvaIndice(nome string, idx *Indice) {
	if err := scriviGzipJSON(a.dirProgetto("indici", nome+".json.gz"), idx); err != nil {
		avvisof("elenco dei file di %s non salvato sul PC: %v", nome, err)
	}
	a.mu.Lock()
	if a.indici == nil {
		a.indici = map[string]*Indice{}
	}
	a.indici[nome] = idx
	a.ricercaOra = time.Time{}
	a.mu.Unlock()
}

// indiceDi: l'elenco dei file di un disco, dal PC. Per l'HD della galleria si può leggere anche quello che viaggia con lui.
func (a *App) indiceDi(nome string) *Indice {
	a.mu.Lock()
	idx := a.indici[nome]
	mio := a.presente && a.cfg != nil && a.cfg.NomeDisco == nome
	a.mu.Unlock()
	if idx != nil {
		return idx
	}
	var i Indice
	if leggiGzipJSON(a.dirProgetto("indici", nome+".json.gz"), &i) == nil {
		a.mu.Lock()
		if a.indici == nil {
			a.indici = map[string]*Indice{}
		}
		a.indici[nome] = &i
		a.mu.Unlock()
		return &i
	}
	if mio && leggiGzipJSON(a.p.CG("stato", "indice.json.gz"), &i) == nil {
		a.salvaIndice(nome, &i)
		return &i
	}
	return nil
}

// aggiornaElenco rilegge l'elenco dei file di un disco collegato.
func (a *App) aggiornaElenco(ctx context.Context, seriale string, passo func(string)) error {
	v, ok := a.volume(seriale)
	if !ok {
		return errors.New("il disco non è collegato")
	}
	a.mu.Lock()
	inUso := seriale == a.serialeInUso()
	a.mu.Unlock()
	if inUso {
		return a.scansiona(ctx, passo)
	}
	idx, err := a.leggiElenco(ctx, v.Radice, passo)
	if err != nil {
		return err
	}
	if _, ancora := a.volume(seriale); !ancora {
		return errors.New("il disco è stato tolto mentre lo leggevo: tengo l'elenco di prima")
	}
	a.salvaIndice(a.nomeDi(seriale), idx)
	return nil
}

// elencoVecchio: un disco appena collegato si rilegge da solo se il suo elenco manca o ha più di un giorno. L'HD della
// galleria no: si rilegge solo quando lo si chiede, e ciò che arriva dal telefono si sa già da Immich.
func (a *App) elencoVecchio(d Disco) bool {
	if idx := a.indiceDi(d.Nome); idx != nil {
		return time.Since(idx.Creato) > 24*time.Hour && !d.Galleria
	}
	return true
}

// ---------- ricerca ----------

type voceCerca struct {
	disco  int
	rel    string
	nome   string // come lo si conosce
	testo  string // cartella e nome, minuscoli e senza accenti
	corto  string // solo il nome
	byte   int64
	quando int64
	scatto bool // data di scatto, non del file
	tipo   int8
	id     string
	copia  bool // sta in una copia fatta dal launcher: si nomina accanto all'originale
}

type ricerca struct {
	chiave string
	dischi []Disco
	voci   []voceCerca
	copie  map[string][]int32 // stesso nome e stesso peso
}

var senzaAccenti = strings.NewReplacer("à", "a", "á", "a", "â", "a", "ä", "a", "ã", "a", "å", "a", "è", "e", "é", "e", "ê", "e", "ë", "e",
	"ì", "i", "í", "i", "î", "i", "ï", "i", "ò", "o", "ó", "o", "ô", "o", "ö", "o", "õ", "o", "ù", "u", "ú", "u", "û", "u", "ü", "u", "ç", "c", "ñ", "n")

// semplice: minuscolo e senza accenti, anche quando l'accento è un carattere a parte (i nomi che arrivano da un Mac).
func semplice(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, s)
	return senzaAccenti.Replace(s)
}

func chiaveCopia(nome string, byte int64) string {
	return strings.ToLower(nome) + "|" + strconv.FormatInt(byte, 10)
}

// orologio: l'ora che segna l'orologio del PC, come la scrive Immich per lo scatto.
func orologio(t time.Time) int64 {
	t = t.Local()
	return time.Date(t.Year(), t.Month(), t.Day(), t.Hour(), t.Minute(), t.Second(), 0, time.UTC).Unix()
}

var nonDaCercare = map[string]bool{"desktop.ini": true, "thumbs.db": true}

// daSaltare: file di servizio che a chi cerca non interessano.
func daSaltare(rel, dest string) bool {
	nome := path.Base(rel)
	if strings.HasPrefix(nome, ".") || strings.HasPrefix(nome, "~$") || nonDaCercare[strings.ToLower(nome)] {
		return true
	}
	if dest == "" {
		return false
	}
	resto, dentro := strings.CutPrefix(strings.ToLower(rel), strings.ToLower(dest)+"/")
	return dentro && !strings.HasPrefix(resto, "library/") && !strings.HasPrefix(resto, "upload/")
}

// componiRicerca mette insieme gli elenchi dei dischi e ciò che sa Immich.
//   - Dentro la cartella del telefono vale solo ciò che dice Immich: l'elenco può essere più vecchio.
//   - Le foto della cartella protetta non compaiono mai, nemmeno le loro copie su altri dischi.
func componiRicerca(dischi []Disco, indici map[string]*Indice, im *DatiImmich, dove func(string) (string, string, bool), dest map[string]string, copie map[string][]string) *ricerca {
	r := &ricerca{dischi: dischi, copie: map[string][]int32{}}
	posto := map[string]int{}
	for i, d := range dischi {
		posto[d.Nome] = i
	}
	type noto struct {
		x    AssetImmich
		dato bool
	}
	diImmich := make([]map[string]*noto, len(dischi))
	protette := map[string]bool{}
	if im != nil {
		for _, x := range im.Asset {
			disco, rel, ok := dove(x.P)
			i, c := posto[disco]
			if !ok || !c {
				continue
			}
			if x.S == "locked" {
				protette[chiaveCopia(path.Base(rel), x.B)] = true
				if x.N != "" {
					protette[chiaveCopia(x.N, x.B)] = true
				}
			}
			if diImmich[i] == nil {
				diImmich[i] = map[string]*noto{}
			}
			diImmich[i][rel] = &noto{x: x}
		}
	}
	aggiungi := func(i int, rel string, byte, modifica int64, n *noto) {
		v := voceCerca{disco: i, rel: rel, nome: path.Base(rel), byte: byte, tipo: tipoFile(rel)}
		for _, c := range copie[dischi[i].Nome] {
			v.copia = v.copia || c == "" || strings.HasPrefix(rel, c+"/")
		}
		v.quando = modifica
		if n != nil {
			n.dato = true
			if n.x.S == "locked" {
				return
			}
			v.quando, v.scatto = n.x.T, true
			if n.x.N != "" {
				v.nome = n.x.N
			}
			if n.x.S == "" || n.x.S == "archive" {
				v.id = n.x.ID
			}
		}
		if protette[chiaveCopia(path.Base(rel), byte)] {
			return
		}
		v.corto = semplice(v.nome)
		v.testo = semplice(path.Dir(rel)) + "/" + v.corto
		if c := semplice(path.Base(rel)); c != v.corto {
			v.testo += "/" + c
		}
		k := chiaveCopia(path.Base(rel), byte)
		r.copie[k] = append(r.copie[k], int32(len(r.voci)))
		r.voci = append(r.voci, v)
	}
	for i, d := range dischi {
		idx := indici[d.Nome]
		if idx != nil {
			for _, x := range idx.Voci {
				n := diImmich[i][x.P]
				if n == nil && im != nil && dest[d.Nome] != "" && strings.HasPrefix(strings.ToLower(x.P), strings.ToLower(dest[d.Nome])+"/") {
					continue // Immich non lo conosce (più): spostato, nel cestino o cancellato dopo la lettura dell'elenco
				}
				if daSaltare(x.P, dest[d.Nome]) {
					continue
				}
				aggiungi(i, x.P, x.B, orologio(time.Unix(x.M, 0)), n)
			}
		}
		for rel, n := range diImmich[i] {
			if !n.dato {
				aggiungi(i, rel, n.x.B, n.x.T, n)
			}
		}
	}
	return r
}

// ricercaPronta prepara i dati una volta e li tiene finché non cambia qualcosa.
func (a *App) ricercaPronta(ctx context.Context) (*ricerca, error) {
	a.mu.Lock()
	if a.ricerca != nil && time.Since(a.ricercaOra) < 15*time.Second { // mentre si scrive, le lettere arrivano una dopo l'altra
		defer a.mu.Unlock()
		return a.ricerca, nil
	}
	a.mu.Unlock()
	im, _ := a.leggiImmich(ctx)
	a.mu.Lock()
	a.ricercaOra = time.Now()
	var dischi []Disco
	for _, d := range a.elencoDischi() {
		if d.Noto {
			dischi = append(dischi, d)
		}
	}
	prima := a.ricerca
	a.mu.Unlock()
	indici := map[string]*Indice{}
	chiave := ""
	if im != nil {
		chiave = fmt.Sprintf("%+v", im.Impronta)
	}
	dest, copie := map[string]string{}, map[string][]string{}
	a.mu.Lock()
	for _, l := range a.lavori {
		if d := a.dischi[l.A]; d != nil && (l.Tipo == tipoCopia || l.Tipo == tipoGemello) {
			copie[d.Nome] = append(copie[d.Nome], l.Dove)
			chiave += "|" + l.ID
		}
	}
	a.mu.Unlock()
	for _, d := range dischi {
		idx := a.indiceDi(d.Nome)
		indici[d.Nome] = idx
		chiave += "|" + d.Nome + "=" + d.Titolo
		if idx != nil {
			chiave += "@" + strconv.FormatInt(idx.Creato.UnixNano(), 10)
		}
		if a.cfg != nil && d.Nome == a.cfg.NomeDisco {
			dest[d.Nome] = a.destRelativa()
		} else if d.Casa {
			dest[d.Nome] = "immich"
		}
	}
	if prima != nil && prima.chiave == chiave {
		return prima, nil
	}
	r := componiRicerca(dischi, indici, im, a.doveSta, dest, copie)
	r.chiave = chiave
	a.mu.Lock()
	a.ricerca = r
	a.mu.Unlock()
	return r, nil
}

type Domanda struct {
	Testo  string
	Tipo   int // -1 = tutti
	Da, A  int32
	Disco  string
	Salta  int
	Limite int
}

type Copia struct {
	Disco     string `json:"disco"`
	Cartella  string `json:"cartella"`
	Collegato bool   `json:"collegato"`
}

type Trovato struct {
	Nome      string  `json:"nome"`
	Rel       string  `json:"rel"`
	Cartella  string  `json:"cartella"`
	Disco     string  `json:"disco"` // il nome che si legge
	Seriale   string  `json:"seriale"`
	Collegato bool    `json:"collegato"`
	Byte      int64   `json:"byte"`
	Quando    string  `json:"quando"`
	Scatto    bool    `json:"scatto"`
	Tipo      int8    `json:"tipo"`
	ID        string  `json:"id,omitempty"`
	Copie     []Copia `json:"copie,omitempty"`
}

// trova: tutte le parole devono esserci, nel nome o nella cartella. Prima chi le ha nel nome, poi i più recenti.
func (r *ricerca) trova(d Domanda) (trovati []int32, totale int) {
	parole := strings.Fields(semplice(d.Testo))
	type punto struct {
		i    int32
		nome bool
	}
	var p []punto
	for i := range r.voci {
		v := &r.voci[i]
		if v.copia && r.haOriginale(int32(i)) {
			continue
		}
		if d.Tipo >= 0 && int(v.tipo) != d.Tipo {
			continue
		}
		if d.Disco != "" && r.dischi[v.disco].Seriale != d.Disco {
			continue
		}
		if g := int32(v.quando / 86400); (d.Da != 0 && g < d.Da) || (d.A != 0 && g > d.A) {
			continue
		}
		tutte, nelNome := true, true
		for _, w := range parole {
			if !strings.Contains(v.testo, w) {
				tutte = false
				break
			}
			nelNome = nelNome && strings.Contains(v.corto, w)
		}
		if tutte {
			p = append(p, punto{int32(i), nelNome})
		}
	}
	sort.Slice(p, func(x, y int) bool {
		a, b := p[x], p[y]
		if a.nome != b.nome {
			return a.nome
		}
		va, vb := &r.voci[a.i], &r.voci[b.i]
		if va.quando != vb.quando {
			return va.quando > vb.quando
		}
		return va.testo < vb.testo
	})
	if d.Limite <= 0 {
		d.Limite = 60
	}
	for i := d.Salta; i >= 0 && i < len(p) && i < d.Salta+d.Limite; i++ {
		trovati = append(trovati, p[i].i)
	}
	return trovati, len(p)
}

// haOriginale: lo stesso file c'è anche fuori dalle copie. Se l'originale non c'è più, la copia si mostra.
func (r *ricerca) haOriginale(i int32) bool {
	v := r.voci[i]
	for _, k := range r.copie[chiaveCopia(path.Base(v.rel), v.byte)] {
		if !r.voci[k].copia {
			return true
		}
	}
	return false
}

func cartellaDi(rel string) string {
	if c := path.Dir(rel); c != "." {
		return c
	}
	return ""
}

func (a *App) cerca(ctx context.Context, d Domanda) (map[string]any, error) {
	r, err := a.ricercaPronta(ctx)
	if err != nil {
		return nil, err
	}
	collegati := map[string]bool{}
	a.mu.Lock()
	for _, v := range a.volumi {
		collegati[v.Seriale] = true
	}
	a.mu.Unlock()
	trovati, totale := r.trova(d)
	voci := make([]Trovato, 0, len(trovati))
	for _, i := range trovati {
		v := r.voci[i]
		disco := r.dischi[v.disco]
		t := Trovato{Nome: v.nome, Rel: v.rel, Cartella: cartellaDi(v.rel), Disco: disco.Titolo, Seriale: disco.Seriale,
			Collegato: collegati[disco.Seriale], Byte: v.byte, Scatto: v.scatto, Tipo: v.tipo, ID: v.id}
		if v.quando != 0 {
			t.Quando = time.Unix(v.quando, 0).UTC().Format("2006-01-02T15:04:05")
		}
		if v.byte > 0 {
			for _, k := range r.copie[chiaveCopia(path.Base(v.rel), v.byte)] {
				if k == i || len(t.Copie) >= 5 {
					continue
				}
				w := r.voci[k]
				t.Copie = append(t.Copie, Copia{Disco: r.dischi[w.disco].Titolo, Cartella: cartellaDi(w.rel), Collegato: collegati[r.dischi[w.disco].Seriale]})
			}
		}
		voci = append(voci, t)
	}
	type elenco struct {
		Titolo  string     `json:"titolo"`
		Seriale string     `json:"seriale"`
		Creato  *time.Time `json:"creato,omitempty"`
		File    int        `json:"file"`
	}
	elenchi := []elenco{}
	for _, d := range r.dischi {
		e := elenco{Titolo: d.Titolo, Seriale: d.Seriale}
		if idx := a.indiceDi(d.Nome); idx != nil {
			e.Creato, e.File = &idx.Creato, len(idx.Voci)
		}
		elenchi = append(elenchi, e)
	}
	return map[string]any{"totale": totale, "voci": voci, "elenchi": elenchi}, nil
}

// mostraFile apre la cartella del file in Esplora file, con il file già scelto.
func (a *App) mostraFile(seriale, rel string) error {
	v, ok := a.volume(seriale)
	if !ok {
		return errors.New("il disco non è collegato")
	}
	p := filepath.Join(v.Radice, filepath.FromSlash(rel))
	if dentro, err := filepath.Rel(v.Radice, p); err != nil || dentro == ".." || strings.HasPrefix(dentro, ".."+string(filepath.Separator)) {
		return errors.New("percorso non valido")
	}
	if !esiste(p) {
		return errors.New("il file non c'è più in quella cartella: aggiorna l'elenco del disco, nella pagina Dischi")
	}
	return apriCartella(p)
}
