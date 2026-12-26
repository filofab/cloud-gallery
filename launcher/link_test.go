package main

import (
	"crypto/sha1"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"hash/crc32"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func improntaSHA1(b []byte) string { h := sha1.Sum(b); return hex.EncodeToString(h[:]) }

// corretto rimette a posto la somma di controllo dell'intestazione di un PNG modificato.
func corretto(png []byte) { binary.BigEndian.PutUint32(png[29:33], crc32.ChecksumIEEE(png[12:29])) }

func ingressoDiProva(t *testing.T) *Ingresso {
	t.Helper()
	a := &App{prog: progettoPredefinito(), locale: &StatoLocale{}, o: Opzioni{Progetto: "prova"}, presente: true}
	a.p = Percorsi{Radice: t.TempDir(), Locale: t.TempDir()}
	finto := filepath.Join(t.TempDir(), "hd")
	_ = os.MkdirAll(finto, 0o755)
	b, _ := json.Marshal(map[string]any{"seriale": "F1", "libero": int64(100e9), "totale": int64(1e12)})
	_ = os.WriteFile(filepath.Join(finto, ".finto-disco.json"), b, 0o644)
	t.Setenv("CG_DISCHI_FINTI", finto)
	a.cfg = &Config{Seriale: "F1", NomeDisco: "hd"}
	a.ingresso = nuovoIngresso(a)
	return a.ingresso
}

func TestIngressoParteChiuso(t *testing.T) {
	i := ingressoDiProva(t)
	id := "03c4694a-3e1e-4fb0-bfec-11c1b97d5078"
	if i.nome() != "" || i.aperto(id) || i.indirizzoPerImmich() != "" {
		t.Fatal("senza una scelta della persona deve essere tutto chiuso")
	}
	i.scelta.Aperti[id] = time.Now()
	if i.aperto(id) {
		t.Error("con i link pubblici spenti nessun link è aperto")
	}
	i.scelta.Attivo, i.scelta.Indirizzo = true, "https://galleria.prova.ts.net"
	if !i.aperto(id) || i.nome() != "galleria.prova.ts.net" || i.indirizzoPerImmich() != "https://galleria.prova.ts.net" {
		t.Error("link acceso ma non aperto")
	}
	if err := i.salva(); err != nil {
		t.Fatal(err)
	}
	if j := nuovoIngresso(i.a); !j.aperto(id) {
		t.Error("la scelta va ricordata")
	}
	if (*Ingresso)(nil).indirizzoPerImmich() != "" {
		t.Error("senza ingresso non c'è indirizzo")
	}
}

func TestLimiteDeiCaricamenti(t *testing.T) {
	i := ingressoDiProva(t)
	a, err := i.prenota(3e9)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := i.prenota(3e9); err != errLimite {
		t.Errorf("due caricamenti insieme superano i 5 GB: %v", err)
	}
	a(1e9)
	b, err := i.prenota(3e9)
	if err != nil {
		t.Errorf("dopo averne usato 1 ce ne stanno altri 3: %v", err)
	} else {
		b(0) // non riuscito: non conta
	}
	if i.uso.ByteOggi != 1e9 || i.uso.FileOggi != 1 || i.prenotati != 0 || i.inArrivo != 0 {
		t.Errorf("conti: %+v prenotati %d", i.uso, i.prenotati)
	}
	i.uso.Giorno = "2020-01-01"
	if c, err := i.prenota(4.9e9); err != nil {
		t.Errorf("il giorno dopo si riparte: %v", err)
	} else {
		c(0)
	}
	if err := i.impostaLimite(150); err != nil {
		t.Fatal(err)
	}
	if _, err := i.prenota(90e9); err != errPosto {
		t.Errorf("sull'HD devono restare liberi 20 GB: %v", err)
	}
	if i.impostaLimite(0) == nil || i.impostaLimite(1000) == nil {
		t.Error("limiti assurdi")
	}
}

func TestLeggiTailscale(t *testing.T) {
	base := `{"BackendState":"%S","CertDomains":["galleria.tail1.ts.net"],"Self":{"DNSName":"galleria.tail1.ts.net.","CapMap":{%C}}}`
	fai := func(stato, cap string) StatoTailscale {
		return leggiTailscale([]byte(strings.NewReplacer("%S", stato, "%C", cap).Replace(base)))
	}
	if s := fai("Running", `"https":null,"funnel":null`); s.Problema != "" || s.Nome != "galleria.tail1.ts.net" {
		t.Errorf("tutto a posto: %+v", s)
	}
	for _, c := range [][3]string{{"Stopped", `"funnel":null`, "spento"}, {"NeedsLogin", "", "account"}, {"Running", `"https":null`, "Funnel"}} {
		if s := fai(c[0], c[1]); !strings.Contains(s.Problema, c[2]) {
			t.Errorf("%s: %q", c[0], s.Problema)
		}
	}
	if s := leggiTailscale([]byte("non json")); s.Problema == "" {
		t.Error("risposta incomprensibile")
	}
}

func TestPubblicaVerso(t *testing.T) {
	leggi := func(s string) serveTailscale {
		var x serveTailscale
		if err := json.Unmarshal([]byte(s), &x); err != nil {
			t.Fatal(err)
		}
		return x
	}
	nome, meta := "galleria.tail1.ts.net", "http://127.0.0.1:2285"
	con := func(proxy, funnel string) serveTailscale {
		return leggi(`{"TCP":{"443":{"HTTPS":true}},"Web":{"` + nome + `:443":{"Handlers":{"/":{"Proxy":"` + proxy + `"}}}},"AllowFunnel":{` + funnel + `}}`)
	}
	casi := []struct {
		s                serveTailscale
		nostro, occupata bool
	}{
		{leggi(`{}`), false, false},
		{con(meta, `"`+nome+`:443":true`), true, false},
		{con(meta, ``), false, false},                                         // nostro, ma non aperto a internet: si rifà
		{con("http://127.0.0.1:2287", `"`+nome+`:443":true`), false, false},   // nostro, di un'altra volta
		{con("http://127.0.0.1:3000", `"`+nome+`:443":true`), false, true},    // della persona: non si tocca
		{leggi(`{"TCP":{"443":{"TCPForward":"127.0.0.1:22"}}}`), false, true}, // idem
		{leggi(`{"TCP":{"443":{"HTTPS":true}},"Web":{"vecchio.tail1.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:9"}}}}}`), false, true},
	}
	for n, c := range casi {
		if a, b := c.s.pubblicaVerso(nome, 443, meta); a != c.nostro || b != c.occupata {
			t.Errorf("caso %d: %v %v", n, a, b)
		}
	}
	if indirizzoPubblico(nome, 443) != "https://"+nome || indirizzoPubblico(nome, 8443) != "https://"+nome+":8443" {
		t.Error("indirizzi")
	}
}

func TestUnisciRighe(t *testing.T) {
	r := unisciRighe([][]string{{"a", "b", "c"}, {"d", "ini"}, {"zio", "f"}, {"g", "h", "i"}}, 3)
	if len(r) != 3 || r[1][1] != "ini\nzio" || r[1][2] != "f" || r[2][0] != "g" {
		t.Errorf("%q", r)
	}
}
