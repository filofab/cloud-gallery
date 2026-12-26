package main

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func quando(s string) int64 {
	t, err := time.Parse("2006-01-02 15:04", s)
	if err != nil {
		panic(err)
	}
	return t.Unix()
}

// Due dischi: quello della galleria e un SSD con delle copie, un documento e le stesse foto protette.
func ricercaDiProva(a *App) (*ricerca, []Disco, map[string]*Indice, *DatiImmich) {
	dischi := []Disco{{Seriale: "AAAA1111", Nome: "francesco-1tb", Titolo: "Francesco 1Tb"}, {Seriale: "BBBB2222", Nome: "ssd", Titolo: "SSD"}}
	m := time.Date(2024, 5, 1, 12, 0, 0, 0, time.Local).Unix()
	indici := map[string]*Indice{
		"francesco-1tb": {Creato: time.Now(), Voci: []VoceIndice{
			{P: "foto/Festa/IMG_1.JPG", B: 100, M: m},
			{P: "immich/library/admin/2025/01/02/IMG_2.heic", B: 200, M: m},
			{P: "immich/library/admin/2025/01/02/cancellata.jpg", B: 201, M: m},
			{P: "immich/library/admin/2025/01/03/segreta.jpg", B: 300, M: m},
			{P: "immich/thumbs/x/y.webp", B: 5, M: m},
			{P: "foto/desktop.ini", B: 1, M: m},
		}},
		"ssd": {Creato: time.Now(), Voci: []VoceIndice{
			{P: "Vecchie/Università/img_1.jpg", B: 100, M: m},
			{P: "Vecchie/segreta.jpg", B: 300, M: m},
			{P: "Documenti/Relazione caffe\u0300.pdf", B: 900, M: m},
			{P: "Droni/Palio/volo.MP4", B: 5000, M: m},
		}},
	}
	im := &DatiImmich{Asset: []AssetImmich{
		{ID: "id-1", P: "/mnt/archivi/francesco-1tb/foto/Festa/IMG_1.JPG", T: quando("2019-07-20 21:30"), B: 100},
		{ID: "id-2", P: "/data/library/admin/2025/01/02/IMG_2.heic", N: "Mare.heic", T: quando("2025-01-02 10:00"), B: 200},
		{ID: "id-3", P: "/data/library/admin/2025/01/03/segreta.jpg", T: quando("2025-01-03 10:00"), B: 300, S: "locked"},
		{ID: "id-4", P: "/data/library/admin/2026/12/26/nuova.jpg", T: quando("2026-12-26 09:00"), B: 400},
		{ID: "id-5", P: "/data/library/admin/2026/12/26/nuova.mov", T: quando("2026-12-26 09:00"), B: 410, V: true, S: "hidden"},
	}}
	return componiRicerca(dischi, indici, im, a.doveSta, map[string]string{"francesco-1tb": "immich"}, nil), dischi, indici, im
}

func TestCerca(t *testing.T) {
	r, _, _, _ := ricercaDiProva(appDiProva(t))
	nomi := func(d Domanda) string {
		tr, _ := r.trova(d)
		var n []string
		for _, i := range tr {
			n = append(n, r.voci[i].nome)
		}
		return strings.Join(n, " ")
	}
	casi := []struct {
		nome   string
		d      Domanda
		attesi string
	}{
		{"tutto, dal più recente", Domanda{Tipo: -1}, "nuova.jpg nuova.mov Mare.heic Relazione caffe\u0300.pdf volo.MP4 img_1.jpg IMG_1.JPG"},
		{"per nome, senza badare a maiuscole", Domanda{Testo: "IMG_1", Tipo: -1}, "img_1.jpg IMG_1.JPG"},
		{"per nome originale di Immich", Domanda{Testo: "mare", Tipo: -1}, "Mare.heic"},
		{"anche con il nome che ha sul disco", Domanda{Testo: "img_2", Tipo: -1}, "Mare.heic"},
		{"nella cartella, senza accenti", Domanda{Testo: "universita", Tipo: -1}, "img_1.jpg"},
		{"accenti composti, come li scrive un Mac", Domanda{Testo: "CAFFÈ relazione", Tipo: -1}, "Relazione caffe\u0300.pdf"},
		{"prima chi ha la parola nel nome", Domanda{Testo: "vo", Tipo: -1}, "nuova.mov volo.MP4"[10:]},
		{"solo video", Domanda{Tipo: TipoVideo}, "nuova.mov volo.MP4"},
		{"solo documenti", Domanda{Tipo: TipoAltro}, "Relazione caffe\u0300.pdf"},
		{"per data di scatto", Domanda{Tipo: -1, Da: giornoDi(time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC)), A: giornoDi(time.Date(2019, 12, 31, 0, 0, 0, 0, time.UTC))}, "IMG_1.JPG"},
		{"su un disco solo", Domanda{Tipo: TipoFoto, Disco: "BBBB2222"}, "img_1.jpg"},
		{"le foto protette non compaiono, nemmeno le copie", Domanda{Testo: "segreta", Tipo: -1}, ""},
		{"cancellate da Immich dopo l'elenco", Domanda{Testo: "cancellata", Tipo: -1}, ""},
		{"file di servizio", Domanda{Testo: "desktop", Tipo: -1}, ""},
		{"niente", Domanda{Testo: "zzz", Tipo: -1}, ""},
	}
	for _, c := range casi {
		if n := nomi(c.d); n != c.attesi {
			t.Errorf("%s: %q, attesi %q", c.nome, n, c.attesi)
		}
	}
	if tr, tot := r.trova(Domanda{Tipo: -1, Salta: 5, Limite: 5}); tot != 7 || len(tr) != 2 {
		t.Errorf("a pagine: %d di %d", len(tr), tot)
	}
	for _, v := range r.voci {
		if (v.nome == "nuova.mov") != (v.id == "" && v.scatto) && v.disco == 0 {
			t.Errorf("la parte video di una Live Photo non si apre da sola in Immich: %+v", v)
		}
	}
	if len(r.copie[chiaveCopia("IMG_1.jpg", 100)]) != 2 {
		t.Error("la stessa foto su due dischi va riconosciuta come copia")
	}
	// una copia fatta dal launcher non è un risultato in più: si nomina accanto all'originale
	_, d2, i2, im2 := ricercaDiProva(appDiProva(t))
	c := componiRicerca(d2, i2, im2, appDiProva(t).doveSta, map[string]string{"francesco-1tb": "immich"}, map[string][]string{"ssd": {"Vecchie"}})
	if tr, _ := c.trova(Domanda{Testo: "img_1", Tipo: -1}); len(tr) != 1 || c.voci[tr[0]].copia {
		t.Errorf("la copia non va contata due volte: %d", len(tr))
	}
	if tr, _ := componiRicerca(d2[1:], i2, nil, appDiProva(t).doveSta, nil, map[string][]string{"ssd": {"Vecchie"}}).trova(Domanda{Testo: "img_1", Tipo: -1}); len(tr) != 1 {
		t.Error("se l'originale non c'è più, la copia si deve trovare")
	}
	// senza Immich si cerca lo stesso, con la data del file
	_, dischi, indici, _ := ricercaDiProva(appDiProva(t))
	if s := componiRicerca(dischi, indici, nil, appDiProva(t).doveSta, map[string]string{"francesco-1tb": "immich"}, nil); len(s.voci) != 8 {
		t.Errorf("senza Immich: %d voci", len(s.voci))
	}
}

func TestCartelleDisco(t *testing.T) {
	a := appDiProva(t)
	_, _, indici, im := ricercaDiProva(a)
	gia := inGalleriaOra(nil, im, a.doveSta, "ssd")
	v := elencaCartelle(indici["ssd"], "", []string{"Droni/Palio"}, gia)
	if len(v) != 2 || v[0].Nome != "Droni" || v[0].Scelta || v[0].Figlie != 1 || v[1].Nome != "Vecchie" || v[1].Gia != 2 {
		t.Errorf("cartelle in cima: %+v", v)
	}
	if v := elencaCartelle(indici["ssd"], "Droni", []string{"Droni/Palio"}, gia); len(v) != 1 || !v[0].Scelta || v[0].Rel != "Droni/Palio" {
		t.Errorf("dentro Droni: %+v", v)
	}
	if v := soloCartelleAlte([]string{"b/c", "a", "/b/", "a/x", "../fuori", "b", "ab"}); !reflect.DeepEqual(v, []string{"a", "ab", "b"}) {
		t.Errorf("cartelle comprese in altre: %v", v)
	}
	m, n := daEscludere("ssd", false, []string{"Vecchie"}, indici["ssd"], im)
	if n != 1 || m[len(m)-1] != "/mnt/archivi/ssd/Vecchie/segreta.jpg" {
		t.Errorf("le copie delle foto protette restano fuori: %d %v", n, m)
	}
	if _, n := daEscludere("ssd", true, []string{"Droni"}, indici["ssd"], im); n != 0 {
		t.Errorf("fuori dalle cartelle scelte non serve: %d", n)
	}
}

func TestLeggiCode(t *testing.T) {
	m := leggiCode("immich_bull:metadataExtraction:wait 12\r\nimmich_bull:metadataExtraction:active 1\nimmich_bull:library:paused 3\nriga strana\n")
	if m["metadataExtraction"] != 13 || m["library"] != 3 || len(m) != 2 {
		t.Errorf("code: %v", m)
	}
	if !idValido("0f8fad5b-d9cb-469f-a165-70867728950e") || idValido("x'; drop table asset; --") || idValido("0F8FAD5B-D9CB-469F-A165-70867728950E") {
		t.Error("id di raccolta")
	}
}
