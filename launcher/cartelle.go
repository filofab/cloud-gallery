package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ---------- dove vanno le foto del telefono ----------

type PropostaDestinazione struct {
	Percorso  string `json:"percorso"`
	Relativo  string `json:"relativo"` // relativo alla radice dell'HD; "" se è fuori
	Esiste    bool   `json:"esiste"`
	Pronta    bool   `json:"pronta"` // ci sono già i file .immich: è la cartella di una galleria
	FuoriHD   bool   `json:"fuoriHD"`
	Messaggio string `json:"messaggio"`
}

// proponiDestinazione trova la cartella giusta partendo da quella indicata, anche solo dall'inizio del percorso:
// se dentro c'è già una galleria la usa, altrimenti propone una cartella "immich" lì dentro.
func proponiDestinazione(radice, scelto string, pronta func(string) bool, esiste func(string) bool) PropostaDestinazione {
	scelto = strings.TrimSpace(strings.Trim(scelto, `"`))
	if scelto == "" {
		scelto = radice
	}
	if !filepath.IsAbs(scelto) {
		scelto = filepath.Join(radice, scelto)
	}
	scelto = filepath.Clean(scelto)
	var p PropostaDestinazione
	switch {
	case pronta(scelto):
		p.Percorso, p.Pronta = scelto, true
		p.Messaggio = "Qui ci sono già le foto del telefono di una galleria: le nuove arriveranno accanto."
	case pronta(filepath.Join(scelto, "immich")):
		p.Percorso, p.Pronta = filepath.Join(scelto, "immich"), true
		p.Messaggio = "Dentro c'è già la cartella \"immich\" di una galleria: uso quella."
	case strings.EqualFold(filepath.Base(scelto), "immich"):
		p.Percorso = scelto
		p.Messaggio = "Le foto del telefono andranno in questa cartella."
	default:
		p.Percorso = filepath.Join(scelto, "immich")
		p.Messaggio = "Dentro la cartella scelta creo \"immich\": lì andranno le foto del telefono, divise per anno, mese e giorno."
	}
	p.Esiste = esiste(p.Percorso)
	rel, err := filepath.Rel(radice, p.Percorso)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		p.FuoriHD = true
		p.Messaggio += " Attenzione: è fuori dall'HD, quindi le foto non viaggerebbero con il disco."
	} else {
		p.Relativo = filepath.ToSlash(rel)
	}
	return p
}

func cartellaGalleriaPronta(dir string) bool {
	for _, c := range cartelleCasa {
		if !esiste(filepath.Join(dir, c, ".immich")) {
			return false
		}
	}
	return true
}

func (a *App) provaDestinazione(scelto string) PropostaDestinazione {
	return proponiDestinazione(a.p.Radice, scelto, cartellaGalleriaPronta, cartellaEsiste)
}

// ---------- cosa mostrare in galleria ----------

type VistaCartella struct {
	Nome       string          `json:"nome"`
	Rel        string          `json:"rel"`
	Modello    string          `json:"modello"`
	Somma      Somma           `json:"somma"`
	InGalleria int             `json:"inGalleria"`
	Stato      string          `json:"stato"` // galleria, esclusa, servizio, nessuna-foto
	Figlie     []VistaCartella `json:"figlie,omitempty"`
}

type VistaCartelle struct {
	Destinazione PropostaDestinazione `json:"destinazione"`
	Modificabile bool                 `json:"modificabile"` // la destinazione si cambia solo prima delle foto del telefono
	Cartelle     []VistaCartella      `json:"cartelle"`
	Radice       Somma                `json:"radice"` // file direttamente nella radice
	Escluse      []string             `json:"escluse"`
	IndicePronto bool                 `json:"indicePronto"`
	Raccolta     bool                 `json:"raccolta"` // Immich ha già la raccolta di questo HD: si può farla rileggere
	Altrove      bool                 `json:"altrove"`  // le cartelle di questo HD si scelgono nella pagina Dischi
}

func (a *App) vistaCartelle() (*VistaCartelle, error) {
	if !a.presente {
		return nil, errNessunDisco
	}
	v := &VistaCartelle{}
	dest := "immich"
	if a.cfg != nil {
		v.Escluse = append([]string{}, a.cfg.Escluse...)
		v.Raccolta = a.cfg.Raccolta != ""
		v.Altrove = a.soloAlcune()
		dest = a.destRelativa()
	} else {
		v.Escluse = []string{}
	}
	v.Destinazione = a.provaDestinazione(filepath.Join(a.p.Radice, filepath.FromSlash(dest)))
	v.Modificabile = !esisteFotoTelefono(v.Destinazione.Percorso)
	dati, _ := a.caricaDati(context.Background())
	if dati == nil {
		// senza indice: solo i nomi delle cartelle in cima, senza pesi
		voci, err := os.ReadDir(a.p.Radice)
		if err != nil {
			return nil, err
		}
		for _, d := range voci {
			if d.IsDir() && !cartelleSistema[strings.ToLower(d.Name())] {
				v.Cartelle = append(v.Cartelle, VistaCartella{Nome: d.Name(), Rel: d.Name(), Modello: modelloCartella(d.Name()), Stato: statoCartella(d.Name(), dest, v.Escluse, 1)})
			}
		}
		return v, nil
	}
	v.IndicePronto = true
	type agg struct {
		VistaCartella
		figlie map[string]*VistaCartella
	}
	cima := map[string]*agg{}
	for _, x := range dati.voci {
		seg := strings.Split(x.Rel, "/")
		if len(seg) == 1 {
			v.Radice.aggiungi(x)
			continue
		}
		c := cima[seg[0]]
		if c == nil {
			c = &agg{VistaCartella: VistaCartella{Nome: seg[0], Rel: seg[0], Modello: modelloCartella(seg[0])}, figlie: map[string]*VistaCartella{}}
			cima[seg[0]] = c
		}
		c.Somma.aggiungi(x)
		if x.Galleria {
			c.InGalleria++
		}
		if len(seg) > 2 {
			f := c.figlie[seg[1]]
			if f == nil {
				f = &VistaCartella{Nome: seg[1], Rel: seg[0] + "/" + seg[1], Modello: modelloCartella(seg[0] + "/" + seg[1])}
				c.figlie[seg[1]] = f
			}
			f.Somma.aggiungi(x)
			if x.Galleria {
				f.InGalleria++
			}
		}
	}
	for _, c := range cima {
		c.Stato = statoCartella(c.Rel, dest, v.Escluse, c.Somma.File[TipoFoto]+c.Somma.File[TipoVideo])
		for _, f := range c.figlie {
			f.Stato = statoCartella(f.Rel, dest, v.Escluse, f.Somma.File[TipoFoto]+f.Somma.File[TipoVideo])
			c.Figlie = append(c.Figlie, *f)
		}
		sort.Slice(c.Figlie, func(i, j int) bool { return pesoTotale(c.Figlie[i].Somma) > pesoTotale(c.Figlie[j].Somma) })
		v.Cartelle = append(v.Cartelle, c.VistaCartella)
	}
	sort.Slice(v.Cartelle, func(i, j int) bool { return pesoTotale(v.Cartelle[i].Somma) > pesoTotale(v.Cartelle[j].Somma) })
	return v, nil
}

// soloAlcune: l'HD in uso è uno di quelli aggiunti dopo, di cui in galleria si vedono solo le cartelle scelte in Dischi.
func (a *App) soloAlcune() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	d := a.dischi[a.serialeInUso()]
	return a.cfg != nil && a.cfg.Raccolta == "" && d != nil && d.Casa && !d.Tutto && a.altraVoltaInUso()
}

// altraVoltaInUso: esiste un altro HD della galleria, quello da cui è partita. Va chiamata con a.mu preso.
func (a *App) altraVoltaInUso() bool {
	for _, d := range a.dischi {
		if d.Tutto && d.Seriale != a.serialeInUso() {
			return true
		}
	}
	return false
}

func pesoTotale(s Somma) int64 { return s.Byte[0] + s.Byte[1] + s.Byte[2] }

func statoCartella(rel, dest string, escluse []string, media int) string {
	basso := strings.ToLower(rel)
	primo := strings.Split(basso, "/")[0]
	if strings.EqualFold(rel, dest) || cartelleServizio[primo] || cartelleSistema[primo] || strings.HasPrefix(primo, ".") {
		return "servizio"
	}
	seg := append(strings.Split(rel, "/"), "x") // un file finto dentro la cartella
	for _, p := range escluse {
		if dentroCartella(p, seg) {
			return "esclusa"
		}
	}
	if media == 0 {
		return "nessuna-foto"
	}
	return "galleria"
}

// esisteFotoTelefono: nella cartella del telefono ci sono già foto (allora non si sposta più).
func esisteFotoTelefono(dest string) bool {
	for _, c := range []string{"library", "upload"} {
		voci, err := os.ReadDir(filepath.Join(dest, c))
		if err != nil {
			continue
		}
		for _, v := range voci {
			if !strings.HasPrefix(v.Name(), ".") {
				return true
			}
		}
	}
	return false
}

// salvaCartelle scrive le scelte sull'HD. Se Immich è acceso aggiorna anche la raccolta: la lettura
// delle cartelle nuove parte solo quando la si chiede.
func (a *App) salvaCartelle(ctx context.Context, destinazione string, escluse []string) (map[string]any, error) {
	if !a.presente {
		return nil, errNessunDisco
	}
	p := a.provaDestinazione(destinazione)
	if p.FuoriHD {
		return nil, errors.New("per ora la cartella delle foto del telefono deve stare sull'HD, così viaggia con il disco")
	}
	pulite := []string{}
	for _, e := range escluse {
		e = strings.Trim(strings.TrimSpace(filepath.ToSlash(e)), "/")
		if e != "" && !strings.Contains(e, "..") {
			pulite = append(pulite, e)
		}
	}
	a.mu.Lock()
	nuovo := a.cfg == nil
	cfg := configPredefinita()
	if !nuovo {
		c := *a.cfg
		cfg = &c
	}
	vecchiaDest := a.destRelativa()
	a.mu.Unlock()
	if !nuovo && !strings.EqualFold(vecchiaDest, p.Relativo) && esisteFotoTelefono(filepath.Join(a.p.Radice, filepath.FromSlash(vecchiaDest))) {
		return nil, errors.New("la cartella delle foto del telefono contiene già foto: non si può più spostare")
	}
	cfg.Destinazione = p.Relativo
	cfg.Escluse = pulite
	if nuovo {
		if err := a.preparaDisco(cfg); err != nil {
			return nil, err
		}
	} else if err := scriviJSON(a.p.CG("config.json"), cfg); err != nil {
		return nil, err
	}
	a.mu.Lock()
	a.cfg = cfg
	a.mu.Unlock()
	logf("cartelle: foto del telefono in %s, %d cartelle escluse dalla galleria", p.Relativo, len(pulite))
	r := map[string]any{"ok": true}
	if a.pingImmich(ctx) && cfg.Raccolta != "" {
		if err := a.aggiornaRaccolta(ctx); err != nil {
			r["avviso"] = "Scelte salvate sull'HD, ma Immich non le ha accettate: " + err.Error()
		} else {
			r["raccolta"] = true
		}
	}
	return r, nil
}

// preparaDisco: la prima volta su un HD nuovo scrive config e segreti (la password del database la genera il launcher).
func (a *App) preparaDisco(cfg *Config) error {
	nome := strings.TrimSuffix(nomeFileSicuro(etichettaVolume(a.p.Radice)), "-")
	if nome == "" || nome == "pc" {
		nome = "disco"
	}
	cfg.NomeDisco = nome + "-" + strings.ToLower(serialeVolume(a.p.Radice))
	cfg.Seriale = serialeVolume(a.p.Radice)
	cfg.Progetto = "cg-" + nomeFileSicuro(cfg.NomeDisco)
	cfg.Prefisso = "cg_" + strings.ReplaceAll(nomeFileSicuro(cfg.NomeDisco), "-", "_")
	if a.segreti == nil {
		a.segreti = &Segreti{DBPassword: casuale(16)}
		if err := scriviJSON(a.p.CG(".segreti.json"), a.segreti); err != nil {
			return err
		}
		nascondiFile(a.p.CG(".segreti.json"))
	}
	nascondiFile(a.p.CG())
	if err := scriviJSON(a.p.CG("config.json"), cfg); err != nil {
		return err
	}
	logf("HD preparato per la galleria: %s", cfg.NomeDisco)
	return nil
}

func etichettaVolume(radice string) string {
	if e := strings.TrimSpace(etichettaDi(radice)); e != "" {
		return e
	}
	return "disco"
}

// modelliRaccolta: le regole con cui la raccolta di Immich salta cartelle dell'HD.
func modelliRaccolta(nomeDisco, dest string, escluse []string) []string {
	base := "/mnt/archivi/" + nomeDisco
	m := []string{"**/$RECYCLE.BIN/**", "**/System Volume Information/**", "**/lost+found/**", "**/Thumbs.db", "**/._*"}
	fisse := []string{"telefono", "immich", "nodi", "_cloud-gallery"}
	if dest != "" && !strings.EqualFold(dest, "immich") {
		fisse = append(fisse, modelloCartella(dest))
	}
	for _, f := range fisse {
		m = append(m, base+"/"+f+"/**")
	}
	for _, e := range escluse {
		m = append(m, base+"/"+e+"/**")
	}
	return m
}

// leggiRaccolta fa leggere a Immich le cartelle dell'HD: i file nuovi li apre (uno alla volta), gli altri li controlla per nome.
// Solo con l'HD collegato: con l'HD staccato Immich metterebbe tutte le foto nel cestino.
func (a *App) leggiRaccolta(ctx context.Context, passo func(string)) error {
	if !a.presente || a.cfg == nil {
		return errNessunDisco
	}
	if !cartellaEsiste(a.p.Radice) || !a.cartelleCasaPronte() {
		return errors.New("non vedo l'HD o le sue cartelle .immich: non faccio leggere nulla a Immich")
	}
	if !a.pingImmich(ctx) {
		return errors.New("la galleria è spenta: accendila prima")
	}
	if a.cfg.Raccolta == "" {
		return errors.New("Immich non ha ancora una raccolta per questo HD")
	}
	if err := a.aggiornaRaccolta(ctx); err != nil {
		return err
	}
	if err := a.apiImmich(ctx, "POST", "/libraries/"+a.cfg.Raccolta+"/scan", map[string]any{}, nil); err != nil {
		return err
	}
	passo("Immich sta leggendo le cartelle: i file nuovi uno alla volta, può volerci molto. La galleria si aggiorna mentre legge.")
	logf("lettura delle cartelle chiesta a Immich")
	return nil
}

func (a *App) aggiornaRaccolta(ctx context.Context) error {
	a.mu.Lock()
	cfg := *a.cfg
	a.mu.Unlock()
	corpo := map[string]any{"exclusionPatterns": modelliRaccolta(cfg.NomeDisco, a.destRelativa(), cfg.Escluse)}
	return a.apiImmich(ctx, "PUT", "/libraries/"+cfg.Raccolta, corpo, nil)
}

// ---------- sfoglia ----------

type VoceSfoglia struct {
	Nome     string `json:"nome"`
	Percorso string `json:"percorso"`
	Pronta   bool   `json:"pronta"`
}

// sfoglia elenca le sottocartelle (solo i nomi) per scegliere la cartella delle foto del telefono.
func sfoglia(percorso, radice string) (map[string]any, error) {
	if percorso == "" {
		percorso = radice
	}
	if percorso == "" {
		return nil, errNessunDisco
	}
	voci, err := os.ReadDir(percorso)
	if err != nil {
		return nil, fmt.Errorf("non riesco ad aprire %s", percorso)
	}
	out := []VoceSfoglia{}
	for _, v := range voci {
		if !v.IsDir() || strings.HasPrefix(v.Name(), ".") || strings.HasPrefix(v.Name(), "$") || cartelleSistema[strings.ToLower(v.Name())] {
			continue
		}
		p := filepath.Join(percorso, v.Name())
		out = append(out, VoceSfoglia{Nome: v.Name(), Percorso: p, Pronta: cartellaGalleriaPronta(p)})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Nome) < strings.ToLower(out[j].Nome) })
	su := filepath.Dir(percorso)
	if su == percorso {
		su = ""
	}
	return map[string]any{"percorso": percorso, "su": su, "cartelle": out}, nil
}
