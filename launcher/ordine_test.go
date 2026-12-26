package main

import (
	"strings"
	"testing"
	"time"
)

func TestScegliHD(t *testing.T) {
	const gb = int64(1e9)
	c := func(s string, collegato bool, libero int64) Candidato {
		return Candidato{Seriale: s, Collegato: collegato, Libero: libero * gb, Soglia: 20 * gb}
	}
	casi := []struct {
		nome   string
		ordine []Candidato
		inUso  string
		atteso string
	}{
		{"uno solo, con spazio", []Candidato{c("A", true, 300)}, "A", "A"},
		{"uno solo, quasi pieno: si va avanti", []Candidato{c("A", true, 10)}, "A", "A"},
		{"il primo è pieno: tocca al secondo", []Candidato{c("A", true, 19), c("B", true, 100)}, "A", "B"},
		{"il primo è staccato", []Candidato{c("A", false, 300), c("B", true, 100)}, "A", "B"},
		{"il primo torna", []Candidato{c("A", true, 300), c("B", true, 100)}, "B", "A"},
		{"il primo torna ma ha appena 25 GB: si resta, per non andare avanti e indietro", []Candidato{c("A", true, 25), c("B", true, 100)}, "B", "B"},
		{"chi è in uso con 25 GB non cambia", []Candidato{c("A", true, 25), c("B", true, 100)}, "A", "A"},
		{"il secondo è pieno: si salta", []Candidato{c("A", false, 0), c("B", true, 5), c("C", true, 80)}, "A", "C"},
		{"tutti quasi pieni: si resta", []Candidato{c("A", true, 8), c("B", true, 15)}, "A", "A"},
		{"in uso davvero finito: quello con più posto", []Candidato{c("A", true, 1), c("B", true, 6), c("C", true, 9)}, "A", "C"},
		{"nessuno collegato", []Candidato{c("A", false, 300), c("B", false, 300)}, "A", ""},
		{"collegati ma tutti finiti", []Candidato{c("A", true, 1), c("B", true, 1)}, "A", ""},
	}
	for _, x := range casi {
		if r := scegliHD(x.ordine, x.inUso); r != x.atteso {
			t.Errorf("%s: %q, atteso %q", x.nome, r, x.atteso)
		}
	}
}

func TestSqlCambio(t *testing.T) {
	s, err := sqlCambio("francesco-1tb", "ssd-512gb")
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []string{
		"BEGIN;\n",
		`UPDATE asset SET "originalPath" = '/mnt/dischi/francesco-1tb' || substr("originalPath", 6) WHERE starts_with("originalPath", '/data/library/') OR starts_with("originalPath", '/data/upload/');`,
		`UPDATE asset SET "originalPath" = '/data' || substr("originalPath", 22) WHERE starts_with("originalPath", '/mnt/dischi/ssd-512gb/');`,
		`UPDATE asset_file SET path = `,
		`UPDATE move_history SET "newPath" = `,
		`'{"hd": "ssd-512gb"}'`,
		"COMMIT;\n",
	} {
		if !strings.Contains(s, x) {
			t.Errorf("manca: %s\n%s", x, s)
		}
	}
	// la stessa regola, provata sui testi: andata e ritorno riportano al punto di partenza
	cambia := func(p, da, a string) string {
		if strings.HasPrefix(p, "/data/library/") || strings.HasPrefix(p, "/data/upload/") {
			return "/mnt/dischi/" + da + p[5:]
		}
		if v := "/mnt/dischi/" + a; strings.HasPrefix(p, v+"/") {
			return "/data" + p[len(v):]
		}
		return p
	}
	for _, p := range []string{"/data/library/admin/2026/a.jpg", "/data/upload/x/b.heic", "/data/thumbs/c.webp", "/mnt/dischi/ssd-512gb/library/d.jpg", "/mnt/dischi/ssd-512gb-2/library/e.jpg", "/mnt/archivi/francesco-1tb/f.jpg"} {
		if r := cambia(cambia(p, "francesco-1tb", "ssd-512gb"), "ssd-512gb", "francesco-1tb"); r != p {
			t.Errorf("andata e ritorno: %s → %s", p, r)
		}
	}
	for _, n := range []string{"", "A", "x'y", "a/b", "../x", "ssd 512", "francesco-1tb"} {
		if _, err := sqlCambio("francesco-1tb", n); err == nil {
			t.Errorf("nome accettato: %q", n)
		}
	}
}

func TestDoveSta(t *testing.T) {
	a := appDiProva(t)
	casi := []struct{ p, disco, rel string }{
		{"/data/library/admin/a.jpg", "francesco-1tb", "immich/library/admin/a.jpg"},
		{"/mnt/dischi/ssd/library/admin/b.jpg", "ssd", "immich/library/admin/b.jpg"},
		{"/mnt/archivi/ssd/Vecchie/c.jpg", "ssd", "Vecchie/c.jpg"},
		{"/data/thumbs/d.webp", "", ""},
	}
	for _, c := range casi {
		if d, r, ok := a.doveSta(c.p); d != c.disco || r != c.rel || ok != (c.disco != "") {
			t.Errorf("%s: %q %q %v", c.p, d, r, ok)
		}
	}
}

func TestPreparaPerRicevere(t *testing.T) {
	a := appDiProva(t)
	a.cfg.Galleria, a.segreti, a.macchina = "g1", &Segreti{DBPassword: "x"}, &Macchina{ID: "pc"}
	dir := t.TempDir()
	d := Disco{Seriale: "BBBB2222", Nome: "ssd", Titolo: "SSD"}
	if err := a.preparaPerRicevere(d, Volume{Radice: dir, FS: "FAT32"}); err == nil {
		t.Error("FAT32 non va bene")
	}
	if err := a.preparaPerRicevere(d, Volume{Radice: dir, FS: "NTFS"}); err != nil {
		t.Fatal(err)
	}
	var c Config
	if err := leggiJSON(dir+"/_cloud-gallery/config.json", &c); err != nil || c.NomeDisco != "ssd" || c.Seriale != "BBBB2222" || c.Galleria != "g1" || c.Raccolta != "" {
		t.Errorf("impostazioni sul nuovo HD: %+v %v", c, err)
	}
	if !cartellaGalleriaPronta(dir + "/immich") {
		t.Error("mancano i file .immich")
	}
	if err := a.preparaPerRicevere(d, Volume{Radice: dir, FS: "NTFS"}); err != nil {
		t.Errorf("la seconda volta va bene com'è: %v", err)
	}
	a.cfg.Galleria = "g2"
	if err := a.preparaPerRicevere(d, Volume{Radice: dir, FS: "NTFS"}); err == nil {
		t.Error("due gallerie diverse non si mescolano")
	}
}

func TestGuasto(t *testing.T) {
	a := appDiProva(t)
	a.cfg.Soglia = 1
	a.dischi = map[string]*Disco{"AAAA1111": {Seriale: "AAAA1111", Ordine: 1}, "BBBB2222": {Seriale: "BBBB2222", Ordine: 2}}
	a.volumi = []Volume{{Seriale: "BBBB2222", Radice: t.TempDir(), Arrivo: "x7"}}
	if c, inUso := a.candidati(); len(c) != 2 || inUso != "AAAA1111" || c[0].Collegato || !c[1].Collegato {
		t.Fatalf("candidati: %+v", c)
	}
	a.guasti = map[string]guasto{"BBBB2222": {quando: time.Now(), arrivo: "x7", ragione: "prova"}}
	if c, _ := a.candidati(); c[1].Collegato {
		t.Error("un HD su cui il cambio non è appena riuscito si lascia stare")
	}
	a.volumi[0].Arrivo = "x8"
	if c, _ := a.candidati(); !c[1].Collegato {
		t.Error("ricollegato: si può riprovare")
	}
	a.volumi[0].Arrivo = "x7"
	a.guasti["BBBB2222"] = guasto{quando: time.Now().Add(-2 * time.Hour), arrivo: "x7"}
	if c, _ := a.candidati(); !c[1].Collegato {
		t.Error("dopo un'ora si può riprovare")
	}
}
