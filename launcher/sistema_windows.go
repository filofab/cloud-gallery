//go:build windows

package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

//go:embed script/inventario.ps1
var scriptInventario string

//go:embed script/amministratore.ps1
var scriptAmministratore string

//go:embed script/dischi.ps1
var scriptDischi string

// comando prepara un programma esterno senza far comparire finestre nere.
func comando(nome string, arg ...string) *exec.Cmd {
	c := exec.Command(nome, arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

func comandoCtx(ctx context.Context, nome string, arg ...string) *exec.Cmd {
	c := exec.CommandContext(ctx, nome, arg...)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	return c
}

var (
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	pAttachConsole  = kernel32.NewProc("AttachConsole")
	cfgmgr32        = windows.NewLazySystemDLL("cfgmgr32.dll")
	pLocateDevNode  = cfgmgr32.NewProc("CM_Locate_DevNodeW")
	pGetParent      = cfgmgr32.NewProc("CM_Get_Parent")
	pGetDeviceID    = cfgmgr32.NewProc("CM_Get_Device_IDW")
	pRequestEject   = cfgmgr32.NewProc("CM_Request_Device_EjectW")
	attivitaVecchia = "Cloud Gallery"
	chiaveAvvio     = `Software\Microsoft\Windows\CurrentVersion\Run`
	valoreAvvio     = "CloudGallery"
)

// collegaConsole: il launcher non apre finestre nere, ma da riga di comando deve poter scrivere.
func collegaConsole() {
	h, _ := windows.GetStdHandle(windows.STD_OUTPUT_HANDLE)
	if h != 0 && h != windows.InvalidHandle {
		return // uscita già rediretta su un file o una pipe
	}
	const parentProcess = ^uintptr(0) // ATTACH_PARENT_PROCESS
	if r, _, _ := pAttachConsole.Call(parentProcess); r == 0 {
		return
	}
	if f, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = f
		os.Stderr = f
	}
}

func avviaStaccato(exe string, arg ...string) error {
	c := exec.Command(exe, arg...)
	c.Dir = filepath.Dir(exe) // mai la cartella dell'HD: la terrebbe aperta
	c.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP,
	}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func nomeEseguibileLocale() string { return "avvia-galleria.exe" }

func cartellaLocale() string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base, _ = os.UserCacheDir()
	}
	return filepath.Join(base, "CloudGallery")
}

func radiceDi(p string) string {
	v := filepath.VolumeName(p)
	if v == "" {
		return ""
	}
	return v + `\`
}

func eRadiceVolume(dir string) bool {
	dir = filepath.Clean(dir)
	v := filepath.VolumeName(dir)
	return v != "" && (dir == v+`\` || dir == v)
}

func infoVolume(radice string) (seriale uint32, etichetta, fs string, err error) {
	r, err := windows.UTF16PtrFromString(radice)
	if err != nil {
		return 0, "", "", err
	}
	nome := make([]uint16, 261)
	nomeFS := make([]uint16, 261)
	var max, flag uint32
	err = windows.GetVolumeInformation(r, &nome[0], uint32(len(nome)), &seriale, &max, &flag, &nomeFS[0], uint32(len(nomeFS)))
	return seriale, windows.UTF16ToString(nome), windows.UTF16ToString(nomeFS), err
}

// serialeVolume: il numero di serie del volume, lo stesso che Windows mostra con "vol D:".
func serialeVolume(radice string) string {
	s, _, _, err := infoVolume(radiceDi(radice))
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%08X", s)
}

// lettereDischi: le lettere di HD, SSD e chiavette. Chiede al sistema, non legge file.
func lettereDischi() []string {
	maschera, err := windows.GetLogicalDrives()
	if err != nil {
		return nil
	}
	var out []string
	for i := 0; i < 26; i++ {
		if maschera&(1<<uint(i)) == 0 {
			continue
		}
		radice := string(rune('A'+i)) + `:\`
		p, _ := windows.UTF16PtrFromString(radice)
		if tipo := windows.GetDriveType(p); tipo == windows.DRIVE_FIXED || tipo == windows.DRIVE_REMOVABLE {
			out = append(out, radice)
		}
	}
	return out
}

// trovaVolumePerSeriale cerca l'HD tra le lettere dei dischi.
func trovaVolumePerSeriale(seriale string) string {
	if seriale == "" {
		return ""
	}
	for _, radice := range lettereDischi() {
		if strings.EqualFold(serialeVolume(radice), seriale) {
			return radice
		}
	}
	return ""
}

// ormaDischi cambia quando si collega o si toglie un disco: lettere e nomi interni, senza toccare i dischi.
func ormaDischi() string {
	var b strings.Builder
	for _, r := range lettereDischi() {
		b.WriteString(r + arrivoDisco(r) + ";")
	}
	return b.String()
}

// elencoVolumi: i dischi collegati adesso, con ciò che si sa subito. Un lettore di schede vuoto non risponde: si salta.
func elencoVolumi() []Volume {
	sistema := strings.ToUpper(os.Getenv("SystemDrive"))
	var out []Volume
	for _, r := range lettereDischi() {
		s, etichetta, fs, err := infoVolume(r)
		if err != nil {
			continue
		}
		v := Volume{Radice: r, Seriale: fmt.Sprintf("%08X", s), Etichetta: etichetta, FS: fs, Arrivo: arrivoDisco(r)}
		v.Numero, v.Avvio = -1, strings.HasPrefix(r, sistema)
		v.Totale, v.Libero, _ = spazioDisco(r)
		out = append(out, v)
	}
	return out
}

// dettagliDischi: modello, salute e dispositivo di ogni lettera ("E:\"). Windows ci mette un secondo o due.
func dettagliDischi(ctx context.Context) (map[string]DettagliDisco, error) {
	ctx, annulla := context.WithTimeout(ctx, 45*time.Second)
	defer annulla()
	var elenco []DettagliDisco
	if err := scriptJSON(ctx, "dischi.ps1", scriptDischi, &elenco); err != nil {
		return nil, err
	}
	out := map[string]DettagliDisco{}
	for _, d := range elenco {
		out[strings.ToUpper(d.Lettera)+`:\`] = d
	}
	return out, nil
}

// arrivoDisco è il nome interno del volume, per esempio \Device\HarddiskVolume7. Windows ne dà uno nuovo a ogni
// collegamento, ma lo lascia uguale se rifiuta un'espulsione e la lettera sparisce per qualche secondo.
func arrivoDisco(radice string) string {
	lettera := filepath.VolumeName(radice)
	if len(lettera) != 2 {
		return ""
	}
	p, err := windows.UTF16PtrFromString(lettera)
	if err != nil {
		return ""
	}
	buf := make([]uint16, 512)
	if n, err := windows.QueryDosDevice(p, &buf[0], uint32(len(buf))); err != nil || n == 0 {
		return ""
	}
	return windows.UTF16ToString(buf)
}

func spazioDisco(dir string) (totale, libero int64, err error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0, err
	}
	var disponibili, tot, liberi uint64
	if err := windows.GetDiskFreeSpaceEx(p, &disponibili, &tot, &liberi); err != nil {
		return 0, 0, err
	}
	return int64(tot), int64(disponibili), nil
}

func apriBrowser(url string) error {
	return exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// apriCartella apre Esplora file sulla cartella del file, con il file già scelto.
func apriCartella(p string) error {
	c := exec.Command("explorer.exe")
	c.SysProcAttr = &syscall.SysProcAttr{CmdLine: `explorer.exe /select,"` + strings.ReplaceAll(p, `"`, "") + `"`}
	return c.Start()
}

// idMacchina: un'impronta del codice di Windows, senza scriverlo per intero.
func idMacchina() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Cryptography`, registry.QUERY_VALUE|registry.WOW64_64KEY)
	if err == nil {
		defer k.Close()
		if g, _, err := k.GetStringValue("MachineGuid"); err == nil && g != "" {
			return impronta("cloud-gallery:" + g)[:12]
		}
	}
	return impronta("cloud-gallery:" + nomePC())[:12]
}

func impostaAvvioAutomatico(attivo bool, exe string) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, chiaveAvvio, registry.SET_VALUE|registry.QUERY_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	if !attivo {
		if err := k.DeleteValue(valoreAvvio); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
		return nil
	}
	return k.SetStringValue(valoreAvvio, fmt.Sprintf(`"%s" --sorveglia`, exe))
}

func avvioAutomaticoAttivo() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, chiaveAvvio, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	v, _, err := k.GetStringValue(valoreAvvio)
	return err == nil && strings.Contains(v, "--sorveglia")
}

func nascondiFile(p string) {
	q, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return
	}
	if a, err := windows.GetFileAttributes(q); err == nil {
		_ = windows.SetFileAttributes(q, a|windows.FILE_ATTRIBUTE_HIDDEN)
	}
}

// scriptTemporaneo scrive uno script incorporato nel launcher in una cartella del PC.
func scriptTemporaneo(nome, contenuto string) (string, error) {
	dir := filepath.Join(os.TempDir(), "cloud-gallery")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, nome)
	// con BOM: PowerShell 5.1 legge le lettere accentate solo così
	return p, os.WriteFile(p, append([]byte("\xef\xbb\xbf"), []byte(contenuto)...), 0o644)
}

func inventarioSistema(radice string) (Inventario, error) {
	ctx, annulla := context.WithTimeout(context.Background(), 90*time.Second)
	defer annulla()
	if radice != "" {
		return leggiInventario(ctx, "-Disco", radiceDi(radice))
	}
	return leggiInventario(ctx)
}

// retiSistema: a quali reti è collegato il PC, e se WSL usa le stesse.
func retiSistema(ctx context.Context) ([]Rete, bool, error) {
	ctx, annulla := context.WithTimeout(ctx, 30*time.Second)
	defer annulla()
	inv, err := leggiInventario(ctx, "-SoloReti")
	return inv.Reti, inv.WSLMirrored, err
}

func leggiInventario(ctx context.Context, opzioni ...string) (Inventario, error) {
	var inv Inventario
	err := scriptJSON(ctx, "inventario.ps1", scriptInventario, &inv, opzioni...)
	return inv, err
}

// scriptJSON esegue uno degli script in sola lettura incorporati nel launcher e legge il JSON che ha scritto.
func scriptJSON(ctx context.Context, nome, contenuto string, v any, opzioni ...string) error {
	script, err := scriptTemporaneo(nome, contenuto)
	if err != nil {
		return err
	}
	uscita := filepath.Join(filepath.Dir(script), fmt.Sprintf("%s-%d.json", strings.TrimSuffix(nome, ".ps1"), time.Now().UnixNano()))
	defer os.Remove(uscita)
	arg := append([]string{"-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Uscita", uscita}, opzioni...)
	if out, err := comandoCtx(ctx, "powershell.exe", arg...).CombinedOutput(); err != nil {
		return fmt.Errorf("%v: %s", err, strings.TrimSpace(string(out)))
	}
	return leggiJSON(uscita, v)
}

// comeAmministratore esegue un'azione che chiede il permesso di Windows (la finestra di controllo account).
func comeAmministratore(azione string, dati map[string]any) (map[string]any, error) {
	return azioneWindows(azione, dati, 10*time.Minute, func(ctx context.Context, script, richiesta string) error {
		q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
		interno := fmt.Sprintf(`-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "%s" -Richiesta "%s"`, script, richiesta)
		esterno := fmt.Sprintf("try { $p = Start-Process -FilePath powershell.exe -Verb RunAs -Wait -PassThru -WindowStyle Hidden -ArgumentList %s; exit $p.ExitCode } catch { exit 1223 }", q(interno))
		return comandoCtx(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", esterno).Run()
	})
}

// senzaPermessi esegue un'azione in sola lettura dello stesso script, con i permessi normali.
func senzaPermessi(azione string, dati map[string]any) (map[string]any, error) {
	return azioneWindows(azione, dati, time.Minute, func(ctx context.Context, script, richiesta string) error {
		return comandoCtx(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Richiesta", richiesta).Run()
	})
}

// azioneWindows passa la richiesta e la risposta con file JSON: niente parametri da mettere tra virgolette.
// Se lo script si ferma a metà, la risposta dice comunque cosa ha già fatto.
func azioneWindows(azione string, dati map[string]any, attesa time.Duration, lancia func(ctx context.Context, script, richiesta string) error) (map[string]any, error) {
	script, err := scriptTemporaneo("amministratore.ps1", scriptAmministratore)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(script)
	id := fmt.Sprintf("%d", time.Now().UnixNano())
	richiesta := filepath.Join(dir, "richiesta-"+id+".json")
	esito := filepath.Join(dir, "esito-"+id+".json")
	defer os.Remove(richiesta)
	defer os.Remove(esito)
	if dati == nil {
		dati = map[string]any{}
	}
	dati["azione"] = azione
	dati["esito"] = esito
	if err := scriviJSON(richiesta, dati); err != nil {
		return nil, err
	}
	ctx, annulla := context.WithTimeout(context.Background(), attesa)
	defer annulla()
	err = lancia(ctx, script, richiesta)
	var r map[string]any
	if e := leggiJSON(esito, &r); e != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 1223 {
			return nil, errors.New("permesso non concesso: non è cambiato nulla")
		}
		if err != nil {
			return nil, fmt.Errorf("l'azione di Windows non è riuscita: %v", err)
		}
		return nil, errors.New("l'azione di Windows non ha risposto")
	}
	if m, ok := r["errore"].(string); ok && m != "" {
		return r, errors.New(m)
	}
	return r, nil
}

var tipiVeto = map[uint32]string{ // PNP_VETO_TYPE di cfgmgr32.h
	0: "motivo sconosciuto", 1: "un dispositivo vecchio", 2: "una chiusura in sospeso", 3: "un programma",
	4: "un servizio di Windows", 5: "file ancora aperti", 6: "un altro dispositivo", 7: "un driver",
	8: "una richiesta non valida", 9: "alimentazione insufficiente", 10: "un dispositivo che non si può disattivare",
	11: "un driver vecchio", 12: "permessi insufficienti", 13: "il disco è già stato tolto",
}

// espelliDisco fa come "Rimozione sicura dell'hardware": se qualcosa usa ancora il disco, dice cosa.
func espelliDisco(radice string, pnp string) error {
	if pnp == "" {
		return errors.New("non trovo il dispositivo del disco")
	}
	p, err := windows.UTF16PtrFromString(pnp)
	if err != nil {
		return err
	}
	var disco uint32
	if r, _, _ := pLocateDevNode.Call(uintptr(unsafe.Pointer(&disco)), uintptr(unsafe.Pointer(p)), 0); r != 0 {
		return fmt.Errorf("dispositivo del disco non trovato (codice %d)", r)
	}
	tentativi := []uint32{disco}
	dispositivo := pnp
	var genitore uint32
	if r, _, _ := pGetParent.Call(uintptr(unsafe.Pointer(&genitore)), uintptr(disco), 0); r == 0 {
		tentativi = []uint32{genitore, disco}
		id := make([]uint16, 512)
		if r, _, _ := pGetDeviceID.Call(uintptr(genitore), uintptr(unsafe.Pointer(&id[0])), uintptr(len(id)), 0); r == 0 {
			dispositivo = windows.UTF16ToString(id)
		}
	}
	inizio := time.Now()
	var primo *ErroreEspulsione // il rifiuto che conta è il primo: il secondo tentativo risponde quasi sempre "richiesta non valida"
	for _, dev := range tentativi {
		var veto uint32
		nome := make([]uint16, 512)
		r, _, _ := pRequestEject.Call(uintptr(dev), uintptr(unsafe.Pointer(&veto)), uintptr(unsafe.Pointer(&nome[0])), uintptr(len(nome)), 0)
		if r == 0 && veto == 0 {
			return nil
		}
		if primo == nil {
			primo = &ErroreEspulsione{Motivo: tipiVeto[veto], Dettaglio: windows.UTF16ToString(nome), Veto: veto}
			if primo.Motivo == "" {
				primo.Motivo = fmt.Sprintf("codice %d/%d", r, veto)
			}
			if primo.Chi = chiTiene(context.Background(), dispositivo, inizio); len(primo.Chi) > 0 {
				break // si sa già chi lo tiene: riprovare subito non cambia nulla
			}
		}
	}
	return primo
}

// ErroreEspulsione: Windows non lascia staccare il disco. Chi: i programmi che lo tengono, quando Windows lo dice.
type ErroreEspulsione struct {
	Motivo    string
	Dettaglio string
	Chi       []string
	Veto      uint32
}

func (e *ErroreEspulsione) Error() string {
	if len(e.Chi) > 0 {
		return "Windows non può staccare il disco: lo sta usando " + strings.Join(e.Chi, ", ")
	}
	return "Windows non può staccare il disco: lo usa ancora " + e.Motivo
}

// cartellaRunDocker: dove Docker Desktop tiene i file di collegamento che a volte restano bloccati.
func cartellaRunDocker() string {
	return filepath.Join(os.Getenv("LOCALAPPDATA"), "Docker", "run")
}

// accendiDocker accende Docker Desktop. Se resta bloccato da un file di collegamento rovinato,
// sposta da parte la cartella (non cancella nulla) e riprova: è il rimedio di pc/sblocca-docker.ps1.
func accendiDocker(ctx context.Context, avanzamento func(string)) error {
	if dockerVersione(ctx) != "" {
		return nil
	}
	if !dockerInstallato() {
		return errors.New("Docker Desktop non è installato")
	}
	if bloccati := fileBloccati(cartellaRunDocker()); len(bloccati) > 0 {
		nuovo := cartellaRunDocker() + ".bloccata-" + time.Now().Format("20060102-150405")
		if err := os.Rename(cartellaRunDocker(), nuovo); err == nil {
			logf("Docker: file bloccati (%s), cartella spostata in %s", strings.Join(bloccati, ", "), filepath.Base(nuovo))
		}
	}
	avanzamento("Accendo Docker Desktop: può volerci qualche minuto")
	c := comandoCtx(ctx, percorsoDocker(), "desktop", "start", "--timeout", "300")
	out, err := c.CombinedOutput()
	if dockerVersione(ctx) != "" {
		return nil
	}
	if err != nil {
		return fmt.Errorf("Docker Desktop non parte: %s", ultimaRiga(string(out)))
	}
	for i := 0; i < 30; i++ {
		if dockerVersione(ctx) != "" {
			return nil
		}
		if !aspetta(ctx, 5*time.Second) {
			return ctx.Err()
		}
	}
	return errors.New("Docker Desktop non risponde")
}

func spegniDocker(ctx context.Context) error {
	out, err := comandoCtx(ctx, percorsoDocker(), "desktop", "stop", "--timeout", "180").CombinedOutput()
	if err != nil {
		return fmt.Errorf("Docker Desktop non si spegne: %s", ultimaRiga(string(out)))
	}
	return nil
}

func riavviaDocker(ctx context.Context) error {
	out, err := comandoCtx(ctx, percorsoDocker(), "desktop", "restart", "--timeout", "300").CombinedOutput()
	if err != nil && dockerVersione(ctx) == "" {
		return fmt.Errorf("Docker Desktop non riparte: %s", ultimaRiga(string(out)))
	}
	return nil
}

func fileBloccati(dir string) []string {
	var bloccati []string
	voci, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, v := range voci {
		p, _ := windows.UTF16PtrFromString(filepath.Join(dir, v.Name()))
		if _, err := windows.GetFileAttributes(p); err != nil {
			bloccati = append(bloccati, v.Name())
		}
	}
	return bloccati
}

func percorsoDocker() string {
	if p, err := exec.LookPath("docker"); err == nil {
		return p
	}
	p := filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "resources", "bin", "docker.exe")
	if esiste(p) {
		return p
	}
	return "docker"
}

func dockerInstallato() bool {
	if _, err := exec.LookPath("docker"); err == nil {
		return true
	}
	return esiste(filepath.Join(os.Getenv("ProgramFiles"), "Docker", "Docker", "Docker Desktop.exe"))
}

// percorsoTailscale: vuoto se Tailscale non è installato.
func percorsoTailscale() string {
	if p, err := exec.LookPath("tailscale"); err == nil {
		return p
	}
	if p := filepath.Join(os.Getenv("ProgramFiles"), "Tailscale", "tailscale.exe"); esiste(p) {
		return p
	}
	return ""
}

// sorgenteDocker: come si scrive una cartella del PC per Docker Desktop.
func sorgenteDocker(p string) string { return p }

func sistemaOperativo() string { return "windows" }

func decodificaJSON(b []byte, v any) error { return json.Unmarshal(b, v) }

func etichettaDi(radice string) string {
	_, e, _, err := infoVolume(radiceDi(radice))
	if err != nil {
		return ""
	}
	return e
}
