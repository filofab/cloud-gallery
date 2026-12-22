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
    volumes: !override
      - dati:/data
      - cache:/cache
      # L'HD con le vecchie foto, in sola lettura, sempre allo stesso percorso: Immich non rifà nulla.
      - type: bind
        source: {{.Archivio}}
        target: /mnt/archivi/{{.NomeDisco}}
        read_only: true
        bind:
          create_host_path: false
{{- range .Cartelle}}
      - type: bind
        source: {{.Sorgente}}
        target: /data/{{.Nome}}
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

type cartellaCasa struct{ Nome, Sorgente string }

// cartelleCasa: le cartelle di Immich che stanno sull'HD. Ognuna ha il file .immich che dice "disco giusto".
var cartelleCasa = []string{"upload", "library", "profile", "backups"}

// yamlStringa mette una stringa tra apici singoli YAML (le barre di Windows restano come sono).
func yamlStringa(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// scriviCompose prepara i file di docker compose nella cartella del PC. Il .env contiene la password del database.
func (a *App) scriviCompose() error {
	dir := a.dirProgetto("compose")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	dest := a.p.Destinazione(a.cfg)
	var cartelle []cartellaCasa
	for _, c := range cartelleCasa {
		cartelle = append(cartelle, cartellaCasa{c, yamlStringa(sorgenteDocker(filepath.Join(dest, c)))})
	}
	variante, gpu := "", false
	switch a.voltiScelti() {
	case "cuda":
		variante, gpu = "-cuda", true
	}
	dati := map[string]any{
		"Progetto":  a.prog.Nome,
		"Prefisso":  a.prog.Prefisso,
		"Archivio":  yamlStringa(sorgenteDocker(a.p.Radice)),
		"NomeDisco": a.cfg.NomeDisco,
		"Cartelle":  cartelle,
		"Ascolto":   "",
		"Porta":     a.cfg.Porta,
		"Variante":  variante,
		"GPU":       gpu,
	}
	var b bytes.Buffer
	if err := modelloOverride.Execute(&b, dati); err != nil {
		return err
	}
	if err := scriviFileSicuro(filepath.Join(dir, "galleria.yml"), b.Bytes()); err != nil {
		return err
	}
	if err := scriviFileSicuro(filepath.Join(dir, "docker-compose.yml"), []byte(composeUfficiale)); err != nil {
		return err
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
	if a.voltiScelti() == "no" {
		// poca memoria: niente riconoscimento di volti e oggetti, la galleria funziona lo stesso
		righe = append(righe, "IMMICH_CONFIG_MACHINE_LEARNING_ENABLED=false")
	}
	return scriviFileSicuro(filepath.Join(dir, ".env"), []byte(strings.Join(righe, "\n")+"\n"))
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
