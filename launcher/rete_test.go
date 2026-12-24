package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

var (
	casa      = Rete{Nome: "Casa", Interfaccia: "Wi-Fi", Categoria: "Private", IPv4: []string{"192.168.1.20"}}
	altraCasa = Rete{Nome: "Altra casa", Interfaccia: "Wi-Fi", Categoria: "Private", IPv4: []string{"192.168.8.44"}}
	bar       = Rete{Nome: "Bar", Interfaccia: "Wi-Fi", Categoria: "Public", IPv4: []string{"10.0.0.5"}}
	tailscale = Rete{Nome: "Tailscale", Interfaccia: "Tailscale", Categoria: "Private", IPv4: []string{"100.64.1.2"}}
)

// La scheda del PC scritta dalle prime versioni aveva una rete sola: non si deve perdere.
func TestReteDelleVecchieVersioni(t *testing.T) {
	var m Macchina
	vecchia := `{"id":"x","rete_casa":"Casa","interfaccia":"Wi-Fi","volti":"cuda","primo_uso":"2026-12-22T22:50:00+01:00"}`
	if err := json.Unmarshal([]byte(vecchia), &m); err != nil {
		t.Fatal(err)
	}
	m.sistemaReti()
	m.sistemaReti() // due volte non raddoppia
	m.aggiungiRete("Altra casa", time.Now())
	m.aggiungiRete("ALTRA CASA", time.Now())
	if len(m.Reti) != 2 || m.Reti[0].Nome != "Casa" || m.Reti[0].Dal.IsZero() || m.Reti[1].Nome != "Altra casa" {
		t.Fatalf("reti: %+v", m.Reti)
	}
	b, _ := json.Marshal(m)
	if strings.Contains(string(b), "rete_casa") || !strings.Contains(string(b), `"volti":"cuda"`) {
		t.Errorf("scheda riscritta: %s", b)
	}
	var nuova Macchina
	if json.Unmarshal(b, &nuova) != nil || !nuova.conosceRete("casa") || !nuova.conosceRete("Altra casa") {
		t.Errorf("riletta: %+v", nuova.Reti)
	}
	vuota := &Macchina{}
	vuota.sistemaReti()
	if len(vuota.Reti) != 0 {
		t.Error("un PC nuovo non ha reti autorizzate")
	}
}

func TestRetiAutorizzate(t *testing.T) {
	m := &Macchina{}
	m.aggiungiRete("Casa", time.Now())
	m.aggiungiRete("Altra casa", time.Now())
	pubblica := casa
	pubblica.Categoria = "Public" // la persona l'ha rimessa pubblica nelle impostazioni di Windows
	casi := []struct {
		nome    string
		reti    []Rete
		m       *Macchina
		frase   string
		fuori   string
		privata bool
	}{
		{"prima rete", []Rete{casa, tailscale}, m, "Casa (autorizzata)", "", false},
		{"seconda rete, senza toccare la prima", []Rete{altraCasa, tailscale}, m, "Altra casa (autorizzata)", "", false},
		{"rete pubblica", []Rete{bar, tailscale}, m, "Bar (non autorizzata)", "Bar", false},
		{"cavo di casa e Wi-Fi del bar", []Rete{bar, casa}, m, "Bar (non autorizzata), Casa (autorizzata)", "", false},
		{"rimessa pubblica in Windows", []Rete{pubblica}, m, "Casa (non autorizzata)", "Casa", false},
		{"privata per Windows ma mai scelta", []Rete{casa}, &Macchina{}, "Casa (non autorizzata)", "Casa", true},
		{"solo Tailscale", []Rete{tailscale}, m, "nessuna", "", false},
		{"nessuna rete", nil, m, "nessuna", "", false},
		{"HD mai collegato", []Rete{casa}, nil, "Casa (non autorizzata)", "Casa", true},
	}
	for _, c := range casi {
		v := vediReti(c.reti, c.m)
		if f := descriviReti(v); f != c.frase {
			t.Errorf("%s: %q, atteso %q", c.nome, f, c.frase)
		}
		fuori, privata := retiFuori(v)
		if strings.Join(fuori, ",") != c.fuori || privata != c.privata {
			t.Errorf("%s: fuori %v privata %v", c.nome, fuori, privata)
		}
		p, c2 := problemaRete(v)
		if c2 != (c.fuori != "") || (c2 && (!strings.Contains(p.Spiegazione, c.fuori) || p.Vai != "rete")) {
			t.Errorf("%s: problema %+v", c.nome, p)
		}
	}
	if vediReti(nil, m) == nil {
		t.Error("la pagina si aspetta un elenco, anche vuoto")
	}
}

// I nomi sono quelli visti davvero nel registro di Windows il 22 e il 24/12/2026.
func TestGuardaHD(t *testing.T) {
	const v6, v7 = `\Device\HarddiskVolume6`, `\Device\HarddiskVolume7`
	casi := []struct {
		nome              string
		trovato, presente bool
		prima, ora        string
		attesa            mossaHD
	}{
		{"sempre collegato", true, true, v6, v6, hdUguale},
		{"mai collegato", false, false, "", "", hdUguale},
		{"primo collegamento", true, false, "", v7, hdCollegato},
		{"staccato", false, true, v6, "", hdSparito},
		{"ricollegato dopo due giorni", true, false, v6, v7, hdCollegato},
		{"tolto e rimesso in meno di un minuto", true, true, v6, v7, hdCollegato},
		{"espulsione rifiutata: la lettera sparisce e torna", true, false, v6, v6, hdRiapparso},
		{"Linux, senza nome: ricompare", true, false, "", "", hdCollegato},
		{"Linux, senza nome: sempre lì", true, true, "", "", hdUguale},
	}
	for _, c := range casi {
		if r := guardaHD(c.trovato, c.presente, c.prima, c.ora); r != c.attesa {
			t.Errorf("%s: %d, atteso %d", c.nome, r, c.attesa)
		}
	}
}
