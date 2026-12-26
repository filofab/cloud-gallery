package main

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

// L'anteprima legge solo l'elenco dei file (nome, peso, data), mai il contenuto, e lo salva
// in un indice sull'HD: le volte dopo riparte da lì. Le date di scatto arrivano dal database del PC.

var estensioniFoto = insieme("jpg jpeg jpe png heic heif webp gif tif tiff bmp avif jxl jp2 dng raw cr2 cr3 crw nef nrw arw srf sr2 orf rw2 raf srw pef rwl dcr kdc mrw x3f 3fr erf mef mos iiq insp psd svg")
var estensioniVideo = insieme("mp4 mov m4v 3gp 3gpp 3g2 avi mkv mts m2ts mpg mpeg mpe wmv webm flv insv mxf vob ogv")

func insieme(s string) map[string]bool {
	m := map[string]bool{}
	for _, e := range strings.Fields(s) {
		m["."+e] = true
	}
	return m
}

func tipoFile(nome string) int8 {
	e := strings.ToLower(path.Ext(nome))
	switch {
	case estensioniFoto[e]:
		return TipoFoto
	case estensioniVideo[e]:
		return TipoVideo
	}
	return TipoAltro
}

// cartelle dell'HD che la raccolta di Immich non legge mai
var cartelleServizio = map[string]bool{"telefono": true, "nodi": true, "immich": true, "_cloud-gallery": true}
var cartelleSistema = map[string]bool{"$recycle.bin": true, "system volume information": true, "lost+found": true}

// inGalleria dice se un file dell'HD si vede nella galleria di Immich.
// dest: la cartella delle foto del telefono, relativa alla radice (es. "immich").
func inGalleria(rel string, tipo int8, dest string, escluse []string) bool {
	if tipo == TipoAltro {
		return false
	}
	seg := strings.Split(rel, "/")
	for _, s := range seg {
		if strings.HasPrefix(s, ".") { // Immich salta file e cartelle nascosti
			return false
		}
	}
	nome := seg[len(seg)-1]
	if strings.EqualFold(nome, "Thumbs.db") || strings.HasPrefix(nome, "._") {
		return false
	}
	if dest != "" && (strings.EqualFold(rel, dest) || strings.HasPrefix(strings.ToLower(rel), strings.ToLower(dest)+"/")) {
		sotto := strings.ToLower(rel[len(dest)+1:])
		return strings.HasPrefix(sotto, "library/") || strings.HasPrefix(sotto, "upload/")
	}
	if len(seg) > 1 && (cartelleServizio[strings.ToLower(seg[0])] || cartelleSistema[strings.ToLower(seg[0])]) {
		return false
	}
	for _, p := range escluse {
		if dentroCartella(p, seg) {
			return false
		}
	}
	return true
}

// dentroCartella: il file (in segmenti) sta dentro una cartella che corrisponde al modello (es. "filo/Dishonored*").
func dentroCartella(modello string, seg []string) bool {
	ps := strings.Split(strings.Trim(modello, "/"), "/")
	if len(seg) <= len(ps) {
		return false
	}
	for i, p := range ps {
		if ok, _ := path.Match(p, seg[i]); !ok {
			return false
		}
	}
	return true
}

// modelloCartella scrive il nome di una cartella come modello per Immich: i caratteri speciali
// (parentesi, asterischi...) diventano "?", che vale qualunque carattere. "Nuova cartella (2)" → "Nuova cartella ?2?".
func modelloCartella(rel string) string {
	var b strings.Builder
	for _, c := range rel {
		if strings.ContainsRune(`*?[]{}()!+@\`, c) {
			b.WriteRune('?')
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// ---------- indice ----------

type VoceIndice struct {
	P string `json:"p"`
	B int64  `json:"b"`
	M int64  `json:"m"` // ultima modifica, secondi
}

type Indice struct {
	Versione int          `json:"versione"`
	Creato   time.Time    `json:"creato"`
	Durata   float64      `json:"durata_secondi"`
	PC       string       `json:"pc"`
	Servizio int64        `json:"servizio"` // byte in _cloud-gallery
	Errori   int          `json:"errori"`
	Voci     []VoceIndice `json:"voci"`
}

type StatoScansione struct {
	File     int    `json:"file"`
	Cartelle int    `json:"cartelle"`
	Byte     int64  `json:"byte"`
	Corrente string `json:"corrente"`
}

// DateImmich: data di scatto e peso dei file dell'HD in uso che Immich conosce.
type DateImmich struct {
	Impronta  Impronta
	Date      map[string]int32 // percorso relativo all'HD → giorno
	Extra     []VoceIndice     // file del telefono arrivati dopo l'indice: p, b, m = giorno
	TipiExtra map[string]int8
}

type DatiAnteprima struct {
	indice *Indice
	date   *DateImmich
	voci   []Voce
	chiave string
}

// scansiona legge l'elenco dei file dell'HD della galleria e lo salva sull'HD, con una copia sul PC per cercarci dentro
// anche quando l'HD è staccato.
func (a *App) scansiona(ctx context.Context, passo func(string)) error {
	if !a.presente {
		return errNessunDisco
	}
	idx, err := a.leggiElenco(ctx, a.p.Radice, passo)
	if err != nil {
		return err
	}
	if err := scriviGzipJSON(a.p.CG("stato", "indice.json.gz"), idx); err != nil {
		return fmt.Errorf("indice non salvato sull'HD: %v", err)
	}
	a.mu.Lock()
	a.dati = &DatiAnteprima{indice: idx}
	nome := ""
	if a.cfg != nil {
		nome = a.cfg.NomeDisco
	}
	a.mu.Unlock()
	if nome != "" {
		a.salvaIndice(nome, idx)
	}
	return nil
}

// leggiElenco legge nomi, pesi e date dei file di un disco, una cartella alla volta, senza aprirli. Non scrive nulla.
func (a *App) leggiElenco(ctx context.Context, radice string, passo func(string)) (*Indice, error) {
	inizio := time.Now()
	idx := &Indice{Versione: 1, Creato: inizio, PC: nomePC()}
	st := &StatoScansione{}
	a.mu.Lock()
	a.scansione = st
	a.mu.Unlock()
	defer func() {
		a.mu.Lock()
		a.scansione = nil
		a.mu.Unlock()
	}()
	passo("Leggo i nomi e il peso dei file, senza aprirli")
	ultimo := time.Now()
	err := filepath.WalkDir(radice, func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			idx.Errori++
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		rel, _ := filepath.Rel(radice, p)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			if rel == "." {
				return nil
			}
			if !strings.Contains(rel, "/") && cartelleSistema[strings.ToLower(rel)] {
				return fs.SkipDir
			}
			a.mu.Lock()
			st.Cartelle++
			st.Corrente = rel
			a.mu.Unlock()
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			idx.Errori++
			return nil
		}
		if strings.HasPrefix(strings.ToLower(rel), "_cloud-gallery/") {
			idx.Servizio += info.Size()
			return nil
		}
		idx.Voci = append(idx.Voci, VoceIndice{P: rel, B: info.Size(), M: info.ModTime().Unix()})
		a.mu.Lock()
		st.File++
		st.Byte += info.Size()
		a.mu.Unlock()
		if time.Since(ultimo) > 5*time.Second {
			ultimo = time.Now()
			passo(fmt.Sprintf("%d file finora (%s)", st.File, dimensione(st.Byte)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(idx.Voci) == 0 && !cartellaEsiste(radice) {
		return nil, errors.New("il disco è sparito mentre lo leggevo")
	}
	idx.Durata = time.Since(inizio).Seconds()
	passo(fmt.Sprintf("Trovati %d file (%s) in %d cartelle, in %.0f secondi", len(idx.Voci), dimensione(st.Byte), st.Cartelle, idx.Durata))
	logf("elenco dei file di %s: %d file, %s, %d errori di lettura, %.0f s", radice, len(idx.Voci), dimensione(st.Byte), idx.Errori, idx.Durata)
	return idx, nil
}

func scriviGzipJSON(percorso string, v any) error {
	if err := os.MkdirAll(filepath.Dir(percorso), 0o755); err != nil {
		return err
	}
	tmp := percorso + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	errJ := json.NewEncoder(gz).Encode(v)
	errG := gz.Close()
	errS := f.Sync()
	errC := f.Close()
	for _, e := range []error{errJ, errG, errS, errC} {
		if e != nil {
			os.Remove(tmp)
			return e
		}
	}
	return os.Rename(tmp, percorso)
}

func leggiGzipJSON(percorso string, v any) error {
	f, err := os.Open(percorso)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	return json.NewDecoder(gz).Decode(v)
}

// ---------- date da Immich ----------

// leggiDateImmich: date e pesi dei file dell'HD in uso, da ciò che Immich sa. Non tocca l'HD.
func (a *App) leggiDateImmich(ctx context.Context) (*DateImmich, error) {
	im, err := a.leggiImmich(ctx)
	if im == nil {
		return nil, err
	}
	d := &DateImmich{Impronta: im.Impronta, Date: map[string]int32{}, TipiExtra: map[string]int8{}}
	for _, x := range im.Asset {
		disco, rel, ok := a.doveSta(x.P)
		if !ok || disco != a.cfg.NomeDisco {
			continue
		}
		giorno := int32(x.T / 86400)
		d.Date[rel] = giorno
		if !strings.HasPrefix(x.P, "/mnt/archivi/") {
			t := int8(TipoFoto)
			if x.V {
				t = TipoVideo
			}
			d.Extra = append(d.Extra, VoceIndice{P: rel, B: x.B, M: int64(giorno)})
			d.TipiExtra[rel] = t
		}
	}
	return d, nil
}

// destRelativa: la cartella delle foto del telefono, relativa alla radice dell'HD ("" se è fuori dall'HD).
func (a *App) destRelativa() string {
	if a.cfg == nil {
		return ""
	}
	d := a.cfg.Destinazione
	if d == "" {
		d = "immich"
	}
	if filepath.IsAbs(d) {
		rel, err := filepath.Rel(a.p.Radice, d)
		if err != nil || strings.HasPrefix(rel, "..") {
			return ""
		}
		d = rel
	}
	return strings.Trim(filepath.ToSlash(d), "/")
}

// ---------- dati per l'anteprima ----------

// caricaDati prepara le voci: indice dell'HD + date di Immich + file del telefono arrivati dopo l'indice.
func (a *App) caricaDati(ctx context.Context) (*DatiAnteprima, error) {
	a.mu.Lock()
	dati := a.dati
	a.mu.Unlock()
	if dati == nil || dati.indice == nil {
		var idx Indice
		if err := leggiGzipJSON(a.p.CG("stato", "indice.json.gz"), &idx); err != nil {
			return nil, nil // nessun indice: va letto l'HD
		}
		dati = &DatiAnteprima{indice: &idx}
	}
	if d, err := a.leggiDateImmich(ctx); err == nil {
		dati.date = d
	}
	dest := a.destRelativa()
	var escluse []string
	if a.cfg != nil {
		escluse = a.cfg.Escluse
	}
	chiave := fmt.Sprintf("%s|%v|%s|%v", a.p.Radice, dati.indice.Creato.UnixNano(), dest, escluse)
	if dati.date != nil {
		chiave += fmt.Sprintf("|%+v", dati.date.Impronta)
	}
	if dati.chiave != chiave {
		dati.voci = costruisciVoci(dati.indice, dati.date, dest, escluse, giornoDi(time.Now()))
		if a.soloAlcune() && dati.date != nil {
			for i := range dati.voci { // in galleria c'è solo ciò che Immich conosce
				_, conosciuto := dati.date.dataDi(dati.voci[i].Rel)
				dati.voci[i].Galleria = conosciuto
			}
		}
		dati.chiave = chiave
	}
	a.mu.Lock()
	a.dati = dati
	a.mu.Unlock()
	return dati, nil
}

func costruisciVoci(idx *Indice, d *DateImmich, dest string, escluse []string, oggi int32) []Voce {
	voci := make([]Voce, 0, len(idx.Voci)+16)
	visti := map[string]bool{}
	for _, x := range idx.Voci {
		v := Voce{Rel: x.P, Byte: x.B, Tipo: tipoFile(x.P)}
		v.Galleria = inGalleria(x.P, v.Tipo, dest, escluse)
		if g, ok := d.dataDi(x.P); ok {
			v.Giorno = g
		} else {
			v.Giorno, v.DataFile = giornoDi(time.Unix(x.M, 0).Local()), true
		}
		if !dataPlausibile(v.Giorno, oggi) {
			v.Giorno = 0
		}
		voci = append(voci, v)
		visti[x.P] = true
	}
	if d != nil {
		for _, x := range d.Extra {
			if visti[x.P] {
				continue
			}
			v := Voce{Rel: x.P, Byte: x.B, Tipo: d.TipiExtra[x.P], Giorno: int32(x.M), Galleria: true}
			if !dataPlausibile(v.Giorno, oggi) {
				v.Giorno = 0
			}
			voci = append(voci, v)
		}
	}
	return voci
}

func (d *DateImmich) dataDi(rel string) (int32, bool) {
	if d == nil {
		return 0, false
	}
	g, ok := d.Date[rel]
	return g, ok
}

type Anteprima struct {
	Pronta     bool            `json:"pronta"`
	Creato     time.Time       `json:"creato"`
	PC         string          `json:"pc"`
	Durata     float64         `json:"durata"`
	Totale     int64           `json:"totale"`
	Libero     int64           `json:"libero"`
	Tutti      Somma           `json:"tutti"`
	Galleria   Somma           `json:"galleria"`
	Servizio   int64           `json:"servizio"`
	Sistema    int64           `json:"sistema"`
	SenzaData  Somma           `json:"senzaData"`
	DataFile   int             `json:"dataFile"`
	DateImmich bool            `json:"dateImmich"`
	Da         string          `json:"da"`
	A          string          `json:"a"`
	Panoramica Linea           `json:"panoramica"`
	Scansione  *StatoScansione `json:"scansione,omitempty"`
}

func (a *App) anteprima(ctx context.Context) (*Anteprima, error) {
	if !a.presente {
		return nil, errNessunDisco
	}
	ant := &Anteprima{}
	ant.Totale, ant.Libero, _ = spazioDisco(a.p.Radice)
	a.mu.Lock()
	if a.scansione != nil {
		s := *a.scansione
		ant.Scansione = &s
	}
	a.mu.Unlock()
	dati, err := a.caricaDati(ctx)
	if err != nil || dati == nil {
		return ant, err
	}
	ant.Pronta, ant.Creato, ant.PC, ant.Durata, ant.Servizio = true, dati.indice.Creato, dati.indice.PC, dati.indice.Durata, dati.indice.Servizio
	ant.DateImmich = dati.date != nil
	var somma int64
	for _, v := range dati.voci {
		ant.Tutti.aggiungi(v)
		somma += v.Byte
		if v.Galleria {
			ant.Galleria.aggiungi(v)
		}
		if v.Giorno == 0 {
			ant.SenzaData.aggiungi(v)
		} else if v.DataFile && v.Tipo != TipoAltro {
			ant.DataFile++
		}
	}
	if usato := ant.Totale - ant.Libero - somma - ant.Servizio; usato > 0 {
		ant.Sistema = usato
	}
	da, aa := Periodo(dati.voci, false)
	if da != 0 {
		ant.Da, ant.A = testoGiorno(da), testoGiorno(aa)
		inizio := giornoDi(time.Date(dataDi(da).Year(), dataDi(da).Month(), 1, 0, 0, 0, 0, time.UTC))
		ant.Panoramica = Raggruppa(dati.voci, inizio, aa, false, "mese")
	}
	return ant, nil
}

func (a *App) linea(ctx context.Context, daTesto, aTesto string, soloGalleria bool) (*Linea, error) {
	dati, err := a.caricaDati(ctx)
	if err != nil {
		return nil, err
	}
	if dati == nil {
		return nil, errors.New("prima va letto l'elenco dei file dell'HD")
	}
	da, ok1 := leggiGiorno(daTesto)
	aa, ok2 := leggiGiorno(aTesto)
	if !ok1 || !ok2 {
		da, aa = Periodo(dati.voci, soloGalleria)
		if da == 0 {
			l := Raggruppa(dati.voci, giornoDi(time.Now()), giornoDi(time.Now()), soloGalleria, "")
			return &l, nil
		}
	}
	l := Raggruppa(dati.voci, da, aa, soloGalleria, "")
	return &l, nil
}
