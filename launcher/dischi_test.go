package main

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

// Collegamenti veri di Docker Desktop, raccolti il 25/12/2026 con due HD collegati: per ogni disco ce n'è uno visibile
// e due nascosti sotto altri, uno per spazio.
const spaziVeri = `@ 1 mnt:[4026532239]
173 158 8:48 / / rw,relatime - ext4 /dev/sdd rw,discard,errors=remount-ro,data=ordered
267 173 0:105 / /mnt/host/d rw,noatime - 9p D:\134 rw,aname=drvfs;path=D:\;uid=0;gid=0;metadata;symlinkroot=/mnt/host/,cache=5,access=client
268 173 0:106 / /mnt/host/e rw,noatime - 9p E:\134 rw,aname=drvfs;path=E:\;uid=0;gid=0;metadata;symlinkroot=/mnt/host/,cache=5,access=client
613 173 8:48 /mnt /mnt rw,relatime shared:227 - ext4 /dev/sdd rw,discard,errors=remount-ro,data=ordered
623 613 0:105 / /mnt/host/d rw,noatime shared:260 - 9p D:\134 rw,aname=drvfs;path=D:\;uid=0;gid=0;metadata;symlinkroot=/mnt/host/,cache=5
624 613 0:106 / /mnt/host/e rw,noatime shared:261 - 9p E:\134 rw,aname=drvfs;path=E:\;uid=0;gid=0;metadata;symlinkroot=/mnt/host/,cache=5
@ 213 mnt:[4026532315]
394 539 8:48 / /parent-distro rw,relatime - ext4 /dev/sdd rw,discard,errors=remount-ro,data=ordered
535 394 0:105 / /parent-distro/mnt/host/d rw,noatime - 9p D:\134 rw,aname=drvfs;path=D:\;uid=0;gid=0;metadata,cache=5
536 394 0:106 / /parent-distro/mnt/host/e rw,noatime - 9p E:\134 rw,aname=drvfs;path=E:\;uid=0;gid=0;metadata,cache=5
539 290 0:116 / / rw,relatime - overlay overlay rw,lowerdir=/tmp/docker-desktop-root-ro
799 394 8:48 /mnt /parent-distro/mnt rw,relatime shared:227 - ext4 /dev/sdd rw,discard
810 799 0:105 / /parent-distro/mnt/host/d rw,noatime shared:260 - 9p D:\134 rw,aname=drvfs;path=D:\;uid=0;gid=0;metadata,cache=5
811 799 0:67 / /parent-distro/mnt/host/wsl/cloud-gallery/x/dischi/ssd rw,noatime shared:95 - 9p E:\134immich rw,aname=drvfs;path=E:\immich;uid=0;gid=0,cache=5
= mnt:[4026532239]
`

func TestMosse(t *testing.T) {
	s := leggiSpazi(strings.ReplaceAll(spaziVeri, "\n", "\r\n"))
	if len(s) != 2 || !s[0].mio || s[1].mio || s[1].pid != 213 || len(s[0].collegamenti) != 6 {
		t.Fatalf("spazi letti male: %+v", s)
	}
	attese := []mossa{
		{pid: 1, mio: true, punto: "/mnt/host/e"},
		{pid: 1, mio: true, punto: "/mnt/host/e", copertura: "/mnt"},
		{pid: 213, punto: "/parent-distro/mnt/host/wsl/cloud-gallery/x/dischi/ssd"},
		{pid: 213, punto: "/parent-distro/mnt/host/e", copertura: "/parent-distro/mnt"},
	}
	if m := mosse(s, "e"); !reflect.DeepEqual(m, attese) {
		t.Errorf("mosse per E:\n%+v\nattese\n%+v", m, attese)
	}
	if m := mosse(s, "F"); len(m) != 0 {
		t.Errorf("nessun disco F: %+v", m)
	}
	testo := scriptMosse(attese)
	for _, x := range []string{"umount '/mnt/host/e'", `x '/mnt' '/mnt/host/e'`, "nsenter -t 213 -m -p umount", "nsenter -t 213 -m -p sh -c", "mount --move $T \"$1\""} {
		if !strings.Contains(testo, x) {
			t.Errorf("nello script manca %q:\n%s", x, testo)
		}
	}
	if strings.Contains(testo, "umount -l") || strings.Contains(testo, "umount -f") {
		t.Error("lo stacco non deve mai essere forzato")
	}
}

func TestApici(t *testing.T) {
	if r := apici(`D:\l'estate`); r != `'D:\l'\''estate'` {
		t.Errorf("apici: %s", r)
	}
}

func TestLeggiDistribuzioni(t *testing.T) {
	if r := leggiDistribuzioni("\ufeffUbuntu\r\ndocker-desktop\r\n\r\n"); !reflect.DeepEqual(r, []string{"Ubuntu", "docker-desktop"}) {
		t.Errorf("distribuzioni: %v", r)
	}
	if r := leggiDistribuzioni("U\x00b\x00u\x00n\x00t\x00u\x00\r\x00\n\x00"); !reflect.DeepEqual(r, []string{"Ubuntu"}) {
		t.Errorf("con caratteri larghi: %v", r)
	}
	if r := leggiDistribuzioni("Non sono presenti distribuzioni in esecuzione.\r\n"); len(r) != 0 {
		t.Errorf("nessuna accesa: %v", r)
	}
}

func TestNomiChiTiene(t *testing.T) {
	wsl := `32128|\Device\HarddiskVolume3\Windows\System32\dllhost.exe|C:\WINDOWS\system32\DllHost.exe /Processid:{DFB65C4C-B34F-435D-AFE9-A86218684AA8}`
	casi := []struct{ testo, attesa string }{
		{wsl + "\r\n4|System|", "la parte Linux di Windows"},
		{"4|System|", "Windows stesso"},
		{`10|\Device\X\Windows\explorer.exe|C:\Windows\Explorer.EXE` + "\n" + `11|\Device\X\vlc.exe|vlc E:\film.mkv` + "\n4|System|", "Esplora file, vlc"},
		{"", ""},
	}
	for _, c := range casi {
		if r := strings.Join(nomiChiTiene(c.testo), ", "); r != c.attesa {
			t.Errorf("%q: %q, atteso %q", c.testo, r, c.attesa)
		}
	}
}

func TestNomiDischi(t *testing.T) {
	ssd := Volume{Etichetta: "Volume", Totale: 489e9, DettagliDisco: DettagliDisco{Tipo: "SSD", Grandezza: 512110190592}}
	casi := []struct {
		v            Volume
		titolo, nome string
	}{
		{ssd, "SSD da 512 GB", "ssd-512gb"},
		{Volume{Etichetta: "", Totale: 1000170586112, DettagliDisco: DettagliDisco{Tipo: "Unspecified", Grandezza: 1000204886016}}, "HD da 1 TB", "hd-1tb"},
		{Volume{Etichetta: "Foto di Àngela!", Totale: 2e12}, "Foto di Àngela!", "foto-di-ngela"},
		{Volume{Etichetta: "Elements", Totale: 1500e9}, "HD da 1,5 TB", "hd-1-5tb"},
	}
	for _, c := range casi {
		titolo := titoloDisco(c.v)
		if nome := nomeDisco(titolo, map[string]bool{}); titolo != c.titolo || nome != c.nome {
			t.Errorf("%q → %q, %q; attesi %q, %q", c.v.Etichetta, titolo, nome, c.titolo, c.nome)
		}
	}
	if n := nomeDisco("SSD da 512 GB", map[string]bool{"ssd-512gb": true, "ssd-512gb-2": true}); n != "ssd-512gb-3" {
		t.Errorf("nome già preso: %s", n)
	}
}

func appDiProva(t *testing.T) *App {
	t.Helper()
	a := &App{prog: progettoPredefinito(), locale: &StatoLocale{}, fine: make(chan struct{}), sveglia: make(chan struct{}, 1), dischi: map[string]*Disco{}}
	a.p = Percorsi{Radice: t.TempDir(), Locale: t.TempDir()}
	a.cfg = &Config{NomeDisco: "francesco-1tb", Seriale: "AAAA1111"}
	a.presente = true
	return a
}

func TestSegnaDischi(t *testing.T) {
	a := appDiProva(t)
	ora := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	pc := Volume{Radice: `C:\`, Seriale: "CCCC", DettagliDisco: DettagliDisco{Avvio: true, Letti: true}}
	hd := Volume{Radice: `D:\`, Seriale: "AAAA1111", Etichetta: "Francesco 1Tb", Totale: 1e12, Libero: 3e11, DettagliDisco: DettagliDisco{Letti: true, Attacco: "USB", Numero: 2, Modello: "WD Elements 1023"}}
	ssd := Volume{Radice: `E:\`, Seriale: "BBBB2222", Etichetta: "Volume", Totale: 489e9, DettagliDisco: DettagliDisco{Letti: true, Attacco: "USB", Tipo: "SSD", Grandezza: 512e9, Numero: 1}}
	nonLetto := ssd
	nonLetto.DettagliDisco = DettagliDisco{Numero: -1}

	a.segnaDischi([]Volume{pc, hd, nonLetto}, ora)
	if len(a.dischi) != 1 || !a.dischi["AAAA1111"].Noto || a.dischi["AAAA1111"].Nome != "francesco-1tb" || a.dischi["AAAA1111"].Titolo != "Francesco 1Tb" {
		t.Fatalf("all'inizio solo l'HD della galleria: %+v", a.dischi)
	}
	a.segnaDischi([]Volume{pc, hd, ssd}, ora)
	d := a.dischi["BBBB2222"]
	if d == nil || d.Noto || d.Titolo != "SSD da 512 GB" || d.Nome != "ssd-512gb" {
		t.Fatalf("disco nuovo: %+v", d)
	}
	v := a.vistaDischi(context.Background())
	if v.PC == nil || v.PC.Radice != `C:\` || len(v.Dischi) != 2 || !v.Dischi[0].InUso || !v.Dischi[1].Nuovo || !v.Dischi[1].Collegato || v.Dischi[1].Salute != "buona" {
		t.Errorf("pagina con un disco nuovo: %+v", v)
	}

	// un disco mai scelto si dimentica quando se ne va, uno aggiunto resta
	a.segnaDischi([]Volume{pc, hd}, ora)
	if a.dischi["BBBB2222"] != nil {
		t.Error("un disco nuovo mai aggiunto non va ricordato")
	}
	a.segnaDischi([]Volume{pc, hd, ssd}, ora)
	if err := a.aggiungiDisco("BBBB2222"); err != nil {
		t.Fatal(err)
	}
	dopo := ora.Add(time.Hour)
	frasi := a.segnaDischi([]Volume{pc, hd}, dopo)
	if d := a.dischi["BBBB2222"]; d == nil || !d.Visto.Equal(dopo) || len(frasi) != 1 || frasi[0] != "disco scollegato: SSD da 512 GB" {
		t.Errorf("disco aggiunto e poi scollegato: %+v %v", d, frasi)
	}
	// torna con un'altra lettera: è lo stesso
	ssd.Radice = `F:\`
	if frasi := a.segnaDischi([]Volume{pc, hd, ssd}, dopo); len(frasi) != 1 || a.dischi["BBBB2222"].Lettera != `F:\` || len(a.dischi) != 2 {
		t.Errorf("tornato con un'altra lettera: %v %+v", frasi, a.dischi["BBBB2222"])
	}

	if err := a.ignoraDisco("AAAA1111"); err == nil {
		t.Error("l'HD della galleria non si può ignorare")
	}
	if err := a.rinominaDisco("BBBB2222", "francesco 1tb"); err == nil {
		t.Error("due dischi con lo stesso nome")
	}
	if err := a.rinominaDisco("BBBB2222", "  SSD   vecchio "); err != nil || a.dischi["BBBB2222"].Titolo != "SSD vecchio" || a.dischi["BBBB2222"].Nome != "ssd-512gb" {
		t.Errorf("rinominare cambia solo ciò che si legge: %v %+v", err, a.dischi["BBBB2222"])
	}
	if err := a.dimenticaDisco("BBBB2222"); err == nil {
		t.Error("un disco collegato non si dimentica")
	}

	// l'elenco si ritrova dopo un riavvio, e su un altro PC arriva con l'HD
	b := &App{prog: a.prog, p: a.p, locale: &StatoLocale{}}
	b.caricaDischi()
	if len(b.dischi) != 2 || b.dischi["BBBB2222"].Titolo != "SSD vecchio" {
		t.Errorf("riletto dal PC: %+v", b.dischi)
	}
	b.p.Locale, b.presente = t.TempDir(), true
	b.caricaDischi()
	if len(b.dischi) != 2 {
		t.Errorf("riletto dall'HD su un PC nuovo: %+v", b.dischi)
	}
}

func TestStessaUnita(t *testing.T) {
	a := appDiProva(t)
	uno := Volume{Radice: `F:\`, Seriale: "1", DettagliDisco: DettagliDisco{Letti: true, Numero: 3}}
	due := Volume{Radice: `G:\`, Seriale: "2", DettagliDisco: DettagliDisco{Letti: true, Numero: 3}}
	altro := Volume{Radice: `H:\`, Seriale: "3", DettagliDisco: DettagliDisco{Letti: true, Numero: 4}}
	a.volumi = []Volume{uno, due, altro}
	if v := a.sullaStessaUnita(uno); len(v) != 2 || v[1].Seriale != "2" {
		t.Errorf("due partizioni dello stesso disco: %+v", v)
	}
}

func TestSegnaTolti(t *testing.T) {
	a := appDiProva(t)
	ora := time.Now()
	ssd := Volume{Radice: `E:\`, Seriale: "BBBB2222", DettagliDisco: DettagliDisco{Letti: true}}
	nuovo := Volume{Radice: `F:\`, Seriale: "CCCC3333", DettagliDisco: DettagliDisco{Letti: true}}
	a.segnaDischi([]Volume{ssd, nuovo}, ora)
	_ = a.aggiungiDisco("BBBB2222")
	a.segnaTolti([]Volume{ssd, nuovo})
	if len(a.volumi) != 0 || a.dischi["BBBB2222"] == nil || a.dischi["CCCC3333"] != nil {
		t.Errorf("espulsi: %+v %+v", a.volumi, a.dischi)
	}
	if frasi := a.segnaDischi(nil, ora); len(frasi) != 0 {
		t.Errorf("non va detto due volte: %v", frasi)
	}
}

func TestSorgenti(t *testing.T) {
	a := appDiProva(t)
	dir := a.p.CG("anteprime")
	if m := a.montaDaHD(dir, "/a", false); !strings.Contains(m, sorgenteDocker(dir)) {
		t.Errorf("collegamento diretto: %s", m)
	}
	a.locale.Vista = vistaWSL
	if m := a.montaDaHD(dir, "/a", true); m != "type=bind,source=/run/desktop/mnt/host/wsl/cloud-gallery/cloud-gallery-pc/servizio/francesco-1tb/anteprime,target=/a,readonly" {
		t.Errorf("con la vista: %s", m)
	}
	if s := a.sorgenteCasa(); s != "/run/desktop/mnt/host/wsl/cloud-gallery/cloud-gallery-pc/dischi/francesco-1tb" {
		t.Errorf("cartella del telefono: %s", s)
	}
	b, err := a.composeGalleria()
	if err != nil || !strings.Contains(string(b), "propagation: rslave") || !strings.Contains(string(b), "target: /mnt/archivi\n") {
		t.Errorf("compose con la vista: %v\n%s", err, b)
	}
	a.locale.Vista = vistaDiretta
	if b, _ := a.composeGalleria(); strings.Contains(string(b), "rslave") || !strings.Contains(string(b), "target: /mnt/archivi/francesco-1tb") {
		t.Errorf("compose diretto:\n%s", b)
	}
	a.locale.Vista = ""
	if !a.composeCambiato() {
		t.Error("dopo l'aggiornamento la galleria va riaccesa una volta nel modo nuovo")
	}
}

// TestVeroDisco prova sul PC vero ad agganciare un disco a Docker e a farlo lasciare, in sola lettura e senza espellerlo.
// Solo a richiesta: CG_VERO=E, con Docker acceso.
func TestVeroDisco(t *testing.T) {
	lettera := os.Getenv("CG_VERO")
	if lettera == "" {
		t.Skip("solo a richiesta")
	}
	ctx := context.Background()
	a := &App{prog: Progetto{Nome: "cg-prova-vero", Prefisso: "cg_prova_vero"}, locale: &StatoLocale{}}
	x := Aggancio{Nome: "prova", Radice: lettera + `:\`}
	t0 := time.Now()
	nuovi, err := a.aggancia(ctx, x, false)
	if err != nil || !nuovi {
		t.Fatalf("aggancia: %v %v", nuovi, err)
	}
	t.Logf("agganciato in %v", time.Since(t0).Round(time.Millisecond))
	if di, err := a.aggancia(ctx, x, false); err != nil || di {
		t.Errorf("la seconda volta non deve rifare nulla: %v %v", di, err)
	}
	fonte := cartellaVistaMotore + "/" + a.prog.Nome + "/archivi"
	out, err := eseguiDocker(ctx, time.Minute, "run", "--rm", "--network", "none", "--mount", "type=bind,source="+fonte+",target=/x,readonly,bind-propagation=rslave",
		"--entrypoint", "sh", "ghcr.io/immich-app/immich-server:v4.0.0", "-c", "ls /x/prova | wc -l; touch /x/prova/no 2>&1 | head -1")
	t.Logf("visto da un contenitore: %s (%v)", strings.ReplaceAll(strings.TrimSpace(out), "\n", " | "), err)
	if err := a.sgancia(ctx, x.Nome, false); err != nil {
		t.Errorf("sgancia: %v", err)
	}
	t0 = time.Now()
	if err := a.liberaDisco(ctx, lettera); err != nil {
		t.Fatalf("libera: %v", err)
	}
	t.Logf("lasciato da tutti in %v", time.Since(t0).Round(time.Millisecond))
	for _, d := range distribuzioniAccese(ctx) {
		for _, f := range []bool{false, true} {
			if out, err := eseguiWSL(ctx, d, f, scriptSpazi); err == nil {
				if m := mosse(leggiSpazi(out), lettera); len(m) > 0 {
					t.Errorf("%s (finestre %v) lo tiene ancora: %+v", d, f, m)
				}
			}
		}
	}
	rimettiInUbuntu(ctx, lettera)
	det, err := dettagliDischi(ctx)
	t.Logf("dischi visti da Windows: %d (%v)", len(det), err)
	for r, d := range det {
		t.Logf("  %s %s %s %s avvio=%v salute=%s pnp=%v", r, d.Modello, d.Tipo, d.Attacco, d.Avvio, d.Salute, d.PNP != "")
	}
	_ = os.RemoveAll(filepath.Join(os.TempDir(), "cloud-gallery-prova"))
}
