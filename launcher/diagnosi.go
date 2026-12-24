package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Autodiagnosi: riconosce i problemi già incontrati e propone il rimedio.

type Problema struct {
	Codice      string `json:"codice"`
	Titolo      string `json:"titolo"`
	Spiegazione string `json:"spiegazione"`
	Rimedio     string `json:"rimedio,omitempty"`  // codice per /api/rimedio
	Pulsante    string `json:"pulsante,omitempty"` // testo del pulsante
	Vai         string `json:"vai,omitempty"`      // al posto del rimedio: la pagina da aprire
}

type Diagnosi struct {
	Problemi    []Problema        `json:"problemi"`
	Contenitori []InfoContenitore `json:"contenitori"`
	Docker      string            `json:"docker"`
	Registro    []string          `json:"registro"`
	UltimaCopia *StatoDB          `json:"ultimaCopia"`
	Locale      StatoLocale       `json:"locale"`
}

func (a *App) diagnosi(ctx context.Context) Diagnosi {
	d := Diagnosi{Registro: reg.ultime(150), UltimaCopia: a.leggiStatoDB()}
	a.mu.Lock()
	d.Locale = *a.locale
	presente, cfg, inv := a.presente, a.cfg, a.inv
	immich := a.immich
	a.mu.Unlock()
	d.Docker = dockerVersione(ctx)
	if d.Docker != "" {
		for _, c := range elencoContenitori(ctx) {
			if strings.HasPrefix(c.Nome, a.prog.Prefisso+"_") {
				d.Contenitori = append(d.Contenitori, c)
			}
		}
	}
	add := func(p Problema) { d.Problemi = append(d.Problemi, p) }
	if d.Docker == "" && dockerInstallato() {
		p := Problema{Codice: "docker-spento", Titolo: "Docker non risponde",
			Spiegazione: "Docker Desktop è spento o bloccato.", Rimedio: "accendi-docker", Pulsante: "Accendi Docker"}
		if b := fileBloccati(cartellaRunDocker()); len(b) > 0 {
			p.Spiegazione = "Docker Desktop è bloccato da un file di collegamento rovinato (" + strings.Join(b, ", ") + "). Il rimedio sposta da parte la sua cartella, senza cancellare nulla, e lo riaccende."
			p.Pulsante = "Sblocca e accendi Docker"
		}
		add(p)
	}
	if presente && cfg != nil && d.Docker != "" {
		stServer, _ := statoContenitore(ctx, a.prog.Server())
		if stServer == "running" {
			if _, err := eseguiDocker(ctx, 15*time.Second, "exec", a.prog.Server(), "test", "-f", "/data/upload/.immich"); err != nil {
				add(Problema{Codice: "docker-non-vede", Titolo: "Docker non vede l'HD",
					Spiegazione: "Immich è acceso ma non trova le cartelle dell'HD. Succede dopo uno stacco forzato del disco (per esempio con chkdsk): Docker va riavviato, a volte serve riavviare il PC.",
					Rimedio:     "riavvia-docker", Pulsante: "Riavvia Docker"})
			}
		}
		if stVolti, salute := statoContenitore(ctx, a.prog.Volti()); a.voltiScelti() == "cuda" && (stVolti == "exited" || salute == "unhealthy") {
			add(Problema{Codice: "volti-gpu", Titolo: "Il servizio dei volti non parte sulla scheda NVIDIA",
				Spiegazione: "Si può usare il processore: è più lento, ma funziona su ogni PC.",
				Rimedio:     "volti-processore", Pulsante: "Usa il processore"})
		}
		if immich == "errore" {
			add(Problema{Codice: "immich-errore", Titolo: "Immich non è partito",
				Spiegazione: "Guarda l'ultimo errore qui sotto. Il rapporto raccoglie tutto per chiedere aiuto.",
				Rimedio:     "riavvia-immich", Pulsante: "Riprova ad accendere"})
		}
	}
	if inv != nil && inv.Disco != nil && discoDaControllare(inv.Disco) {
		add(Problema{Codice: "disco-da-controllare", Titolo: "Windows segna l'HD come da controllare",
			Spiegazione: "Prima di usarlo serve chkdsk: vedi i controlli. Il launcher non ripara da solo."})
	}
	if p, ok := problemaRete(a.reti()); ok && cfg != nil && a.passoFatto("rete") {
		add(p)
	}
	if inv != nil && inv.VecchiaAttivita != "" && a.passoFatto("avvio") {
		add(Problema{Codice: "vecchia-sorveglianza", Titolo: "C'è ancora la vecchia sorveglianza",
			Spiegazione: "L'operazione pianificata \"Cloud Gallery\" (pc\\analizza.ps1) va tolta: il launcher fa lo stesso lavoro. Windows chiederà il permesso.",
			Rimedio:     "togli-vecchia", Pulsante: "Togli la vecchia sorveglianza"})
	}
	return d
}

// problemaRete: il PC è collegato solo a reti non autorizzate, quindi il telefono non trova la galleria sulla Wi-Fi.
func problemaRete(reti []ReteVista) (Problema, bool) {
	nomi, privata := retiFuori(reti)
	if len(nomi) == 0 {
		return Problema{}, false
	}
	p := Problema{Codice: "rete-non-autorizzata", Titolo: "Il PC è su una rete non autorizzata", Vai: "rete", Pulsante: "Vai alle reti di casa",
		Spiegazione: "Adesso è collegato a " + strings.Join(nomi, ", ") + ". Qui la galleria è chiusa: il telefono ci arriva solo con Tailscale. Se è una rete di cui ti fidi, autorizzala."}
	if privata {
		p.Spiegazione = "Adesso è collegato a " + strings.Join(nomi, ", ") + ". Windows la considera già privata, quindi la galleria risponde all'indirizzo numerico ma non al nome galleria.local. Se è una rete di cui ti fidi, autorizzala."
	}
	return p, true
}

func (a *App) rimedio(codice string) error {
	switch codice {
	case "accendi-docker":
		return a.esegui("Accendo Docker", func(ctx context.Context, passo func(string)) error { return accendiDocker(ctx, passo) })
	case "riavvia-docker":
		return a.esegui("Riavvio Docker", func(ctx context.Context, passo func(string)) error {
			passo("Riavvio Docker Desktop: qualche minuto")
			if err := riavviaDocker(ctx); err != nil {
				return err
			}
			return a.accendi(ctx, passo)
		})
	case "volti-processore":
		a.mu.Lock()
		if a.macchina != nil {
			a.macchina.Volti = "cpu"
		}
		a.mu.Unlock()
		a.salvaMacchina()
		return a.esegui("Passo i volti al processore", a.accendi)
	case "riavvia-immich":
		return a.esegui("Accendo la galleria", a.accendi)
	case "togli-vecchia":
		return a.esegui("Tolgo la vecchia sorveglianza", func(ctx context.Context, passo func(string)) error {
			passo("Windows chiede il permesso: rispondi Sì nella finestra che si apre")
			r, err := comeAmministratore("togli-attivita", nil)
			if err != nil {
				return err
			}
			if f, ok := r["fatto"].([]any); ok {
				for _, x := range f {
					passo(fmt.Sprint(x))
				}
			}
			a.aggiornaInventario(ctx)
			return nil
		})
	}
	return errors.New("rimedio sconosciuto")
}

// scriviRapporto salva un riepilogo per chiedere aiuto (anche a una sessione Claude). Senza password.
func (a *App) scriviRapporto(ctx context.Context) (string, error) {
	if a.inv == nil {
		a.aggiornaInventario(ctx)
	}
	d := a.diagnosi(ctx)
	var b strings.Builder
	fmt.Fprintf(&b, "Rapporto del launcher di Cloud Gallery\nversione %s, PC %s, %s\n\n", versione, nomePC(), time.Now().Format("02/01/2006 15:04"))
	a.mu.Lock()
	inv := *a.inv
	stato := a.immich
	a.mu.Unlock()
	fmt.Fprintf(&b, "Immich: %s\nDocker: %s\n\n== Controlli ==\n", stato, d.Docker)
	for _, c := range Valuta(inv) {
		fmt.Fprintf(&b, "[%s] %s: %s. %s %s\n", c.Esito, c.Titolo, c.Valore, c.Spiegazione, c.Rimedio)
	}
	b.WriteString("\n== Problemi riconosciuti ==\n")
	for _, p := range d.Problemi {
		fmt.Fprintf(&b, "- %s: %s\n", p.Titolo, p.Spiegazione)
	}
	b.WriteString("\n== Contenitori ==\n")
	for _, c := range d.Contenitori {
		fmt.Fprintf(&b, "%s  %s  %s  %s\n", c.Nome, c.Stato, c.Immagine, c.Porte)
	}
	fmt.Fprintf(&b, "\n== Database ==\nultima copia sull'HD: %s\n", descriviCopia(d.UltimaCopia))
	j, _ := json.MarshalIndent(d.Locale, "", "  ")
	fmt.Fprintf(&b, "stato del PC: %s\n", j)
	inv.Errori = append(inv.Errori, "") // per vederlo anche vuoto
	j, _ = json.MarshalIndent(inv, "", "  ")
	fmt.Fprintf(&b, "\n== Inventario ==\n%s\n", j)
	for _, nome := range []string{a.prog.Server(), a.prog.Volti(), a.prog.Database()} {
		out, err := eseguiDocker(ctx, 20*time.Second, "logs", "--tail", "40", nome)
		if err == nil || out != "" {
			fmt.Fprintf(&b, "\n== Ultime righe di %s ==\n%s\n", nome, out)
		}
	}
	b.WriteString("\n== Registro del launcher ==\n")
	b.WriteString(strings.Join(d.Registro, "\n"))
	b.WriteString("\n")
	testo := togliSegreti(b.String(), a.segreti)
	dir := a.p.Loc("rapporti")
	if a.presente && a.cfg != nil {
		dir = a.p.CG("log")
	}
	nome := filepath.Join(dir, fmt.Sprintf("rapporto-%s-%s.txt", nomeFileSicuro(nomePC()), time.Now().Format("20060102-150405")))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(nome, []byte(testo), 0o644); err != nil {
		return "", err
	}
	logf("rapporto scritto: %s", nome)
	return nome, nil
}

func togliSegreti(s string, seg *Segreti) string {
	if seg == nil {
		return s
	}
	for _, x := range []string{seg.DBPassword, seg.ChiaveAPI} {
		if len(x) >= 6 {
			s = strings.ReplaceAll(s, x, "[nascosto]")
		}
	}
	return s
}
