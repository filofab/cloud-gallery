package main

import (
	"fmt"
	"strings"

	"rsc.io/qr"
)

// L'app Immich non legge un QR per l'indirizzo: i QR servono a scaricare l'app e ad aprire
// la galleria nel browser del telefono. Se si apre, la rete funziona e l'indirizzo da scrivere è quello.

const (
	linkAppStore   = "https://apps.apple.com/app/immich/id1613945652"
	linkGooglePlay = "https://play.google.com/store/apps/details?id=app.alextran.immich"
)

type QR struct {
	Testo string `json:"testo"`
	SVG   string `json:"svg"`
}

type InfoTelefono struct {
	Indirizzi  Indirizzi     `json:"indirizzi"`
	Principale string        `json:"principale"`
	Numerico   string        `json:"numerico"`
	QR         map[string]QR `json:"qr"`
	Acceso     bool          `json:"acceso"`
}

func (a *App) telefono() InfoTelefono {
	ind := a.indirizzi()
	t := InfoTelefono{Indirizzi: ind, QR: map[string]QR{}}
	a.mu.Lock()
	t.Acceso = a.immich == "acceso"
	a.mu.Unlock()
	if len(ind.Casa) > 0 {
		t.Numerico = ind.Casa[0]
	}
	t.Principale = ind.Nome
	if t.Principale == "" {
		t.Principale = t.Numerico
	}
	aggiungi := func(chiave, testo string) {
		if testo == "" {
			return
		}
		if svg, err := svgQR(testo); err == nil {
			t.QR[chiave] = QR{Testo: testo, SVG: svg}
		}
	}
	aggiungi("appstore", linkAppStore)
	aggiungi("play", linkGooglePlay)
	aggiungi("galleria", t.Principale)
	if t.Numerico != t.Principale {
		aggiungi("numerico", t.Numerico)
	}
	return t
}

// svgQR disegna il QR come SVG: un rettangolo per ogni tratto nero di una riga, con il margine bianco di 4 moduli.
func svgQR(testo string) (string, error) {
	c, err := qr.Encode(testo, qr.M)
	if err != nil {
		return "", err
	}
	const margine = 4
	lato := c.Size + 2*margine
	var b strings.Builder
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d %d" shape-rendering="crispEdges" role="img" aria-label="QR: %s">`, lato, lato, htmlSicuro(testo))
	fmt.Fprintf(&b, `<rect width="%d" height="%d" fill="#fff"/><path fill="#000" d="`, lato, lato)
	for y := 0; y < c.Size; y++ {
		for x := 0; x < c.Size; {
			if !c.Black(x, y) {
				x++
				continue
			}
			inizio := x
			for x < c.Size && c.Black(x, y) {
				x++
			}
			fmt.Fprintf(&b, "M%d %dh%dv1h-%dz", inizio+margine, y+margine, x-inizio, x-inizio)
		}
	}
	b.WriteString(`"/></svg>`)
	return b.String(), nil
}

func htmlSicuro(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;")
	return r.Replace(s)
}
