package main

import (
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- database: letture ----------

const separatore = "\x1f"

// psql esegue una query sul database della galleria (dentro il suo contenitore) e restituisce le righe.
func (a *App) psql(ctx context.Context, query string) ([][]string, error) {
	out, err := eseguiDocker(ctx, 3*time.Minute, "exec", a.prog.Database(), "psql", "-U", "postgres", "-d", "immich",
		"-v", "ON_ERROR_STOP=1", "-At", "-F", separatore, "-c", query)
	if err != nil {
		return nil, err
	}
	var righe [][]string
	for _, r := range strings.Split(strings.TrimRight(out, "\r\n"), "\n") {
		r = strings.TrimRight(r, "\r")
		if r == "" {
			continue
		}
		righe = append(righe, strings.Split(r, separatore))
	}
	return righe, nil
}

// tabelle che contano per l'impronta: tutte quelle con "updatedAt", tranne sessioni e notifiche
// (cambiano a ogni apertura dell'app e non sono contenuti da salvare).
var tabelleEscluseImpronta = map[string]bool{"session": true, "session_sync_checkpoint": true, "notification": true}

func (a *App) leggiImpronta(ctx context.Context) (Impronta, error) {
	q, err := a.queryImpronta(ctx)
	if err != nil {
		return Impronta{}, err
	}
	r, err := a.psql(ctx, q)
	if err != nil {
		return Impronta{}, err
	}
	if len(r) != 1 {
		return Impronta{}, errors.New("risposta del database inattesa")
	}
	return leggiRigaImpronta(r[0])
}

func (a *App) queryImpronta(ctx context.Context) (string, error) {
	righe, err := a.psql(ctx, `select table_name from information_schema.columns where table_schema='public' and column_name='updatedAt' order by 1`)
	if err != nil {
		return "", err
	}
	var massimi []string
	for _, r := range righe {
		if !tabelleEscluseImpronta[r[0]] {
			massimi = append(massimi, fmt.Sprintf(`(select max("updatedAt") from public.%q)`, r[0]))
		}
	}
	if len(massimi) == 0 {
		massimi = []string{"null::timestamptz"}
	}
	q := `select
 (select count(*) from asset where "deletedAt" is null and type='IMAGE'),
 (select count(*) from asset where "deletedAt" is null and type='VIDEO'),
 (select count(*) from person),
 (select count(*) from person where name <> ''),
 (select count(*) from album),
 (select count(*) from "user"),
 (select count(*) from asset where "libraryId" is null and "deletedAt" is null),
 coalesce(greatest(` + strings.Join(massimi, ",") + `)::text, '')`
	return q, nil
}

func leggiRigaImpronta(r []string) (Impronta, error) {
	if len(r) < 8 {
		return Impronta{}, errors.New("risposta del database inattesa")
	}
	n := func(i int) int { v, _ := strconv.Atoi(r[i]); return v }
	return Impronta{Foto: n(0), Video: n(1), Persone: n(2), Nomi: n(3), Album: n(4), Utenti: n(5), Caricate: n(6), Ultima: r[7]}, nil
}

// databaseVuoto: vero se il database di questo PC non ha ancora tabelle di Immich.
func (a *App) databaseVuoto(ctx context.Context) (bool, error) {
	r, err := a.psql(ctx, `select count(*) from information_schema.tables where table_schema='public' and table_name='asset'`)
	if err != nil {
		return false, err
	}
	return len(r) == 1 && r[0][0] == "0", nil
}

// ---------- decisione all'avvio ----------

type Decisione string

const (
	UsaLocale   Decisione = "usa-locale"   // il PC ha già l'ultima versione (o una più nuova)
	Ripristina  Decisione = "ripristina"   // l'HD ha una copia più nuova: si rimette sul PC
	PrimaCopia  Decisione = "prima-copia"  // l'HD non ha copie: si salva quella del PC
	NuovoImmich Decisione = "nuovo-immich" // né copie né database: Immich vuoto, si crea l'account
	Conflitto   Decisione = "conflitto"    // il database del PC è di un altro HD e questo HD non ha copie: ci si ferma
)

// decidi sceglie tra database del PC e copia sull'HD. È sempre l'HD ad avere l'ultima parola,
// tranne quando l'ultima copia l'ha fatta proprio questo PC: allora il PC ha la stessa versione o una più nuova
// (per esempio foto arrivate dopo l'ultima copia). Il database del PC conta solo se è di questo HD.
func decidi(hd *StatoDB, locale Impronta, pc string, localeVuoto, localeDiQuestoHD bool) Decisione {
	if hd == nil || hd.Generazione == 0 {
		if localeVuoto {
			return NuovoImmich
		}
		if !localeDiQuestoHD {
			return Conflitto // il database del PC è di un altro HD: non va mescolato
		}
		return PrimaCopia
	}
	if localeVuoto || !localeDiQuestoHD {
		return Ripristina
	}
	if locale == hd.Impronta || hd.PC == pc {
		return UsaLocale
	}
	return Ripristina
}

// leggiStatoDB: l'ultima copia del database sull'HD. Il file si legge una volta per collegamento:
// mentre l'HD è attaccato qui, solo questo PC lo può cambiare.
func (a *App) leggiStatoDB() *StatoDB {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.copiaLetta {
		return a.copiaHD
	}
	if !a.presente || a.p.Radice == "" {
		return nil
	}
	var s StatoDB
	a.copiaLetta = true
	a.copiaHD = nil
	if err := leggiJSON(a.p.CG("stato", "database.json"), &s); err == nil {
		a.copiaHD = &s
	}
	return a.copiaHD
}

func (a *App) ricordaStatoDB(s *StatoDB) {
	a.mu.Lock()
	a.copiaHD, a.copiaLetta = s, true
	a.mu.Unlock()
}

// ---------- copia del database sull'HD ----------

// copiaDatabase salva il database di questo PC sull'HD, in un unico file compresso, e lo rilegge per controllarlo.
// Se dall'ultima copia non è cambiato nulla, non scrive niente (forza = false).
func (a *App) copiaDatabase(ctx context.Context, motivo string, forza bool, passo func(string)) (*StatoDB, error) {
	imp, err := a.leggiImpronta(ctx)
	if err != nil {
		return nil, fmt.Errorf("non riesco a leggere il database: %v", err)
	}
	prec := a.leggiStatoDB()
	if !forza && prec != nil && prec.Impronta == imp {
		// niente di nuovo da salvare: l'HD resta fermo
		a.mu.Lock()
		a.locale.Generazione, a.locale.Impronta = prec.Generazione, imp
		a.mu.Unlock()
		a.salvaLocale()
		return prec, nil
	}
	gen := 1
	if prec != nil {
		gen = prec.Generazione + 1
	}
	passo("Salvo il database sull'HD")
	dir := a.p.CG("database")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	nome := fmt.Sprintf("db-%s-g%d-%s.sql.gz", time.Now().Format("20060102-150405"), gen, nomeFileSicuro(a.macchina.Nome))
	finale := filepath.Join(dir, nome)
	tmp := finale + ".tmp"
	// copia e conti dalla stessa fotografia del database: coincidono anche se intanto arrivano foto
	n, somma, imp, err := a.scriviDumpCoerente(ctx, tmp)
	if err != nil {
		os.Remove(tmp)
		return nil, err
	}
	passo("Rileggo la copia dall'HD per controllarla")
	if err := controllaDump(tmp, somma); err != nil {
		os.Remove(tmp)
		return nil, err
	}
	if err := os.Rename(tmp, finale); err != nil {
		return nil, err
	}
	s := &StatoDB{Generazione: gen, File: "database/" + nome, PC: a.macchina.ID, NomePC: a.macchina.Nome, Ora: time.Now(),
		Byte: n, SHA256: somma, Impronta: imp, Motivo: motivo}
	if err := scriviJSON(a.p.CG("stato", "database.json"), s); err != nil {
		return nil, err
	}
	a.ricordaStatoDB(s)
	a.mu.Lock()
	a.locale.Generazione, a.locale.Impronta, a.locale.OraCopia = gen, imp, s.Ora
	oggi := time.Now().Format("2006-01-02")
	if a.locale.GiornoCopie != oggi {
		a.locale.GiornoCopie, a.locale.CopieOggi = oggi, 0
	}
	a.locale.CopieOggi++
	a.mu.Unlock()
	a.salvaLocale()
	a.ruotaCopie(dir, 3)
	logf("database salvato sull'HD: %s (%s, %d foto, %d video, %d persone, motivo: %s)", nome, dimensione(n), imp.Foto, imp.Video, imp.Persone, motivo)
	return s, nil
}

// scriviDumpCoerente: una transazione di sola lettura esporta la sua "fotografia" del database; pg_dump copia
// quella fotografia e i conti si leggono nella stessa transazione. Così i conti scritti accanto alla copia sono
// proprio quelli della copia, anche con Immich acceso e il telefono che manda foto.
func (a *App) scriviDumpCoerente(ctx context.Context, percorso string) (int64, string, Impronta, error) {
	var imp Impronta
	q, err := a.queryImpronta(ctx)
	if err != nil {
		return 0, "", imp, err
	}
	ctx, annulla := context.WithTimeout(ctx, 2*time.Hour)
	defer annulla()
	c := comandoCtx(ctx, percorsoDocker(), "exec", "-i", a.prog.Database(), "psql", "-U", "postgres", "-d", "immich",
		"-qAt", "-v", "ON_ERROR_STOP=1", "-F", separatore)
	ingresso, err := c.StdinPipe()
	if err != nil {
		return 0, "", imp, err
	}
	uscita, err := c.StdoutPipe()
	if err != nil {
		return 0, "", imp, err
	}
	var errOut strings.Builder
	c.Stderr = &errOut
	if err := c.Start(); err != nil {
		return 0, "", imp, err
	}
	finito := false
	defer func() {
		if !finito {
			ingresso.Close()
			annulla()
		}
		_ = c.Wait()
	}()
	r := bufio.NewReader(uscita)
	riga := func() (string, error) {
		s, err := r.ReadString('\n')
		if err != nil {
			return "", fmt.Errorf("il database non risponde: %v %s", err, ultimaRiga(errOut.String()))
		}
		return strings.TrimRight(s, "\r\n"), nil
	}
	if _, err := io.WriteString(ingresso, "BEGIN ISOLATION LEVEL REPEATABLE READ READ ONLY;\nSELECT pg_export_snapshot();\n"); err != nil {
		return 0, "", imp, err
	}
	foto, err := riga()
	if err != nil {
		return 0, "", imp, err
	}
	if _, err := io.WriteString(ingresso, q+";\n"); err != nil {
		return 0, "", imp, err
	}
	conti, err := riga()
	if err != nil {
		return 0, "", imp, err
	}
	if imp, err = leggiRigaImpronta(strings.Split(conti, separatore)); err != nil {
		return 0, "", imp, err
	}
	n, somma, err := a.scriviDump(ctx, percorso, "--snapshot="+foto)
	if err != nil {
		return 0, "", imp, err
	}
	_, _ = io.WriteString(ingresso, "COMMIT;\n\\q\n")
	ingresso.Close()
	finito = true
	return n, somma, imp, nil
}

// scriviDump: pg_dump come lo fa Immich (--clean --if-exists), compresso mentre arriva.
func (a *App) scriviDump(ctx context.Context, percorso string, altro ...string) (int64, string, error) {
	f, err := os.Create(percorso)
	if err != nil {
		return 0, "", err
	}
	h := sha256.New()
	conta := &contatore{}
	gz, _ := gzip.NewWriterLevel(io.MultiWriter(f, h, conta), gzip.DefaultCompression)
	arg := append([]string{"exec", a.prog.Database(), "pg_dump", "--clean", "--if-exists", "--username=postgres", "--dbname=immich"}, altro...)
	errDump := flussoDocker(ctx, nil, gz, arg...)
	errGz := gz.Close()
	errSync := f.Sync()
	errClose := f.Close()
	for _, e := range []error{errDump, errGz, errSync, errClose} {
		if e != nil {
			return 0, "", fmt.Errorf("copia del database non riuscita: %v", e)
		}
	}
	return conta.n, hex.EncodeToString(h.Sum(nil)), nil
}

type contatore struct{ n int64 }

func (c *contatore) Write(p []byte) (int, error) { c.n += int64(len(p)); return len(p), nil }

// controllaDump rilegge il file: impronta uguale, compressione integra, ultima riga di pg_dump presente.
func controllaDump(percorso, somma string) error {
	f, err := os.Open(percorso)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	gz, err := gzip.NewReader(io.TeeReader(f, h))
	if err != nil {
		return fmt.Errorf("la copia del database è rovinata: %v", err)
	}
	coda := &ultimiByte{max: 4096}
	if _, err := io.Copy(coda, gz); err != nil {
		return fmt.Errorf("la copia del database è rovinata: %v", err)
	}
	if _, err := io.Copy(io.Discard, f); err != nil {
		return err
	}
	if somma != "" && hex.EncodeToString(h.Sum(nil)) != somma {
		return errors.New("la copia del database sull'HD è diversa da quella scritta")
	}
	if !strings.Contains(string(coda.b), "PostgreSQL database dump complete") {
		return errors.New("la copia del database è incompleta")
	}
	return nil
}

type ultimiByte struct {
	b   []byte
	max int
}

func (u *ultimiByte) Write(p []byte) (int, error) {
	u.b = append(u.b, p...)
	if len(u.b) > u.max {
		u.b = u.b[len(u.b)-u.max:]
	}
	return len(p), nil
}

// ruotaCopie tiene solo le ultime n copie fatte dal launcher (mai altri file).
func (a *App) ruotaCopie(dir string, n int) { a.ruotaFile(dir, "db-*.sql.gz", n) }

func (a *App) ruotaFile(dir, modello string, n int) {
	voci, err := filepath.Glob(filepath.Join(dir, modello))
	if err != nil || len(voci) <= n {
		return
	}
	sort.Strings(voci) // il nome comincia con la data
	for _, v := range voci[:len(voci)-n] {
		if err := os.Remove(v); err == nil {
			logf("tolta la copia del database più vecchia: %s", filepath.Base(v))
		}
	}
}

// ---------- ripristino ----------

// ripristinaDatabase rimette sul PC la copia dell'HD. Prima salva sull'HD il database del PC, se ha qualcosa:
// se il ripristino non riesce, si torna indietro e non si perde nulla.
func (a *App) ripristinaDatabase(ctx context.Context, s *StatoDB, passo func(string)) error {
	file := a.p.CG(filepath.FromSlash(s.File))
	passo("Controllo la copia del database sull'HD")
	if err := controllaDump(file, s.SHA256); err != nil {
		return err
	}
	_, _ = a.compose(ctx, 3*time.Minute, "stop", "immich-server", "immich-machine-learning")
	if _, err := a.compose(ctx, 5*time.Minute, "up", "-d", "database", "redis"); err != nil {
		return err
	}
	if err := a.aspettaDatabase(ctx); err != nil {
		return err
	}
	var sicurezza string
	if vuoto, err := a.databaseVuoto(ctx); err == nil && !vuoto {
		if imp, err := a.leggiImpronta(ctx); err == nil && !imp.Vuota() && imp != s.Impronta {
			passo("Metto da parte sull'HD il database di questo PC, per sicurezza")
			sicurezza = a.p.CG("database", fmt.Sprintf("sicurezza-%s-%s.sql.gz", time.Now().Format("20060102-150405"), nomeFileSicuro(a.macchina.Nome)))
			if _, somma, err := a.scriviDump(ctx, sicurezza); err != nil {
				return fmt.Errorf("non riesco a mettere da parte il database di questo PC: %v", err)
			} else if err := controllaDump(sicurezza, somma); err != nil {
				return err
			}
			logf("database di questo PC messo da parte: %s", filepath.Base(sicurezza))
			a.ruotaFile(filepath.Dir(sicurezza), "sicurezza-*.sql.gz", 3)
		}
	}
	passo("Rimetto il database dall'HD: un paio di minuti")
	if err := a.caricaDump(ctx, file); err != nil {
		return a.tornaIndietro(ctx, sicurezza, err)
	}
	imp, err := a.leggiImpronta(ctx)
	if err != nil {
		return a.tornaIndietro(ctx, sicurezza, err)
	}
	if imp != s.Impronta {
		return a.tornaIndietro(ctx, sicurezza, fmt.Errorf("dopo il ripristino i conti non tornano (%d foto invece di %d)", imp.Foto, s.Impronta.Foto))
	}
	a.mu.Lock()
	a.locale.Generazione, a.locale.Impronta, a.locale.OraCopia = s.Generazione, imp, s.Ora
	a.mu.Unlock()
	a.salvaLocale()
	logf("database rimesso dall'HD: %s (generazione %d, fatta da %s)", filepath.Base(file), s.Generazione, s.NomePC)
	return nil
}

func (a *App) tornaIndietro(ctx context.Context, sicurezza string, causa error) error {
	if sicurezza == "" {
		return fmt.Errorf("ripristino non riuscito: %v", causa)
	}
	if err := a.caricaDump(ctx, sicurezza); err != nil {
		return fmt.Errorf("ripristino non riuscito (%v) e neanche il ritorno indietro (%v): la copia di sicurezza è %s", causa, err, sicurezza)
	}
	return fmt.Errorf("ripristino non riuscito, rimesso il database di prima: %v", causa)
}

// caricaDump: la procedura ufficiale di Immich (gunzip | sed search_path | psql).
func (a *App) caricaDump(ctx context.Context, file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	lettore, scrittore := io.Pipe()
	go func() {
		s := bufio.NewReaderSize(gz, 1<<20)
		w := bufio.NewWriterSize(scrittore, 1<<20)
		vecchia := "SELECT pg_catalog.set_config('search_path', '', false);"
		nuova := "SELECT pg_catalog.set_config('search_path', 'public, pg_catalog', true);"
		for {
			riga, err := s.ReadString('\n')
			if riga != "" {
				if strings.HasPrefix(riga, vecchia) {
					riga = strings.Replace(riga, vecchia, nuova, 1)
				}
				if _, e := w.WriteString(riga); e != nil {
					scrittore.CloseWithError(e)
					return
				}
			}
			if err == io.EOF {
				break
			}
			if err != nil {
				scrittore.CloseWithError(err)
				return
			}
		}
		scrittore.CloseWithError(w.Flush())
	}()
	msg, err := flussoDockerErrori(ctx, lettore, io.Discard, "exec", "-i", a.prog.Database(), "psql", "--username=postgres", "--dbname=immich", "-q")
	if err != nil {
		return fmt.Errorf("psql: %v %s", err, ultimaRiga(msg))
	}
	if n := strings.Count(msg, "ERROR:"); n > 0 {
		avvisof("ripristino: %d messaggi di errore da psql, il primo: %s", n, primaRigaCon(msg, "ERROR:"))
	}
	return nil
}

func primaRigaCon(s, sotto string) string {
	for _, r := range strings.Split(s, "\n") {
		if strings.Contains(r, sotto) {
			return strings.TrimSpace(r)
		}
	}
	return ""
}

func (a *App) aspettaDatabase(ctx context.Context) error {
	for i := 0; i < 60; i++ {
		if _, err := eseguiDocker(ctx, 10*time.Second, "exec", a.prog.Database(), "pg_isready", "-U", "postgres", "-d", "immich"); err == nil {
			return nil
		}
		if !aspetta(ctx, 2*time.Second) {
			return ctx.Err()
		}
	}
	return errors.New("il database non risponde")
}

// ---------- anteprime ----------

// anteprimeDi: a che punto è la copia delle anteprime sull'HD in uso. Fino al 26/12/2026 l'HD era uno solo.
func (a *App) anteprimeDi() CopiaAnteprime {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c, ok := a.locale.AnteprimeHD[a.cfg.NomeDisco]; ok {
		return c
	}
	if len(a.locale.AnteprimeHD) == 0 && (a.locale.DiscoDB == "" || a.locale.DiscoDB == a.cfg.NomeDisco) {
		return CopiaAnteprime{Fino: a.locale.AnteprimeFino, Ultima: a.locale.UltimaAnteprima}
	}
	return CopiaAnteprime{}
}

func (a *App) segnaAnteprime(c CopiaAnteprime) {
	a.mu.Lock()
	if a.locale.AnteprimeHD == nil {
		a.locale.AnteprimeHD = map[string]CopiaAnteprime{}
		if a.locale.DiscoDB != "" && !a.locale.AnteprimeFino.IsZero() {
			a.locale.AnteprimeHD[a.locale.DiscoDB] = CopiaAnteprime{Fino: a.locale.AnteprimeFino, Ultima: a.locale.UltimaAnteprima}
		}
	}
	a.locale.AnteprimeHD[a.cfg.NomeDisco] = c
	a.mu.Unlock()
	a.salvaLocale()
}

// salvaAnteprime scrive sull'HD le anteprime nuove in un unico file (la prima volta tutte).
// Un file per volta, mai riscritto: l'HD lavora in sequenza e i file vecchi restano intatti.
func (a *App) salvaAnteprime(ctx context.Context, passo func(string)) error {
	dir := a.p.CG("anteprime")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	da := a.anteprimeDi().Fino
	esistenti, _ := filepath.Glob(filepath.Join(dir, "anteprime-*.tar"))
	if len(esistenti) == 0 {
		da = time.Time{}
	}
	inizio := time.Now()
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	nome := fmt.Sprintf("anteprime-%s.tar", inizio.Format("20060102-150405"))
	filtro := ""
	if !da.IsZero() {
		// solo i file più nuovi dell'ultima volta (con un minuto di margine)
		filtro = fmt.Sprintf("--exclude=./.immich --newer-mtime='%s' ", da.Add(-time.Minute).UTC().Format("2006-01-02 15:04:05 UTC"))
		passo("Salvo sull'HD le anteprime nuove")
	} else {
		passo("Salvo sull'HD tutte le anteprime: la prima volta qualche minuto")
	}
	// Dopo la scrittura rilegge il file e lo confronta con le anteprime: contano contenuto e dimensione
	// (le date delle cartelle cambiano da sole quando Immich aggiunge anteprime).
	// Con Immich acceso tar può rispondere 1, "file cambiato durante la lettura": basta il confronto che segue.
	// Un file a metà, di un tentativo interrotto, si toglie sempre: sull'HD restano solo copie controllate.
	script := fmt.Sprintf(`set -e; rm -f /a/anteprime-*.tar.tmp; trap 'rm -f /a/%[1]s.tmp' EXIT; cd /da/thumbs
tar -cf /a/%[1]s.tmp %[2]s. || [ $? -eq 1 ]
n=$(tar -tf /a/%[1]s.tmp | grep -vc '/$' || true)
if [ "$n" = 0 ]; then echo vuoto; exit 0; fi
diff=$(tar -df /a/%[1]s.tmp 2>&1 | grep -v 'Mod time differs' || true)
if [ -n "$diff" ]; then printf '%%s\n' "$diff" | head -5 >&2; exit 1; fi
mv /a/%[1]s.tmp /a/%[1]s; echo $n`, nome, filtro)
	out, err := eseguiDocker(ctx, 2*time.Hour, "run", "--rm", "-v", a.prog.Volume("dati")+":/da:ro", "--mount", a.montaDaHD(dir, "/a", false),
		"--entrypoint", "sh", img, "-c", script)
	if err != nil {
		return fmt.Errorf("anteprime non salvate: %v", err)
	}
	risultato := ultimaRiga(out)
	c := a.anteprimeDi()
	c.Fino = inizio
	if risultato != "vuoto" {
		c.Ultima = nome
	}
	a.segnaAnteprime(c)
	if risultato == "vuoto" {
		return nil
	}
	logf("anteprime salvate sull'HD: %s (%s file, controllate)", nome, risultato)
	return nil
}

// rimettiAnteprime copia sul PC le anteprime dell'HD che questo PC non ha ancora (su un PC nuovo: tutte).
// Legge i file .tar uno dopo l'altro, in sequenza; quelle che mancano Immich le rifà leggendo solo quelle foto.
func (a *App) rimettiAnteprime(ctx context.Context, passo func(string)) error {
	dir := a.p.CG("anteprime")
	tutti, _ := filepath.Glob(filepath.Join(dir, "anteprime-*.tar"))
	sort.Strings(tutti)
	ultima := a.anteprimeDi().Ultima
	var nuovi []string
	var peso int64
	for _, f := range tutti {
		if filepath.Base(f) > ultima {
			nuovi = append(nuovi, filepath.Base(f))
			if st, err := os.Stat(f); err == nil {
				peso += st.Size()
			}
		}
	}
	if len(nuovi) == 0 {
		return nil
	}
	passo(fmt.Sprintf("Copio le anteprime dall'HD (%s, in sequenza)", dimensione(peso)))
	a.assicuraVolume(ctx, "dati")
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	script := "set -e; mkdir -p /a/thumbs; cd /a/thumbs; for f in \"$@\"; do tar -xf \"/da/$f\"; done"
	arg := []string{"run", "--rm", "-v", a.prog.Volume("dati") + ":/a", "--mount", a.montaDaHD(dir, "/da", true), "--entrypoint", "sh", img, "-c", script, "rimetti"}
	if _, err := eseguiDocker(ctx, 2*time.Hour, append(arg, nuovi...)...); err != nil {
		// la galleria funziona lo stesso: mancano solo le immagini piccole
		avvisof("anteprime non copiate dall'HD: %v", err)
		passo("Anteprime non copiate: la galleria funziona, ma alcune immagini piccole mancheranno (vedi Diagnosi)")
		return nil
	}
	a.segnaAnteprime(CopiaAnteprime{Fino: time.Now(), Ultima: nuovi[len(nuovi)-1]})
	logf("anteprime copiate dall'HD: %d file .tar", len(nuovi))
	return nil
}

// preparaVolumeDati: anteprime e video convertiti stanno sul PC, in un volume di Docker. Immich all'avvio controlla
// che in ogni sua cartella ci sia il file .immich; su un PC nuovo, dopo il ripristino, qui mancano e Immich non parte.
// Si creano solo in queste due cartelle del PC: quelle sull'HD (foto e profili) restano protette dal controllo.
func (a *App) preparaVolumeDati(ctx context.Context) error {
	a.assicuraVolume(ctx, "dati")
	img := "ghcr.io/immich-app/immich-server:" + a.cfg.Immich
	script := `set -e; for d in ` + strings.Join(cartelleSulPC, " ") + `; do mkdir -p /a/$d; [ -f /a/$d/.immich ] || : > /a/$d/.immich; done`
	if _, err := eseguiDocker(ctx, 5*time.Minute, "run", "--rm", "-v", a.prog.Volume("dati")+":/a", "--entrypoint", "sh", img, "-c", script); err != nil {
		return fmt.Errorf("non preparo le cartelle delle anteprime: %v", err)
	}
	return nil
}

// assicuraVolume crea un volume con le etichette di docker compose, se manca: compose lo riconosce come suo
// (senza etichette avviserebbe e non lo toglierebbe con il resto del progetto).
func (a *App) assicuraVolume(ctx context.Context, nome string) {
	v := a.prog.Volume(nome)
	if esisteVolume(ctx, v) {
		return
	}
	_, _ = eseguiDocker(ctx, time.Minute, "volume", "create", "--label", "com.docker.compose.project="+a.prog.Nome, "--label", "com.docker.compose.volume="+nome, v)
}

// ---------- Immich acceso / spento ----------

func (a *App) pingImmich(ctx context.Context) bool {
	ctx, annulla := context.WithTimeout(ctx, 5*time.Second)
	defer annulla()
	req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/api/server/ping", a.cfg.Porta), nil)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return false
	}
	defer r.Body.Close()
	var v struct{ Res string }
	return json.NewDecoder(r.Body).Decode(&v) == nil && v.Res == "pong"
}

// apiImmich chiama l'API di Immich con la chiave salvata sull'HD.
func (a *App) apiImmich(ctx context.Context, metodo, percorso string, corpo any, risposta any) error {
	if a.segreti == nil || a.segreti.ChiaveAPI == "" {
		return errors.New("manca la chiave per parlare con Immich")
	}
	var body io.Reader
	if corpo != nil {
		b, _ := json.Marshal(corpo)
		body = strings.NewReader(string(b))
	}
	ctx, annulla := context.WithTimeout(ctx, time.Minute)
	defer annulla()
	req, _ := http.NewRequestWithContext(ctx, metodo, fmt.Sprintf("http://127.0.0.1:%d/api%s", a.cfg.Porta, percorso), body)
	req.Header.Set("x-api-key", a.segreti.ChiaveAPI)
	req.Header.Set("Accept", "application/json")
	if corpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	if r.StatusCode >= 300 {
		b, _ := io.ReadAll(io.LimitReader(r.Body, 500))
		return fmt.Errorf("Immich ha risposto %d: %s", r.StatusCode, strings.TrimSpace(string(b)))
	}
	if risposta != nil {
		return json.NewDecoder(r.Body).Decode(risposta)
	}
	return nil
}

func dimensione(n int64) string {
	var s string
	switch {
	case n >= 1<<40:
		s = fmt.Sprintf("%.1f TB", float64(n)/(1<<40))
	case n >= 1<<30:
		s = fmt.Sprintf("%.1f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		s = fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		s = fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d byte", n)
	}
	return strings.Replace(s, ".", ",", 1) // all'italiana: 399,9 GB
}
