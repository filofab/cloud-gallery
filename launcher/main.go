// Launcher di Cloud Gallery: con un doppio clic sull'HD accende la galleria di casa su questo PC.
// Controlla che il PC sia adatto, accende Immich con Docker, mostra lo spazio e la linea del tempo,
// spiega i passi sul telefono. Regole del progetto: CLAUDE.md. Guida per le persone: docs/8-launcher.md.
//
//	Avvia Galleria.exe              apre la pagina del launcher (doppio clic)
//	avvia-galleria --sorveglia      avvio automatico: aspetta il disco e accende Immich, senza aprire nulla
//	avvia-galleria --controlla      solo i controlli, senza cambiare nulla
//	avvia-galleria --passaggio DIR  porta sull'HD la galleria preparata con pc/analizza.ps1 (DIR = cartella pc)
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// versione viene impostata da costruisci.ps1: anno.mese.giorno-oraminuti
var versione = "0.0.0-sviluppo"

type Opzioni struct {
	Controlla    bool
	Sorveglia    bool
	Passaggio    string
	Disco        string
	Progetto     string
	NonAprire    bool
	Qui          bool
	Versione     bool
	PreparaProva string
	InPassaggio  bool // passaggio in corso: il PC si registra solo alla fine
}

func main() {
	var o Opzioni
	f := flag.NewFlagSet("avvia-galleria", flag.ContinueOnError)
	f.BoolVar(&o.Controlla, "controlla", false, "fa solo i controlli, senza cambiare nulla")
	f.BoolVar(&o.Sorveglia, "sorveglia", false, "aspetta il disco e accende Immich quando c'è, senza aprire la pagina")
	f.StringVar(&o.Passaggio, "passaggio", "", "porta sull'HD la galleria preparata con pc/analizza.ps1: cartella pc della repo")
	f.StringVar(&o.Disco, "disco", "", "radice dell'HD, quando il launcher non parte dall'HD")
	f.StringVar(&o.Progetto, "progetto", "", "solo per le prove: nome di un progetto Docker separato")
	f.BoolVar(&o.NonAprire, "non-aprire", false, "non apre la pagina nel browser")
	f.BoolVar(&o.Qui, "qui", false, "non si copia sul PC prima di partire (prove)")
	f.BoolVar(&o.Versione, "versione", false, "mostra la versione")
	f.StringVar(&o.PreparaProva, "prepara-prova", "", "solo per le prove: prepara un finto HD in questa cartella")
	if len(os.Args) > 1 {
		collegaConsole()
	}
	if err := f.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	switch {
	case o.Versione:
		fmt.Println(versione)
	case o.Controlla:
		os.Exit(eseguiControlla(o))
	case o.Passaggio != "":
		os.Exit(eseguiPassaggio(o))
	case o.PreparaProva != "":
		os.Exit(eseguiPreparaProva(o))
	default:
		avviaLauncher(o)
	}
}

// avviaLauncher è il modo normale: pagina nel browser e sorveglianza del disco.
func avviaLauncher(o Opzioni) {
	locale := cartellaLocale()
	_ = os.MkdirAll(locale, 0o755)
	if o.Disco != "" {
		if p, err := filepath.Abs(o.Disco); err == nil {
			o.Disco = p
		}
	}
	_ = os.Chdir(locale) // aperto con doppio clic, il programma resterebbe "dentro" l'HD e impedirebbe di staccarlo
	reg.impostaLocale(filepath.Join(locale, "launcher.log"))

	// Se un launcher è già acceso su questo PC basta aprire la sua pagina (o sostituirlo, se è più vecchio).
	// Una prova non tocca mai quello vero.
	if v, ok := launcherAcceso(); ok && o.Progetto == "" {
		if !piuNuova(versione, v) {
			if !o.Sorveglia && !o.NonAprire {
				_ = apriBrowser(indirizzoPannello())
			}
			return
		}
		chiediChiusura()
	}

	// Il launcher non gira mai dall'HD: un programma aperto sull'HD impedirebbe di staccarlo in sicurezza.
	if !o.Qui {
		if partito := ripartiDalPC(o, locale); partito {
			return
		}
	}

	a := nuovaApp(o)
	if err := a.avviaServer(); err != nil {
		reg.scrivi("ERRORE", "pagina del launcher non avviata: "+err.Error())
		os.Exit(1)
	}
	if !o.Sorveglia && !o.NonAprire {
		go func() {
			time.Sleep(300 * time.Millisecond)
			_ = apriBrowser(indirizzoPannello())
		}()
	}
	a.sorveglia()
}

// ripartiDalPC copia il launcher nella cartella del PC e lo riavvia da lì. Vero se ha passato la mano.
func ripartiDalPC(o Opzioni, locale string) bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	exe, _ = filepath.EvalSymlinks(exe)
	copia := filepath.Join(locale, nomeEseguibileLocale())
	if stessoPercorso(exe, copia) {
		return false
	}
	radice := o.Disco
	if radice == "" {
		radice = filepath.Dir(exe)
	}
	if err := copiaSeDiversa(exe, copia); err != nil {
		reg.scrivi("AVVISO", "non riesco a copiare il launcher sul PC, parto dall'HD: "+err.Error())
		return false
	}
	arg := []string{"--disco", radice}
	if o.Sorveglia {
		arg = append(arg, "--sorveglia")
	}
	if o.NonAprire {
		arg = append(arg, "--non-aprire")
	}
	if o.Progetto != "" {
		arg = append(arg, "--progetto", o.Progetto)
	}
	if err := avviaStaccato(copia, arg...); err != nil {
		reg.scrivi("AVVISO", "non riesco ad avviare la copia sul PC, parto dall'HD: "+err.Error())
		return false
	}
	return true
}
