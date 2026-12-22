package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// --controlla: solo i controlli, senza cambiare nulla.
func eseguiControlla(o Opzioni) int {
	var noto DiscoNoto
	_ = leggiJSON(filepath.Join(cartellaLocale(), "disco.json"), &noto)
	radice := o.Disco
	if radice == "" {
		if exe, err := os.Executable(); err == nil && eRadiceVolume(filepath.Dir(exe)) {
			radice = filepath.Dir(exe)
		}
	}
	if radice == "" {
		radice = trovaVolumePerSeriale(noto.Seriale)
	}
	porta, versioneImmich, prefisso := 2284, "v4.0.0", progettoPredefinito().Prefisso
	if radice != "" {
		var cfg Config
		if leggiJSON(filepath.Join(radice, "_cloud-gallery", "config.json"), &cfg) == nil {
			if cfg.Porta != 0 {
				porta = cfg.Porta
			}
			if cfg.Immich != "" {
				versioneImmich = cfg.Immich
			}
			if cfg.Prefisso != "" {
				prefisso = cfg.Prefisso
			}
		}
	}
	fmt.Printf("Controlli di Cloud Gallery (versione %s) su %s. Nessuna modifica.\n", versione, nomePC())
	if radice != "" {
		fmt.Printf("HD: %s\n", radice)
	}
	inv := raccogliInventario(context.Background(), radice, porta, prefisso, versioneImmich)
	for _, e := range inv.Errori {
		fmt.Println("  (errore di lettura: " + e + ")")
	}
	segni := map[string]string{EsitoOK: "  ok  ", EsitoAttenzione: "  !!  ", EsitoBlocca: " STOP ", EsitoInfo: "  i   "}
	c := Valuta(inv)
	for _, x := range c {
		fmt.Printf("[%s] %s: %s\n", segni[x.Esito], x.Titolo, x.Valore)
		if x.Spiegazione != "" && x.Esito != EsitoOK {
			fmt.Printf("         %s\n", x.Spiegazione)
		}
		if x.Rimedio != "" {
			fmt.Printf("         Cosa fare: %s\n", x.Rimedio)
		}
	}
	switch Peggiore(c) {
	case EsitoBlocca:
		fmt.Println("Esito: questo PC per ora non può fare da galleria (vedi STOP).")
		return 1
	case EsitoAttenzione:
		fmt.Println("Esito: si può fare, con le attenzioni segnate con !!.")
	default:
		fmt.Println("Esito: tutto a posto.")
	}
	return 0
}

// --passaggio <cartella pc della repo>: porta sull'HD la galleria accesa finora con pc/analizza.ps1.
// Usa gli stessi volumi di Docker (database e anteprime restano dove sono) e non cancella nulla.
func eseguiPassaggio(o Opzioni) int {
	reg.impostaLocale(filepath.Join(cartellaLocale(), "launcher.log"))
	ctx := context.Background()
	dir := o.Passaggio
	esci := func(f string, arg ...any) int {
		fmt.Printf("ERRORE: "+f+"\n", arg...)
		erroref("passaggio: "+f, arg...)
		return 1
	}
	env, err := leggiEnv(filepath.Join(dir, ".env"))
	if err != nil {
		return esci("non trovo %s: %v", filepath.Join(dir, ".env"), err)
	}
	radice := env["DISCO"]
	if o.Disco != "" {
		radice = o.Disco
	}
	if radice == "" || !cartellaEsiste(radice) {
		return esci("l'HD %q non è collegato", radice)
	}
	nome, casa := env["NOME"], env["CASA"]
	if nome == "" || casa == "" {
		return esci("in .env mancano NOME o CASA: prima serve analizza.ps1 casa")
	}
	dest, err := filepath.Rel(radice, casa)
	if err != nil || strings.HasPrefix(dest, "..") {
		return esci("la cartella del telefono %s non è sull'HD %s", casa, radice)
	}
	if !cartellaGalleriaPronta(casa) {
		return esci("in %s mancano i file .immich", casa)
	}
	var esistente Config
	if leggiJSON(filepath.Join(radice, "_cloud-gallery", "config.json"), &esistente) == nil && esistente.NomeDisco != "" && esistente.NomeDisco != nome {
		return esci("l'HD è già preparato come %q, non come %q: mi fermo", esistente.NomeDisco, nome)
	}
	chiave, _ := os.ReadFile(filepath.Join(dir, ".chiave"))
	escluse := []string{}
	if b, err := os.ReadFile(filepath.Join(dir, ".escludi")); err == nil {
		for _, r := range strings.Split(strings.ReplaceAll(string(b), "\r", ""), "\n") {
			if r = strings.TrimSpace(r); r != "" {
				escluse = append(escluse, r)
			}
		}
	}

	cfg := configPredefinita()
	cfg.NomeDisco, cfg.Seriale = nome, serialeVolume(radice)
	if v := env["IMMICH_VERSION"]; v != "" {
		cfg.Immich = v
	}
	cfg.Destinazione, cfg.Escluse, cfg.Video = filepath.ToSlash(dest), escluse, env["VIDEO"]
	cfg.Progetto, cfg.Prefisso = progettoPredefinito().Nome, progettoPredefinito().Prefisso
	cfg.Raccolta = esistente.Raccolta
	for k, v := range env {
		if strings.HasPrefix(k, "IMMICH_CONFIG_") {
			cfg.Impostazioni[k] = v
		}
	}
	seg := Segreti{DBPassword: env["DB_PASSWORD"], ChiaveAPI: strings.TrimSpace(string(chiave))}
	if seg.DBPassword == "" {
		return esci("in .env manca la password del database")
	}
	var noto DiscoNoto
	if o.Progetto == "" && leggiJSON(filepath.Join(cartellaLocale(), "disco.json"), &noto) == nil && noto.Progetto == progettoPredefinito().Nome {
		return esci("questo PC usa già il launcher: il passaggio è già stato fatto. Apri \"Avvia Galleria\" dall'HD")
	}
	fmt.Printf("Passaggio al launcher: HD %s (%s), foto del telefono in %s\n", radice, nome, casa)

	// La vecchia sorveglianza si mette in pausa: non deve riaccendere Immich con i file vecchi.
	fermo := filepath.Join(dir, ".fermo")
	if err := os.WriteFile(fermo, []byte("passaggio al launcher "+time.Now().Format(time.RFC3339)+"\n"), 0o644); err != nil {
		return esci("non riesco a mettere in pausa la vecchia sorveglianza: %v", err)
	}
	fallito := func(f string, arg ...any) int {
		// Si torna alla vecchia sorveglianza, che entro un minuto riaccende Immich come prima: disco.json, che la
		// farebbe spegnere, si scrive solo a passaggio riuscito.
		_ = os.Remove(fermo)
		fmt.Println("La vecchia sorveglianza riprende: entro un paio di minuti Immich torna come prima.")
		return esci(f, arg...)
	}
	fmt.Println("Vecchia sorveglianza in pausa (pc\\.fermo).")

	if err := scriviJSON(filepath.Join(radice, "_cloud-gallery", ".segreti.json"), seg); err != nil {
		return fallito("segreti non scritti sull'HD: %v", err)
	}
	nascondiFile(filepath.Join(radice, "_cloud-gallery", ".segreti.json"))
	nascondiFile(filepath.Join(radice, "_cloud-gallery"))
	if err := scriviJSON(filepath.Join(radice, "_cloud-gallery", "config.json"), cfg); err != nil {
		return fallito("configurazione non scritta sull'HD: %v", err)
	}

	o2 := Opzioni{Disco: radice, Progetto: o.Progetto, NonAprire: true, InPassaggio: true}
	a := nuovaApp(o2)
	if a.cfg == nil || a.segreti == nil {
		return fallito("non rileggo la configurazione dall'HD")
	}
	passo := func(t string) { fmt.Println("  " + t); logf("  %s", t) }

	prima, err := a.leggiImpronta(ctx)
	if err != nil {
		return fallito("non leggo il database di Immich (è acceso?): %v", err)
	}
	fmt.Printf("Prima: %d foto, %d video, %d persone (%d con nome), %d album, %d dal telefono\n", prima.Foto, prima.Video, prima.Persone, prima.Nomi, prima.Album, prima.Caricate)

	if a.cfg.Raccolta == "" && a.pingImmich(ctx) {
		var raccolte []struct {
			ID          string   `json:"id"`
			ImportPaths []string `json:"importPaths"`
		}
		if err := a.apiImmich(ctx, "GET", "/libraries", nil, &raccolte); err == nil {
			for _, r := range raccolte {
				for _, p := range r.ImportPaths {
					if p == "/mnt/archivi/"+nome {
						a.cfg.Raccolta = r.ID
					}
				}
			}
		} else {
			fmt.Println("  (raccolta di Immich non trovata: " + err.Error() + ")")
		}
		_ = scriviJSON(a.p.CG("config.json"), a.cfg)
	}

	a.aggiornaInventario(ctx)
	a.mu.Lock()
	m := a.macchina
	if strings.Contains(env["VARIANTE"], "cuda") {
		m.Volti = "cuda"
	}
	// La rete resta da scegliere nella pagina: Immich è già aperto alla Wi-Fi di casa (casa-admin.ps1), ma
	// per galleria.local serve una regola del firewall che si crea con il permesso di Windows. Senza la regola,
	// Windows mostrerebbe un avviso a sorpresa appena il launcher si mette in ascolto.
	m.Passi = []string{"controlli", "avvio"}
	a.locale.DiscoDB = nome
	a.mu.Unlock()
	a.salvaMacchina()
	a.salvaLocale()
	fmt.Println("Rete di casa: da confermare nella pagina del launcher (Windows chiederà il permesso).")

	fmt.Println("Riaccendo Immich con i file del launcher e salvo il database sull'HD:")
	if err := a.accendi(ctx, passo); err != nil {
		return fallito("%v", err)
	}
	if a.leggiStatoDB() == nil {
		if _, err := a.copiaDatabase(ctx, "passaggio al launcher", true, passo); err != nil {
			return fallito("%v", err)
		}
	}
	fmt.Println("Salvo le anteprime sull'HD (un solo file, la prima volta qualche minuto):")
	if err := a.salvaAnteprime(ctx, passo); err != nil {
		fmt.Println("  ATTENZIONE: " + err.Error() + " (si riprova a ogni stacco in sicurezza)")
	}
	dopo, err := a.leggiImpronta(ctx)
	if err != nil {
		return esci("non rileggo il database dopo il passaggio: %v", err)
	}
	fmt.Printf("Dopo:  %d foto, %d video, %d persone (%d con nome), %d album, %d dal telefono\n", dopo.Foto, dopo.Video, dopo.Persone, dopo.Nomi, dopo.Album, dopo.Caricate)
	// il database è lo stesso di prima: i conti possono solo crescere (foto arrivate dal telefono nel frattempo)
	if dopo.Foto < prima.Foto || dopo.Video < prima.Video || dopo.Persone < prima.Persone || dopo.Nomi < prima.Nomi || dopo.Album < prima.Album || dopo.Utenti < prima.Utenti {
		return esci("i conti non tornano: controlla prima di andare avanti (nulla è stato cancellato)")
	}
	a.mu.Lock()
	a.o.InPassaggio = false
	a.registraDisco() // da qui la vecchia sorveglianza si spegne da sola
	a.mu.Unlock()
	logf("passaggio al launcher riuscito: %d foto, %d video, %d persone", dopo.Foto, dopo.Video, dopo.Persone)
	fmt.Println("Fatto: conti uguali. Ora apri il launcher dall'HD per togliere la vecchia sorveglianza e scegliere l'avvio automatico.")
	a.fermaMDNS()
	return 0
}

// leggiEnv legge un file .env (chiave=valore, # commenti).
func leggiEnv(p string) (map[string]string, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	m := map[string]string{}
	s := bufio.NewScanner(f)
	for s.Scan() {
		r := strings.TrimSpace(strings.TrimPrefix(s.Text(), "\ufeff"))
		if r == "" || strings.HasPrefix(r, "#") {
			continue
		}
		if k, v, ok := strings.Cut(r, "="); ok {
			m[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return m, s.Err()
}
