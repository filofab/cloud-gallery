package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestDecidi(t *testing.T) {
	imp := Impronta{Foto: 10, Utenti: 1, Ultima: "x"}
	altra := Impronta{Foto: 12, Utenti: 1, Ultima: "y"}
	copiaQui := &StatoDB{Generazione: 3, PC: "qui", Impronta: imp}
	copiaAltrove := &StatoDB{Generazione: 4, PC: "altrove", Impronta: altra}
	casi := []struct {
		nome     string
		hd       *StatoDB
		locale   Impronta
		vuoto    bool
		diQuesto bool
		attesa   Decisione
	}{
		{"HD nuovo, PC vuoto", nil, Impronta{}, true, true, NuovoImmich},
		{"HD senza copie, PC con la galleria", nil, imp, false, true, PrimaCopia},
		{"HD senza copie, database di un altro HD", nil, imp, false, false, Conflitto},
		{"PC nuovo: ripristina", copiaQui, Impronta{}, true, true, Ripristina},
		{"ultima copia fatta qui, foto arrivate dopo", copiaQui, altra, false, true, UsaLocale},
		{"copia fatta altrove: ripristina", copiaAltrove, imp, false, true, Ripristina},
		{"copia fatta altrove ma identica", copiaAltrove, altra, false, true, UsaLocale},
		{"database di un altro HD: ripristina", copiaQui, imp, false, false, Ripristina},
	}
	for _, c := range casi {
		if r := decidi(c.hd, c.locale, "qui", c.vuoto, c.diQuesto); r != c.attesa {
			t.Errorf("%s: %s, atteso %s", c.nome, r, c.attesa)
		}
	}
}

func TestInGalleria(t *testing.T) {
	escluse := []string{"filo/Dishonored*", "filo/Nuova cartella ?2?"}
	casi := []struct {
		rel    string
		attesa bool
	}{
		{"foto/2019/IMG_1.JPG", true},
		{"filo/vacanze/a.mp4", true},
		{"filo/Dishonored 2/base/x.png", false},
		{"filo/Nuova cartella (2)/y.jpg", false},
		{"filo/Nuova cartella (3)/y.jpg", true},
		{"immich/library/admin/2026/11/14/IMG_8377.mov", true},
		{"immich/thumbs/a.jpg", false},
		{"immich/backups/immich-db-backup.sql.gz", false},
		{"telefono/a.jpg", false},
		{"_cloud-gallery/anteprime/x.jpg", false},
		{"foto/.thumbnails/a.jpg", false},
		{"foto/._a.jpg", false},
		{"foto/documento.pdf", false},
		{"$RECYCLE.BIN/x.jpg", false},
		{"radice.jpg", true},
	}
	for _, c := range casi {
		if r := inGalleria(c.rel, tipoFile(c.rel), "immich", escluse); r != c.attesa {
			t.Errorf("%s: %v, atteso %v", c.rel, r, c.attesa)
		}
	}
	if modelloCartella("filo/Nuova cartella (2)") != "filo/Nuova cartella ?2?" {
		t.Errorf("modello: %s", modelloCartella("filo/Nuova cartella (2)"))
	}
	if tipoFile("A.HEIC") != TipoFoto || tipoFile("b.MOV") != TipoVideo || tipoFile("c.exe") != TipoAltro {
		t.Error("tipi di file")
	}
}

func TestModelliRaccolta(t *testing.T) {
	m := modelliRaccolta("francesco-1tb", "immich", []string{"filo/Dishonored*", "filo/Nuova cartella ?2?"})
	attesi := []string{
		"**/$RECYCLE.BIN/**", "**/System Volume Information/**", "**/lost+found/**", "**/Thumbs.db", "**/._*",
		"/mnt/archivi/francesco-1tb/telefono/**", "/mnt/archivi/francesco-1tb/immich/**", "/mnt/archivi/francesco-1tb/nodi/**",
		"/mnt/archivi/francesco-1tb/_cloud-gallery/**", "/mnt/archivi/francesco-1tb/filo/Dishonored*/**",
		"/mnt/archivi/francesco-1tb/filo/Nuova cartella ?2?/**",
	}
	if strings.Join(m, "|") != strings.Join(attesi, "|") {
		t.Errorf("modelli diversi da quelli già nella raccolta:\n%v", m)
	}
}

func TestProponiDestinazione(t *testing.T) {
	radice := `/hd`
	if runtime.GOOS == "windows" {
		radice = `D:\`
	}
	pronte := map[string]bool{filepath.Join(radice, "vecchia", "immich"): true}
	pronta := func(p string) bool { return pronte[p] }
	esiste := func(p string) bool { return false }
	if p := proponiDestinazione(radice, "", pronta, esiste); p.Percorso != filepath.Join(radice, "immich") || p.Relativo != "immich" {
		t.Errorf("vuoto: %+v", p)
	}
	if p := proponiDestinazione(radice, "Foto", pronta, esiste); p.Relativo != "Foto/immich" {
		t.Errorf("inizio del percorso: %+v", p)
	}
	if p := proponiDestinazione(radice, "vecchia", pronta, esiste); !p.Pronta || p.Relativo != "vecchia/immich" {
		t.Errorf("galleria già presente: %+v", p)
	}
	fuori := "/altro"
	if runtime.GOOS == "windows" {
		fuori = `C:\Foto`
	}
	if p := proponiDestinazione(radice, fuori, pronta, esiste); !p.FuoriHD {
		t.Errorf("fuori dall'HD: %+v", p)
	}
}

func TestControlli(t *testing.T) {
	base := Inventario{Sistema: "Microsoft Windows 11 Home", Build: "26300", Arch: "AMD64", RAM: 32 * gb, Hypervisor: true,
		LiberoSistema: 100 * gb, DockerInstallato: true, DockerVersione: "28.4.0", Porta: 2284, SospensioneAC: 0,
		Disco: &InfoDisco{Salute: "Healthy", Stato: "OK", Totale: 1000 * gb, Libero: 400 * gb, FS: "NTFS"}}
	if p := Peggiore(Valuta(base)); p != EsitoOK {
		t.Errorf("PC adatto: %s %+v", p, Valuta(base))
	}
	poca := base
	poca.RAM = 3 * gb
	if Peggiore(Valuta(poca)) != EsitoBlocca {
		t.Error("3 GB di RAM devono bloccare")
	}
	media := base
	media.RAM = 4 * gb
	if Peggiore(Valuta(media)) != EsitoAttenzione || VoltiPossibili(media) {
		t.Error("4 GB: galleria sì, volti no")
	}
	occupata := base
	occupata.PortaOccupata = "altro"
	if Peggiore(Valuta(occupata)) != EsitoBlocca {
		t.Error("porta occupata deve bloccare")
	}
	nostra := base
	nostra.PortaOccupata = "galleria"
	if Peggiore(Valuta(nostra)) != EsitoOK {
		t.Error("la porta usata dalla galleria stessa va bene")
	}
	sporco := base
	d := *base.Disco
	d.Stato = "Spot Fix Needed"
	sporco.Disco = &d
	if Peggiore(Valuta(sporco)) != EsitoBlocca {
		t.Error("disco da controllare deve bloccare")
	}
	altro := base
	altro.AltroImmich = []string{"immich_server"}
	if Peggiore(Valuta(altro)) != EsitoOK {
		t.Error("un altro Immich è solo un'informazione")
	}
	senza := base
	senza.Hypervisor, senza.VirtFirmware = false, false
	if Peggiore(Valuta(senza)) != EsitoBlocca {
		t.Error("senza virtualizzazione non si può")
	}
	solo := base
	solo.Hypervisor, solo.VirtFirmware = false, true
	if Peggiore(Valuta(solo)) != EsitoOK {
		t.Error("virtualizzazione attiva nel firmware basta")
	}
	vecchio := base
	vecchio.DockerVersione = "25.0.3"
	if Peggiore(Valuta(vecchio)) != EsitoBlocca {
		t.Error("Docker prima della versione 26 deve bloccare")
	}
	for v, atteso := range map[string]bool{"": false, "26.0.0": false, "28.4.0": false, "24.0.7": true, "sconosciuta": false} {
		if dockerVecchio(v) != atteso {
			t.Errorf("Docker %q: vecchio %v, atteso %v", v, !atteso, atteso)
		}
	}
}

func TestDiversi(t *testing.T) {
	dir := t.TempDir()
	file := map[string][]byte{"galleria.yml": []byte("a"), ".env": []byte("b")}
	if diversi(dir, file) {
		t.Error("senza file scritti prima non c'è nulla da aggiornare")
	}
	for nome, b := range file {
		if err := os.WriteFile(filepath.Join(dir, nome), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if diversi(dir, file) {
		t.Error("i file sono uguali")
	}
	file["galleria.yml"] = []byte("nuova")
	if !diversi(dir, file) {
		t.Error("una configurazione nuova va applicata")
	}
	file["galleria.yml"], file["altro.yml"] = []byte("a"), []byte("c")
	if !diversi(dir, file) {
		t.Error("un file in più va applicato")
	}
}

// Immich sposta le foto da "upload" a "library" senza riscriverle solo se stanno nello stesso collegamento.
// Fino al 24/12/2026 ogni cartella aveva il suo, e l'HD scriveva due volte ogni foto.
func TestComposeGalleria(t *testing.T) {
	radice, casa := `/hd`, `/hd/immich`
	if runtime.GOOS == "windows" {
		radice, casa = `D:\`, `D:\immich`
	}
	a := &App{prog: progettoPredefinito(), p: Percorsi{Radice: radice}, macchina: &Macchina{Volti: "cuda"},
		cfg: &Config{NomeDisco: "disco", Destinazione: "immich", Porta: 2284}}
	b, err := a.composeGalleria()
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	for _, c := range []string{
		"source: '" + casa + "'\n        target: /data\n",
		"source: dati\n        target: /data/thumbs\n        volume:\n          subpath: thumbs\n",
		"source: dati\n        target: /data/encoded-video\n        volume:\n          subpath: encoded-video\n",
		"source: '" + radice + "'\n        target: /mnt/archivi/disco\n        read_only: true\n",
		"- '2284:2283'", "immich-machine-learning:${IMMICH_VERSION}-cuda",
	} {
		if !strings.Contains(s, c) {
			t.Errorf("nel compose manca %q:\n%s", c, s)
		}
	}
	for _, c := range cartelleCasa {
		if strings.Contains(s, "target: /data/"+c) {
			t.Errorf("%s ha di nuovo un collegamento suo: l'HD scriverebbe due volte ogni foto", c)
		}
	}
}

func TestVaCopiato(t *testing.T) {
	ora := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	copia := ora.Add(-2 * time.Hour)
	if vaCopiato(ora, ora.Add(-5*time.Minute), copia, 0) {
		t.Error("il telefono sta ancora mandando foto: si aspetta")
	}
	if !vaCopiato(ora, ora.Add(-20*time.Minute), copia, 0) {
		t.Error("finito da 20 minuti: si copia")
	}
	if vaCopiato(ora, ora.Add(-20*time.Minute), copia, 4) {
		t.Error("già 4 copie oggi")
	}
	if vaCopiato(ora, copia.Add(-time.Minute), copia, 0) {
		t.Error("niente di nuovo dopo l'ultima copia")
	}
	if !vaCopiato(ora, ora.Add(-time.Minute), ora.Add(-25*time.Hour), 4) {
		t.Error("una novità che aspetta da più di un giorno si copia comunque")
	}
}

func TestAttesaDopoFallimento(t *testing.T) {
	attese := []time.Duration{2 * time.Minute, 2 * time.Minute, 4 * time.Minute, 8 * time.Minute, 16 * time.Minute, 32 * time.Minute, time.Hour, time.Hour}
	for n, voluta := range attese {
		if g := attesaDopoFallimento(n); g != voluta {
			t.Errorf("dopo %d fallimenti: %s, volevo %s", n, g, voluta)
		}
	}
}

// Gli errori sono quelli veri: l'HD collegato dopo l'accensione di Docker (22/12/2026) e lo stacco forzato di chkdsk.
func TestErroriDocker(t *testing.T) {
	uscita := errors.New("exit status 1")
	manca := `Error response from daemon: invalid mount config for type "bind": bind source path does not exist: /run/desktop/mnt/host/d/immich/upload`
	casi := map[string]string{
		"docker run":     "docker: " + manca + "\n\nRun 'docker run --help' for more information",
		"docker compose": " Container cg_pc_database  Running\n Container cg_pc_server  Starting\n" + manca,
		"dopo chkdsk":    "Error response from daemon: error while creating mount source path '/run/desktop/mnt/host/d': mkdir /run/desktop/mnt/host/d: file exists",
	}
	for nome, testo := range casi {
		if m := messaggioErrore(testo, uscita); !montaggioRotto(errors.New("docker compose up -d: " + m)) {
			t.Errorf("%s: non riconosciuto come HD non visto da Docker: %q", nome, m)
		}
	}
	porta := " Container cg_pc_server  Starting\nError response from daemon: Bind for 0.0.0.0:2284 failed: port is already allocated"
	if e := spiegaErroreDocker(errors.New(messaggioErrore(porta, uscita))); !strings.Contains(e.Error(), "già usata") {
		t.Errorf("porta occupata non spiegata: %v", e)
	}
	if m := messaggioErrore("\n", uscita); m != "exit status 1" {
		t.Errorf("senza testo resta il codice di uscita, non %q", m)
	}
	if montaggioRotto(errors.New("bind source path does not exist: /home/foto")) {
		t.Error("su Linux una cartella che manca non è un problema di Docker Desktop")
	}
}

func TestMontaHD(t *testing.T) {
	if g, v := montaHD(`D:\`, "/hd", true), `type=bind,source=D:\,target=/hd,readonly`; g != v {
		t.Errorf("%s, volevo %s", g, v)
	}
	if g, v := montaHD(`D:\foto, video`, "/a", false), `type=bind,"source=D:\foto, video",target=/a`; g != v {
		t.Errorf("%s, volevo %s", g, v)
	}
}
