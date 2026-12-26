package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Disco: un HD o SSD conosciuto dal launcher, collegato o no. Si riconosce dal numero di serie del volume, che resta
// uguale su ogni porta USB e con ogni lettera. L'elenco sta su questo PC; una copia viaggia sull'HD della galleria.
type Disco struct {
	Seriale  string    `json:"seriale_volume"`
	Nome     string    `json:"nome"`   // corto e fisso: finisce nei percorsi di Immich
	Titolo   string    `json:"titolo"` // quello che si legge nella pagina: si può cambiare
	Modello  string    `json:"modello,omitempty"`
	Attacco  string    `json:"attacco,omitempty"` // USB, NVMe, SATA...
	FS       string    `json:"fs,omitempty"`
	Totale   int64     `json:"totale"`
	Libero   int64     `json:"libero"`
	Lettera  string    `json:"lettera,omitempty"` // l'ultima che ha avuto
	Dal      time.Time `json:"dal"`
	Visto    time.Time `json:"visto"`
	Noto     bool      `json:"noto"`               // aggiunto dalla persona, oppure è l'HD della galleria
	Ignorato bool      `json:"ignorato,omitempty"` // la persona non vuole usarlo qui
	Galleria bool      `json:"galleria,omitempty"` // ha dentro una galleria
	Raccolta string    `json:"raccolta,omitempty"` // id della raccolta di Immich che mostra le sue foto
	Cartelle []string  `json:"cartelle,omitempty"` // le cartelle che si vedono in galleria
	Tutto    bool      `json:"tutto,omitempty"`    // si vede tutto l'HD, tranne le cartelle escluse (pagina Cartelle)
	Casa     bool      `json:"casa,omitempty"`     // ha la cartella "immich" di questa galleria, con foto del telefono
	Ordine   int       `json:"ordine,omitempty"`   // posto nell'elenco di chi riceve le foto nuove, da 1
}

// Volume: un disco collegato in questo momento. Prima arriva ciò che si sa subito, poi modello e salute.
type Volume struct {
	Radice    string `json:"radice"` // "E:\"
	Seriale   string `json:"seriale"`
	Etichetta string `json:"etichetta"`
	FS        string `json:"fs"`
	Totale    int64  `json:"totale"`
	Libero    int64  `json:"libero"`
	Arrivo    string `json:"-"`
	DettagliDisco
}

// DettagliDisco: ciò che Windows dice del disco fisico.
type DettagliDisco struct {
	Lettera   string `json:"lettera"`
	Numero    int    `json:"numero"`
	Grandezza int64  `json:"grandezza"`
	Modello   string `json:"modello"`
	Tipo      string `json:"tipo"` // SSD, HDD, Unspecified
	Attacco   string `json:"attacco"`
	Avvio     bool   `json:"avvio"` // il disco da cui parte il PC
	Salute    string `json:"salute"`
	Stato     string `json:"stato"`
	Fisica    string `json:"fisica"`
	PNP       string `json:"pnp"`
	Letti     bool   `json:"letti"`
}

func (v Volume) Esterno() bool { return strings.EqualFold(v.Attacco, "USB") && !v.Avvio }

// ---------- nomi ----------

// etichette che non dicono nulla: al loro posto si usano tipo e capienza
var etichetteVuote = insiemeParole("volume|nuovo volume|new volume|disco locale|local disk|untitled|senza nome|no name|elements|my passport|usb|usb drive|usb disk|disco|disk|data|dati|backup")

func insiemeParole(s string) map[string]bool {
	m := map[string]bool{"": true}
	for _, p := range strings.Split(s, "|") {
		m[p] = true
	}
	return m
}

// capienza come sulla scatola: 512 GB, 1 TB, 1,5 TB.
func capienza(n int64) string {
	gb := float64(n) / 1e9
	if gb >= 950 {
		return strings.Replace(strings.TrimSuffix(fmt.Sprintf("%.1f", gb/1000), ".0"), ".", ",", 1) + " TB"
	}
	return fmt.Sprintf("%.0f GB", math.Max(1, math.Round(gb)))
}

func tipoBreve(tipo string) string {
	if strings.EqualFold(tipo, "SSD") {
		return "SSD"
	}
	return "HD"
}

func (v Volume) capienza() string {
	if v.Grandezza > 0 {
		return capienza(v.Grandezza)
	}
	return capienza(v.Totale)
}

func titoloDisco(v Volume) string {
	e := strings.TrimSpace(v.Etichetta)
	if !etichetteVuote[strings.ToLower(e)] {
		return e
	}
	return tipoBreve(v.Tipo) + " da " + v.capienza()
}

// nomeDisco: corto, senza spazi e diverso da quelli già presi.
func nomeDisco(titolo string, presi map[string]bool) string {
	parti := strings.FieldsFunc(nomeFileSicuro(titolo), func(r rune) bool { return r == '-' })
	base := strings.Join(parti, "-")
	base = strings.NewReplacer("-da-", "-", "-gb", "gb", "-tb", "tb").Replace(base)
	if len(base) > 32 {
		base = strings.Trim(base[:32], "-")
	}
	if base == "" {
		base = "disco"
	}
	nome := base
	for i := 2; presi[nome]; i++ {
		nome = fmt.Sprintf("%s-%d", base, i)
	}
	return nome
}

// ---------- registro ----------

func (a *App) fileDischi() string { return a.dirProgetto("dischi.json") }

// caricaDischi legge l'elenco di questo PC; su un PC nuovo parte da quello che viaggia con l'HD.
func (a *App) caricaDischi() {
	var d []Disco
	if err := leggiJSON(a.fileDischi(), &d); err != nil && a.presente {
		_ = leggiJSON(a.p.CG("dischi.json"), &d)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.dischi = map[string]*Disco{}
	for i := range d {
		if d[i].Seriale != "" {
			a.dischi[d[i].Seriale] = &d[i]
		}
	}
}

func (a *App) elencoDischi() []Disco {
	out := make([]Disco, 0, len(a.dischi))
	for _, d := range a.dischi {
		out = append(out, *d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dal.Before(out[j].Dal) })
	return out
}

// salvaDischi scrive l'elenco sul PC; anche sull'HD della galleria solo quando cambia una scelta, per non svegliarlo.
func (a *App) salvaDischi(ancheSullHD bool) {
	a.mu.Lock()
	d := a.elencoDischi()
	hd := ancheSullHD && a.presente && a.cfg != nil
	a.mu.Unlock()
	if err := scriviJSON(a.fileDischi(), d); err != nil {
		avvisof("elenco dei dischi non salvato: %v", err)
	}
	if hd {
		if err := scriviJSON(a.p.CG("dischi.json"), d); err != nil {
			avvisof("elenco dei dischi non salvato sull'HD: %v", err)
		}
	}
}

// segnaDischi aggiorna il registro con i volumi collegati adesso. Restituisce le frasi da scrivere nel diario.
// Un disco mai visto resta "nuovo" finché la persona non sceglie; se se ne va prima, si dimentica.
func (a *App) segnaDischi(volumi []Volume, ora time.Time) []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.dischi == nil {
		a.dischi = map[string]*Disco{}
	}
	var frasi []string
	prima := map[string]bool{}
	for _, v := range a.volumi {
		prima[v.Seriale] = true
	}
	qui := map[string]bool{}
	presi := map[string]bool{}
	for _, d := range a.dischi {
		presi[d.Nome] = true
	}
	inUso := a.serialeInUso()
	for _, v := range volumi {
		if v.Avvio || v.Seriale == "" {
			continue
		}
		qui[v.Seriale] = true
		d := a.dischi[v.Seriale]
		if d == nil {
			if !v.Letti {
				continue // modello e tipo arrivano tra un secondo: servono per dargli un nome sensato
			}
			d = &Disco{Seriale: v.Seriale, Titolo: titoloDisco(v), Dal: ora}
			if v.Seriale == inUso && a.cfg != nil {
				d.Nome, d.Titolo = a.cfg.NomeDisco, titoloGalleria(v, a.cfg.NomeDisco)
			} else {
				d.Nome = nomeDisco(d.Titolo, presi)
			}
			presi[d.Nome] = true
			a.dischi[v.Seriale] = d
		}
		if v.Seriale == inUso {
			d.Noto, d.Ignorato = true, false
			if a.cfg != nil && a.cfg.Seriale == v.Seriale {
				d.Casa = true
				if a.cfg.Raccolta != "" {
					d.Raccolta, d.Tutto = a.cfg.Raccolta, true
				}
			}
		}
		d.Totale, d.Libero, d.FS, d.Lettera, d.Visto = v.Totale, v.Libero, v.FS, v.Radice, ora
		if v.Letti {
			d.Modello, d.Attacco = v.Modello, v.Attacco
		}
		d.Galleria = esiste(filepath.Join(v.Radice, "_cloud-gallery", "config.json"))
		if !prima[v.Seriale] {
			frasi = append(frasi, fmt.Sprintf("disco collegato: %s (%s)", d.Titolo, v.Radice))
		}
	}
	for s := range prima {
		d := a.dischi[s]
		if qui[s] || d == nil {
			continue
		}
		d.Visto = ora
		frasi = append(frasi, "disco scollegato: "+d.Titolo)
		if !d.Noto && !d.Ignorato {
			delete(a.dischi, s)
		}
	}
	a.volumi = volumi
	return frasi
}

func titoloGalleria(v Volume, nome string) string {
	if e := strings.TrimSpace(v.Etichetta); e != "" {
		return e
	}
	return nome
}

// serialeInUso: l'HD della galleria. Va chiamata con a.mu preso.
func (a *App) serialeInUso() string {
	if a.cfg != nil && a.cfg.Seriale != "" {
		return a.cfg.Seriale
	}
	return a.noto.Seriale
}

func (a *App) volume(seriale string) (Volume, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, v := range a.volumi {
		if v.Seriale == seriale {
			return v, true
		}
	}
	return Volume{}, false
}

// ---------- seguire i dischi ----------

const attesaDischi = 3 * time.Second

// seguiDischi guarda ogni pochi secondi se la lista dei dischi è cambiata. Chiede solo a Windows quali lettere ci
// sono: non legge i dischi, che possono restare fermi.
func (a *App) seguiDischi() {
	t := time.NewTicker(attesaDischi)
	defer t.Stop()
	a.guardaDischi(context.Background())
	for {
		select {
		case <-a.fine:
			return
		case <-t.C:
			if a.guardaDischi(context.Background()) {
				a.svegliati()
			}
		}
	}
}

func (a *App) guardaDischi(ctx context.Context) bool {
	defer func() {
		if r := recover(); r != nil {
			erroref("errore inatteso seguendo i dischi: %v", r)
		}
	}()
	orma := a.ormaDischi()
	if orma == a.dischiOrma {
		return false
	}
	a.dischiOrma = orma
	volumi := a.volumiAdesso()
	a.mu.Lock()
	for i := range volumi { // ciò che si sapeva già resta finché Windows non risponde di nuovo
		for _, w := range a.volumi {
			if w.Seriale == volumi[i].Seriale && w.Radice == volumi[i].Radice {
				volumi[i].DettagliDisco = w.DettagliDisco
			}
		}
	}
	a.mu.Unlock()
	frasi := a.segnaDischi(volumi, time.Now())
	if det := a.dettagli(ctx); len(det) > 0 {
		for i := range volumi {
			if d, ok := det[strings.ToUpper(volumi[i].Radice)]; ok {
				d.Letti = true
				volumi[i].DettagliDisco = d
			}
		}
		frasi = append(frasi, a.segnaDischi(volumi, time.Now())...)
	}
	for _, f := range frasi {
		logf("%s", f)
	}
	a.salvaDischi(false)
	return true
}

// svegliati fa fare subito un giro alla sorveglianza, senza aspettare il minuto.
func (a *App) svegliati() {
	select {
	case a.sveglia <- struct{}{}:
	default:
	}
}

// Nelle prove i dischi sono cartelle: CG_DISCHI_FINTI le elenca, separate da ";". Dentro, .finto-disco.json dice
// numero di serie e capienza; con un file .scollegato il finto disco risulta staccato.
func (a *App) dischiFinti() []Volume {
	var out []Volume
	for _, dir := range strings.Split(os.Getenv("CG_DISCHI_FINTI"), ";") {
		dir = strings.TrimSpace(dir)
		if dir == "" || !cartellaEsiste(dir) || esiste(filepath.Join(dir, ".scollegato")) {
			continue
		}
		v := Volume{Radice: dir, FS: "NTFS"}
		if leggiJSON(filepath.Join(dir, ".finto-disco.json"), &v) != nil {
			continue
		}
		v.Radice, v.Letti, v.Attacco, v.Salute, v.Stato, v.Numero = dir, true, "USB", "Healthy", "OK", len(out)+100
		v.Arrivo = v.Etichetta + v.PNP // nelle prove "pnp" cambia a ogni finto collegamento
		out = append(out, v)
	}
	return out
}

func (a *App) inProva() bool { return a.o.Progetto != "" }

func (a *App) ormaDischi() string {
	if a.inProva() {
		return fmt.Sprintf("%+v", a.dischiFinti())
	}
	return ormaDischi()
}

func (a *App) volumiAdesso() []Volume {
	if a.inProva() {
		return a.dischiFinti()
	}
	return elencoVolumi()
}

func (a *App) dettagli(ctx context.Context) map[string]DettagliDisco {
	if a.inProva() {
		return nil
	}
	d, err := dettagliDischi(ctx)
	if err != nil {
		avvisof("non leggo modello e salute dei dischi: %v", err)
	}
	return d
}

// trovaVolume cerca un disco collegato dal numero di serie.
func (a *App) trovaVolume(seriale string) string {
	if a.inProva() && os.Getenv("CG_DISCHI_FINTI") != "" {
		for _, v := range a.dischiFinti() {
			if strings.EqualFold(v.Seriale, seriale) {
				return v.Radice
			}
		}
		return ""
	}
	return trovaVolumePerSeriale(seriale)
}

func (a *App) arrivoDi(radice string) string {
	if a.inProva() {
		for _, v := range a.dischiFinti() {
			if stessoPercorso(v.Radice, radice) {
				return v.Arrivo
			}
		}
		return ""
	}
	return arrivoDisco(radice)
}

// ---------- scelte della persona ----------

func (a *App) cambiaDisco(seriale string, f func(d *Disco) error) error {
	a.mu.Lock()
	d := a.dischi[seriale]
	if d == nil {
		a.mu.Unlock()
		return errors.New("non conosco questo disco: ricollegalo e riprova")
	}
	err := f(d)
	a.ricercaOra = time.Time{}
	a.mu.Unlock()
	if err != nil {
		return err
	}
	a.salvaDischi(true)
	return nil
}

func (a *App) aggiungiDisco(seriale string) error {
	return a.cambiaDisco(seriale, func(d *Disco) error {
		d.Noto, d.Ignorato = true, false
		return nil
	})
}

func (a *App) ignoraDisco(seriale string) error {
	return a.cambiaDisco(seriale, func(d *Disco) error {
		if d.Seriale == a.serialeInUso() {
			return errors.New("è l'HD della galleria: non si può ignorare")
		}
		if len(d.Cartelle) > 0 {
			return errors.New("le sue foto sono in galleria: prima toglile, da Foto in galleria")
		}
		if d.Casa {
			return errors.New("ci sono sopra delle foto del telefono: non si può ignorare")
		}
		d.Noto, d.Ignorato = false, true
		return nil
	})
}

func (a *App) rinominaDisco(seriale, titolo string) error {
	titolo = strings.Join(strings.Fields(titolo), " ")
	if titolo == "" || len([]rune(titolo)) > 40 {
		return errors.New("scrivi un nome, al massimo di 40 lettere")
	}
	return a.cambiaDisco(seriale, func(d *Disco) error {
		for _, x := range a.dischi {
			if x != d && strings.EqualFold(x.Titolo, titolo) {
				return fmt.Errorf("c'è già un disco di nome %q", x.Titolo)
			}
		}
		d.Titolo = titolo
		return nil
	})
}

// dimenticaDisco toglie dall'elenco un disco che non è collegato. Sul disco non cambia nulla.
func (a *App) dimenticaDisco(seriale string) error {
	if _, ok := a.volume(seriale); ok {
		return errors.New("il disco è collegato: staccalo, oppure scegli Ignora")
	}
	a.mu.Lock()
	if seriale == a.serialeInUso() {
		a.mu.Unlock()
		return errors.New("è l'HD della galleria: non si può dimenticare")
	}
	d := a.dischi[seriale]
	if d != nil && (len(d.Cartelle) > 0 || d.Casa || d.Tutto) {
		a.mu.Unlock()
		return errors.New("le sue foto sono in galleria: non si può dimenticare")
	}
	for _, l := range a.lavori {
		if l.Da == seriale || l.A == seriale {
			a.mu.Unlock()
			return errors.New("c'è una copia che lo riguarda: prima toglila dall'elenco, nella pagina Copie")
		}
	}
	delete(a.dischi, seriale)
	a.ricercaOra = time.Time{}
	a.mu.Unlock()
	if d != nil {
		_ = os.Remove(a.dirProgetto("indici", d.Nome+".json.gz"))
	}
	a.salvaDischi(true)
	return nil
}

// ---------- staccare ----------

// sullaStessaUnita: gli altri volumi dello stesso disco fisico. Espellendone uno se ne vanno tutti.
func (a *App) sullaStessaUnita(v Volume) []Volume {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []Volume{v}
	for _, x := range a.volumi {
		if x.Seriale != v.Seriale && x.Letti && v.Letti && x.Numero == v.Numero {
			out = append(out, x)
		}
	}
	return out
}

// staccaDisco espelle un disco solo, lasciando accesa la galleria. Se è l'HD in uso, la salva e la spegne.
func (a *App) staccaDisco(ctx context.Context, seriale string, passo func(string)) error {
	v, ok := a.volume(seriale)
	if !ok {
		return errors.New("il disco non è collegato")
	}
	a.mu.Lock()
	inUso := a.serialeInUso()
	a.mu.Unlock()
	tutti := a.sullaStessaUnita(v)
	via := map[string]bool{}
	for _, x := range tutti {
		via[x.Seriale] = true
	}
	for s := range via {
		if a.fermaLavoro(false, s) {
			passo("Ho fermato la copia: riprende da dov'era quando ricolleghi il disco")
		}
	}
	if !via[inUso] {
		return a.espelliVolumi(ctx, tutti, passo)
	}
	if acceso, _ := statoContenitore(ctx, a.prog.Server()); acceso == "running" && a.presente {
		if s := a.successivo(via); s != "" {
			// un altro HD può continuare: la galleria non si spegne
			if err := a.salvaAnteprime(ctx, passo); err != nil {
				avvisof("anteprime non salvate prima dello stacco: %v", err)
			}
			if err := a.cambiaHD(ctx, s, passo); err != nil {
				return err
			}
			return a.espelliVolumi(ctx, tutti, passo)
		}
	}
	return a.stacca(ctx, passo)
}

// espelliVolumi fa lasciare i volumi a Docker e alla parte Linux di Windows, poi chiede a Windows di espellere il disco.
func (a *App) espelliVolumi(ctx context.Context, volumi []Volume, passo func(string)) error {
	v := volumi[0]
	if !a.inProva() && !v.Esterno() {
		return errors.New("non è un disco USB esterno: si stacca solo a PC spento")
	}
	for _, x := range volumi {
		if d, ok := a.disco(x.Seriale); ok {
			riparti, err := a.lasciaImmich(ctx, d, passo)
			defer riparti()
			if err != nil {
				return err
			}
		}
	}
	passo("Lo faccio lasciare a Docker e alla parte Linux di Windows")
	for _, x := range volumi {
		if nome := a.nomeDi(x.Seriale); nome != "" {
			if err := a.sgancia(ctx, nome, false); err != nil && !errors.Is(err, errVistaAssente) {
				avvisof("%s: %v", nome, err)
			}
		}
		if a.inProva() {
			continue
		}
		if err := a.liberaDisco(ctx, x.Radice[:1]); err != nil {
			a.riprendi(ctx, volumi)
			return err
		}
	}
	if a.inProva() {
		passo("Prova: il disco non viene espulso")
		_ = os.WriteFile(filepath.Join(v.Radice, ".scollegato"), nil, 0o644)
		a.segnaTolti(volumi)
		return nil
	}
	passo("Chiedo a " + nomeSistema() + " di espellerlo")
	if err := espelliDisco(v.Radice, v.PNP); err != nil {
		a.riprendi(ctx, volumi)
		return err
	}
	a.segnaTolti(volumi)
	a.guardaPresto()
	passo("Fatto: ora puoi togliere il cavo")
	return nil
}

// segnaTolti: espulsi adesso. Va detto subito, senza aspettare il prossimo sguardo ai dischi: altrimenti la sorveglianza
// li crederebbe ancora qui e li riaggancerebbe alla galleria.
func (a *App) segnaTolti(volumi []Volume) {
	a.mu.Lock()
	defer a.mu.Unlock()
	via := map[string]bool{}
	for _, v := range volumi {
		via[v.Seriale] = true
		if d := a.dischi[v.Seriale]; d != nil {
			d.Visto = time.Now()
			if !d.Noto && !d.Ignorato {
				delete(a.dischi, v.Seriale)
			}
		}
	}
	var resto []Volume
	for _, v := range a.volumi {
		if !via[v.Seriale] {
			resto = append(resto, v)
		}
	}
	a.volumi = resto
}

// riprendi: Windows ha rifiutato, quindi il disco resta qui e torna com'era.
func (a *App) riprendi(ctx context.Context, volumi []Volume) {
	if a.inProva() {
		return
	}
	for _, x := range volumi {
		rimettiInUbuntu(ctx, x.Radice[:1])
	}
}

func (a *App) nomeDi(seriale string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.dischi[seriale]; d != nil {
		return d.Nome
	}
	return ""
}

func (a *App) titoloDi(seriale string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.dischi[seriale]; d != nil {
		return d.Titolo
	}
	return "il disco"
}

// guardaPresto aspetta che Windows tolga la lettera, così la pagina è già giusta quando l'operazione finisce.
func (a *App) guardaPresto() {
	prima := ormaDischi()
	for i := 0; i < 20 && ormaDischi() == prima; i++ {
		time.Sleep(150 * time.Millisecond)
	}
}

// ---------- per la pagina ----------

type VistaDisco struct {
	Disco
	Collegato bool   `json:"collegato"`
	Radice    string `json:"radice,omitempty"`
	InUso     bool   `json:"inUso"` // l'HD della galleria
	Esterno   bool   `json:"esterno"`
	Nuovo     bool   `json:"nuovo"`
	Salute    string `json:"salute,omitempty"` // buona, da controllare, cattiva

	ElencoDel  *time.Time     `json:"elencoDel,omitempty"`
	File       int            `json:"file"`
	InGalleria *StatoRaccolta `json:"inGalleria,omitempty"`
	Telefono   int            `json:"telefono"` // foto e video arrivati dal telefono che stanno qui
	Problema   string         `json:"problema,omitempty"`
	GemelloDi  string         `json:"gemelloDi,omitempty"` // il nome dell'originale
	Copie      []CopiaSu      `json:"copie,omitempty"`     // dove ha una copia finita
}

type CopiaSu struct {
	Su     string    `json:"su"`
	Quando time.Time `json:"quando"`
}

type VistaDischi struct {
	Dischi   []VistaDisco `json:"dischi"`
	PC       *Volume      `json:"pc,omitempty"`
	Soglia   int64        `json:"soglia"`
	PiuHD    bool         `json:"piuHD"` // questo PC può usare più HD insieme
	Accesa   bool         `json:"accesa"`
	Ordinati []string     `json:"ordinati"` // numeri di serie di chi riceve le foto nuove, in ordine
}

func salutePerPagina(v Volume) string {
	if !v.Letti {
		return ""
	}
	d := &InfoDisco{Salute: v.Salute, Stato: v.Stato}
	switch {
	case strings.EqualFold(v.Fisica, "Unhealthy") || strings.EqualFold(v.Salute, "Unhealthy"):
		return "cattiva"
	case discoDaControllare(d) || strings.EqualFold(v.Fisica, "Warning") || strings.EqualFold(v.Salute, "Warning"):
		return "da controllare"
	}
	return "buona"
}

func (a *App) vistaDischi(ctx context.Context) VistaDischi {
	a.mu.Lock()
	mostrati, acceso := []string{}, a.immich == "acceso"
	nomi := []string{}
	for _, d := range a.dischi {
		nomi = append(nomi, d.Nome)
		if d.Raccolta != "" {
			mostrati = append(mostrati, d.Raccolta)
		}
	}
	a.mu.Unlock()
	var stati map[string]StatoRaccolta
	if acceso && len(mostrati) > 0 {
		stati = a.statiRaccolte(ctx)
	}
	indici := map[string]*Indice{}
	for _, n := range nomi {
		indici[n] = a.indiceDi(n)
	}
	if acceso {
		a.rinfrescaImmich()
	}
	telefono := map[string]int{}
	if im, _ := a.immichInMente(); im != nil {
		for _, x := range im.Asset {
			if strings.HasPrefix(x.P, "/data/") || strings.HasPrefix(x.P, "/mnt/dischi/") {
				if n, _, ok := a.doveSta(x.P); ok {
					telefono[n]++
				}
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	out := VistaDischi{Dischi: []VistaDisco{}, Soglia: a.sogliaLibera(), Accesa: acceso, PiuHD: a.locale != nil && a.locale.Vista == vistaWSL, Ordinati: []string{}}
	for _, d := range a.inOrdine() {
		out.Ordinati = append(out.Ordinati, d.Seriale)
	}
	collegati := map[string]Volume{}
	for _, v := range a.volumi {
		if v.Avvio {
			if out.PC == nil {
				pc := v
				_, pc.Libero, _ = spazioDisco(pc.Radice)
				out.PC = &pc
			}
			continue
		}
		collegati[v.Seriale] = v
	}
	inUso := a.serialeInUso()
	for _, d := range a.elencoDischi() {
		x := VistaDisco{Disco: d, InUso: d.Seriale == inUso, Nuovo: !d.Noto && !d.Ignorato, Telefono: telefono[d.Nome]}
		for _, l := range a.lavori {
			if su := a.dischi[l.A]; l.Da == d.Seriale && su != nil && !l.Ultima.IsZero() && (l.Tipo == tipoCopia || l.Tipo == tipoGemello) {
				x.Copie = append(x.Copie, CopiaSu{Su: su.Titolo, Quando: l.Ultima})
			}
		}
		if o := a.dischi[a.gemelloDi(d.Seriale)]; o != nil {
			x.GemelloDi = o.Titolo
		}
		if idx := indici[d.Nome]; idx != nil {
			x.ElencoDel, x.File = &idx.Creato, len(idx.Voci)
		}
		if s, ok := stati[d.Raccolta]; ok && d.Raccolta != "" {
			x.InGalleria = &s
		}
		if v, ok := collegati[d.Seriale]; ok {
			x.Collegato, x.Radice, x.Esterno, x.Salute = true, v.Radice, v.Esterno(), salutePerPagina(v)
			if g := a.guasti[d.Seriale]; g.vale(v.Arrivo) {
				x.Problema = g.ragione
			}
			if tot, lib, err := spazioDisco(v.Radice); err == nil && tot > 0 && !a.inProva() {
				x.Totale, x.Libero = tot, lib
			}
		}
		out.Dischi = append(out.Dischi, x)
	}
	// prima l'HD della galleria, poi i collegati, poi gli altri
	posto := func(x VistaDisco) int {
		switch {
		case x.InUso:
			return 0
		case x.Nuovo:
			return 1
		case x.Collegato:
			return 2
		case x.Ignorato:
			return 4
		}
		return 3
	}
	sort.SliceStable(out.Dischi, func(i, j int) bool { return posto(out.Dischi[i]) < posto(out.Dischi[j]) })
	return out
}

// nomiChiTiene traduce i programmi che impediscono l'espulsione: una riga per ognuno, "processo|programma|comando".
// "Windows" compare quasi sempre insieme al vero colpevole: si nomina solo se non c'è nessun altro.
func nomiChiTiene(testo string) []string {
	visti := map[string]bool{}
	var out []string
	windows := false
	for _, r := range strings.Split(strings.ReplaceAll(testo, "\r", ""), "\n") {
		c := strings.SplitN(strings.TrimSpace(r), "|", 3)
		if len(c) < 3 {
			continue
		}
		nome := c[1][strings.LastIndexAny(c[1], `\/`)+1:]
		nome = strings.TrimSuffix(strings.TrimSuffix(nome, ".exe"), ".EXE")
		switch {
		case c[0] == "4":
			windows = true
			continue
		case strings.Contains(strings.ToUpper(c[2]), "DFB65C4C-B34F-435D-AFE9-A86218684AA8"):
			nome = "la parte Linux di Windows"
		case strings.EqualFold(nome, "explorer"):
			nome = "Esplora file"
		case strings.EqualFold(nome, "SearchIndexer") || strings.EqualFold(nome, "SearchProtocolHost"):
			nome = "la ricerca di Windows"
		case strings.EqualFold(nome, "MsMpEng"):
			nome = "l'antivirus di Windows"
		}
		if nome != "" && !visti[nome] {
			visti[nome] = true
			out = append(out, nome)
		}
	}
	if len(out) == 0 && windows {
		out = []string{"Windows stesso"}
	}
	return out
}
