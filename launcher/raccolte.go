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
)

// Raccolte: le foto degli altri HD in galleria, senza copiarle. Restano sul loro disco, in sola lettura; sul PC stanno
// solo le anteprime, quindi si vedono anche quando l'HD è staccato.

// VoceCartella: una cartella di un disco, con quanto c'è dentro e quanto è già in galleria.
type VoceCartella struct {
	Nome    string `json:"nome"`
	Rel     string `json:"rel"`
	Somma   Somma  `json:"somma"`
	Gia     int    `json:"gia"`    // foto e video che la galleria ha già, uguali per nome e peso
	Figlie  int    `json:"figlie"` // sottocartelle con foto o video
	Scelta  bool   `json:"scelta"`
	Vecchio bool   `json:"vecchio,omitempty"` // dentro c'è un vecchio Immich
}

// inGalleriaOra: nome e peso di ciò che si vede già in galleria, tranne ciò che viene da questo disco.
func inGalleriaOra(r *ricerca, im *DatiImmich, dove func(string) (string, string, bool), nome string) map[string]bool {
	m := map[string]bool{}
	if im == nil {
		return m
	}
	for _, x := range im.Asset {
		if disco, rel, ok := dove(x.P); ok && disco != nome {
			m[chiaveCopia(path.Base(rel), x.B)] = true
		}
	}
	return m
}

func (a *App) disco(seriale string) (Disco, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if d := a.dischi[seriale]; d != nil {
		return *d, true
	}
	return Disco{}, false
}

// cartelleDisco elenca le sottocartelle di "dentro" che contengono foto o video.
func (a *App) cartelleDisco(ctx context.Context, seriale, dentro string) (map[string]any, error) {
	d, ok := a.disco(seriale)
	if !ok {
		return nil, errors.New("non conosco questo disco")
	}
	idx := a.indiceDi(d.Nome)
	if idx == nil {
		return map[string]any{"titolo": d.Titolo, "pronto": false}, nil
	}
	im, _ := a.leggiImmich(ctx)
	if d.Tutto {
		return nil, errors.New("le cartelle di questo HD si scelgono nella pagina Cartelle, quando è lui a ricevere le foto")
	}
	voci := elencaCartelle(idx, dentro, d.Cartelle, inGalleriaOra(nil, im, a.doveSta, d.Nome))
	if dentro == "" { // le foto del telefono che stanno qui si vedono già, e le copie di altri dischi si vedrebbero doppie
		copie := a.cartelleCopieSu(d.Seriale)
		altre := voci[:0]
		for _, v := range voci {
			if !(d.Casa && strings.EqualFold(v.Nome, "immich")) && !contiene(copie, v.Nome) {
				altre = append(altre, v)
			}
		}
		voci = altre
	}
	return map[string]any{"titolo": d.Titolo, "pronto": true, "creato": idx.Creato, "dentro": dentro, "voci": voci, "cartelle": d.Cartelle, "raccolta": d.Raccolta != ""}, nil
}

func elencaCartelle(idx *Indice, dentro string, scelte []string, gia map[string]bool) []VoceCartella {
	prefisso := ""
	if dentro != "" {
		prefisso = dentro + "/"
	}
	m := map[string]*VoceCartella{}
	figlie := map[string]map[string]bool{}
	for _, x := range idx.Voci {
		resto, ok := strings.CutPrefix(x.P, prefisso)
		if !ok {
			continue
		}
		nome, sotto, dir := strings.Cut(resto, "/")
		if !dir || cartelleSistema[strings.ToLower(nome)] {
			continue
		}
		v := m[nome]
		if v == nil {
			v = &VoceCartella{Nome: nome, Rel: prefisso + nome}
			for _, s := range scelte {
				v.Scelta = v.Scelta || v.Rel == s || strings.HasPrefix(v.Rel, s+"/")
			}
			m[nome], figlie[nome] = v, map[string]bool{}
		}
		if path.Base(x.P) == ".immich" {
			v.Vecchio = true
		}
		if strings.HasPrefix(path.Base(x.P), ".") {
			continue
		}
		t := tipoFile(x.P)
		v.Somma.Byte[t] += x.B
		v.Somma.File[t]++
		if t == TipoAltro {
			continue
		}
		if gia[chiaveCopia(path.Base(x.P), x.B)] {
			v.Gia++
		}
		if n, _, c := strings.Cut(sotto, "/"); c {
			figlie[nome][n] = true
		}
	}
	out := []VoceCartella{}
	for nome, v := range m {
		if v.Somma.File[TipoFoto]+v.Somma.File[TipoVideo] == 0 {
			continue
		}
		v.Figlie = len(figlie[nome])
		out = append(out, *v)
	}
	sort.Slice(out, func(i, j int) bool { return pesoTotale(out[i].Somma) > pesoTotale(out[j].Somma) })
	return out
}

// soloCartelleAlte toglie i doppioni e le cartelle già comprese in un'altra scelta.
func soloCartelleAlte(cartelle []string) []string {
	var pulite []string
	for _, c := range cartelle {
		c = strings.Trim(strings.TrimSpace(filepath.ToSlash(c)), "/")
		if c != "" && c != ".." && !strings.HasPrefix(c, "../") && !strings.Contains(c, "/../") {
			pulite = append(pulite, c)
		}
	}
	sort.Strings(pulite)
	out := []string{}
	for _, c := range pulite {
		dentro := false
		for _, o := range out {
			dentro = dentro || c == o || strings.HasPrefix(c, o+"/")
		}
		if !dentro {
			out = append(out, c)
		}
	}
	return out
}

// daEscludere: cosa la raccolta di un altro HD non deve mai mostrare. Oltre ai file di servizio, le copie delle foto
// che in galleria stanno nella cartella protetta: altrimenti si vedrebbero in quella normale.
func daEscludere(nome string, casa bool, cartelle []string, idx *Indice, im *DatiImmich) (modelli []string, protette int) {
	modelli = []string{"**/$RECYCLE.BIN/**", "**/System Volume Information/**", "**/lost+found/**", "**/Thumbs.db", "**/._*",
		"/mnt/archivi/" + nome + "/_cloud-gallery/**"}
	if casa {
		modelli = append(modelli, "/mnt/archivi/"+nome+"/immich/**")
	}
	if idx == nil || im == nil {
		return modelli, 0
	}
	chiuse := map[string]bool{}
	for _, x := range im.Asset {
		if x.S == "locked" {
			chiuse[chiaveCopia(path.Base(x.P), x.B)] = true
			if x.N != "" {
				chiuse[chiaveCopia(x.N, x.B)] = true
			}
		}
	}
	for _, x := range idx.Voci {
		if !chiuse[chiaveCopia(path.Base(x.P), x.B)] {
			continue
		}
		for _, c := range cartelle {
			if strings.HasPrefix(x.P, c+"/") {
				modelli = append(modelli, "/mnt/archivi/"+nome+"/"+modelloCartella(x.P))
				protette++
				break
			}
		}
	}
	return modelli, protette
}

// mostraCartelle sceglie quali cartelle di un altro HD si vedono in galleria, e le fa leggere a Immich.
func (a *App) mostraCartelle(ctx context.Context, seriale string, cartelle []string, passo func(string)) error {
	d, ok := a.disco(seriale)
	v, collegato := a.volume(seriale)
	if !ok || !collegato {
		return errors.New("il disco non è collegato")
	}
	a.mu.Lock()
	inUso := seriale == a.serialeInUso()
	a.mu.Unlock()
	if d.Tutto {
		return errors.New("le cartelle di questo HD si scelgono nella pagina Cartelle, quando è lui a ricevere le foto")
	}
	if !a.presente || a.cfg == nil || !a.pingImmich(ctx) {
		return errors.New("la galleria è spenta: accendila prima")
	}
	if !a.conVista() {
		return errors.New("su questo PC non è ancora possibile: Docker vede solo gli HD collegati prima di accendersi")
	}
	cartelle = soloCartelleAlte(cartelle)
	if len(cartelle) == 0 && d.Raccolta == "" {
		return errors.New("scegli almeno una cartella")
	}
	for _, c := range cartelle {
		if !cartellaEsiste(filepath.Join(v.Radice, filepath.FromSlash(c))) {
			return fmt.Errorf("sul disco non trovo più la cartella %s: aggiorna l'elenco", c)
		}
	}
	if !inUso { // quello in uso è già agganciato
		passo("Aggancio il disco alla galleria, in sola lettura")
		if _, err := a.agganciaMostrato(ctx, d, v); err != nil {
			return fmt.Errorf("la galleria non vede il disco: %v", err)
		}
	}
	im, _ := a.leggiImmich(ctx)
	modelli, protette := daEscludere(d.Nome, d.Casa, cartelle, a.indiceDi(d.Nome), im)
	percorsi := make([]string, len(cartelle))
	for i, c := range cartelle {
		percorsi[i] = "/mnt/archivi/" + d.Nome + "/" + c
	}
	corpo := map[string]any{"name": d.Titolo, "importPaths": percorsi, "exclusionPatterns": modelli}
	if d.Raccolta == "" {
		r, err := a.psql(ctx, `select id from "user" where "isAdmin" and "deletedAt" is null order by "createdAt" limit 1`)
		if err != nil || len(r) != 1 {
			return errors.New("non trovo l'account principale di Immich")
		}
		corpo["ownerId"] = r[0][0]
		var nuova struct {
			ID string `json:"id"`
		}
		if err := a.apiImmich(ctx, "POST", "/libraries", corpo, &nuova); err != nil {
			return err
		}
		d.Raccolta = nuova.ID
	} else if err := a.apiImmich(ctx, "PUT", "/libraries/"+d.Raccolta, corpo, nil); err != nil {
		return err
	}
	if err := a.cambiaDisco(seriale, func(x *Disco) error {
		x.Raccolta, x.Cartelle, x.Noto, x.Ignorato = d.Raccolta, cartelle, true, false
		return nil
	}); err != nil {
		return err
	}
	if err := a.apiImmich(ctx, "POST", "/libraries/"+d.Raccolta+"/scan", map[string]any{}, nil); err != nil {
		return err
	}
	a.mu.Lock()
	a.composeVisto = false // con più HD in galleria cambiano anche gli avvisi notturni di Immich
	delete(a.completati, d.Nome)
	a.mu.Unlock()
	if protette > 0 {
		passo(fmt.Sprintf("%d foto restano fuori: in galleria sono nella cartella protetta", protette))
	}
	switch {
	case len(cartelle) == 0:
		passo("Tolte dalla galleria. Sul disco non è cambiato nulla")
	default:
		passo("Immich le sta leggendo una alla volta: compaiono man mano. Se stacchi il disco prima che finisca, riprende quando lo ricolleghi")
	}
	return nil
}

// ---------- dischi che vanno e vengono ----------

// agganciaMostrato rende visibile alla galleria un HD che non è quello in uso: le vecchie foto in sola lettura e, se ne
// ha, quelle del telefono, che Immich deve poter spostare e cancellare.
func (a *App) agganciaMostrato(ctx context.Context, d Disco, v Volume) (bool, error) {
	a.mu.Lock()
	if a.agganciati == nil {
		a.agganciati = map[string]string{}
	}
	segno := "x" + v.Arrivo
	prima := a.agganciati[d.Nome]
	a.mu.Unlock()
	x := Aggancio{Nome: d.Nome, Radice: v.Radice}
	if d.Casa {
		x.Casa = filepath.Join(v.Radice, "immich")
	}
	nuovi, err := a.aggancia(ctx, x, prima != "" && prima != segno)
	if err != nil {
		return false, err
	}
	a.mu.Lock()
	a.agganciati[d.Nome] = segno
	a.mu.Unlock()
	return nuovi, nil
}

// seguiMostrati aggancia gli HD tornati e sgancia quelli spariti. A ogni giro, ma lavora solo se è cambiato qualcosa.
func (a *App) seguiMostrati(ctx context.Context) {
	if !a.conVista() {
		return
	}
	a.mu.Lock()
	type coppia struct {
		d    Disco
		v    Volume
		c    bool
		fare bool
	}
	var tutti []coppia
	inUso := a.serialeInUso()
	for _, d := range a.elencoDischi() {
		if (d.Raccolta == "" && !d.Casa) || d.Seriale == inUso {
			continue
		}
		x := coppia{d: d}
		for _, v := range a.volumi {
			if v.Seriale == d.Seriale {
				x.v, x.c = v, true
			}
		}
		x.fare = a.agganciati[d.Nome] != "x"+x.v.Arrivo
		tutti = append(tutti, x)
	}
	a.mu.Unlock()
	for _, x := range tutti {
		switch {
		case x.c && x.fare:
			if _, err := a.agganciaMostrato(ctx, x.d, x.v); err != nil {
				reg.cambio(fmt.Sprintf("%s: la galleria non lo vede (%v)", x.d.Titolo, err))
				continue
			}
			logf("%s: le sue foto si possono di nuovo aprire", x.d.Titolo)
		case !x.c && a.agganciatoOra(x.d.Nome):
			_ = a.sgancia(ctx, x.d.Nome, true)
			a.mu.Lock()
			delete(a.agganciati, x.d.Nome)
			a.mu.Unlock()
			logf("%s: scollegato, in galleria restano le anteprime", x.d.Titolo)
		}
	}
}

func (a *App) agganciatoOra(nome string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.agganciati[nome] != ""
}

// guardiaRaccolte: se qualcuno fa rileggere le cartelle a Immich mentre un HD è staccato, Immich crede cancellate le sue
// foto e le mette nel cestino. Finché l'HD non c'è, si rimettono subito al loro posto.
func (a *App) guardiaRaccolte(ctx context.Context) {
	var staccate []string
	a.mu.Lock()
	collegati := map[string]bool{}
	for _, v := range a.volumi {
		collegati[v.Seriale] = true
	}
	for _, d := range a.dischi {
		if d.Raccolta != "" && !collegati[d.Seriale] && idValido(d.Raccolta) {
			staccate = append(staccate, "'"+d.Raccolta+"'")
		}
	}
	a.mu.Unlock()
	if len(staccate) == 0 {
		return
	}
	r, err := a.psql(ctx, `with rimesse as (update asset set "isOffline" = false, "deletedAt" = null, status = 'active'
 where "isOffline" and "libraryId" in (`+strings.Join(staccate, ",")+`) returning id) select count(*) from rimesse`)
	if err != nil || len(r) != 1 || r[0][0] == "0" {
		return
	}
	logf("Immich aveva messo nel cestino %s foto di HD staccati: le ho rimesse", r[0][0])
}

func idValido(s string) bool {
	if len(s) != 36 {
		return false
	}
	for _, c := range s {
		if !strings.ContainsRune("0123456789abcdef-", c) {
			return false
		}
	}
	return true
}

// ---------- a che punto è la lettura ----------

type StatoRaccolta struct {
	Foto      int `json:"foto"`
	Video     int `json:"video"`
	DaLeggere int `json:"daLeggere"`
}

// statiRaccolte: quante foto di ogni HD sono in galleria e quante aspettano ancora l'anteprima.
func (a *App) statiRaccolte(ctx context.Context) map[string]StatoRaccolta {
	a.mu.Lock()
	in, ora := a.statiVisti, a.statiOra
	a.mu.Unlock()
	if in != nil && time.Since(ora) < 5*time.Second {
		return in
	}
	r, err := a.psql(ctx, `select a."libraryId", count(*) filter (where a.type = 'IMAGE'), count(*) filter (where a.type = 'VIDEO'),
 count(*) filter (where not exists (select 1 from asset_file f where f."assetId" = a.id and f.type = 'preview'))
 from asset a where a."libraryId" is not null and a."deletedAt" is null group by 1`)
	if err != nil {
		return in
	}
	m := map[string]StatoRaccolta{}
	for _, x := range r {
		if len(x) == 4 {
			n := func(i int) int { v, _ := strconv.Atoi(x[i]); return v }
			m[x[0]] = StatoRaccolta{Foto: n(1), Video: n(2), DaLeggere: n(3)}
		}
	}
	a.mu.Lock()
	a.statiVisti, a.statiOra = m, time.Now()
	a.mu.Unlock()
	return m
}

// codeImmich: lavori in attesa o in corso, per coda.
func (a *App) codeImmich(ctx context.Context) (map[string]int, error) {
	r, err := eseguiDocker(ctx, 20*time.Second, "exec", a.prog.Redis(), "sh", "-c",
		`for s in wait active paused; do for k in $(redis-cli --scan --pattern "immich_bull:*:$s"); do echo "$k $(redis-cli llen $k)"; done; done`)
	if err != nil {
		return nil, err
	}
	return leggiCode(r), nil
}

func leggiCode(testo string) map[string]int {
	m := map[string]int{}
	for _, riga := range strings.Split(strings.ReplaceAll(testo, "\r", ""), "\n") {
		k, n, ok := strings.Cut(strings.TrimSpace(riga), " ")
		p := strings.Split(k, ":")
		if !ok || len(p) != 3 {
			continue
		}
		v, _ := strconv.Atoi(n)
		m[p[1]] += v
	}
	return m
}

// completaRaccolte: le foto che Immich non è riuscito a leggere perché l'HD era staccato si rileggono quando torna. Una
// volta per ogni collegamento, così un file rovinato non viene riprovato all'infinito.
func (a *App) completaRaccolte(ctx context.Context) {
	a.mu.Lock()
	var pronte []Disco
	inUso := a.serialeInUso()
	for _, v := range a.volumi {
		if d := a.dischi[v.Seriale]; d != nil && ((d.Raccolta != "" && !d.Tutto) || d.Casa) && d.Seriale != inUso && a.completati[d.Nome] != "x"+v.Arrivo {
			pronte = append(pronte, *d)
		}
	}
	a.mu.Unlock()
	if len(pronte) == 0 {
		return
	}
	code, err := a.codeImmich(ctx)
	if err != nil {
		return
	}
	for _, n := range code {
		if n > 0 {
			return // Immich sta ancora lavorando
		}
	}
	for _, d := range pronte {
		v, ok := a.volume(d.Seriale)
		if !ok {
			continue
		}
		a.mu.Lock()
		if a.completati == nil {
			a.completati = map[string]string{}
		}
		a.completati[d.Nome] = "x" + v.Arrivo
		a.mu.Unlock()
		var suoi []string
		if idValido(d.Raccolta) && !d.Tutto {
			suoi = append(suoi, `a."libraryId" = '`+d.Raccolta+`'`)
		}
		if d.Casa && nomeSicuro.MatchString(d.Nome) {
			suoi = append(suoi, `starts_with(a."originalPath", '/mnt/dischi/`+d.Nome+`/')`)
		}
		if len(suoi) == 0 {
			continue
		}
		r, err := a.psql(ctx, `select a.id from asset a where (`+strings.Join(suoi, " or ")+`) and a."deletedAt" is null and a.visibility <> 'hidden'
 and not exists (select 1 from asset_file f where f."assetId" = a.id and f.type = 'preview')`)
		if err != nil || len(r) == 0 {
			continue
		}
		logf("%s: faccio rileggere a Immich %d file rimasti senza anteprima", d.Titolo, len(r))
		for _, lavoro := range []string{"refresh-metadata", "regenerate-thumbnail"} {
			for i := 0; i < len(r); i += 500 {
				var ids []string
				for _, x := range r[i:min(i+500, len(r))] {
					ids = append(ids, x[0])
				}
				if err := a.apiImmich(ctx, "POST", "/assets/jobs", map[string]any{"assetIds": ids, "name": lavoro}, nil); err != nil {
					avvisof("%s: %v", d.Titolo, err)
					return
				}
			}
		}
		a.mu.Lock()
		a.voltiDopo = true // volti, ricerca e testo Immich li cerca da solo soltanto per le foto nuove
		a.mu.Unlock()
	}
}

// voltiMancanti fa partire volti, ricerca e testo per le foto che hanno l'anteprima ma non ancora l'analisi.
func (a *App) voltiMancanti(ctx context.Context) {
	a.mu.Lock()
	da := a.voltiDopo
	a.mu.Unlock()
	if !da || a.voltiScelti() == "no" {
		return
	}
	code, err := a.codeImmich(ctx)
	if err != nil {
		return
	}
	for _, n := range code {
		if n > 0 {
			return
		}
	}
	a.mu.Lock()
	a.voltiDopo = false
	a.mu.Unlock()
	for _, c := range []string{"smartSearch", "faceDetection", "ocr"} {
		if err := a.apiImmich(ctx, "PUT", "/jobs/"+c, map[string]any{"command": "start", "force": false}, nil); err != nil {
			avvisof("analisi delle foto rilette (%s): %v", c, err)
		}
	}
}

// ---------- staccare un HD che Immich sta leggendo ----------

var codeCheLeggono = []string{"library", "sidecar", "metadataExtraction", "thumbnailGeneration", "videoConversion"}

// lasciaImmich fa smettere a Immich di leggere un HD prima di staccarlo: finisce il file che ha aperto e si ferma. Il
// valore restituito rimette in moto le code, che servono anche per gli altri dischi.
func (a *App) lasciaImmich(ctx context.Context, d Disco, passo func(string)) (riprendi func(), err error) {
	riprendi = func() {}
	if (d.Raccolta == "" && !d.Casa) || !a.agganciatoOra(d.Nome) || !a.conVista() {
		return riprendi, nil
	}
	occupato := false
	if code, err := a.codeImmich(ctx); err == nil {
		for _, c := range codeCheLeggono {
			occupato = occupato || code[c] > 0
		}
	}
	if occupato {
		passo("Immich sta leggendo delle foto: gli faccio finire il file che ha aperto")
		for _, c := range codeCheLeggono {
			_ = a.apiImmich(ctx, "PUT", "/jobs/"+c, map[string]any{"command": "pause"}, nil)
		}
		riprendi = func() {
			for _, c := range codeCheLeggono {
				_ = a.apiImmich(context.Background(), "PUT", "/jobs/"+c, map[string]any{"command": "resume"}, nil)
			}
		}
	}
	limite := time.Now().Add(20 * time.Second)
	if occupato {
		limite = time.Now().Add(3 * time.Minute)
	}
	for {
		if err = a.sgancia(ctx, d.Nome, false); err == nil {
			a.mu.Lock()
			delete(a.agganciati, d.Nome)
			a.mu.Unlock()
			return riprendi, nil
		}
		if time.Now().After(limite) {
			riprendi()
			return func() {}, &ErroreInUso{Chi: "Immich: forse qualcuno sta guardando un video che sta su questo disco"}
		}
		if !aspetta(ctx, 2*time.Second) {
			riprendi()
			return func() {}, ctx.Err()
		}
	}
}
