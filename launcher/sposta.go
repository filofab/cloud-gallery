package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Spostare: prima si copia e si rilegge tutto, poi la galleria passa ai file nuovi scrivendo il loro percorso nel
// database, così volti, nomi, album e preferiti restano. Gli originali non si toccano: si tolgono solo quando la persona
// lo conferma, uno per uno e solo se la galleria non li usa più.

// ---------- foto del telefono di certi anni ----------

type AnnoTelefono struct {
	Anno string `json:"anno"`
	File int    `json:"file"`
	Byte int64  `json:"byte"`
}

// annoDi: "immich/library/<account>/<anno>/..." → l'anno.
func annoDi(rel string) string {
	p := strings.Split(rel, "/")
	for i := range p {
		if p[i] == "library" && i+3 < len(p) && len(p[i+2]) == 4 {
			return p[i+2]
		}
	}
	return ""
}

func (a *App) anniTelefono(ctx context.Context, seriale string) ([]AnnoTelefono, error) {
	d, ok := a.disco(seriale)
	if !ok {
		return nil, errors.New("non conosco questo disco")
	}
	im, err := a.leggiImmich(ctx)
	if err != nil {
		return nil, err
	}
	m := map[string]*AnnoTelefono{}
	for _, x := range im.Asset {
		if strings.HasPrefix(x.P, "/mnt/archivi/") {
			continue
		}
		disco, rel, ok := a.doveSta(x.P)
		if !ok || disco != d.Nome {
			continue
		}
		if anno := annoDi(rel); anno != "" {
			if m[anno] == nil {
				m[anno] = &AnnoTelefono{Anno: anno}
			}
			m[anno].File++
			m[anno].Byte += x.B
		}
	}
	out := []AnnoTelefono{}
	for _, x := range m {
		out = append(out, *x)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Anno > out[j].Anno })
	return out, nil
}

// pezziTelefono: le foto e i video di quegli anni, con l'impronta di quando sono arrivati e i file accanto (.xmp).
func (a *App) pezziTelefono(ctx context.Context, l *Lavoro, da Volume) ([]pezzo, error) {
	d, _ := a.disco(l.Da)
	casa := a.casaDi(l.A)
	anni := map[string]bool{}
	for _, x := range l.Anni {
		anni[x] = true
	}
	r, err := a.psql(ctx, `select a.id::text, a."originalPath", encode(a.checksum, 'hex') from asset a where a."libraryId" is null and a."deletedAt" is null
 union all select 's:' || f.id::text, f.path, '' from asset_file f join asset a on a.id = f."assetId" where f.type = 'sidecar' and a."libraryId" is null and a."deletedAt" is null`)
	if err != nil {
		return nil, fmt.Errorf("serve la galleria accesa: %v", err)
	}
	var out []pezzo
	for _, x := range r {
		if len(x) < 3 {
			continue
		}
		disco, rel, ok := a.doveSta(x[1])
		if !ok || disco != d.Nome || !anni[annoDi(rel)] {
			continue
		}
		src := filepath.Join(da.Radice, filepath.FromSlash(rel))
		p := pezzo{rel: rel, src: src, atteso: x[2], asset: x[0], dst: casa + "/" + rel[strings.Index(rel, "library/"):]}
		if st, err := os.Stat(src); err == nil {
			p.byte, p.mod = st.Size(), st.ModTime().Unix()
		}
		out = append(out, p)
	}
	return out, nil
}

// casaDi: la cartella delle foto del telefono su un disco. Sull'HD in uso la persona può averne scelta un'altra.
func (a *App) casaDi(seriale string) string {
	a.mu.Lock()
	inUso := seriale == a.serialeInUso() && a.cfg != nil
	a.mu.Unlock()
	if inUso {
		if d := a.destRelativa(); d != "" {
			return d
		}
	}
	return "immich"
}

// percorsoImmich: come Immich chiama una foto del telefono che sta su un disco. È il contrario di doveSta.
func (a *App) percorsoImmich(d Disco, rel string) string {
	i := strings.Index(rel, "library/")
	if i < 0 {
		return ""
	}
	a.mu.Lock()
	inUso := d.Seriale == a.serialeInUso() && a.cfg != nil
	a.mu.Unlock()
	if inUso {
		return "/data/" + rel[i:]
	}
	return "/mnt/dischi/" + d.Nome + "/" + rel[i:]
}

// ---------- prima di cominciare ----------

func (a *App) controllaSpostamento(ctx context.Context, l *Lavoro) error {
	if l.Tipo != tipoSpostaT && l.Tipo != tipoSpostaC {
		return nil
	}
	if !a.presente || a.cfg == nil || !a.pingImmich(ctx) {
		return errors.New("per spostare serve la galleria accesa")
	}
	if !a.conVista() {
		return errors.New("su questo PC non è ancora possibile")
	}
	l.Auto = false
	da, _ := a.disco(l.Da)
	su, _ := a.disco(l.A)
	a.mu.Lock()
	for _, x := range a.lavori {
		if x.Tipo == tipoGemello && x.A == l.A {
			a.mu.Unlock()
			return fmt.Errorf("%s è la copia di un altro disco: lascialo com'è", su.Titolo)
		}
		if x.Tipo == l.Tipo && x.Da == l.Da && x.InCorso {
			a.mu.Unlock()
			return errors.New("c'è già uno spostamento da finire da questo disco")
		}
	}
	a.mu.Unlock()
	v, ok := a.volume(l.A)
	if !ok {
		return errors.New("il disco di arrivo non è collegato")
	}
	if l.Tipo == tipoSpostaT {
		return a.preparaPerRicevere(su, v)
	}
	for _, c := range l.Cartelle {
		primo, _, _ := strings.Cut(strings.ToLower(c), "/")
		if primo == "immich" || primo == "_cloud-gallery" || cartelleSistema[primo] {
			return fmt.Errorf("la cartella %s è della galleria: per le foto del telefono scegli gli anni", c)
		}
		if voci, err := os.ReadDir(filepath.Join(v.Radice, filepath.FromSlash(c))); err == nil && len(voci) > 0 {
			return fmt.Errorf("su %s c'è già una cartella %s con dentro qualcosa: rinominala, poi riprova", su.Titolo, c)
		}
		if !da.Tutto {
			for _, m := range da.Cartelle {
				if strings.HasPrefix(m, c+"/") || (strings.HasPrefix(c, m+"/") && c != m) {
					return fmt.Errorf("in galleria si vede %s: sposta quella cartella intera", m)
				}
			}
		}
	}
	return nil
}

func (a *App) preparaSpostamento(ctx context.Context, l *Lavoro, su Volume) error {
	d, ok := a.disco(l.A)
	if !ok {
		return errors.New("non conosco il disco di arrivo")
	}
	if l.Tipo == tipoSpostaT {
		if err := a.preparaPerRicevere(d, su); err != nil {
			return err
		}
		if !d.Casa {
			if err := a.cambiaDisco(l.A, func(x *Disco) error {
				x.Casa, x.Noto, x.Ignorato = true, true, false
				delete(a.agganciati, x.Nome) // ora serve anche la sua cartella immich
				a.composeVisto = false
				return nil
			}); err != nil {
				return err
			}
			d.Casa = true
		}
	}
	a.mu.Lock()
	inUso := l.A == a.serialeInUso()
	a.mu.Unlock()
	if inUso {
		return nil
	}
	_, err := a.agganciaMostrato(ctx, d, su)
	return err
}

// ---------- passare ai file nuovi ----------

func sqlTesto(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// psqlIngresso esegue un comando lungo, passandolo come file: sulla riga di comando non ci starebbe.
func (a *App) psqlIngresso(ctx context.Context, sql string) ([]string, error) {
	var out strings.Builder
	err := flussoDocker(ctx, strings.NewReader(sql), &out, "exec", "-i", a.prog.Database(), "psql", "-U", "postgres", "-d", "immich",
		"-v", "ON_ERROR_STOP=1", "-qAt", "-f", "-")
	if err != nil {
		return nil, err
	}
	var r []string
	for _, x := range strings.Split(strings.ReplaceAll(out.String(), "\r", ""), "\n") {
		if x = strings.TrimSpace(x); x != "" {
			r = append(r, x)
		}
	}
	return r, nil
}

// immichLegge: dal contenitore di Immich si leggono davvero questi file?
func (a *App) immichLegge(ctx context.Context, percorsi []string) error {
	if len(percorsi) == 0 {
		return nil
	}
	arg := append([]string{"exec", a.prog.Server(), "sh", "-c", `for p in "$@"; do head -c 1 "$p" >/dev/null 2>&1 || { [ -f "$p" ] && [ ! -s "$p" ]; } || { echo "$p"; exit 1; }; done`, "x"}, percorsi...)
	if out, err := eseguiDocker(ctx, 2*time.Minute, arg...); err != nil {
		return fmt.Errorf("la galleria non legge i file nuovi (%s): non cambio nulla", strings.TrimSpace(out))
	}
	return nil
}

func campione(tutti []string, n int) []string {
	if len(tutti) <= n {
		return tutti
	}
	var out []string
	for i := 0; i < n; i++ {
		out = append(out, tutti[i*len(tutti)/n])
	}
	return out
}

type passaggio struct{ rel, id, vecchio, nuovo string }

func (a *App) concludiSpostamento(ctx context.Context, l *Lavoro, fatti map[string]VoceCopia) error {
	if !a.pingImmich(ctx) {
		return errors.New("la galleria è spenta: accendila e riprendi lo spostamento")
	}
	da, _ := a.disco(l.Da)
	su, _ := a.disco(l.A)
	if l.Tipo == tipoSpostaC {
		return a.concludiCartelle(ctx, l, da, su, fatti)
	}
	var tutti []passaggio
	for rel, v := range fatti {
		if v.I != "" && !v.S {
			tutti = append(tutti, passaggio{rel, v.I, a.percorsoImmich(da, rel), a.percorsoImmich(su, v.D)})
		}
	}
	return a.passaAiNuovi(ctx, l, tutti, fatti, func(p passaggio) string { return "" })
}

// passaAiNuovi scrive nel database i percorsi nuovi, a gruppi. Se intanto Immich ha spostato o cancellato una foto, quella
// si lascia stare. extra: altro da cambiare per ogni foto.
func (a *App) passaAiNuovi(ctx context.Context, l *Lavoro, tutti []passaggio, fatti map[string]VoceCopia, extra func(passaggio) string) error {
	var nuovi []string
	for _, p := range tutti {
		if p.vecchio == "" || p.nuovo == "" {
			return errors.New("un percorso non torna: non cambio nulla")
		}
		nuovi = append(nuovi, p.nuovo)
	}
	if err := a.immichLegge(ctx, campione(nuovi, 40)); err != nil {
		return err
	}
	passati := 0
	for i := 0; i < len(tutti); i += 400 {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		gruppo := tutti[i:min(i+400, len(tutti))]
		perID := map[string]passaggio{}
		var b strings.Builder
		b.WriteString("BEGIN;\n")
		for _, p := range gruppo {
			perID[p.id] = p
			if id, sidecar := strings.CutPrefix(p.id, "s:"); sidecar {
				if !idValido(id) {
					continue
				}
				fmt.Fprintf(&b, "UPDATE asset_file SET path = %s WHERE id = '%s' AND path = %s RETURNING 's:' || id::text;\n", sqlTesto(p.nuovo), id, sqlTesto(p.vecchio))
				continue
			}
			if !idValido(p.id) {
				continue
			}
			fmt.Fprintf(&b, "UPDATE asset SET \"originalPath\" = %s%s WHERE id = '%s' AND \"originalPath\" = %s RETURNING id::text;\n", sqlTesto(p.nuovo), extra(p), p.id, sqlTesto(p.vecchio))
		}
		b.WriteString("COMMIT;\n")
		r, err := a.psqlIngresso(ctx, b.String())
		if err != nil {
			return fmt.Errorf("il database non accetta i percorsi nuovi: %v. Le foto restano dove sono", err)
		}
		for _, id := range r {
			if p, ok := perID[id]; ok {
				v := fatti[p.rel]
				v.S = true
				fatti[p.rel] = v
				passati++
			}
		}
	}
	a.mu.Lock()
	l.Liberabili, l.LiberaByte = 0, 0
	for _, v := range fatti {
		if v.S && !v.L {
			l.Liberabili++
			l.LiberaByte += v.B
		}
	}
	a.immichDati, a.ricercaOra = nil, time.Time{}
	a.mu.Unlock()
	logf("spostamento: la galleria usa %d file nuovi su %d", passati, len(tutti))
	return nil
}

// ---------- cartelle con vecchie foto ----------

// concludiCartelle: le foto passano dalla raccolta di un disco a quella dell'altro. L'ordine conta: prima cambiano le
// foto, poi la raccolta di partenza smette di guardare quella cartella. Al contrario Immich le crederebbe sparite.
func (a *App) concludiCartelle(ctx context.Context, l *Lavoro, da, su Disco, fatti map[string]VoceCopia) error {
	segnaTutti := func() {
		a.mu.Lock()
		l.Liberabili, l.LiberaByte = 0, 0
		for rel, v := range fatti {
			v.S = true
			fatti[rel] = v
			if !v.L {
				l.Liberabili++
				l.LiberaByte += v.B
			}
		}
		a.mu.Unlock()
	}
	var condizioni []string
	for _, c := range l.Cartelle {
		condizioni = append(condizioni, `starts_with("originalPath", `+sqlTesto("/mnt/archivi/"+da.Nome+"/"+c+"/")+`)`)
	}
	righe, err := a.psqlIngresso(ctx, `select id::text || '|' || "originalPath" from asset where "libraryId" is not null and (`+strings.Join(condizioni, " or ")+");\n")
	if err != nil {
		return err
	}
	if len(righe) == 0 { // in galleria non si vedono, oppure sono già passate e ci si era fermati subito dopo
		if da.Raccolta != "" && (da.Tutto || contieneUna(da.Cartelle, l.Cartelle)) {
			if err := a.lasciaCartelle(ctx, da, l.Cartelle); err != nil {
				return err
			}
		}
		segnaTutti()
		return nil
	}
	var tutti []passaggio
	for _, r := range righe {
		id, p, ok := strings.Cut(r, "|")
		rel := strings.TrimPrefix(p, "/mnt/archivi/"+da.Nome+"/")
		if !ok {
			continue
		}
		if v, c := fatti[rel]; c {
			tutti = append(tutti, passaggio{rel, id, p, "/mnt/archivi/" + su.Nome + "/" + v.D})
		}
	}
	if len(tutti)*20 < len(righe)*19 {
		return fmt.Errorf("in galleria ci sono %d foto di queste cartelle, ma ne ho copiate %d: non cambio nulla", len(righe), len(tutti))
	}
	raccolta, err := a.raccoltaPer(ctx, su, l.Cartelle)
	if err != nil {
		return err
	}
	if err := a.passaAiNuovi(ctx, l, tutti, fatti, func(p passaggio) string {
		h := sha1.Sum([]byte("path:" + p.nuovo)) // l'impronta che Immich dà ai file che legge da una cartella
		return fmt.Sprintf(", \"libraryId\" = '%s', checksum = decode('%s', 'hex')", raccolta, hex.EncodeToString(h[:]))
	}); err != nil {
		return err
	}
	if err := a.lasciaCartelle(ctx, da, l.Cartelle); err != nil {
		return err
	}
	segnaTutti()
	return a.apiImmich(ctx, "POST", "/libraries/"+raccolta+"/scan", map[string]any{}, nil)
}

func contieneUna(tutte, alcune []string) bool {
	for _, x := range alcune {
		if contiene(tutte, x) {
			return true
		}
	}
	return false
}

// raccoltaPer: la raccolta del disco di arrivo, con anche le cartelle nuove. Non fa partire la lettura.
func (a *App) raccoltaPer(ctx context.Context, d Disco, cartelle []string) (string, error) {
	if d.Tutto { // mostra già tutto l'HD, tranne le cartelle escluse: queste potrebbero esserlo da uno spostamento di prima
		return d.Raccolta, a.cambiaEscluse(ctx, d, cartelle, false)
	}
	tutte := soloCartelleAlte(append(append([]string{}, d.Cartelle...), cartelle...))
	im, _ := a.leggiImmich(ctx)
	modelli, _ := daEscludere(d.Nome, d.Casa, tutte, a.indiceDi(d.Nome), im)
	percorsi := make([]string, len(tutte))
	for i, c := range tutte {
		percorsi[i] = "/mnt/archivi/" + d.Nome + "/" + c
	}
	corpo := map[string]any{"name": d.Titolo, "importPaths": percorsi, "exclusionPatterns": modelli}
	id := d.Raccolta
	if id == "" {
		r, err := a.psql(ctx, `select id from "user" where "isAdmin" and "deletedAt" is null order by "createdAt" limit 1`)
		if err != nil || len(r) != 1 {
			return "", errors.New("non trovo l'account principale di Immich")
		}
		corpo["ownerId"] = r[0][0]
		var nuova struct {
			ID string `json:"id"`
		}
		if err := a.apiImmich(ctx, "POST", "/libraries", corpo, &nuova); err != nil {
			return "", err
		}
		id = nuova.ID
	} else if err := a.apiImmich(ctx, "PUT", "/libraries/"+id, corpo, nil); err != nil {
		return "", err
	}
	if !idValido(id) {
		return "", errors.New("Immich ha risposto con una raccolta non valida")
	}
	return id, a.cambiaDisco(d.Seriale, func(x *Disco) error {
		x.Raccolta, x.Cartelle, x.Noto = id, tutte, true
		a.composeVisto = false
		return nil
	})
}

// lasciaCartelle: la raccolta di partenza non guarda più quelle cartelle, anche se i file ci sono ancora.
func (a *App) lasciaCartelle(ctx context.Context, d Disco, cartelle []string) error {
	if d.Tutto {
		return a.cambiaEscluse(ctx, d, cartelle, true)
	}
	var resto []string
	for _, m := range d.Cartelle {
		if !contiene(cartelle, m) {
			resto = append(resto, m)
		}
	}
	percorsi := []string{}
	for _, c := range resto {
		percorsi = append(percorsi, "/mnt/archivi/"+d.Nome+"/"+c)
	}
	if err := a.apiImmich(ctx, "PUT", "/libraries/"+d.Raccolta, map[string]any{"importPaths": percorsi}, nil); err != nil {
		return err
	}
	return a.cambiaDisco(d.Seriale, func(x *Disco) error { x.Cartelle = resto; return nil })
}

// cambiaEscluse aggiunge o toglie delle cartelle da quelle che un HD mostrato tutto intero non deve mostrare. La scelta sta
// nelle impostazioni di quell'HD, che sia in uso o no.
func (a *App) cambiaEscluse(ctx context.Context, d Disco, cartelle []string, escludi bool) error {
	v, ok := a.volume(d.Seriale)
	if !ok {
		return fmt.Errorf("%s non è collegato", d.Titolo)
	}
	f := filepath.Join(v.Radice, "_cloud-gallery", "config.json")
	var c Config
	if err := leggiJSON(f, &c); err != nil {
		return err
	}
	c.Escluse = conEscluse(c.Escluse, cartelle, escludi)
	if err := scriviJSON(f, c); err != nil {
		return err
	}
	a.mu.Lock()
	if a.cfg != nil && a.cfg.Seriale == d.Seriale {
		a.cfg.Escluse = c.Escluse
	}
	a.mu.Unlock()
	return a.apiImmich(ctx, "PUT", "/libraries/"+d.Raccolta, map[string]any{"exclusionPatterns": modelliRaccolta(c.NomeDisco, strings.Trim(filepath.ToSlash(c.Destinazione), "/"), c.Escluse)}, nil)
}

func conEscluse(prima, cartelle []string, escludi bool) []string {
	out := []string{}
	for _, m := range prima {
		togli := false
		for _, c := range cartelle {
			togli = togli || strings.EqualFold(m, modelloCartella(c))
		}
		if !togli {
			out = append(out, m)
		}
	}
	if escludi {
		for _, c := range cartelle {
			out = append(out, modelloCartella(c))
		}
	}
	return out
}

// ---------- togliere gli originali spostati ----------

// libera cancella dal disco di partenza i file già spostati, dopo la conferma della persona. Un file si tocca solo se la
// copia nuova c'è ancora, l'originale è rimasto com'era e la galleria non lo usa più.
func (a *App) libera(ctx context.Context, id string, quanti int, passo func(string)) error {
	l := a.lavoro(id)
	if l == nil || (l.Tipo != tipoSpostaT && l.Tipo != tipoSpostaC) {
		return errors.New("non trovo questo spostamento")
	}
	if l.InCorso {
		return errors.New("lo spostamento non è finito")
	}
	da, su, err := a.controllaLavoro(l)
	if err != nil {
		return err
	}
	if quanti != l.Liberabili || quanti == 0 {
		return errors.New("il numero di file è cambiato: ricontrolla e conferma di nuovo")
	}
	var m Manifesto
	fm := fileManifesto(su.Radice, l.ID)
	if err := leggiGzipJSON(fm, &m); err != nil {
		return fmt.Errorf("non trovo l'elenco di ciò che è stato spostato: %v", err)
	}
	r, err := a.psql(ctx, `select "originalPath" from asset union all select path from asset_file where type = 'sidecar'`)
	if err != nil {
		return fmt.Errorf("serve la galleria accesa: %v", err)
	}
	d, _ := a.disco(l.Da)
	usati := map[string]bool{}
	for _, x := range r {
		if disco, rel, ok := a.doveSta(x[0]); ok && disco == d.Nome {
			usati[rel] = true
		}
	}
	passo(fmt.Sprintf("Tolgo da %s %d file già spostati", d.Titolo, quanti))
	tolti, saltati := 0, 0
	var byte int64
	cartelle := map[string]bool{}
	for i := range m.Voci {
		v := &m.Voci[i]
		if !v.S || v.L {
			continue
		}
		src := filepath.Join(da.Radice, filepath.FromSlash(v.P))
		dst := filepath.Join(su.Radice, filepath.FromSlash(v.D))
		st, err := os.Stat(src)
		if err != nil {
			v.L = os.IsNotExist(err)
			continue
		}
		if usati[v.P] || !esisteCon(dst, v.B) || st.Size() != v.B || st.ModTime().Unix() != v.M || stessoPercorso(src, dst) {
			saltati++
			continue
		}
		if err := os.Remove(src); err != nil {
			saltati++
			avvisof("non tolto %s: %v", v.P, err)
			continue
		}
		v.L = true
		tolti++
		byte += v.B
		cartelle[filepath.Dir(src)] = true
	}
	for c := range cartelle { // le cartelle rimaste vuote, dal fondo verso l'alto; una con dentro qualcosa non si cancella
		for c != da.Radice && len(c) > len(da.Radice) && os.Remove(c) == nil {
			c = filepath.Dir(c)
		}
	}
	a.mu.Lock()
	l.Liberabili, l.LiberaByte = 0, 0
	for _, v := range m.Voci {
		if v.S && !v.L {
			l.Liberabili++
			l.LiberaByte += v.B
		}
	}
	m.Lavoro = *l
	a.mu.Unlock()
	a.salvaLavori()
	if err := scriviGzipJSON(fm, m); err != nil {
		return err
	}
	logf("%s: tolti %d file già spostati (%s), %d lasciati", d.Titolo, tolti, dimensione(byte), saltati)
	passo(fmt.Sprintf("Fatto: %d file tolti, %s liberati", tolti, dimensione(byte)))
	if saltati > 0 {
		passo(fmt.Sprintf("%d file sono rimasti: sono cambiati o la galleria li usa ancora", saltati))
	}
	return nil
}

// ---------- il gemello prende il posto dell'originale ----------

// usaGemello: la galleria passa sul disco gemello, che prende nome e ruolo dell'originale. I percorsi nel database non
// cambiano, perché portano il nome. L'originale resta com'è, da parte. Funziona anche se l'originale si è rotto.
func (a *App) usaGemello(ctx context.Context, id string, passo func(string)) error {
	l := a.lavoro(id)
	if l == nil || l.Tipo != tipoGemello {
		return errors.New("solo un gemello può prendere il posto dell'originale")
	}
	if l.Ultima.IsZero() {
		return errors.New("la copia non è mai stata finita")
	}
	su, ok := a.volume(l.A)
	if !ok {
		return errors.New("il gemello non è collegato")
	}
	da, originale := a.volume(l.Da)
	vecchio, _ := a.disco(l.Da)
	a.mu.Lock()
	inUso := a.serialeInUso() == l.Da
	a.mu.Unlock()
	a.fermaLavoro(false)
	if originale {
		if inUso {
			passo("Fermo Immich, così non cambia più nulla")
			if acceso, _ := statoContenitore(ctx, a.prog.Database()); acceso == "running" {
				a.impostaImmich("in arresto")
				if _, err := a.compose(ctx, 5*time.Minute, "stop", "immich-server", "immich-machine-learning"); err != nil {
					return err
				}
				if _, err := a.copiaDatabase(ctx, "prima di passare al gemello", false, passo); err != nil {
					return err
				}
				if err := a.salvaAnteprime(ctx, passo); err != nil {
					avvisof("anteprime non salvate: %v", err)
				}
			}
		}
		passo("Copio le ultime novità e le rileggo")
		c := &lavoroInCorso{l: l, ferma: func() {}, finito: make(chan struct{}), av: Avanzamento{ID: id, Fase: "ultime novità", Inizio: time.Now()}}
		a.mu.Lock()
		a.copiaOra = c
		a.mu.Unlock()
		err := a.eseguiLavoro(ctx, c)
		a.mu.Lock()
		a.copiaOra = nil
		nonLetti := l.NonLettiN
		a.mu.Unlock()
		if err == nil && nonLetti > 0 {
			err = fmt.Errorf("%d file dell'originale non si leggono: guardali prima di passare", nonLetti)
		}
		if err != nil {
			if inUso {
				passo("Non ci riesco: riaccendo la galleria sull'HD di prima")
				_ = a.accendi(ctx, passo)
			}
			return err
		}
	} else {
		passo("L'originale non è collegato: uso la copia del " + l.Ultima.Local().Format("02/01/2006 alle 15:04"))
		if inUso {
			_, _ = a.compose(ctx, 5*time.Minute, "stop")
		}
	}
	cgA := filepath.Join(su.Radice, "_cloud-gallery")
	copia := filepath.Join(cgA, "config.copia.json")
	var c Config
	haGalleria := leggiJSON(copia, &c) == nil
	if haGalleria {
		c.Seriale = l.A
		if err := scriviJSON(filepath.Join(cgA, "config.json"), c); err != nil {
			return err
		}
	}
	if originale && haGalleria { // l'originale resta com'è, ma non è più "la galleria"
		f := filepath.Join(da.Radice, "_cloud-gallery", "config.json")
		if err := os.Rename(f, nomeLibero(filepath.Join(da.Radice, "_cloud-gallery", "config.sostituito.json"))); err != nil {
			_ = os.Remove(filepath.Join(cgA, "config.json"))
			return fmt.Errorf("non riesco a mettere da parte l'originale: %v", err)
		}
	}
	_ = os.Remove(copia)
	_ = a.sgancia(ctx, vecchio.Nome, !originale)
	a.scambiaRuoli(l.Da, l.A)
	a.salvaLavori()
	a.salvaDischi(false)
	logf("%s prende il posto di %s", a.titoloDi(l.A), vecchio.Titolo)
	if inUso {
		a.collegaDisco(su.Radice)
		if err := a.accendi(ctx, passo); err != nil {
			return err
		}
		a.salvaDischi(true)
		if err := a.controllaPercorsi(ctx); err != nil {
			return err
		}
	}
	passo("Fatto: da adesso la galleria usa " + a.titoloDi(l.A) + ". Su " + vecchio.Titolo + " non ho cancellato nulla")
	return nil
}

// scambiaRuoli dà al nuovo disco nome e compiti del vecchio, e toglie la copia dall'elenco.
func (a *App) scambiaRuoli(da, su string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	v, n := a.dischi[da], a.dischi[su]
	if v == nil || n == nil {
		return
	}
	presi := map[string]bool{}
	for _, d := range a.dischi {
		presi[d.Nome] = true
	}
	n.Nome, n.Raccolta, n.Cartelle, n.Tutto, n.Casa, n.Ordine = v.Nome, v.Raccolta, v.Cartelle, v.Tutto, v.Casa, v.Ordine
	n.Noto, n.Ignorato = true, false
	v.Nome = nomeDisco(v.Nome+"-vecchio", presi)
	v.Raccolta, v.Cartelle, v.Tutto, v.Casa, v.Ordine, v.Galleria = "", nil, false, false, 0, false
	delete(a.agganciati, n.Nome)
	delete(a.indici, n.Nome)
	var resto []*Lavoro
	for _, l := range a.lavori {
		if l.Tipo == tipoGemello && l.Da == da && l.A == su {
			continue
		}
		if l.Da == da { // le altre copie dell'originale continuano dal nuovo
			l.Da = su
		}
		resto = append(resto, l)
	}
	a.lavori = resto
	a.ricercaOra, a.composeVisto = time.Time{}, false
	if a.noto.Seriale == da {
		a.noto.Seriale = su
	}
}
