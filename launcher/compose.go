package main

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"
)

// Il file ufficiale di Immich, copiato da centrale/docker-compose.yml (costruisci.ps1 controlla che sia uguale).
//
//go:embed compose/docker-compose.yml
var composeUfficiale string

// Progetto: nomi di Docker della galleria. Sono gli stessi di pc/analizza.ps1, così su questo PC
// il launcher ritrova il database e le anteprime che ci sono già. Un altro Immich non viene mai toccato.
type Progetto struct {
	Nome     string // progetto di docker compose, prefisso dei volumi
	Prefisso string // prefisso dei contenitori
}

func progettoPredefinito() Progetto { return Progetto{Nome: "cloud-gallery-pc", Prefisso: "cg_pc"} }

func (p Progetto) Server() string   { return p.Prefisso + "_server" }
func (p Progetto) Volti() string    { return p.Prefisso + "_volti" }
func (p Progetto) Redis() string    { return p.Prefisso + "_redis" }
func (p Progetto) Database() string { return p.Prefisso + "_database" }
func (p Progetto) Volume(n string) string {
	return p.Nome + "_" + n
}

var modelloOverride = template.Must(template.New("galleria").Parse(`# Scritto dal launcher di Cloud Gallery a ogni avvio: non modificarlo a mano.
# Database e anteprime restano su questo PC; originali e copie del database stanno sull'HD.
name: {{.Progetto}}

services:
  immich-server:
    container_name: {{.Prefisso}}_server
{{- if .Pubblico}}
    environment:
      # L'indirizzo dei link pubblici: Immich lo mette in quelli che si copiano.
      IMMICH_CONFIG_SERVER_EXTERNAL_DOMAIN: {{.Pubblico}}
{{- end}}
    volumes: !override
      # La cartella dell'HD è collegata tutta insieme: così Immich sposta le foto appena arrivate da "upload" a
      # "library" senza riscriverle. Collegate una per una, le copiava, le rileggeva e cancellava la prima copia:
      # il doppio delle scritture sull'HD per ogni foto.
      - type: bind
        source: {{.Casa}}
        target: /data
        bind:
          create_host_path: false
{{- range .SulPC}}
      - type: volume
        source: dati
        target: /data/{{.}}
        volume:
          subpath: {{.}}
{{- end}}
      - cache:/cache
      # Gli HD con le vecchie foto, in sola lettura, ognuno sempre allo stesso percorso: Immich non rifà nulla.
{{- if .ConVista}}
      # "rslave": un HD agganciato o tolto dopo si vede subito, senza riavviare Immich.
      - type: bind
        source: {{.Archivi}}
        target: /mnt/archivi
        read_only: true
        bind:
          create_host_path: false
          propagation: rslave
      # Le foto del telefono che stanno sugli altri HD della galleria. Si scrive solo dove c'è davvero un HD: nella
      # cartella vuota di uno staccato no, altrimenti qualcosa finirebbe nella memoria del PC e andrebbe perso.
      - type: bind
        source: {{.Dischi}}
        target: /mnt/dischi
        read_only: true
        bind:
          create_host_path: false
          propagation: rslave
          recursive: writable
{{- else}}
      - type: bind
        source: {{.Archivio}}
        target: /mnt/archivi/{{.NomeDisco}}
        read_only: true
        bind:
          create_host_path: false
{{- end}}
    ports: !override
      - '{{.Ascolto}}{{.Porta}}:2283'
    restart: 'no'

  immich-machine-learning:
    container_name: {{.Prefisso}}_volti
    image: ghcr.io/immich-app/immich-machine-learning:${IMMICH_VERSION}{{.Variante}}
    environment:
      # Scarica i modelli prima di rispondere: le foto analizzate nel frattempo resterebbero senza volti.
      MACHINE_LEARNING_PRELOAD__CLIP__VISUAL: ViT-B-16-SigLIP2__webli
      MACHINE_LEARNING_PRELOAD__FACIAL_RECOGNITION__DETECTION: buffalo_l
      MACHINE_LEARNING_PRELOAD__FACIAL_RECOGNITION__RECOGNITION: buffalo_l
      MACHINE_LEARNING_PRELOAD__OCR__DETECTION: PP-OCRv5_mobile
      MACHINE_LEARNING_PRELOAD__OCR__RECOGNITION: PP-OCRv5_mobile
{{- if .GPU}}
    deploy:
      resources:
        reservations:
          devices:
            - driver: nvidia
              count: 1
              capabilities: [gpu]
{{- end}}
    restart: 'no'

  redis:
    container_name: {{.Prefisso}}_redis
    restart: 'no'

  database:
    container_name: {{.Prefisso}}_database
    volumes: !override
      - database:/var/lib/postgresql/data
    restart: 'no'

volumes:
  dati:
  cache:
  database:
`))

// cartelleCasa: le cartelle di Immich che stanno sull'HD. Ognuna ha il file .immich che dice "disco giusto".
var cartelleCasa = []string{"upload", "library", "profile", "backups"}

// cartelleSulPC: anteprime e video convertiti, che restano nel volume "dati" del PC e coprono le cartelle con lo
// stesso nome dell'HD (dove Docker ne crea due vuote).
var cartelleSulPC = []string{"thumbs", "encoded-video"}

// yamlStringa mette una stringa tra apici singoli YAML (le barre di Windows restano come sono).
func yamlStringa(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// scriviCompose prepara i file di docker compose nella cartella del PC. Il .env contiene la password del database.
func (a *App) scriviCompose() error {
	dir := a.dirProgetto("compose")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	file, err := a.fileCompose()
	if err != nil {
		return err
	}
	for nome, b := range file {
		if err := scriviFileSicuro(filepath.Join(dir, nome), b); err != nil {
			return err
		}
	}
	return nil
}

// composeCambiato dice se Immich è stato acceso con una configurazione diversa da quella che questo launcher userebbe:
// succede dopo un aggiornamento del launcher o delle impostazioni sull'HD.
func (a *App) composeCambiato() bool {
	a.mu.Lock()
	daScegliere := a.locale.Vista == ""
	a.mu.Unlock()
	if daScegliere { // il launcher di prima non sapeva agganciare gli HD da sé: si prova alla prossima accensione
		return true
	}
	file, err := a.fileCompose()
	return err == nil && diversi(a.dirProgetto("compose"), file)
}

// diversi confronta i file con quelli scritti l'ultima volta. Se non ce n'è nessuno non c'è nulla da aggiornare.
func diversi(dir string, file map[string][]byte) bool {
	letti, cambiati := 0, 0
	for nome, b := range file {
		prima, err := os.ReadFile(filepath.Join(dir, nome))
		if err == nil {
			letti++
		}
		if err != nil || !bytes.Equal(prima, b) {
			cambiati++
		}
	}
	return letti > 0 && cambiati > 0
}

// fileCompose: i file di docker compose, nome e contenuto.
func (a *App) fileCompose() (map[string][]byte, error) {
	galleria, err := a.composeGalleria()
	if err != nil {
		return nil, err
	}
	righe := []string{
		"# Scritto dal launcher di Cloud Gallery. Contiene la password del database: resta su questo PC.",
		"IMMICH_VERSION=" + a.cfg.Immich,
		"TZ=" + fusoOrario(),
		"UPLOAD_LOCATION=dati",
		"DB_DATA_LOCATION=database",
		"DB_PASSWORD=" + a.segreti.DBPassword,
		"DB_USERNAME=postgres",
		"DB_DATABASE_NAME=immich",
	}
	chiavi := make([]string, 0, len(a.cfg.Impostazioni))
	for k := range a.cfg.Impostazioni {
		chiavi = append(chiavi, k)
	}
	sort.Strings(chiavi)
	for _, k := range chiavi {
		righe = append(righe, k+"="+a.cfg.Impostazioni[k])
	}
	if a.altriInGalleria() {
		// Con un HD staccato Immich darebbe per mancanti tutte le sue foto, con un pulsante per cancellarle dalla
		// galleria. Il controllo delle impronte, che rilegge davvero i file, resta acceso.
		righe = append(righe, "IMMICH_CONFIG_INTEGRITY_CHECKS_MISSING_FILES_ENABLED=false", "IMMICH_CONFIG_INTEGRITY_CHECKS_UNTRACKED_FILES_ENABLED=false")
	}
	if a.voltiScelti() == "no" {
		// poca memoria: niente riconoscimento di volti e oggetti, la galleria funziona lo stesso
		righe = append(righe, "IMMICH_CONFIG_MACHINE_LEARNING_ENABLED=false")
	}
	return map[string][]byte{
		"galleria.yml":       galleria,
		"docker-compose.yml": []byte(composeUfficiale),
		".env":               []byte(strings.Join(righe, "\n") + "\n"),
	}, nil
}

// altriInGalleria: in galleria ci sono foto che stanno su HD diversi da quello in uso.
func (a *App) altriInGalleria() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, d := range a.dischi {
		if (d.Raccolta != "" || d.Casa) && d.Seriale != a.serialeInUso() {
			return true
		}
	}
	return false
}

// composeGalleria: le modifiche al file ufficiale di Immich per questo HD e questo PC.
func (a *App) composeGalleria() ([]byte, error) {
	variante, gpu := "", false
	switch a.voltiScelti() {
	case "cuda":
		variante, gpu = "-cuda", true
	}
	pubblico := ""
	if u := a.ingresso.indirizzoPerImmich(); u != "" {
		pubblico = yamlStringa(u)
	}
	var b bytes.Buffer
	err := modelloOverride.Execute(&b, map[string]any{
		"Pubblico":  pubblico,
		"Progetto":  a.prog.Nome,
		"Prefisso":  a.prog.Prefisso,
		"Casa":      yamlStringa(a.sorgenteCasa()),
		"ConVista":  a.conVista(),
		"Archivi":   yamlStringa(cartellaVistaMotore + "/" + a.prog.Nome + "/archivi"),
		"Dischi":    yamlStringa(cartellaVistaMotore + "/" + a.prog.Nome + "/dischi"),
		"SulPC":     cartelleSulPC,
		"Archivio":  yamlStringa(sorgenteDocker(a.p.Radice)),
		"NomeDisco": a.cfg.NomeDisco,
		"Ascolto":   "",
		"Porta":     a.cfg.Porta,
		"Variante":  variante,
		"GPU":       gpu,
	})
	return b.Bytes(), err
}

func fusoOrario() string {
	if tz := os.Getenv("TZ"); tz != "" {
		return tz
	}
	if _, off := time.Now().Zone(); off == 3600 || off == 7200 {
		return "Europe/Rome"
	}
	return "UTC"
}

// compose esegue docker compose sul progetto della galleria.
func (a *App) compose(ctx context.Context, timeout time.Duration, arg ...string) (string, error) {
	dir := a.dirProgetto("compose")
	base := []string{"compose", "--project-directory", dir, "-f", filepath.Join(dir, "docker-compose.yml"), "-f", filepath.Join(dir, "galleria.yml")}
	out, err := eseguiDocker(ctx, timeout, append(base, arg...)...)
	if err != nil {
		return out, fmt.Errorf("docker compose %s: %v", strings.Join(arg, " "), err)
	}
	return out, nil
}
