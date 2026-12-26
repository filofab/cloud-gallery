package main

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

//go:embed web
var fileWeb embed.FS

// La pagina del launcher risponde solo da questo PC (127.0.0.1). Le azioni chiedono un gettone
// che conosce solo la pagina servita dal launcher: un sito qualunque non può comandarlo.

const portaPannelloBase = 2290

var portaPannello int

type infoPannello struct {
	Porta    int    `json:"porta"`
	Gettone  string `json:"gettone"`
	Versione string `json:"versione"`
	PID      int    `json:"pid"`
}

func filePannello() string { return filepath.Join(cartellaLocale(), "pannello.json") }

func leggiPannello() (infoPannello, bool) {
	var p infoPannello
	if err := leggiJSON(filePannello(), &p); err != nil || p.Porta == 0 {
		return p, false
	}
	return p, true
}

func indirizzoPannello() string {
	porta := portaPannello
	if porta == 0 {
		if p, ok := leggiPannello(); ok {
			porta = p.Porta
		} else {
			porta = portaPannelloBase
		}
	}
	return fmt.Sprintf("http://127.0.0.1:%d/", porta)
}

// launcherAcceso: c'è già un launcher su questo PC? Restituisce la sua versione.
func launcherAcceso() (string, bool) {
	p, ok := leggiPannello()
	if !ok {
		return "", false
	}
	c := http.Client{Timeout: 2 * time.Second}
	r, err := c.Get(fmt.Sprintf("http://127.0.0.1:%d/api/ciao", p.Porta))
	if err != nil {
		return "", false
	}
	defer r.Body.Close()
	var v struct {
		CloudGallery bool   `json:"cloudGallery"`
		Versione     string `json:"versione"`
	}
	if json.NewDecoder(r.Body).Decode(&v) != nil || !v.CloudGallery {
		return "", false
	}
	return v.Versione, true
}

// chiediChiusura chiude il launcher acceso (più vecchio): Immich resta com'è.
func chiediChiusura() {
	p, ok := leggiPannello()
	if !ok {
		return
	}
	req, _ := http.NewRequest("POST", fmt.Sprintf("http://127.0.0.1:%d/api/chiudi", p.Porta), nil)
	req.Header.Set("X-Gettone", p.Gettone)
	req.Host = fmt.Sprintf("127.0.0.1:%d", p.Porta)
	c := http.Client{Timeout: 3 * time.Second}
	if r, err := c.Do(req); err == nil {
		r.Body.Close()
	}
	for i := 0; i < 20; i++ {
		if _, ok := launcherAcceso(); !ok {
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
}

func (a *App) avviaServer() error {
	var l net.Listener
	var err error
	for porta := portaPannelloBase; porta < portaPannelloBase+10; porta++ {
		l, err = net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", porta))
		if err == nil {
			portaPannello = porta
			break
		}
	}
	if l == nil {
		return err
	}
	if a.o.Progetto == "" {
		_ = scriviJSON(filePannello(), infoPannello{Porta: portaPannello, Gettone: a.token, Versione: versione, PID: os.Getpid()})
	}
	mux := http.NewServeMux()
	statici, _ := fs.Sub(fileWeb, "web")
	mux.HandleFunc("/", a.pagina)
	mux.Handle("/web/", http.StripPrefix("/web/", http.FileServer(http.FS(statici))))
	mux.HandleFunc("/api/ciao", func(w http.ResponseWriter, r *http.Request) {
		rispondi(w, map[string]any{"cloudGallery": true, "versione": versione})
	})
	get := func(p string, h func(*http.Request) (any, error)) {
		mux.HandleFunc("GET "+p, func(w http.ResponseWriter, r *http.Request) {
			v, err := h(r)
			if err != nil {
				errore(w, err)
				return
			}
			rispondi(w, v)
		})
	}
	post := func(p string, h func(*http.Request) (any, error)) {
		mux.HandleFunc("POST "+p, func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("X-Gettone") != a.token {
				http.Error(w, "gettone mancante", http.StatusForbidden)
				return
			}
			v, err := h(r)
			if err != nil {
				errore(w, err)
				return
			}
			rispondi(w, v)
		})
	}

	get("/api/stato", func(r *http.Request) (any, error) { return a.statoPagina(), nil })
	get("/api/controlli", func(r *http.Request) (any, error) {
		a.mu.Lock()
		vecchio := a.inv == nil || time.Since(a.invOra) > 2*time.Minute
		a.mu.Unlock()
		if vecchio || r.URL.Query().Get("aggiorna") != "" {
			a.aggiornaInventario(r.Context())
		}
		a.mu.Lock()
		inv := *a.inv
		a.mu.Unlock()
		c := Valuta(inv)
		return map[string]any{"controlli": c, "peggiore": Peggiore(c), "ora": time.Now()}, nil
	})
	get("/api/reti", func(r *http.Request) (any, error) {
		err := a.aggiornaReti(r.Context())
		a.mu.Lock()
		note := []ReteNota{}
		if a.macchina != nil {
			note = append(note, a.macchina.Reti...)
		}
		a.mu.Unlock()
		if err != nil && len(a.reti()) == 0 {
			return nil, fmt.Errorf("non riesco a leggere le reti di questo PC: %v", err)
		}
		return map[string]any{"reti": a.reti(), "note": note}, nil
	})
	post("/api/rete", func(r *http.Request) (any, error) {
		var q struct{ Interfaccia string }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return ok(), a.esegui("Autorizzo la rete", func(ctx context.Context, passo func(string)) error {
			return a.autorizzaRete(ctx, q.Interfaccia, passo)
		})
	})
	get("/api/cartelle", func(r *http.Request) (any, error) { return a.vistaCartelle() })
	post("/api/cartelle/prova", func(r *http.Request) (any, error) {
		var q struct{ Percorso string }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return a.provaDestinazione(q.Percorso), nil
	})
	post("/api/cartelle", func(r *http.Request) (any, error) {
		var q struct {
			Destinazione string
			Escluse      []string
		}
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return a.salvaCartelle(r.Context(), q.Destinazione, q.Escluse)
	})
	get("/api/sfoglia", func(r *http.Request) (any, error) { return sfoglia(r.URL.Query().Get("percorso"), a.p.Radice) })
	get("/api/anteprima", func(r *http.Request) (any, error) { return a.anteprima(r.Context()) })
	post("/api/scansiona", func(r *http.Request) (any, error) {
		return ok(), a.esegui("Leggo l'elenco dei file dell'HD", a.scansiona)
	})
	get("/api/linea", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return a.linea(r.Context(), q.Get("da"), q.Get("a"), q.Get("galleria") == "1")
	})
	post("/api/avvia", func(r *http.Request) (any, error) {
		return ok(), a.esegui("Accendo la galleria", func(ctx context.Context, passo func(string)) error {
			if err := a.accendi(ctx, passo); err != nil {
				return err
			}
			a.segnaPasso("avvio")
			return nil
		})
	})
	post("/api/ferma", func(r *http.Request) (any, error) { return ok(), a.esegui("Spengo la galleria", a.ferma) })
	post("/api/stacca", func(r *http.Request) (any, error) {
		a.mu.Lock()
		s := a.serialeInUso()
		a.mu.Unlock()
		return ok(), a.esegui("Stacco l'HD in sicurezza", func(ctx context.Context, passo func(string)) error {
			if _, trovato := a.volume(s); !trovato {
				return a.stacca(ctx, passo)
			}
			return a.staccaDisco(ctx, s, passo)
		})
	})
	get("/api/copie", func(r *http.Request) (any, error) { return a.vistaCopie(), nil })
	get("/api/copie/anni", func(r *http.Request) (any, error) { return a.anniTelefono(r.Context(), r.URL.Query().Get("seriale")) })
	get("/api/copie/cartelle", func(r *http.Request) (any, error) {
		return a.cartelleDaCopiare(r.URL.Query().Get("seriale"), strings.Trim(r.URL.Query().Get("dentro"), "/"))
	})
	post("/api/copie/{azione}", func(r *http.Request) (any, error) {
		var q struct {
			Lavoro
			Quanti int
		}
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		chiesto := Lavoro{Tipo: q.Tipo, Da: q.Da, A: q.A, Cartelle: q.Cartelle, Anni: q.Anni, Auto: q.Auto}
		switch r.PathValue("azione") {
		case "stima":
			return a.stima(r.Context(), &chiesto)
		case "avvia":
			_, err := a.nuovoLavoro(r.Context(), chiesto)
			return ok(), err
		case "usa":
			return ok(), a.esegui("Passo la galleria al gemello", func(ctx context.Context, passo func(string)) error { return a.usaGemello(ctx, q.ID, passo) })
		case "libera":
			return ok(), a.esegui("Tolgo gli originali già spostati", func(ctx context.Context, passo func(string)) error {
				return a.libera(ctx, q.ID, q.Quanti, passo)
			})
		}
		return ok(), a.azioneCopia(r.PathValue("azione"), q.ID)
	})
	post("/api/ordine", func(r *http.Request) (any, error) {
		var q struct {
			Ordine []string
			Soglia int64
		}
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		if a.inCorso() {
			return nil, errOccupato
		}
		return ok(), a.impostaOrdine(r.Context(), q.Ordine, q.Soglia)
	})
	get("/api/dischi", func(r *http.Request) (any, error) { return a.vistaDischi(r.Context()), nil })
	get("/api/dischi/cartelle", func(r *http.Request) (any, error) {
		return a.cartelleDisco(r.Context(), r.URL.Query().Get("seriale"), strings.Trim(r.URL.Query().Get("dentro"), "/"))
	})
	get("/api/cerca", func(r *http.Request) (any, error) {
		q := r.URL.Query()
		d := Domanda{Testo: q.Get("q"), Tipo: -1, Disco: q.Get("disco")}
		if t, err := strconv.Atoi(q.Get("tipo")); err == nil && t >= TipoFoto && t <= TipoAltro {
			d.Tipo = t
		}
		d.Da, _ = leggiGiorno(q.Get("da"))
		d.A, _ = leggiGiorno(q.Get("a"))
		d.Salta, _ = strconv.Atoi(q.Get("salta"))
		return a.cerca(r.Context(), d)
	})
	post("/api/cerca/mostra", func(r *http.Request) (any, error) {
		var q struct{ Seriale, Rel string }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return ok(), a.mostraFile(q.Seriale, q.Rel)
	})
	post("/api/dischi/{azione}", func(r *http.Request) (any, error) {
		var q struct {
			Seriale, Titolo string
			Cartelle        []string
		}
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		switch r.PathValue("azione") {
		case "stacca":
			titolo := a.titoloDi(q.Seriale)
			return ok(), a.esegui("Stacco "+titolo, func(ctx context.Context, passo func(string)) error {
				return a.staccaDisco(ctx, q.Seriale, passo)
			})
		case "elenco":
			return ok(), a.esegui("Leggo l'elenco dei file di "+a.titoloDi(q.Seriale), func(ctx context.Context, passo func(string)) error {
				return a.aggiornaElenco(ctx, q.Seriale, passo)
			})
		case "mostra":
			return ok(), a.esegui("Foto di "+a.titoloDi(q.Seriale)+" in galleria", func(ctx context.Context, passo func(string)) error {
				return a.mostraCartelle(ctx, q.Seriale, q.Cartelle, passo)
			})
		case "aggiungi":
			err := a.aggiungiDisco(q.Seriale)
			a.svegliati() // si legge subito l'elenco dei suoi file
			return ok(), err
		case "ignora":
			return ok(), a.ignoraDisco(q.Seriale)
		case "dimentica":
			return ok(), a.dimenticaDisco(q.Seriale)
		case "nome":
			return ok(), a.rinominaDisco(q.Seriale, q.Titolo)
		}
		return nil, errors.New("richiesta sconosciuta")
	})
	get("/api/link", func(r *http.Request) (any, error) { return a.ingresso.vista(r.Context()), nil })
	post("/api/link/{azione}", func(r *http.Request) (any, error) {
		var q struct {
			ID string
			GB int
		}
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		switch r.PathValue("azione") {
		case "apri":
			return ok(), a.esegui("Accendo i link pubblici", a.ingresso.apri)
		case "chiudi":
			return ok(), a.esegui("Spengo i link pubblici", a.ingresso.chiudi)
		case "accendi", "spegni":
			return ok(), a.ingresso.scegli(r.Context(), q.ID, r.PathValue("azione") == "accendi")
		case "limite":
			return ok(), a.ingresso.impostaLimite(q.GB)
		}
		return nil, errors.New("richiesta sconosciuta")
	})
	post("/api/spegni-docker", func(r *http.Request) (any, error) {
		return ok(), a.esegui("Spengo Docker Desktop", func(ctx context.Context, passo func(string)) error {
			passo("Spengo Docker Desktop: si ferma anche l'altro Immich, se c'è")
			return spegniDocker(ctx)
		})
	})
	post("/api/salva-ora", func(r *http.Request) (any, error) {
		return ok(), a.esegui("Salvo il database sull'HD", func(ctx context.Context, passo func(string)) error {
			_, err := a.copiaDatabase(ctx, "chiesto dalla pagina", false, passo)
			return err
		})
	})
	post("/api/raccolta/leggi", func(r *http.Request) (any, error) {
		return ok(), a.esegui("Immich legge le cartelle dell'HD", a.leggiRaccolta)
	})
	get("/api/telefono", func(r *http.Request) (any, error) { return a.telefono(), nil })
	post("/api/telefono/visto", func(r *http.Request) (any, error) { a.segnaPasso("telefono"); return ok(), nil })
	post("/api/controlli/visti", func(r *http.Request) (any, error) { a.segnaPasso("controlli"); return ok(), nil })
	get("/api/diagnosi", func(r *http.Request) (any, error) { return a.diagnosi(r.Context()), nil })
	post("/api/rapporto", func(r *http.Request) (any, error) {
		p, err := a.scriviRapporto(r.Context())
		return map[string]any{"file": p}, err
	})
	post("/api/rimedio", func(r *http.Request) (any, error) {
		var q struct{ Codice string }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return ok(), a.rimedio(q.Codice)
	})
	post("/api/avvio-automatico", func(r *http.Request) (any, error) {
		var q struct{ Attivo bool }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		return ok(), a.impostaAvvio(q.Attivo)
	})
	post("/api/volti", func(r *http.Request) (any, error) {
		var q struct{ Volti string }
		if err := leggiCorpo(r, &q); err != nil {
			return nil, err
		}
		if q.Volti != "cuda" && q.Volti != "cpu" {
			return nil, errors.New("scelta non valida")
		}
		a.mu.Lock()
		if a.macchina != nil {
			a.macchina.Volti = q.Volti
		}
		a.mu.Unlock()
		a.salvaMacchina()
		return ok(), nil
	})
	post("/api/chiudi", func(r *http.Request) (any, error) {
		go func() { time.Sleep(200 * time.Millisecond); a.chiudi() }()
		return ok(), nil
	})

	a.srv = &http.Server{Handler: controllaOrigine(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		if err := a.srv.Serve(l); err != nil && !errors.Is(err, http.ErrServerClosed) {
			erroref("pagina del launcher: %v", err)
		}
	}()
	logf("pagina del launcher su %s", indirizzoPannello())
	return nil
}

// controllaOrigine accetta solo richieste rivolte a 127.0.0.1 o localhost (protezione dal "DNS rebinding").
func controllaOrigine(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host := r.Host
		if i := strings.LastIndex(host, ":"); i >= 0 {
			host = host[:i]
		}
		if host != "127.0.0.1" && host != "localhost" {
			http.Error(w, "solo da questo PC", http.StatusForbidden)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		h.ServeHTTP(w, r)
	})
}

func (a *App) pagina(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	b, err := fileWeb.ReadFile("web/index.html")
	if err != nil {
		http.Error(w, err.Error(), 500)
		return
	}
	testo := strings.ReplaceAll(string(b), "{{GETTONE}}", a.token)
	testo = strings.ReplaceAll(testo, "{{VERSIONE}}", versione)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
	_, _ = w.Write([]byte(testo))
}

func rispondi(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_ = json.NewEncoder(w).Encode(v)
}

func errore(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	codice := http.StatusInternalServerError
	if errors.Is(err, errOccupato) {
		codice = http.StatusConflict
	}
	w.WriteHeader(codice)
	_ = json.NewEncoder(w).Encode(map[string]string{"errore": err.Error()})
}

func leggiCorpo(r *http.Request, v any) error {
	defer r.Body.Close()
	if err := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(v); err != nil {
		return fmt.Errorf("richiesta non valida: %v", err)
	}
	return nil
}

func ok() map[string]any { return map[string]any{"ok": true} }

// ---------- stato per la pagina ----------

type StatoPagina struct {
	Versione        string      `json:"versione"`
	PC              string      `json:"pc"`
	Sistema         string      `json:"sistema"`
	Presente        bool        `json:"presente"`
	Radice          string      `json:"radice"`
	Preparato       bool        `json:"preparato"`
	NomeDisco       string      `json:"nomeDisco"`
	TitoloDisco     string      `json:"titoloDisco"`
	Destinazione    string      `json:"destinazione"`
	Fase            string      `json:"fase"`
	Passi           []string    `json:"passi"`
	Immich          string      `json:"immich"`
	Operazione      *Operazione `json:"operazione"`
	Indirizzi       Indirizzi   `json:"indirizzi"`
	AvvioAutomatico bool        `json:"avvioAutomatico"`
	UltimaCopia     *StatoDB    `json:"ultimaCopia"`
	Volti           string      `json:"volti"`
	NVIDIA          bool        `json:"nvidia"`
	Porta           int         `json:"porta"`
	Prova           bool        `json:"prova"`
	Staccato        bool        `json:"staccato"`
}

func (a *App) statoPagina() StatoPagina {
	s := StatoPagina{Versione: versione, PC: nomePC(), Sistema: sistemaOperativo(), Prova: a.o.Progetto != ""}
	ultima := a.leggiStatoDB()
	volti := a.voltiScelti()
	ind := a.indirizzi()
	a.mu.Lock()
	defer a.mu.Unlock()
	s.Presente, s.Radice, s.Immich, s.Indirizzi = a.presente, a.p.Radice, a.immich, ind
	s.Staccato = a.locale.Staccato
	if a.op != nil {
		op := *a.op
		op.Passi = append([]string(nil), a.op.Passi...)
		s.Operazione = &op
	}
	if a.cfg != nil {
		s.Preparato, s.NomeDisco, s.Porta = true, a.cfg.NomeDisco, a.cfg.Porta
		s.Destinazione = a.p.Destinazione(a.cfg)
	}
	if d := a.dischi[a.serialeInUso()]; d != nil {
		s.TitoloDisco = d.Titolo
	}
	if a.macchina != nil {
		s.Passi = append([]string(nil), a.macchina.Passi...)
		s.AvvioAutomatico = a.macchina.AvvioAutomatico
	}
	if a.inv != nil {
		s.NVIDIA = a.inv.NVIDIA
	}
	s.UltimaCopia, s.Volti = ultima, volti
	fatto := map[string]bool{}
	for _, p := range s.Passi {
		fatto[p] = true
	}
	switch {
	case !a.presente:
		s.Fase = "nessun-disco"
	case a.cfg == nil:
		s.Fase = "nuovo-disco"
	case !fatto["controlli"]:
		s.Fase = "controlli"
	case !fatto["rete"]:
		s.Fase = "rete"
	case !fatto["avvio"]:
		s.Fase = "anteprima"
	case !fatto["telefono"]:
		s.Fase = "telefono"
	default:
		s.Fase = "pannello"
	}
	return s
}

// impostaAvvio: il launcher parte da solo quando si entra in Windows (o nel desktop di Linux), senza aprire nulla.
func (a *App) impostaAvvio(attivo bool) error {
	exe := filepath.Join(cartellaLocale(), nomeEseguibileLocale())
	if attivo && !esiste(exe) {
		if proprio, err := os.Executable(); err == nil {
			if err := copiaSeDiversa(proprio, exe); err != nil {
				return err
			}
		}
	}
	if err := impostaAvvioAutomatico(attivo, exe); err != nil {
		return err
	}
	a.mu.Lock()
	if a.macchina != nil {
		a.macchina.AvvioAutomatico = attivo
	}
	a.mu.Unlock()
	a.salvaMacchina()
	logf("avvio automatico su questo PC: %v", attivo)
	return nil
}
