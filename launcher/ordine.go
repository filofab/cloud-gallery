package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Ordine: su quale HD vanno le foto nuove. Immich ne conosce uno solo, "/data"; gli altri HD che hanno foto del telefono
// li vede in "/mnt/dischi/<nome>". Nel database ogni foto porta il nome del suo HD, tranne quelle dell'HD in uso, che
// stanno in /data. Quando l'HD in uso cambia si riscrivono solo quei percorsi, a Immich fermo e in una volta sola: è ciò
// che fa Immich stesso quando gli si cambia cartella. Quale HD sia "/data" è scritto nel database, insieme ai percorsi:
// se il PC si spegne a metà, alla prossima accensione si riparte da lì.

const (
	sogliaPredefinita = int64(20e9) // spazio da lasciare libero prima di passare al prossimo
	margineRitorno    = int64(10e9) // in più, per tornare su un HD: altrimenti si andrebbe avanti e indietro
	minimoSpazio      = int64(2e9)  // sotto, su un HD non si scrive più
	attesaAssente     = 75 * time.Second
)

type Candidato struct {
	Seriale        string
	Collegato      bool
	Libero, Soglia int64
}

// scegliHD: il primo dell'elenco che è collegato e ha spazio. Se sono tutti quasi pieni si resta dove si è finché si può,
// poi si va su quello con più posto. Vuoto se non ce n'è nessuno.
func scegliHD(ordine []Candidato, inUso string) string {
	for _, c := range ordine {
		serve := c.Soglia
		if c.Seriale != inUso {
			serve += margineRitorno
		}
		if c.Collegato && c.Libero > serve {
			return c.Seriale
		}
	}
	migliore := Candidato{Libero: minimoSpazio}
	for _, c := range ordine {
		if !c.Collegato || c.Libero <= minimoSpazio {
			continue
		}
		if c.Seriale == inUso {
			return inUso
		}
		if c.Libero > migliore.Libero {
			migliore = c
		}
	}
	return migliore.Seriale
}

// inOrdine: i dischi che ricevono le foto nuove, dal primo. L'HD in uso c'è sempre, anche se nessuno ha scelto un ordine.
// Va chiamata con a.mu preso.
func (a *App) inOrdine() []Disco {
	var d []Disco
	inUso := a.serialeInUso()
	for _, x := range a.elencoDischi() {
		if x.Ordine > 0 || x.Seriale == inUso {
			d = append(d, x)
		}
	}
	sort.SliceStable(d, func(i, j int) bool {
		a, b := d[i].Ordine, d[j].Ordine
		if a == 0 || b == 0 {
			return a == 0 && b != 0 // l'HD in uso senza un posto viene prima
		}
		return a < b
	})
	return d
}

func (a *App) candidati() (c []Candidato, inUso string) {
	a.mu.Lock()
	ordine := a.inOrdine()
	inUso = a.serialeInUso()
	soglia := a.sogliaLibera()
	collegati := map[string]string{}
	for _, v := range a.volumi {
		if v.Seriale == inUso || !a.guasti[v.Seriale].vale(v.Arrivo) {
			collegati[v.Seriale] = v.Radice
		}
	}
	a.mu.Unlock()
	for _, d := range ordine {
		x := Candidato{Seriale: d.Seriale, Soglia: soglia}
		if r, ok := collegati[d.Seriale]; ok {
			x.Collegato, x.Libero = true, a.liberoAdesso(d.Seriale, r)
		}
		c = append(c, x)
	}
	return c, inUso
}

// guasto: su questo HD il cambio non è riuscito. Non si riprova subito, altrimenti la galleria si fermerebbe di continuo:
// tra un'ora, quando lo si ricollega o quando si salva di nuovo l'ordine.
type guasto struct {
	quando  time.Time
	arrivo  string
	ragione string
}

func (g guasto) vale(arrivo string) bool {
	return !g.quando.IsZero() && time.Since(g.quando) < time.Hour && g.arrivo == arrivo
}

// provaCambio passa a un altro HD di propria iniziativa e, se non riesce, se lo ricorda.
func (a *App) provaCambio(ctx context.Context, seriale string, passo func(string)) error {
	v, _ := a.volume(seriale)
	err := a.cambiaHD(ctx, seriale, passo)
	a.mu.Lock()
	defer a.mu.Unlock()
	if err == nil {
		delete(a.guasti, seriale)
		return nil
	}
	if a.guasti == nil {
		a.guasti = map[string]guasto{}
	}
	a.guasti[seriale] = guasto{quando: time.Now(), arrivo: v.Arrivo, ragione: err.Error()}
	return err
}

// liberoAdesso: nelle prove lo spazio è quello scritto nel finto disco.
func (a *App) liberoAdesso(seriale, radice string) int64 {
	if a.inProva() {
		for _, v := range a.dischiFinti() {
			if v.Seriale == seriale {
				return v.Libero
			}
		}
	}
	_, l, err := spazioDisco(radice)
	if err != nil {
		return 0
	}
	return l
}

func (a *App) sogliaLibera() int64 {
	if a.cfg != nil && a.cfg.Soglia > 0 {
		return a.cfg.Soglia
	}
	return sogliaPredefinita
}

// ---------- i percorsi nel database ----------

var nomeSicuro = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,40}$`)

// colonne di Immich che contengono percorsi delle foto del telefono (anteprime e volti stanno sul PC e non cambiano)
var colonnePercorsi = [][2]string{{"asset", `"originalPath"`}, {"asset_file", "path"}, {"asset_upload", "path"},
	{"asset_upload", `"sidecarPath"`}, {"move_history", `"oldPath"`}, {"move_history", `"newPath"`}}

// sqlCambio porta i percorsi da un HD in uso a un altro, e scrive quale HD è "/data". O tutto o niente.
func sqlCambio(da, a string) (string, error) {
	if !nomeSicuro.MatchString(da) || !nomeSicuro.MatchString(a) || da == a {
		return "", fmt.Errorf("nomi di HD non validi: %q, %q", da, a)
	}
	var b strings.Builder
	b.WriteString("BEGIN;\n")
	for _, c := range colonnePercorsi {
		fmt.Fprintf(&b, "UPDATE %[1]s SET %[2]s = '/mnt/dischi/%[3]s' || substr(%[2]s, 6) WHERE starts_with(%[2]s, '/data/library/') OR starts_with(%[2]s, '/data/upload/');\n", c[0], c[1], da)
		fmt.Fprintf(&b, "UPDATE %[1]s SET %[2]s = '/data' || substr(%[2]s, %[4]d) WHERE starts_with(%[2]s, '/mnt/dischi/%[3]s/');\n", c[0], c[1], a, len("/mnt/dischi/"+a)+1)
	}
	b.WriteString(sqlSegna(a))
	b.WriteString("COMMIT;\n")
	return b.String(), nil
}

func sqlSegna(nome string) string {
	return fmt.Sprintf("INSERT INTO system_metadata (key, value) VALUES ('cloud-gallery', '{\"hd\": \"%s\"}') ON CONFLICT (key) DO UPDATE SET value = excluded.value;\n", nome)
}

// hdNelDatabase: l'HD che per il database è "/data". Vuoto se non è ancora scritto.
func (a *App) hdNelDatabase(ctx context.Context) (string, error) {
	r, err := a.psql(ctx, `select value->>'hd' from system_metadata where key = 'cloud-gallery'`)
	if err != nil || len(r) == 0 {
		return "", err
	}
	return r[0][0], nil
}

// segnaSeManca scrive nel database quale HD è in uso adesso. Va fatto prima di poterne usare un altro: senza, i percorsi
// delle foto già arrivate verrebbero attribuiti all'HD sbagliato.
func (a *App) segnaSeManca(ctx context.Context) error {
	scritto, err := a.hdNelDatabase(ctx)
	if err != nil || scritto != "" {
		return err
	}
	if !nomeSicuro.MatchString(a.cfg.NomeDisco) {
		return fmt.Errorf("il nome dell'HD %q non va bene per una galleria su più HD", a.cfg.NomeDisco)
	}
	_, err = a.psql(ctx, sqlSegna(a.cfg.NomeDisco))
	return err
}

// allineaPercorsi: prima di accendere Immich, "/data" nel database deve essere l'HD che si sta per usare.
func (a *App) allineaPercorsi(ctx context.Context, passo func(string)) error {
	c, err := a.psql(ctx, `select count(*) from information_schema.tables where table_schema='public' and table_name='system_metadata'`)
	if err != nil || len(c) != 1 || c[0][0] == "0" {
		return err // Immich nuovo: le tabelle nascono alla prima accensione
	}
	scritto, err := a.hdNelDatabase(ctx)
	if err != nil {
		return err
	}
	nome := a.cfg.NomeDisco
	if scritto == nome {
		return nil
	}
	if !nomeSicuro.MatchString(nome) {
		if scritto == "" {
			return nil // un nome così può avere un HD solo
		}
		return fmt.Errorf("il nome dell'HD %q non va bene per una galleria su più HD", nome)
	}
	if scritto == "" {
		_, err := a.psql(ctx, sqlSegna(nome))
		return err
	}
	if _, err := a.compose(ctx, 5*time.Minute, "stop", "immich-server"); err != nil {
		return err
	}
	sql, err := sqlCambio(scritto, nome)
	if err != nil {
		return err
	}
	passo("Scrivo nel database che le foto nuove vanno su questo HD")
	if _, err := a.psql(ctx, sql); err != nil {
		return fmt.Errorf("non riesco a cambiare HD nel database: %v", err)
	}
	if err := a.controllaPercorsi(ctx); err != nil {
		if indietro, e := sqlCambio(nome, scritto); e == nil {
			if _, e := a.psql(ctx, indietro); e != nil {
				erroref("non riesco a tornare indietro nel database: %v", e)
			}
		}
		return err
	}
	logf("le foto nuove passano da %s a %s", scritto, nome)
	return nil
}

// controllaPercorsi: un campione delle foto che per il database stanno sull'HD in uso deve esserci davvero.
func (a *App) controllaPercorsi(ctx context.Context) error {
	r, err := a.psql(ctx, `select "originalPath" from asset where starts_with("originalPath", '/data/library/') and "deletedAt" is null order by random() limit 100`)
	if err != nil || len(r) == 0 {
		return err
	}
	mancano := 0
	for _, x := range r {
		if !esiste(filepath.Join(a.p.Destinazione(a.cfg), filepath.FromSlash(strings.TrimPrefix(x[0], "/data/")))) {
			mancano++
		}
	}
	if mancano*5 > len(r) { // qualche file spostato a mano si perdona, un HD sbagliato no
		return fmt.Errorf("su questo HD non trovo %d foto su %d di quelle che dovrebbero esserci: non cambio nulla", mancano, len(r))
	}
	return nil
}

// ---------- preparare un HD ----------

// preparaPerRicevere crea su un HD la cartella delle foto del telefono e una copia delle impostazioni della galleria,
// così anche da solo può accenderla su un altro PC. Non tocca i file che ci sono già.
func (a *App) preparaPerRicevere(d Disco, v Volume) error {
	if fs := strings.ToUpper(v.FS); fs == "FAT32" || fs == "FAT" {
		return fmt.Errorf("%s è formattato in FAT32, che non accetta file sopra i 4 GB: per i video non va bene", d.Titolo)
	}
	if !nomeSicuro.MatchString(d.Nome) || (a.cfg != nil && !nomeSicuro.MatchString(a.cfg.NomeDisco)) {
		return errors.New("il nome interno di uno dei due HD non va bene per usarli insieme")
	}
	cg := filepath.Join(v.Radice, "_cloud-gallery")
	casa := filepath.Join(v.Radice, "immich")
	var sua Config
	if leggiJSON(filepath.Join(cg, "config.json"), &sua) == nil {
		if a.cfg == nil || (sua.Galleria != "" && sua.Galleria == a.cfg.Galleria) {
			return nil // già preparato per questa galleria
		}
		return fmt.Errorf("su %s c'è già un'altra galleria: non le mescolo", d.Titolo)
	}
	if a.cfg == nil || a.segreti == nil || a.macchina == nil {
		return errors.New("prima serve l'HD da cui è partita la galleria")
	}
	for _, c := range []string{"library", "upload"} {
		if voci, err := os.ReadDir(filepath.Join(casa, c)); err == nil && len(voci) > 0 {
			return fmt.Errorf("su %s c'è già una cartella immich con dentro altre foto: rinominala, poi riprova", d.Titolo)
		}
	}
	for _, c := range cartelleCasa {
		dir := filepath.Join(casa, c)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return fmt.Errorf("non riesco a scrivere su %s: %v", d.Titolo, err)
		}
		if f := filepath.Join(dir, ".immich"); !esiste(f) {
			if err := os.WriteFile(f, nil, 0o644); err != nil {
				return fmt.Errorf("non riesco a scrivere su %s: %v", d.Titolo, err)
			}
		}
	}
	c := *a.cfg
	c.NomeDisco, c.Seriale, c.Destinazione, c.Escluse, c.Raccolta = d.Nome, d.Seriale, "immich", nil, ""
	m := *a.macchina
	if err := scriviJSON(filepath.Join(cg, ".segreti.json"), a.segreti); err != nil {
		return err
	}
	if err := scriviJSON(filepath.Join(cg, "macchine", m.ID+".json"), m); err != nil {
		return err
	}
	if err := scriviJSON(filepath.Join(cg, "config.json"), c); err != nil { // per ultimo: senza, l'HD non risulta preparato
		return err
	}
	nascondiFile(filepath.Join(cg, ".segreti.json"))
	nascondiFile(cg)
	logf("%s è pronto a ricevere le foto nuove", d.Titolo)
	return nil
}

// assicuraGalleria dà alla galleria un nome suo, uguale su tutti i suoi HD.
func (a *App) assicuraGalleria() error {
	if a.cfg.Galleria != "" {
		return nil
	}
	a.mu.Lock()
	a.cfg.Galleria = casuale(8)
	c := *a.cfg
	a.mu.Unlock()
	return scriviJSON(a.p.CG("config.json"), c)
}

// impostaOrdine salva la scelta della persona: in che ordine riempire gli HD, e quanto spazio lasciare.
func (a *App) impostaOrdine(ctx context.Context, seriali []string, soglia int64) error {
	if soglia < 5e9 || soglia > 500e9 {
		return errors.New("lo spazio da lasciare libero deve stare tra 5 e 500 GB")
	}
	if !a.conVista() && len(seriali) > 1 {
		return errors.New("su questo PC non è ancora possibile usare più HD insieme")
	}
	if a.cfg == nil || !a.pingImmich(ctx) {
		return errors.New("la galleria è spenta: accendila prima")
	}
	if err := a.assicuraGalleria(); err != nil {
		return err
	}
	if err := a.segnaSeManca(ctx); err != nil {
		return err
	}
	a.mu.Lock()
	inUso := a.serialeInUso()
	visti := map[string]bool{}
	for _, s := range seriali {
		d := a.dischi[s]
		if d == nil || visti[s] {
			a.mu.Unlock()
			return errors.New("elenco dei dischi non valido")
		}
		if a.gemelloDi(s) != "" {
			a.mu.Unlock()
			return fmt.Errorf("%s è la copia di un altro disco: lascialo com'è", d.Titolo)
		}
		visti[s] = true
	}
	dentro := visti[inUso]
	a.mu.Unlock()
	if len(seriali) == 0 {
		return errors.New("almeno un HD deve ricevere le foto")
	}
	if !dentro {
		if _, ok := a.primoPronto(seriali); !ok {
			return errors.New("l'HD in uso si può togliere solo se un altro dell'elenco è collegato")
		}
	}
	for _, s := range seriali {
		d, _ := a.disco(s)
		if v, ok := a.volume(s); ok && s != inUso {
			if err := a.preparaPerRicevere(d, v); err != nil {
				return err
			}
		} else if !ok && !d.Casa {
			return fmt.Errorf("per la prima volta %s va collegato", d.Titolo)
		}
	}
	a.mu.Lock()
	for _, d := range a.dischi {
		d.Ordine = 0
	}
	for i, s := range seriali {
		d := a.dischi[s]
		d.Ordine, d.Noto, d.Ignorato = i+1, true, false
		if !d.Casa {
			d.Casa = true
			delete(a.agganciati, d.Nome) // va riagganciato: ora Immich ci scrive
		}
	}
	a.cfg.Soglia = soglia
	a.guasti = nil
	c := *a.cfg
	a.ricercaOra = time.Time{}
	a.composeVisto = false
	a.mu.Unlock()
	if a.presente {
		if err := scriviJSON(a.p.CG("config.json"), c); err != nil {
			return err
		}
	}
	a.salvaDischi(true)
	a.svegliati()
	return nil
}

func (a *App) primoPronto(seriali []string) (string, bool) {
	for _, s := range seriali {
		if _, ok := a.volume(s); ok {
			return s, true
		}
	}
	return "", false
}

// ---------- cambiare HD ----------

// inArrivo: foto appena ricevute che Immich non ha ancora messo a posto. Il cambio aspetta che finisca.
func (a *App) inArrivo(ctx context.Context) int {
	r, err := a.psql(ctx, `select (select count(*) from asset where "libraryId" is null and "deletedAt" is null and starts_with("originalPath", '/data/upload/'))
 + (select count(*) from asset a where "libraryId" is null and "deletedAt" is null and visibility <> 'hidden' and "createdAt" > now() - interval '1 hour'
 and not exists (select 1 from asset_file f where f."assetId" = a.id and f.type = 'preview'))`)
	if err != nil || len(r) != 1 {
		return 0
	}
	n, _ := strconv.Atoi(r[0][0])
	return n
}

func (a *App) aspettaArrivi(ctx context.Context, limite time.Duration, passo func(string)) {
	fine := time.Now().Add(limite)
	detto := false
	for time.Now().Before(fine) {
		n := a.inArrivo(ctx)
		if n == 0 {
			return
		}
		if !detto {
			detto = true
			passo(fmt.Sprintf("Aspetto che Immich metta a posto le ultime %d foto arrivate", n))
		}
		if !aspetta(ctx, 2*time.Second) {
			return
		}
	}
	avvisof("cambio HD con delle foto ancora da sistemare: si completano quando il loro HD è collegato")
}

// cambiaHD: da qui le foto nuove vanno su un altro HD. La galleria si ferma qualche secondo. Se qualcosa va storto torna
// all'HD di prima.
func (a *App) cambiaHD(ctx context.Context, seriale string, passo func(string)) error {
	d, ok := a.disco(seriale)
	v, collegato := a.volume(seriale)
	if !ok || !collegato {
		return errors.New("il disco non è collegato")
	}
	a.mu.Lock()
	vecchia, presente, giaLui := a.p.Radice, a.presente && a.cfg != nil, a.presente && seriale == a.serialeInUso()
	a.mu.Unlock()
	if giaLui {
		return nil
	}
	if err := a.preparaPerRicevere(d, v); err != nil {
		return err
	}
	passo("Le foto nuove passano su " + d.Titolo)
	acceso, _ := statoContenitore(ctx, a.prog.Database())
	if presente && acceso == "running" {
		a.aspettaArrivi(ctx, time.Minute, passo)
		a.impostaImmich("in arresto")
		if _, err := a.compose(ctx, 5*time.Minute, "stop", "immich-server"); err != nil {
			return err
		}
		if err := a.segnaSeManca(ctx); err != nil {
			return err
		}
		if _, err := a.copiaDatabase(ctx, "prima di cambiare HD", false, passo); err != nil {
			return err
		}
		if err := copiaCartella(filepath.Join(a.p.Destinazione(a.cfg), "profile"), filepath.Join(v.Radice, "immich", "profile")); err != nil {
			avvisof("immagini degli account non copiate: %v", err)
		}
	}
	a.collegaDisco(v.Radice)
	err := a.accendi(ctx, passo)
	if err == nil {
		if _, e := a.copiaDatabase(ctx, "primo uso di questo HD", false, passo); e != nil {
			avvisof("copia del database su %s rimandata: %v", d.Titolo, e)
		}
		return nil
	}
	if presente && cartellaEsiste(vecchia) {
		passo("Qualcosa non va: torno all'HD di prima")
		a.collegaDisco(vecchia)
		if e := a.accendi(ctx, passo); e != nil {
			return fmt.Errorf("%v. E non riesco a tornare all'HD di prima: %v", err, e)
		}
	}
	return err
}

// copiaCartella copia i file che mancano. Serve per le immagini degli account: poche e piccole.
func copiaCartella(da, a string) error {
	return filepath.WalkDir(da, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return err
		}
		rel, err := filepath.Rel(da, p)
		if err != nil {
			return err
		}
		dst := filepath.Join(a, rel)
		if x, e := os.Stat(dst); e == nil {
			if y, e := d.Info(); e == nil && x.Size() == y.Size() {
				return nil
			}
		}
		return copiaFile(p, dst)
	})
}

// seguiOrdine passa al prossimo HD quando quello in uso è pieno, e torna al primo quando ricompare. Vero se ha iniziato.
func (a *App) seguiOrdine(ctx context.Context) bool {
	c, inUso := a.candidati()
	if len(c) < 2 {
		return false
	}
	scelto := scegliHD(c, inUso)
	if scelto == "" || scelto == inUso {
		return false
	}
	urgente := false
	for _, x := range c {
		urgente = urgente || (x.Seriale == inUso && x.Libero < x.Soglia/4)
	}
	if !urgente {
		imp, err := a.leggiImpronta(ctx)
		if err != nil || time.Since(quandoCambiato(imp.Ultima)) < a.quiete() || a.inArrivo(ctx) > 0 {
			reg.cambio("tra poco le foto nuove passano su " + a.titoloDi(scelto) + ": aspetto che il telefono finisca")
			return false
		}
	}
	return a.esegui("Cambio HD per le foto nuove", func(ctx context.Context, passo func(string)) error {
		return a.provaCambio(ctx, scelto, passo)
	}) == nil
}

func (a *App) quiete() time.Duration {
	if a.inProva() {
		if n, err := strconv.Atoi(os.Getenv("CG_QUIETE")); err == nil {
			return time.Duration(n) * time.Second
		}
	}
	return 2 * time.Minute
}

// riserva: l'HD della galleria non c'è, ma un altro dell'elenco sì. Si aspetta un po', perché all'accensione del PC gli
// HD compaiono uno alla volta e un cavo può essere stato solo spostato.
func (a *App) riserva(ctx context.Context) bool {
	a.mu.Lock()
	if a.assenteDal.IsZero() {
		a.assenteDal = time.Now()
	}
	dal, staccato, fermato := a.assenteDal, a.locale.Staccato, a.locale.FermatoAMano
	a.mu.Unlock()
	attesa := attesaAssente
	if a.inProva() {
		attesa = 5 * time.Second
	}
	if staccato || fermato || time.Since(dal) < attesa {
		return false
	}
	c, inUso := a.candidati()
	scelto := scegliHD(c, inUso)
	if scelto == "" || scelto == inUso {
		return false
	}
	if d, ok := a.disco(scelto); !ok || !d.Casa {
		return false
	}
	reg.cambio("l'HD in uso non c'è: continuo con " + a.titoloDi(scelto))
	return a.esegui("Continuo con un altro HD", func(ctx context.Context, passo func(string)) error {
		return a.provaCambio(ctx, scelto, passo)
	}) == nil
}

// successivo: chi può continuare se si stacca l'HD in uso.
func (a *App) successivo(via map[string]bool) string {
	c, inUso := a.candidati()
	for i := range c {
		if via[c[i].Seriale] {
			c[i].Collegato = false
		}
	}
	if s := scegliHD(c, inUso); s != inUso {
		return s
	}
	return ""
}
