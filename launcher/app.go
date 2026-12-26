package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Operazione: un lavoro lungo (accendere, staccare, salvare) di cui la pagina mostra i passi.
type Operazione struct {
	Nome   string    `json:"nome"`
	Inizio time.Time `json:"inizio"`
	Passi  []string  `json:"passi"`
	Finita bool      `json:"finita"`
	Errore string    `json:"errore,omitempty"`
	Fine   time.Time `json:"fine,omitempty"`
	Codice string    `json:"codice,omitempty"` // per proporre un rimedio, es. "docker-tiene-il-disco"
}

type App struct {
	mu       sync.Mutex
	o        Opzioni
	p        Percorsi
	prog     Progetto
	cfg      *Config
	segreti  *Segreti
	macchina *Macchina
	locale   *StatoLocale

	inv                 *Inventario
	invOra              time.Time
	immich              string // spento, in avvio, acceso, in arresto, errore
	op                  *Operazione
	mdns                map[string]*Annunciatore // uno per ogni rete autorizzata a cui il PC è collegato
	mdnsMu              sync.Mutex
	retiPC              []Rete    // reti a cui il PC è collegato, lette dal sistema
	retiOrma            string    // cambia quando il PC cambia rete
	retiOra             time.Time // ultima lettura
	retiRiguarda        int       // giri in cui riguardare le reti dopo un cambio
	retiDette           string    // ultima frase scritta nel registro
	mirrored            bool      // WSL usa le stesse reti di Windows
	arrivo              string    // nome interno dell'HD: cambia solo se viene ricollegato davvero
	token               string
	presente            bool
	srv                 *http.Server
	fine                chan struct{}
	ultimoGiroCopie     time.Time
	prossimoControlloHD time.Time // quando chiedere a Immich se vede ancora l'HD
	composeVisto        bool      // la configurazione con cui è acceso Immich è quella di questo launcher
	falliti             int       // avvii falliti di fila
	prossimoTentativo   time.Time // prima di allora la sorveglianza non riprova da sola
	nonVedeHD           int
	dati                *DatiAnteprima
	scansione           *StatoScansione
	noto                DiscoNoto
	copiaHD             *StatoDB // _cloud-gallery/stato/database.json, letto una volta per collegamento
	copiaLetta          bool

	dischi     map[string]*Disco // tutti i dischi conosciuti, per numero di serie
	volumi     []Volume          // quelli collegati adesso
	dischiOrma string            // cambia quando si collega o si toglie un disco
	agganciati map[string]string // HD agganciati a Docker: nome, e nome interno di quando è stato fatto
	sveglia    chan struct{}     // fa fare subito un giro alla sorveglianza

	indici     map[string]*Indice // elenco dei file di ogni disco, per nome
	immichDati *DatiImmich        // che cosa c'è in galleria, dall'ultima domanda al database
	ricerca    *ricerca
	ricercaOra time.Time                // ultima volta che si è guardato se è cambiato qualcosa
	statiVisti map[string]StatoRaccolta // foto degli altri HD in galleria
	statiOra   time.Time
	completati map[string]string // raccolte già ricontrollate da quando l'HD è collegato
	voltiDopo  bool              // finite le anteprime, cercare i volti delle foto rilette
	assenteDal time.Time         // da quando l'HD in uso non c'è
	guasti     map[string]guasto // HD su cui il cambio non è riuscito, per numero di serie
	immichOra  time.Time         // ultima domanda al database per i conti della pagina
	lavori     []*Lavoro         // copie e spostamenti
	copiaOra   *lavoroInCorso    // quello che sta lavorando adesso, uno solo per volta
	ingresso   *Ingresso         // i link pubblici: chi li apre da fuori casa
}

// DiscoNoto: l'ultimo HD della galleria usato su questo PC, da aspettare all'accensione.
type DiscoNoto struct {
	Seriale  string `json:"seriale_volume"`
	Radice   string `json:"ultima_radice"`
	Progetto string `json:"progetto"`
	Prefisso string `json:"prefisso,omitempty"`
}

// dirProgetto: la cartella del PC con stato e file di Docker della galleria di questo HD.
func (a *App) dirProgetto(parti ...string) string {
	return a.p.Loc(append([]string{"gallerie", a.prog.Nome}, parti...)...)
}

func nuovaApp(o Opzioni) *App {
	a := &App{o: o, prog: progettoPredefinito(), token: casuale(16), immich: "spento", fine: make(chan struct{}),
		sveglia: make(chan struct{}, 1), agganciati: map[string]string{}}
	a.p.Locale = cartellaLocale()
	if o.Progetto != "" {
		// prove: progetto Docker separato e stato separato, la galleria vera non si tocca
		a.prog = Progetto{Nome: "cg-" + nomeFileSicuro(o.Progetto), Prefisso: "cg_" + strings.ReplaceAll(nomeFileSicuro(o.Progetto), "-", "_")}
		a.p.Locale = filepath.Join(a.p.Locale, "prova-"+nomeFileSicuro(o.Progetto))
	}
	_ = os.MkdirAll(a.p.Locale, 0o755)
	a.locale = &StatoLocale{}
	_ = leggiJSON(a.p.Loc("disco.json"), &a.noto)
	radice := o.Disco
	if radice == "" {
		radice = a.trovaVolume(a.noto.Seriale)
	}
	if radice != "" && cartellaEsiste(radice) {
		a.collegaDisco(radice)
		if a.locale.Staccato {
			// "Stacca in sicurezza" vale finché il launcher resta acceso: se riparte con l'HD collegato, la galleria serve di nuovo
			a.locale.Staccato = false
			a.salvaLocale()
		}
	} else if a.noto.Progetto != "" && o.Progetto == "" {
		// l'HD in uso non c'è, ma un altro della stessa galleria potrebbe continuare
		a.prog = Progetto{Nome: a.noto.Progetto, Prefisso: a.noto.Prefisso}
		if a.prog.Prefisso == "" {
			a.prog.Prefisso = progettoPredefinito().Prefisso
		}
		_ = leggiJSON(a.dirProgetto("stato.json"), a.locale)
	} else if o.Progetto != "" {
		_ = leggiJSON(a.dirProgetto("stato.json"), a.locale)
	}
	a.caricaDischi()
	a.caricaLavori()
	a.ingresso = nuovoIngresso(a)
	logf("launcher %s acceso su %s (%s)", versione, nomePC(), sistemaOperativo())
	return a
}

// collegaDisco legge dall'HD configurazione, segreti e scheda di questo PC.
func (a *App) collegaDisco(radice string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.p.Radice != radice {
		a.dati = nil // l'anteprima era di un altro HD
	}
	a.p.Radice = radice
	a.presente = true
	a.arrivo = a.arrivoDi(radice)
	a.cfg, a.segreti = nil, nil
	a.copiaHD, a.copiaLetta = nil, false
	var c Config
	if err := leggiJSON(a.p.CG("config.json"), &c); err == nil {
		if c.Impostazioni == nil {
			c.Impostazioni = impostazioniImmichPredefinite()
		}
		if c.Porta == 0 {
			c.Porta = 2284
		}
		a.cfg = &c
	}
	var s Segreti
	if err := leggiJSON(a.p.CG(".segreti.json"), &s); err == nil {
		a.segreti = &s
	}
	id := idMacchina()
	m := &Macchina{ID: id, Nome: nomePC(), Sistema: sistemaOperativo(), PrimoUso: time.Now()}
	_ = leggiJSON(a.p.CG("macchine", id+".json"), m)
	m.ID, m.Nome, m.Sistema = id, nomePC(), sistemaOperativo()
	m.sistemaReti()
	a.macchina = m
	if a.cfg == nil {
		return
	}
	if a.o.Progetto == "" && a.cfg.Progetto != "" {
		a.prog = Progetto{Nome: a.cfg.Progetto, Prefisso: a.cfg.Prefisso}
	}
	a.locale = &StatoLocale{}
	_ = leggiJSON(a.dirProgetto("stato.json"), a.locale)
	a.locale.Seriale, a.locale.Radice = a.cfg.Seriale, radice
	reg.impostaHD(a.p.CG("log"), m.Nome)
	if !a.o.InPassaggio {
		a.registraDisco()
	}
}

// registraDisco annota su questo PC quale HD usa il launcher. Da quel momento pc/analizza.ps1 si fa da parte:
// durante il passaggio si aspetta quindi che tutto sia riuscito. Va chiamata con a.mu preso.
func (a *App) registraDisco() {
	n := DiscoNoto{Radice: a.p.Radice, Progetto: a.prog.Nome, Prefisso: a.prog.Prefisso}
	if a.cfg != nil {
		n.Seriale = a.cfg.Seriale
	}
	if n.Seriale == "" || a.noto == n {
		return
	}
	a.noto = n
	_ = scriviJSON(a.p.Loc("disco.json"), a.noto)
}

func (a *App) discoStaccato() {
	a.mu.Lock()
	a.presente = false
	a.mu.Unlock()
	reg.impostaHD("", "")
}

func (a *App) salvaLocale() {
	a.mu.Lock()
	l := *a.locale
	dir := a.dirProgetto("stato.json")
	a.mu.Unlock()
	if err := scriviJSON(dir, l); err != nil {
		erroref("stato del PC non salvato: %v", err)
	}
}

func (a *App) salvaMacchina() {
	a.mu.Lock()
	if a.macchina == nil || !a.presente || a.cfg == nil {
		a.mu.Unlock()
		return
	}
	m := *a.macchina
	m.UltimoUso = time.Now()
	a.mu.Unlock()
	if err := scriviJSON(a.p.CG("macchine", m.ID+".json"), m); err != nil {
		erroref("scheda del PC non salvata sull'HD: %v", err)
	}
}

func (a *App) passoFatto(nome string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.macchina == nil {
		return false
	}
	for _, p := range a.macchina.Passi {
		if p == nome {
			return true
		}
	}
	return false
}

func (a *App) segnaPasso(nome string) {
	a.mu.Lock()
	if a.macchina != nil {
		trovato := false
		for _, p := range a.macchina.Passi {
			trovato = trovato || p == nome
		}
		if !trovato {
			a.macchina.Passi = append(a.macchina.Passi, nome)
		}
	}
	a.mu.Unlock()
	a.salvaMacchina()
}

// voltiScelti: scheda NVIDIA se c'è e la sua versione di Immich è sul PC, altrimenti il processore.
func (a *App) voltiScelti() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.inv != nil && !VoltiPossibili(*a.inv) {
		return "no"
	}
	if a.macchina != nil && a.macchina.Volti != "" {
		return a.macchina.Volti
	}
	if a.inv != nil && a.inv.NVIDIA && a.inv.ImmagineCUDA {
		return "cuda"
	}
	return "cpu"
}

// ---------- operazioni lunghe ----------

var errOccupato = errors.New("c'è già un'operazione in corso: aspetta che finisca")

// esegui avvia un'operazione in sottofondo; la pagina ne segue i passi.
func (a *App) esegui(nome string, f func(ctx context.Context, passo func(string)) error) error {
	a.mu.Lock()
	if a.op != nil && !a.op.Finita {
		a.mu.Unlock()
		return errOccupato
	}
	op := &Operazione{Nome: nome, Inizio: time.Now()}
	a.op = op
	a.mu.Unlock()
	logf("inizio: %s", nome)
	go func() {
		passo := func(t string) {
			a.mu.Lock()
			op.Passi = append(op.Passi, t)
			a.mu.Unlock()
			logf("  %s", t)
		}
		err := f(context.Background(), passo)
		a.mu.Lock()
		op.Finita, op.Fine = true, time.Now()
		if err != nil {
			op.Errore = err.Error()
			var ee *ErroreEspulsione
			var eu *ErroreInUso
			if errors.As(err, &ee) || errors.As(err, &eu) {
				op.Codice = "disco-in-uso" // la pagina propone di chiudere i programmi e riprovare
			}
		}
		a.mu.Unlock()
		if err != nil {
			erroref("%s: %v", nome, err)
		} else {
			logf("fatto: %s", nome)
		}
		a.svegliati() // un disco può essere arrivato o sparito nel frattempo
	}()
	return nil
}

func (a *App) inCorso() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.op != nil && !a.op.Finita
}

func (a *App) impostaImmich(s string) {
	a.mu.Lock()
	a.immich = s
	a.mu.Unlock()
}

// ---------- accendere, fermare, staccare ----------

func (a *App) cartelleCasaPronte() bool {
	dest := a.p.Destinazione(a.cfg)
	for _, c := range cartelleCasa {
		if !esiste(filepath.Join(dest, c, ".immich")) {
			return false
		}
	}
	return true
}

// accendi porta Immich da spento ad acceso, scegliendo tra il database del PC e la copia sull'HD.
func (a *App) accendi(ctx context.Context, passo func(string)) error {
	if !a.presente || a.cfg == nil || a.segreti == nil {
		return errors.New("l'HD della galleria non è collegato o non è preparato")
	}
	a.impostaImmich("in avvio")
	err := a.accendiDentro(ctx, passo)
	if err != nil {
		a.impostaImmich("errore")
		a.mu.Lock()
		a.falliti++
		n, attesa := a.falliti, attesaDopoFallimento(a.falliti)
		a.prossimoTentativo = time.Now().Add(attesa)
		a.mu.Unlock()
		avvisof("avvio non riuscito (%d di fila): la sorveglianza riprova tra %s, o si preme Accendi", n, attesa)
		return err
	}
	a.mu.Lock()
	a.falliti, a.prossimoTentativo = 0, time.Time{}
	a.mu.Unlock()
	a.impostaImmich("acceso")
	a.mu.Lock()
	a.locale.FermatoAMano, a.locale.Staccato = false, false
	a.mu.Unlock()
	a.salvaLocale()
	if len(a.reti()) == 0 {
		_ = a.aggiornaReti(ctx)
	}
	a.aggiornaMDNS()
	return nil
}

func (a *App) accendiDentro(ctx context.Context, passo func(string)) error {
	passo("Controllo l'HD")
	if err := a.assicuraGalleria(); err != nil {
		return fmt.Errorf("non riesco a scrivere sull'HD: %v", err)
	}
	if a.inv == nil || time.Since(a.invOra) > 10*time.Minute {
		a.aggiornaInventario(ctx)
	}
	if a.inv != nil && a.inv.Disco != nil && discoDaControllare(a.inv.Disco) {
		return fmt.Errorf("Windows segna l'HD come da controllare (%s): prima serve chkdsk, vedi i controlli", a.inv.Disco.Stato)
	}
	if err := accendiDocker(ctx, passo); err != nil {
		return err
	}
	rifatto := a.agganciaGalleria(ctx)
	a.mu.Lock()
	for n := range a.agganciati { // Docker può essere ripartito da zero: gli altri HD si riagganciano dopo l'accensione
		if n != a.cfg.NomeDisco {
			delete(a.agganciati, n)
		}
	}
	a.mu.Unlock()
	if err := a.scriviCompose(); err != nil {
		return err
	}
	if err := a.assicuraVistaHD(ctx, passo); err != nil {
		return err
	}
	if rifatto {
		// un Immich ancora acceso guarderebbe il collegamento di prima, che punta a un disco che non c'è più
		_, _ = a.compose(ctx, 5*time.Minute, "rm", "--stop", "--force", "immich-server")
	}
	passo("Accendo il database di questo PC")
	if _, err := a.compose(ctx, 10*time.Minute, "up", "-d", "database", "redis"); err != nil {
		return spiegaErroreDocker(err)
	}
	if err := a.aspettaDatabase(ctx); err != nil {
		return err
	}
	vuoto, err := a.databaseVuoto(ctx)
	if err != nil {
		return err
	}
	var impLocale Impronta
	if !vuoto {
		if impLocale, err = a.leggiImpronta(ctx); err != nil {
			return err
		}
	}
	hd := a.leggiStatoDB()
	a.mu.Lock()
	stessoHD := a.locale.DiscoDB == "" || a.locale.DiscoDB == a.cfg.NomeDisco
	diQuesto := stessoHD || (a.locale.GalleriaDB != "" && a.locale.GalleriaDB == a.cfg.Galleria)
	ultimaCopia, altroHD := a.locale.OraCopia, a.locale.DiscoDB
	a.mu.Unlock()
	d := decidi(hd, impLocale, a.macchina.ID, vuoto, diQuesto)
	if d == Ripristina && !vuoto && !stessoHD && diQuesto {
		// Questo HD torna dopo che la galleria è andata avanti con un altro HD della stessa galleria.
		if hd.Ora.After(ultimaCopia) {
			return fmt.Errorf("questo HD è stato usato su %s il %s, mentre qui la galleria è andata avanti con %s: le due versioni non si possono unire da sole. Mi fermo per non perdere nulla", hd.NomePC, hd.Ora.Local().Format("02/01 alle 15:04"), altroHD)
		}
		d = UsaLocale
	}
	logf("database: %s (PC: %d foto, %d persone; HD: %s)", d, impLocale.Foto, impLocale.Persone, descriviCopia(hd))
	if d == Conflitto {
		return fmt.Errorf("il database di questo PC appartiene all'HD %q e questo HD non ha ancora una copia: per non mescolare due gallerie mi fermo", a.locale.DiscoDB)
	}
	if d != NuovoImmich && !a.cartelleCasaPronte() {
		return fmt.Errorf("in %s mancano i file .immich: è il disco giusto? Immich resta spento per non mettere le foto altrove", a.p.Destinazione(a.cfg))
	}
	switch d {
	case Ripristina:
		passo(fmt.Sprintf("L'HD ha una copia del database più nuova (fatta da %s il %s)", hd.NomePC, hd.Ora.Local().Format("02/01 alle 15:04")))
		if err := a.ripristinaDatabase(ctx, hd, passo); err != nil {
			return err
		}
		if err := a.rimettiAnteprime(ctx, passo); err != nil {
			return err
		}
	case NuovoImmich:
		passo("Galleria nuova: dopo l'avvio si crea l'account nella pagina di Immich")
		for _, c := range cartelleCasa {
			if err := os.MkdirAll(filepath.Join(a.p.Destinazione(a.cfg), c), 0o755); err != nil {
				return err
			}
		}
	case UsaLocale:
		passo("Questo PC ha già l'ultima versione del database")
	case PrimaCopia:
		passo("L'HD non ha ancora una copia del database: la faccio appena Immich è acceso")
	}
	if err := a.preparaVolumeDati(ctx); err != nil {
		return err
	}
	if err := a.allineaPercorsi(ctx, passo); err != nil {
		return err
	}
	passo("Accendo Immich")
	volti := a.voltiScelti()
	su := []string{"up", "-d"}
	if volti == "no" {
		// senza volti il loro servizio non si accende (e la sua immagine non serve)
		_, _ = a.compose(ctx, 3*time.Minute, "stop", "immich-machine-learning")
		su = append(su, "immich-server", "database", "redis")
	}
	if _, err := a.compose(ctx, 20*time.Minute, su...); err != nil {
		if !montaggioRotto(err) {
			return spiegaErroreDocker(err)
		}
		// già successo dopo chkdsk e dopo uno stacco brusco: Docker tiene un collegamento vecchio all'HD
		passo("Docker non vede l'HD: riavvio Docker Desktop e riprovo (anche l'altro Immich, se c'è, si ferma un momento)")
		logf("Docker non vede l'HD (%v): riavvio Docker Desktop", err)
		if e := riavviaDocker(ctx); e != nil {
			return spiegaErroreDocker(err)
		}
		if _, err := a.compose(ctx, 20*time.Minute, su...); err != nil {
			return spiegaErroreDocker(err)
		}
	}
	a.seguiMostrati(ctx)
	passo("Aspetto che Immich risponda")
	limite := time.Now().Add(5 * time.Minute)
	for !a.pingImmich(ctx) {
		if time.Now().After(limite) {
			log, _ := eseguiDocker(ctx, 20*time.Second, "logs", "--tail", "15", a.prog.Server())
			return fmt.Errorf("Immich non risponde. Ultime righe: %s", ultimaRiga(log))
		}
		if !aspetta(ctx, 2*time.Second) {
			return ctx.Err()
		}
	}
	if volti != "no" {
		passo("Aspetto il servizio dei volti (la prima volta scarica i modelli)")
	}
	limite = time.Now().Add(45 * time.Minute)
	for volti != "no" {
		stato, salute := statoContenitore(ctx, a.prog.Volti())
		if stato == "running" && salute == "healthy" {
			break
		}
		if stato != "running" || time.Now().After(limite) {
			log, _ := eseguiDocker(ctx, 20*time.Second, "logs", "--tail", "15", a.prog.Volti())
			avvisof("servizio dei volti non pronto (%s %s): %s", stato, salute, ultimaRiga(log))
			passo("Il servizio dei volti non parte: la galleria funziona, i volti delle foto nuove arriveranno dopo (vedi Diagnosi)")
			break
		}
		if !aspetta(ctx, 3*time.Second) {
			return ctx.Err()
		}
	}
	a.mu.Lock()
	a.locale.DiscoDB, a.locale.GalleriaDB = a.cfg.NomeDisco, a.cfg.Galleria
	a.mu.Unlock()
	a.salvaLocale()
	if d == NuovoImmich {
		if err := a.allineaPercorsi(ctx, passo); err != nil { // le tabelle sono nate adesso
			avvisof("HD in uso non scritto nel database: %v", err)
		}
	}
	if d == PrimaCopia {
		if _, err := a.copiaDatabase(ctx, "prima copia", true, passo); err != nil {
			avvisof("prima copia del database rimandata: %v", err)
			passo("Prima copia del database rimandata (" + err.Error() + "): la sorveglianza la fa appena Immich è tranquillo")
		}
	}
	passo("Galleria accesa")
	return nil
}

// attesaDopoFallimento: 2, 4, 8, 16, 32 minuti, poi una volta all'ora.
func attesaDopoFallimento(n int) time.Duration {
	if n < 1 {
		n = 1
	}
	if n > 5 {
		return time.Hour
	}
	return time.Duration(1<<n) * time.Minute
}

func descriviCopia(s *StatoDB) string {
	if s == nil {
		return "nessuna copia"
	}
	return fmt.Sprintf("copia %d di %s del %s, %d foto, %d persone", s.Generazione, s.NomePC, s.Ora.Local().Format("02/01 15:04"), s.Impronta.Foto, s.Impronta.Persone)
}

func discoDaControllare(d *InfoDisco) bool {
	s := strings.ToLower(d.Stato)
	return strings.Contains(s, "scan") || strings.Contains(s, "repair") || strings.Contains(s, "fix") ||
		strings.EqualFold(d.Salute, "Unhealthy")
}

// montaggioRotto: Docker Desktop non vede l'HD, anche se Windows lo vede. Succede se l'HD viene collegato dopo
// l'accensione di Docker ("does not exist") o dopo uno stacco brusco, per esempio con chkdsk ("file exists").
func montaggioRotto(err error) bool {
	m := err.Error()
	return strings.Contains(m, "/run/desktop/mnt/host") && (strings.Contains(m, "file exists") || strings.Contains(m, "does not exist"))
}

// dockerVedeHD controlla che dai contenitori si legga davvero questo HD, in sola lettura e senza creare nulla.
func (a *App) dockerVedeHD(ctx context.Context) error {
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	_, err := eseguiDocker(ctx, 2*time.Minute, "run", "--rm", "--pull", "never", "--network", "none",
		"--mount", a.montaDaHD(a.p.CG(), "/hd", true), "--entrypoint", "test", img, "-f", "/hd/config.json")
	return err
}

// assicuraVistaHD: prima di accendere Immich e di toccare le copie, Docker deve vedere l'HD. Se non lo vede nel modo
// nuovo si prova quello diretto; se non basta, su Windows si riavvia Docker Desktop.
func (a *App) assicuraVistaHD(ctx context.Context, passo func(string)) error {
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	if _, err := eseguiDocker(ctx, time.Minute, "image", "inspect", "--format", "{{.Id}}", img); err != nil {
		passo("Scarico Immich da internet: qualche minuto")
		if _, err := a.compose(ctx, 90*time.Minute, "pull", "immich-server"); err != nil {
			return fmt.Errorf("Immich non è su questo PC e non riesco a scaricarlo: %v", err)
		}
	}
	err := a.dockerVedeHD(ctx)
	if err == nil {
		return nil
	}
	if a.conVista() {
		avvisof("Docker non legge l'HD agganciato (%v): passo ai collegamenti diretti", err)
		a.mu.Lock()
		a.locale.Vista = vistaDiretta
		a.mu.Unlock()
		a.salvaLocale()
		if err := a.scriviCompose(); err != nil {
			return err
		}
		if err = a.dockerVedeHD(ctx); err == nil {
			return nil
		}
	}
	if runtime.GOOS != "windows" {
		return fmt.Errorf("Docker non vede l'HD: %v", err)
	}
	passo("Docker non vede l'HD: riavvio Docker Desktop. Anche l'altro Immich, se c'è, si ferma un momento")
	logf("Docker non vede l'HD (%v): riavvio Docker Desktop", err)
	if e := riavviaDocker(ctx); e != nil {
		return e
	}
	if err := a.dockerVedeHD(ctx); err != nil {
		return fmt.Errorf("Docker non vede l'HD nemmeno dopo averlo riavviato: riavvia il PC e riprova. Dettaglio: %v", err)
	}
	return nil
}

// spiegaErroreDocker riconosce gli errori di Docker già incontrati e li spiega.
func spiegaErroreDocker(err error) error {
	m := err.Error()
	switch {
	case montaggioRotto(err):
		return fmt.Errorf("Docker non vede più l'HD (succede dopo uno stacco forzato, per esempio con chkdsk): serve riavviare Docker Desktop, o il PC se non basta. Dettaglio: %s", m)
	case strings.Contains(m, "port is already allocated") || strings.Contains(m, "address already in use"):
		return fmt.Errorf("la porta di Immich è già usata da un altro programma: %s", m)
	case strings.Contains(m, "could not select device driver") || strings.Contains(m, "nvidia"):
		return fmt.Errorf("la scheda NVIDIA non è disponibile per Docker: in Diagnosi si può passare al processore. Dettaglio: %s", m)
	}
	return err
}

// ferma spegne Immich e lo lascia spento finché non si preme Avvia (o si ricollega il disco dopo uno stacco).
func (a *App) ferma(ctx context.Context, passo func(string)) error {
	a.impostaImmich("in arresto")
	a.fermaMDNS()
	passo("Spengo Immich")
	if _, err := a.compose(ctx, 5*time.Minute, "stop"); err != nil {
		a.impostaImmich("errore")
		return err
	}
	a.impostaImmich("spento")
	a.mu.Lock()
	a.locale.FermatoAMano = true
	a.mu.Unlock()
	a.salvaLocale()
	return nil
}

// stacca: salva sull'HD della galleria ciò che serve a un altro PC, spegne tutto ed espelle il disco come "Rimozione
// sicura". Gli altri dischi si staccano con staccaDisco, che lascia accesa la galleria.
func (a *App) stacca(ctx context.Context, passo func(string)) error {
	if !a.presente {
		return errNessunDisco
	}
	a.fermaMDNS()
	acceso, _ := statoContenitore(ctx, a.prog.Database())
	if acceso == "running" && a.cfg != nil {
		a.impostaImmich("in arresto")
		passo("Fermo Immich: da qui l'HD non riceve più file")
		if _, err := a.compose(ctx, 5*time.Minute, "stop", "immich-server", "immich-machine-learning"); err != nil {
			return err
		}
		if _, err := a.copiaDatabase(ctx, "stacca in sicurezza", false, passo); err != nil {
			return err
		}
		if err := a.salvaAnteprime(ctx, passo); err != nil {
			return err
		}
		passo("Spengo il database di questo PC")
		if _, err := a.compose(ctx, 3*time.Minute, "stop"); err != nil {
			return err
		}
	}
	a.impostaImmich("spento")
	a.mu.Lock()
	a.locale.FermatoAMano, a.locale.Staccato = false, true
	seriale := a.serialeInUso()
	a.mu.Unlock()
	a.salvaLocale()
	a.salvaMacchina()
	v, trovato := a.volume(seriale)
	if a.inProva() && !trovato {
		passo("Prova: il disco non viene espulso")
		return nil
	}
	if !trovato || !v.Esterno() {
		passo("Il disco non risulta collegato via USB: non lo espello. Ora puoi spegnere il PC o staccarlo da " + nomeSistema() + ".")
		return nil
	}
	logf("stacco in sicurezza: espulsione del disco")
	reg.impostaHD("", "")
	if err := a.espelliVolumi(ctx, a.sullaStessaUnita(v), passo); err != nil {
		a.mu.Lock()
		cfgOK := a.cfg != nil
		a.mu.Unlock()
		if cfgOK {
			reg.impostaHD(a.p.CG("log"), a.macchina.Nome)
		}
		return err
	}
	a.discoStaccato()
	a.mu.Lock()
	a.arrivo = "" // espulso davvero: quando ricompare è un nuovo collegamento
	a.mu.Unlock()
	return nil
}

func nomeSistema() string {
	if sistemaOperativo() == "windows" {
		return "Windows"
	}
	return "Linux"
}

func (a *App) aggiornaInventario(ctx context.Context) {
	porta, versioneImmich := 2284, "v4.0.0"
	a.mu.Lock()
	if a.cfg != nil {
		porta, versioneImmich = a.cfg.Porta, a.cfg.Immich
	}
	radice := ""
	if a.presente {
		radice = a.p.Radice
	}
	a.mu.Unlock()
	inv := raccogliInventario(ctx, radice, porta, a.prog.Prefisso, versioneImmich)
	a.mu.Lock()
	a.inv, a.invOra = &inv, time.Now()
	if len(inv.Reti) > 0 {
		a.retiPC, a.mirrored, a.retiOra = inv.Reti, inv.WSLMirrored, time.Now()
	}
	a.mu.Unlock()
}

// ---------- sorveglianza ----------

func attesaSorveglianza() time.Duration {
	if s := os.Getenv("CG_ATTESA"); s != "" {
		if n, err := strconv.Atoi(s); err == nil && n > 0 {
			return time.Duration(n) * time.Second
		}
	}
	return time.Minute
}

// sorveglia gira finché il launcher è acceso: accende Immich quando c'è il disco, lo ferma se sparisce,
// salva il database sull'HD dopo i backup del telefono. Scrive nel diario solo i cambiamenti.
func (a *App) sorveglia() {
	t := time.NewTicker(attesaSorveglianza())
	defer t.Stop()
	go a.seguiDischi()
	a.giro()
	for {
		select {
		case <-a.fine:
			a.fermaMDNS()
			logf("launcher chiuso (Immich resta com'è)")
			return
		case <-t.C:
			a.giro()
		case <-a.sveglia:
			a.giro()
		}
	}
}

type mossaHD int

const (
	hdUguale    mossaHD = iota // come al giro prima, collegato o no
	hdCollegato                // collegato adesso, oppure tolto e rimesso tra un giro e l'altro
	hdRiapparso                // sparito per qualche secondo senza essere scollegato, come quando Windows rifiuta l'espulsione
	hdSparito
)

// guardaHD confronta l'HD con il giro prima. "prima" e "ora" sono i nomi interni del volume, che cambiano a ogni collegamento.
func guardaHD(trovato, presente bool, prima, ora string) mossaHD {
	noti := prima != "" && ora != ""
	switch {
	case !trovato && presente:
		return hdSparito
	case !trovato:
		return hdUguale
	case !presente && noti && prima == ora:
		return hdRiapparso
	case !presente, noti && prima != ora:
		return hdCollegato
	}
	return hdUguale
}

func (a *App) seriale() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.cfg != nil && a.cfg.Seriale != "" {
		return a.cfg.Seriale
	}
	return a.noto.Seriale
}

func (a *App) giro() {
	defer func() {
		if r := recover(); r != nil {
			erroref("errore inatteso nella sorveglianza: %v", r)
		}
	}()
	if a.inCorso() {
		return
	}
	ctx := context.Background()
	a.seguiReti(ctx)
	a.ingresso.segui(ctx) // anche a galleria spenta: chi apre un link deve trovare una risposta
	a.seguiLavori()       // le copie vanno avanti anche a galleria spenta
	radice := ""
	if s := a.seriale(); s != "" {
		radice = a.trovaVolume(s)
	} else if a.o.Disco != "" && cartellaEsiste(a.o.Disco) {
		radice = a.o.Disco
	}
	arrivo := ""
	if radice != "" {
		arrivo = a.arrivoDi(radice)
	}
	a.mu.Lock()
	presente, staccato, fermato := a.presente, a.locale.Staccato, a.locale.FermatoAMano
	mossa := guardaHD(radice != "", presente, a.arrivo, arrivo)
	a.mu.Unlock()
	switch mossa {
	case hdRiapparso:
		a.collegaDisco(radice)
		reg.cambio("l'HD era sparito per un attimo, ma nessuno l'ha scollegato: " + radice)
	case hdCollegato:
		a.collegaDisco(radice)
		reg.cambio("disco collegato: " + radice)
		a.prossimoControlloHD = time.Time{} // se è stato tolto e rimesso, Docker potrebbe non vederlo più: si guarda subito
		if staccato {
			a.mu.Lock()
			a.locale.Staccato = false
			a.mu.Unlock()
			a.salvaLocale()
		}
	case hdSparito:
		a.discoStaccato()
		if s, _ := statoContenitore(ctx, a.prog.Server()); s == "running" {
			avvisof("il disco è sparito senza \"Stacca in sicurezza\": fermo Immich")
			_, _ = a.compose(ctx, 3*time.Minute, "stop")
			a.fermaMDNS()
			a.impostaImmich("spento")
		}
		if a.conVista() && a.cfg != nil {
			_ = a.sgancia(ctx, a.cfg.NomeDisco, true) // il collegamento di Docker punta a un disco che non c'è più
		}
	}
	if radice == "" {
		if !a.riserva(ctx) {
			reg.cambio("aspetto il disco")
		}
		return
	}
	a.mu.Lock()
	a.assenteDal = time.Time{}
	a.mu.Unlock()
	if a.cfg == nil || !a.passoFatto("avvio") {
		reg.cambio("disco collegato: la galleria su questo PC è da preparare nella pagina del launcher")
		return
	}
	if fermato {
		reg.cambio("fermato a mano: riparte con Avvia")
		return
	}
	a.mu.Lock()
	staccato = a.locale.Staccato
	a.mu.Unlock()
	if staccato {
		// "Stacca in sicurezza" fatto ma il disco è ancora qui (espulsione rifiutata o disco non USB):
		// Immich resta spento finché il disco non viene ricollegato o si preme Accendi
		reg.cambio("staccato in sicurezza: Immich riparte quando ricolleghi l'HD o premi Accendi")
		return
	}
	if dockerVersione(ctx) == "" {
		reg.cambio("aspetto Docker")
		_ = a.esegui("Accendo Docker", func(ctx context.Context, passo func(string)) error { return accendiDocker(ctx, passo) })
		return
	}
	if s, _ := statoContenitore(ctx, a.prog.Server()); s != "running" || !a.pingImmich(ctx) {
		a.mu.Lock()
		dopo := a.prossimoTentativo
		a.mu.Unlock()
		if time.Now().Before(dopo) {
			reg.cambio("Immich non è partito: la sorveglianza riprova alle " + dopo.Format("15:04") + " (o premi Accendi)")
			return
		}
		reg.cambio("disco collegato: accendo Immich")
		_ = a.esegui("Accendo la galleria", a.accendi)
		return
	}
	a.impostaImmich("acceso")
	a.aggiornaMDNS()
	// Launcher o impostazioni aggiornati: Immich va riacceso con la configurazione nuova, mentre il telefono è fermo.
	// Una volta sola per ogni avvio del launcher, così un confronto sbagliato non lo riaccende di continuo.
	if !a.composeVisto {
		if !a.composeCambiato() {
			a.composeVisto = true
		} else if imp, err := a.leggiImpronta(ctx); err == nil && time.Since(quandoCambiato(imp.Ultima)) >= a.quiete() {
			a.composeVisto = true
			reg.cambio("la configurazione è cambiata: riaccendo Immich")
			_ = a.esegui("Aggiorno la galleria alla configurazione nuova", a.accendi)
			return
		}
	}
	// Immich vede ancora l'HD? Ogni 10 minuti (un file solo, che Windows tiene in memoria): se no, riavvio Docker
	if time.Now().After(a.prossimoControlloHD) {
		a.prossimoControlloHD = time.Now().Add(10 * time.Minute)
		if _, err := eseguiDocker(ctx, 30*time.Second, "exec", a.prog.Server(), "test", "-f", "/data/upload/.immich"); err != nil {
			a.nonVedeHD++
			a.prossimoControlloHD = time.Now().Add(time.Minute)
			avvisof("Immich non vede l'HD (volta %d)", a.nonVedeHD)
			if a.nonVedeHD >= 2 {
				a.nonVedeHD = 0
				if a.conVista() {
					_ = a.esegui("Ricollego l'HD alla galleria", func(ctx context.Context, passo func(string)) error {
						passo("Fermo Immich e riaggancio l'HD a Docker")
						_, _ = a.compose(ctx, 3*time.Minute, "stop", "immich-server")
						_ = a.sgancia(ctx, a.cfg.NomeDisco, true)
						return a.accendi(ctx, passo)
					})
					return
				}
				_ = a.esegui("Docker non vede l'HD: lo riavvio", func(ctx context.Context, passo func(string)) error {
					passo("Spengo Immich e riavvio Docker Desktop (anche l'altro Immich, se c'è, si ferma un momento)")
					_, _ = a.compose(ctx, 3*time.Minute, "stop")
					if err := riavviaDocker(ctx); err != nil {
						return err
					}
					return a.accendi(ctx, passo)
				})
			}
			return
		}
		a.nonVedeHD = 0
	}
	reg.cambio("Immich acceso, disco collegato")
	a.seguiMostrati(ctx)
	a.guardiaRaccolte(ctx)
	a.completaRaccolte(ctx)
	a.voltiMancanti(ctx)
	if a.seguiOrdine(ctx) {
		return
	}
	if a.leggiElenchiVecchi() {
		return
	}
	if time.Since(a.ultimoGiroCopie) >= 5*time.Minute {
		a.ultimoGiroCopie = time.Now()
		a.forseCopia(ctx)
	}
}

// leggiElenchiVecchi: per cercare anche negli HD staccati, l'elenco dei file di un disco si rilegge quando torna.
func (a *App) leggiElenchiVecchi() bool {
	a.mu.Lock()
	var pronti []Disco
	for _, v := range a.volumi {
		if d := a.dischi[v.Seriale]; d != nil && d.Noto {
			pronti = append(pronti, *d)
		}
	}
	a.mu.Unlock()
	for _, d := range pronti {
		if a.elencoVecchio(d) {
			return a.esegui("Leggo l'elenco dei file di "+d.Titolo, func(ctx context.Context, passo func(string)) error {
				return a.aggiornaElenco(ctx, d.Seriale, passo)
			}) == nil
		}
	}
	return false
}

// forseCopia salva il database sull'HD quando il telefono ha finito di mandare foto da 15 minuti
// (al massimo 4 volte al giorno), oppure se c'è qualcosa di nuovo da più di un giorno.
func (a *App) forseCopia(ctx context.Context) {
	imp, err := a.leggiImpronta(ctx)
	if err != nil {
		return
	}
	anteprime := a.anteprimeDi().Fino
	a.mu.Lock()
	oraCopia, copieOggi, giorno, uguale := a.locale.OraCopia, a.locale.CopieOggi, a.locale.GiornoCopie, a.locale.Impronta == imp
	a.mu.Unlock()
	if giorno != time.Now().Format("2006-01-02") {
		copieOggi = 0
	}
	if !uguale && vaCopiato(time.Now(), quandoCambiato(imp.Ultima), oraCopia, copieOggi) {
		_ = a.esegui("Salvo il database sull'HD", func(ctx context.Context, passo func(string)) error {
			_, err := a.copiaDatabase(ctx, "dopo un backup o una modifica", false, passo)
			return err
		})
		return
	}
	if time.Since(anteprime) > 24*time.Hour && a.anteprimeNuove(ctx, anteprime) > 0 {
		_ = a.esegui("Salvo le anteprime nuove sull'HD", a.salvaAnteprime)
	}
}

// vaCopiato: c'è qualcosa di nuovo e il telefono ha finito da 15 minuti (max 4 copie al giorno),
// oppure la novità aspetta da più di un giorno.
func vaCopiato(ora, cambiato, oraCopia time.Time, copieOggi int) bool {
	if cambiato.IsZero() || !cambiato.After(oraCopia) {
		return false
	}
	if ora.Sub(oraCopia) >= 24*time.Hour {
		return true
	}
	return ora.Sub(cambiato) >= 15*time.Minute && copieOggi < 4
}

func quandoCambiato(s string) time.Time {
	for _, f := range []string{"2006-01-02 15:04:05.999999-07", "2006-01-02 15:04:05-07", time.RFC3339Nano} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// anteprimeNuove conta, senza scrivere sull'HD, le anteprime più nuove di una data.
func (a *App) anteprimeNuove(ctx context.Context, da time.Time) int {
	if da.IsZero() {
		return 1
	}
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	script := fmt.Sprintf("cd /da/thumbs && tar -cf - --newer-mtime='%s' . | tar -tf - | grep -vc '/$' || true", da.Add(-time.Minute).UTC().Format("2006-01-02 15:04:05 UTC"))
	out, err := eseguiDocker(ctx, 10*time.Minute, "run", "--rm", "-v", a.prog.Volume("dati")+":/da:ro", "--entrypoint", "sh", img, "-c", script)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(ultimaRiga(out)))
	return n
}

func (a *App) chiudi() {
	select {
	case <-a.fine:
	default:
		close(a.fine)
	}
}
