package main

import (
	"testing"
	"time"
)

func g(s string) int32 {
	v, ok := leggiGiorno(s)
	if !ok {
		panic(s)
	}
	return v
}

func TestGranularita(t *testing.T) {
	casi := []struct {
		da, a, attesa string
	}{
		{"2026-01-01", "2026-01-01", "giorno"},
		{"2026-01-01", "2026-04-02", "giorno"}, // 92 giorni
		{"2026-01-01", "2026-04-03", "mese"},   // 93 giorni
		{"2024-01-01", "2026-12-31", "mese"},   // 36 mesi
		{"2023-12-31", "2026-12-31", "anno"},   // 37 mesi
		{"2005-06-10", "2026-12-22", "anno"},
	}
	for _, c := range casi {
		if r := scegliGranularita(g(c.da), g(c.a)); r != c.attesa {
			t.Errorf("%s..%s: %s, atteso %s", c.da, c.a, r, c.attesa)
		}
	}
}

func TestColonneParziali(t *testing.T) {
	iv := colonneTra(g("2026-01-15"), g("2026-04-10"), "mese")
	if len(iv) != 4 {
		t.Fatalf("colonne: %d", len(iv))
	}
	if testoGiorno(iv[0].da) != "2026-01-15" || testoGiorno(iv[0].a) != "2026-01-31" {
		t.Errorf("prima colonna: %s..%s", testoGiorno(iv[0].da), testoGiorno(iv[0].a))
	}
	if testoGiorno(iv[1].da) != "2026-02-01" || testoGiorno(iv[1].a) != "2026-02-28" {
		t.Errorf("febbraio: %s..%s", testoGiorno(iv[1].da), testoGiorno(iv[1].a))
	}
	if testoGiorno(iv[3].da) != "2026-04-01" || testoGiorno(iv[3].a) != "2026-04-10" {
		t.Errorf("ultima colonna: %s..%s", testoGiorno(iv[3].da), testoGiorno(iv[3].a))
	}
	anni := colonneTra(g("2019-07-01"), g("2026-02-01"), "anno")
	if len(anni) != 8 || testoGiorno(anni[0].a) != "2019-12-31" || testoGiorno(anni[7].da) != "2026-01-01" {
		t.Errorf("anni: %d colonne", len(anni))
	}
	giorni := colonneTra(g("2024-02-27"), g("2024-03-01"), "giorno")
	if len(giorni) != 4 { // anno bisestile: 27, 28, 29 febbraio, 1 marzo
		t.Errorf("giorni: %d", len(giorni))
	}
}

func TestRaggruppa(t *testing.T) {
	voci := []Voce{
		{Byte: 100, Giorno: g("2026-01-15"), Tipo: TipoFoto, Galleria: true},
		{Byte: 200, Giorno: g("2026-01-31"), Tipo: TipoVideo, Galleria: true},
		{Byte: 50, Giorno: g("2026-03-02"), Tipo: TipoAltro},
		{Byte: 70, Giorno: 0, Tipo: TipoFoto, Galleria: true},
		{Byte: 999, Giorno: g("2025-12-31"), Tipo: TipoFoto, Galleria: true}, // fuori periodo
	}
	l := Raggruppa(voci, g("2026-01-01"), g("2026-04-30"), false, "")
	if l.Granularita != "mese" || len(l.Colonne) != 4 {
		t.Fatalf("granularità %s, %d colonne", l.Granularita, len(l.Colonne))
	}
	gen := l.Colonne[0]
	if gen.Byte[TipoFoto] != 100 || gen.Byte[TipoVideo] != 200 || gen.File[TipoFoto] != 1 {
		t.Errorf("gennaio: %+v", gen.Somma)
	}
	if l.Colonne[1].Byte != [3]int64{} {
		t.Errorf("febbraio deve essere vuoto: %+v", l.Colonne[1].Somma)
	}
	if l.Colonne[2].Byte[TipoAltro] != 50 {
		t.Errorf("marzo: %+v", l.Colonne[2].Somma)
	}
	if l.SenzaData.Byte[TipoFoto] != 70 {
		t.Errorf("senza data: %+v", l.SenzaData)
	}
	if l.Totale.Byte[TipoFoto] != 100 {
		t.Errorf("totale foto: %d", l.Totale.Byte[TipoFoto])
	}
	sg := Raggruppa(voci, g("2026-01-01"), g("2026-04-30"), true, "")
	if sg.Colonne[2].Byte[TipoAltro] != 0 {
		t.Errorf("solo galleria: l'altro file non deve contare")
	}
	if l.Colonne[0].Etichetta != "gen 2026" {
		t.Errorf("etichetta: %s", l.Colonne[0].Etichetta)
	}
}

func TestPeriodoEDate(t *testing.T) {
	voci := []Voce{{Giorno: g("2010-05-01")}, {Giorno: 0}, {Giorno: g("2026-12-01")}}
	da, a := Periodo(voci, false)
	if testoGiorno(da) != "2010-05-01" || testoGiorno(a) != "2026-12-01" {
		t.Errorf("periodo: %s..%s", testoGiorno(da), testoGiorno(a))
	}
	oggi := giornoDi(time.Date(2026, 12, 22, 0, 0, 0, 0, time.UTC))
	if dataPlausibile(g("1980-01-01"), oggi) || dataPlausibile(g("2030-01-01"), oggi) || !dataPlausibile(g("2026-12-22"), oggi) {
		t.Error("date plausibili sbagliate")
	}
}
