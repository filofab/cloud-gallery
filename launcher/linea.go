package main

import (
	"fmt"
	"sort"
	"time"
)

// Linea del tempo: il peso dei file giorno per giorno, mese per mese o anno per anno.
// Le colonne si adattano al periodo scelto: giorni fino a circa 3 mesi, mesi fino a 3 anni, poi anni.

// Tipi di file: indice nelle somme.
const (
	TipoFoto  = 0
	TipoVideo = 1
	TipoAltro = 2
)

// Voce: un file dell'HD, come serve all'anteprima.
type Voce struct {
	Rel      string // percorso relativo alla radice, con le barre /
	Byte     int64
	Giorno   int32 // giorni dal 1/1/1970; 0 = senza data
	Tipo     int8
	DataFile bool // data presa dal file, non da Immich
	Galleria bool
}

type Somma struct {
	Byte [3]int64 `json:"byte"` // foto, video, altro
	File [3]int   `json:"file"`
}

func (s *Somma) aggiungi(v Voce) {
	s.Byte[v.Tipo] += v.Byte
	s.File[v.Tipo]++
}

type Colonna struct {
	Da        string `json:"da"` // AAAA-MM-GG
	A         string `json:"a"`  // compreso
	Etichetta string `json:"etichetta"`
	Somma
}

type Linea struct {
	Granularita string    `json:"granularita"` // giorno, mese, anno
	Da          string    `json:"da"`
	A           string    `json:"a"`
	Colonne     []Colonna `json:"colonne"`
	Totale      Somma     `json:"totale"`
	SenzaData   Somma     `json:"senzaData"`
}

var mesiBrevi = [...]string{"gen", "feb", "mar", "apr", "mag", "giu", "lug", "ago", "set", "ott", "nov", "dic"}

func giornoDi(t time.Time) int32 {
	t = time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int32(t.Unix() / 86400)
}

func dataDi(g int32) time.Time { return time.Unix(int64(g)*86400, 0).UTC() }

func testoGiorno(g int32) string { return dataDi(g).Format("2006-01-02") }

func leggiGiorno(s string) (int32, bool) {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return 0, false
	}
	return giornoDi(t), true
}

// scegliGranularita: giorni fino a 92 giorni (circa 3 mesi), mesi fino a 36 mesi, poi anni.
func scegliGranularita(da, a int32) string {
	if a-da+1 <= 92 {
		return "giorno"
	}
	t1, t2 := dataDi(da), dataDi(a)
	mesi := (t2.Year()-t1.Year())*12 + int(t2.Month()) - int(t1.Month()) + 1
	if mesi <= 36 {
		return "mese"
	}
	return "anno"
}

type intervallo struct{ da, a int32 }

// colonneTra divide [da, a] in colonne allineate al calendario. La prima e l'ultima possono essere parziali.
func colonneTra(da, a int32, g string) []intervallo {
	var out []intervallo
	for inizio := da; inizio <= a; {
		t := dataDi(inizio)
		var fine int32
		switch g {
		case "giorno":
			fine = inizio
		case "mese":
			fine = giornoDi(time.Date(t.Year(), t.Month()+1, 1, 0, 0, 0, 0, time.UTC)) - 1
		default:
			fine = giornoDi(time.Date(t.Year()+1, 1, 1, 0, 0, 0, 0, time.UTC)) - 1
		}
		if fine > a {
			fine = a
		}
		out = append(out, intervallo{inizio, fine})
		inizio = fine + 1
	}
	return out
}

func etichetta(iv intervallo, g string) string {
	t := dataDi(iv.da)
	switch g {
	case "giorno":
		return fmt.Sprintf("%d %s %d", t.Day(), mesiBrevi[t.Month()-1], t.Year())
	case "mese":
		return fmt.Sprintf("%s %d", mesiBrevi[t.Month()-1], t.Year())
	}
	return fmt.Sprint(t.Year())
}

// Raggruppa somma i file per colonna nel periodo [da, a] (compresi). Con granularita "" la sceglie da sola.
// Le colonne vuote ci sono: un buco nella linea del tempo è un'informazione.
func Raggruppa(voci []Voce, da, a int32, soloGalleria bool, granularita string) Linea {
	if a < da {
		da, a = a, da
	}
	g := granularita
	if g == "" {
		g = scegliGranularita(da, a)
	}
	iv := colonneTra(da, a, g)
	l := Linea{Granularita: g, Da: testoGiorno(da), A: testoGiorno(a), Colonne: make([]Colonna, len(iv))}
	for i, x := range iv {
		l.Colonne[i] = Colonna{Da: testoGiorno(x.da), A: testoGiorno(x.a), Etichetta: etichetta(x, g)}
	}
	for _, v := range voci {
		if soloGalleria && !v.Galleria {
			continue
		}
		if v.Giorno == 0 {
			l.SenzaData.aggiungi(v)
			continue
		}
		if v.Giorno < da || v.Giorno > a {
			continue
		}
		i := sort.Search(len(iv), func(i int) bool { return iv[i].a >= v.Giorno })
		l.Colonne[i].aggiungi(v)
		l.Totale.aggiungi(v)
	}
	return l
}

// Periodo: il primo e l'ultimo giorno con dei file (0, 0 se nessun file ha una data).
func Periodo(voci []Voce, soloGalleria bool) (int32, int32) {
	var da, a int32
	for _, v := range voci {
		if v.Giorno == 0 || (soloGalleria && !v.Galleria) {
			continue
		}
		if da == 0 || v.Giorno < da {
			da = v.Giorno
		}
		if v.Giorno > a {
			a = v.Giorno
		}
	}
	return da, a
}

// dataPlausibile: prima del 1990 o nel futuro la data di un file è quasi sempre sbagliata.
func dataPlausibile(g int32, oggi int32) bool {
	return g >= giornoDi(time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC)) && g <= oggi+1
}
