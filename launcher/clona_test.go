package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type bancoCopie struct {
	t      *testing.T
	a      *App
	da, su string
}

func nuovoBanco(t *testing.T) *bancoCopie {
	t.Helper()
	b := &bancoCopie{t: t, da: t.TempDir(), su: t.TempDir()}
	b.a = &App{o: Opzioni{Progetto: "prove"}, prog: Progetto{Nome: "cg-prove", Prefisso: "cg_prove"}, locale: &StatoLocale{}, fine: make(chan struct{}),
		sveglia: make(chan struct{}, 1), immich: "spento", p: Percorsi{Locale: t.TempDir()}}
	for i, d := range []string{b.da, b.su} {
		s := []string{"DADA", "SUSU"}[i]
		_ = scriviJSON(filepath.Join(d, ".finto-disco.json"), map[string]any{"seriale": s, "etichetta": []string{"Originale", "Arrivo"}[i], "totale": 1e12, "libero": 5e11, "grandezza": 1e12})
	}
	t.Setenv("CG_DISCHI_FINTI", b.da+";"+b.su)
	b.a.segnaDischi(b.a.dischiFinti(), time.Now())
	return b
}

func (b *bancoCopie) scrivi(radice, rel, testo string, quando time.Time) {
	b.t.Helper()
	p := filepath.Join(radice, filepath.FromSlash(rel))
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, []byte(testo), 0o644); err != nil {
		b.t.Fatal(err)
	}
	_ = os.Chtimes(p, quando, quando)
}

func (b *bancoCopie) leggi(rel string) string {
	c, err := os.ReadFile(filepath.Join(b.su, filepath.FromSlash(rel)))
	if err != nil {
		return "(manca)"
	}
	return string(c)
}

func (b *bancoCopie) fai(l *Lavoro, ctx context.Context) error {
	b.t.Helper()
	b.a.indici = nil // l'elenco del disco di arrivo si rilegge
	return b.a.eseguiLavoro(ctx, &lavoroInCorso{l: l, finito: make(chan struct{})})
}

func TestCopiaDiUnDisco(t *testing.T) {
	b := nuovoBanco(t)
	ieri := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	b.scrivi(b.da, "foto/a.jpg", "foto-a", ieri)
	b.scrivi(b.da, "foto/b.jpg", "foto-b", ieri)
	b.scrivi(b.da, "doc/c.txt", "testo", ieri)
	b.scrivi(b.da, "vuoto.txt", "", ieri)
	b.scrivi(b.da, "_cloud-gallery/config.json", "{}", ieri)
	b.scrivi(b.da, "_cloud-gallery/log/x.log", "registro", ieri)
	b.scrivi(b.da, "$RECYCLE.BIN/z.jpg", "cestino", ieri)
	b.scrivi(b.da, "immich/thumbs/t.webp", "anteprima", ieri)
	b.scrivi(b.su, "Vecchie/b.jpg", "foto-b", ieri) // uguale: non si ricopia
	b.scrivi(b.su, "Altro/a.jpg", "FOTO-A", ieri)   // stesso nome e peso, contenuto diverso: si ricopia
	b.scrivi(b.su, "mie/privato.txt", "non toccare", ieri)
	l := &Lavoro{ID: "x1", Tipo: tipoCopia, Da: "DADA", A: "SUSU", Dove: cartellaCopia("Originale: HD?")}
	if l.Dove != "Copia di Originale- HD-" {
		t.Errorf("nome della cartella: %q", l.Dove)
	}
	ctx := context.Background()
	if err := b.fai(l, ctx); err != nil {
		t.Fatal(err)
	}
	d := l.Dove + "/"
	if b.leggi(d+"foto/a.jpg") != "foto-a" || b.leggi(d+"doc/c.txt") != "testo" || b.leggi(d+"vuoto.txt") != "" || b.leggi(d+"_cloud-gallery/config.copia.json") != "{}" {
		t.Error("mancano dei file nella copia")
	}
	for _, no := range []string{"foto/b.jpg", "_cloud-gallery/log/x.log", "$RECYCLE.BIN/z.jpg", "immich/thumbs/t.webp", "_cloud-gallery/config.json"} {
		if b.leggi(d+no) != "(manca)" {
			t.Errorf("%s non andava copiato", no)
		}
	}
	if l.File != 5 || l.GiaLi != 1 || l.Tolti != 0 || l.NonLettiN != 0 {
		t.Errorf("conti: %+v", l)
	}
	st, _ := os.Stat(filepath.Join(b.su, d, "foto", "a.jpg"))
	if !st.ModTime().Equal(ieri) {
		t.Errorf("la data dell'originale va conservata: %v", st.ModTime())
	}

	// la seconda volta non c'è nulla da fare
	c := &lavoroInCorso{l: l, finito: make(chan struct{})}
	if err := b.a.eseguiLavoro(ctx, c); err != nil || c.av.FileTot != 0 || c.copiati != 0 {
		t.Errorf("seconda volta: %v, da fare %d", err, c.av.FileTot)
	}

	// un originale cambia, uno sparisce, uno è nuovo
	b.scrivi(b.da, "foto/a.jpg", "foto-a ritoccata", time.Now().Truncate(time.Second))
	_ = os.Remove(filepath.Join(b.da, "doc", "c.txt"))
	b.scrivi(b.da, "foto/nuova.jpg", "nuova", ieri)
	if err := b.fai(l, ctx); err != nil {
		t.Fatal(err)
	}
	if b.leggi(d+"foto/a.jpg") != "foto-a ritoccata" || b.leggi(d+"foto/a (prima del "+dataBreve(time.Now())+").jpg") != "foto-a" {
		t.Error("la versione di prima deve restare accanto a quella nuova")
	}
	if b.leggi(d+"doc/c.txt") != "testo" || l.Tolti != 1 || b.leggi(d+"foto/nuova.jpg") != "nuova" {
		t.Errorf("ciò che sparisce dall'originale resta nella copia: %+v", l)
	}

	// un file della copia si rovina: una rilettura completa lo trova e lo rimette
	st, _ = os.Stat(filepath.Join(b.su, d, "foto", "nuova.jpg"))
	b.scrivi(b.su, d+"foto/nuova.jpg", "nuovX", st.ModTime())
	if err := b.fai(l, ctx); err != nil || l.Rovinati != 0 || b.leggi(d+"foto/nuova.jpg") != "nuovX" {
		t.Errorf("senza rilettura completa non lo si può sapere: %v %+v", err, l)
	}
	l.Ricontrolla = true
	if err := b.fai(l, ctx); err != nil || l.Rovinati != 1 || b.leggi(d+"foto/nuova.jpg") != "nuova" || l.Ricontrolla || l.Riletta.IsZero() {
		t.Errorf("rilettura completa: %v, rovinati %d, %q", err, l.Rovinati, b.leggi(d+"foto/nuova.jpg"))
	}

	// il file che c'era già altrove sparisce: la copia ne fa uno suo
	_ = os.Remove(filepath.Join(b.su, "Vecchie", "b.jpg"))
	if err := b.fai(l, ctx); err != nil || b.leggi(d+"foto/b.jpg") != "foto-b" || l.GiaLi != 0 {
		t.Errorf("file di appoggio sparito: %v %q %+v", err, b.leggi(d+"foto/b.jpg"), l)
	}
	if b.leggi("mie/privato.txt") != "non toccare" || b.leggi("Altro/a.jpg") != "FOTO-A" {
		t.Error("i file della persona sul disco di arrivo non si toccano")
	}
}

func TestCopiaInterrotta(t *testing.T) {
	b := nuovoBanco(t)
	ieri := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	for i := 0; i < 40; i++ {
		b.scrivi(b.da, "f/"+string(rune('a'+i%26))+strings.Repeat("x", i/26)+".jpg", strings.Repeat("z", 1000+i), ieri)
	}
	l := &Lavoro{ID: "x2", Tipo: tipoGemello, Da: "DADA", A: "SUSU"}
	ctx, ferma := context.WithCancel(context.Background())
	c := &lavoroInCorso{l: l, finito: make(chan struct{})}
	go func() {
		for {
			b.a.mu.Lock()
			n := c.av.File
			b.a.mu.Unlock()
			if n >= 5 {
				ferma()
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	err := b.a.eseguiLavoro(ctx, c)
	if err != nil && !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ferma()
	if err := b.a.eseguiLavoro(context.Background(), &lavoroInCorso{l: l, finito: make(chan struct{})}); err != nil || l.File != 40 {
		t.Fatalf("ripresa: %v %+v", err, l)
	}
	resti := 0
	_ = filepath.WalkDir(b.su, func(p string, _ os.DirEntry, _ error) error {
		if strings.HasSuffix(p, suffissoProvvisorio) || strings.Contains(p, "prima del") {
			resti++
		}
		return nil
	})
	if resti != 0 {
		t.Errorf("dopo la ripresa restano %d file provvisori o doppi", resti)
	}
	// disco tolto: non è un errore, si riprende
	_ = os.WriteFile(filepath.Join(b.su, ".scollegato"), nil, 0o644)
	if err := b.a.discoSparito(l, errors.New("qualunque")); !errors.Is(err, context.Canceled) {
		t.Errorf("disco tolto: %v", err)
	}
}

func TestStimaEControlli(t *testing.T) {
	b := nuovoBanco(t)
	ieri := time.Now().Add(-48 * time.Hour)
	b.scrivi(b.da, "foto/a.jpg", "foto-a", ieri)
	ctx := context.Background()
	s, err := b.a.stima(ctx, &Lavoro{Tipo: tipoGemello, Da: "DADA", A: "SUSU"})
	if err != nil || !s.Vuoto || s.Problema != "" || s.File != 1 || s.DaFare != 6 {
		t.Errorf("disco vuoto: %+v %v", s, err)
	}
	b.scrivi(b.su, "altro.txt", "x", ieri)
	if s, _ := b.a.stima(ctx, &Lavoro{Tipo: tipoGemello, Da: "DADA", A: "SUSU"}); s.Problema == "" {
		t.Error("un gemello vuole un disco vuoto")
	}
	if _, err := b.a.stima(ctx, &Lavoro{Tipo: tipoCopia, Da: "DADA", A: "DADA"}); err == nil {
		t.Error("due volte lo stesso disco")
	}
	b.a.volumi[1].Numero = b.a.volumi[0].Numero
	if _, err := b.a.stima(ctx, &Lavoro{Tipo: tipoCopia, Da: "DADA", A: "SUSU"}); err == nil {
		t.Error("due partizioni dello stesso disco non sono una seconda copia")
	}
	if annoDi("immich/library/admin/2024/05/01/x.jpg") != "2024" || annoDi("immich/upload/x/y.jpg") != "" || annoDi("immich/library/2024/x.jpg") != "" {
		t.Error("anno di una foto del telefono")
	}
	if sqlTesto("l'estate") != "'l''estate'" {
		t.Error("apostrofi")
	}
}

func TestConEscluse(t *testing.T) {
	e := conEscluse([]string{"filo/Dishonored*"}, []string{"Estate (mare)", "Inverno"}, true)
	if strings.Join(e, "|") != "filo/Dishonored*|Estate ?mare?|Inverno" {
		t.Errorf("escluse: %v", e)
	}
	if e = conEscluse(e, []string{"Inverno"}, true); strings.Join(e, "|") != "filo/Dishonored*|Estate ?mare?|Inverno" {
		t.Errorf("due volte la stessa cartella: %v", e)
	}
	if e = conEscluse(e, []string{"Estate (mare)"}, false); strings.Join(e, "|") != "filo/Dishonored*|Inverno" {
		t.Errorf("una cartella che torna si rivede: %v", e)
	}
}

func TestScambiaRuoli(t *testing.T) {
	a := appDiProva(t)
	a.dischi = map[string]*Disco{
		"AAAA1111": {Seriale: "AAAA1111", Nome: "francesco-1tb", Titolo: "Vecchio", Raccolta: "r", Tutto: true, Casa: true, Ordine: 1},
		"NNNN":     {Seriale: "NNNN", Nome: "hd-2tb", Titolo: "Nuovo"}}
	a.lavori = []*Lavoro{{ID: "g", Tipo: tipoGemello, Da: "AAAA1111", A: "NNNN"}, {ID: "c", Tipo: tipoCopia, Da: "AAAA1111", A: "SSSS"}}
	a.scambiaRuoli("AAAA1111", "NNNN")
	n, v := a.dischi["NNNN"], a.dischi["AAAA1111"]
	if n.Nome != "francesco-1tb" || !n.Tutto || !n.Casa || n.Ordine != 1 || n.Raccolta != "r" || n.Titolo != "Nuovo" {
		t.Errorf("il nuovo: %+v", n)
	}
	if v.Nome != "francesco-1tb-vecchio" || v.Tutto || v.Casa || v.Ordine != 0 || v.Raccolta != "" {
		t.Errorf("il vecchio: %+v", v)
	}
	if len(a.lavori) != 1 || a.lavori[0].Da != "NNNN" {
		t.Errorf("le altre copie continuano dal nuovo: %+v", a.lavori)
	}
}
