package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// --prepara-prova DIR: prepara un finto HD in DIR per provare il ripristino su un "PC nuovo".
// Copia (in sola lettura) il database della galleria vera in DIR, come farebbe "Stacca in sicurezza".
// Poi: avvia-galleria --progetto prova --qui --disco DIR. La galleria vera non viene toccata:
// il progetto Docker, i contenitori, i volumi e la porta della prova sono separati.
func eseguiPreparaProva(o Opzioni) int {
	ctx := context.Background()
	dir, _ := filepath.Abs(o.PreparaProva)
	esci := func(f string, arg ...any) int { fmt.Printf("ERRORE: "+f+"\n", arg...); return 1 }
	if esiste(filepath.Join(dir, "_cloud-gallery", "config.json")) {
		return esci("%s è già preparato: cancellalo prima di rifare la prova", dir)
	}
	a := &App{prog: progettoPredefinito(), locale: &StatoLocale{}, fine: make(chan struct{})}
	a.p = Percorsi{Radice: dir, Locale: filepath.Join(dir, "_stato-della-prova")}
	a.macchina = &Macchina{ID: "pc-della-prova", Nome: "pc-della-prova"}
	righe, err := a.psql(ctx, `select name from library order by "createdAt" limit 1`)
	if err != nil {
		return esci("non leggo il database della galleria (è accesa?): %v", err)
	}
	nome := "disco-di-prova"
	if len(righe) == 1 && righe[0][0] != "" {
		nome = righe[0][0]
	}
	for _, c := range cartelleCasa {
		d := filepath.Join(dir, "immich", c)
		if err := os.MkdirAll(d, 0o755); err != nil {
			return esci("%v", err)
		}
		if err := os.WriteFile(filepath.Join(d, ".immich"), nil, 0o644); err != nil {
			return esci("%v", err)
		}
	}
	cfg := configPredefinita()
	cfg.NomeDisco, cfg.Seriale = nome, ""
	cfg.Porta, cfg.NomeInRete = 2286, "galleria-prova"
	cfg.Progetto, cfg.Prefisso = "cg-prova", "cg_prova"
	a.cfg = cfg
	if err := scriviJSON(a.p.CG("config.json"), cfg); err != nil {
		return esci("%v", err)
	}
	if err := scriviJSON(a.p.CG(".segreti.json"), Segreti{DBPassword: casuale(16)}); err != nil {
		return esci("%v", err)
	}
	// questo PC, per la prova: niente volti (non scarica modelli), rete non scelta (nessuna modifica al firewall)
	m := Macchina{ID: idMacchina(), Nome: nomePC(), Sistema: sistemaOperativo(), Volti: "no", PrimoUso: time.Now(), Passi: []string{"controlli"}}
	if err := scriviJSON(a.p.CG("macchine", m.ID+".json"), m); err != nil {
		return esci("%v", err)
	}
	s, err := a.copiaDatabase(ctx, "prova di ripristino", true, func(t string) { fmt.Println("  " + t) })
	if err != nil {
		return esci("%v", err)
	}
	// una piccola parte delle anteprime (circa 1 su 256), per provare anche il loro ripristino
	cartellaAnt := a.p.CG("anteprime")
	_ = os.MkdirAll(cartellaAnt, 0o755)
	fileAnt := fmt.Sprintf("anteprime-%s.tar", time.Now().Format("20060102-150405"))
	script := fmt.Sprintf(`set -e; cd /da/thumbs; ls -d ./*/00 >/dev/null; tar -cf /a/%[1]s ./*/00; tar -tf /a/%[1]s | grep -vc '/$'`, fileAnt)
	out, err := eseguiDocker(ctx, 10*time.Minute, "run", "--rm", "-v", a.prog.Volume("dati")+":/da:ro", "--mount", montaHD(cartellaAnt, "/a", false),
		"--entrypoint", "sh", "ghcr.io/immich-app/immich-server:"+cfg.Immich, "-c", script)
	if err != nil {
		return esci("anteprime di prova: %v", err)
	}
	fmt.Printf("  anteprime di prova: %s file in %s\n", ultimaRiga(out), fileAnt)
	fmt.Printf("Finto HD pronto in %s: copia %s (%d foto, %d video, %d persone).\n", dir, s.File, s.Impronta.Foto, s.Impronta.Video, s.Impronta.Persone)
	fmt.Printf("Ora: avvia-galleria --progetto prova --qui --disco \"%s\"\n", dir)
	return 0
}
