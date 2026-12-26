//go:build linux

package main

// Linux: fase 3 del piano. Qui c'è ciò che serve per compilare e per i controlli di base;
// installazione di Docker, rete e permessi arrivano dopo le prove su un PC Linux vero.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func comando(nome string, arg ...string) *exec.Cmd { return exec.Command(nome, arg...) }

func comandoCtx(ctx context.Context, nome string, arg ...string) *exec.Cmd {
	return exec.CommandContext(ctx, nome, arg...)
}

func collegaConsole() {}

func avviaStaccato(exe string, arg ...string) error {
	c := exec.Command(exe, arg...)
	c.Dir = filepath.Dir(exe) // mai la cartella dell'HD: la terrebbe aperta
	c.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := c.Start(); err != nil {
		return err
	}
	return c.Process.Release()
}

func nomeEseguibileLocale() string { return "avvia-galleria" }

func cartellaLocale() string {
	if d := os.Getenv("XDG_DATA_HOME"); d != "" {
		return filepath.Join(d, "cloud-gallery")
	}
	casa, _ := os.UserHomeDir()
	return filepath.Join(casa, ".local", "share", "cloud-gallery")
}

func radiceDi(p string) string { return puntoDiMontaggio(p) }

func puntoDiMontaggio(p string) string {
	p, _ = filepath.Abs(p)
	migliore := "/"
	for _, m := range montaggi() {
		if (p == m.punto || strings.HasPrefix(p, strings.TrimSuffix(m.punto, "/")+"/")) && len(m.punto) > len(migliore) {
			migliore = m.punto
		}
	}
	return migliore
}

type montaggio struct{ dispositivo, punto, fs string }

func montaggi() []montaggio {
	f, err := os.Open("/proc/self/mounts")
	if err != nil {
		return nil
	}
	defer f.Close()
	var out []montaggio
	s := bufio.NewScanner(f)
	for s.Scan() {
		c := strings.Fields(s.Text())
		if len(c) >= 3 {
			out = append(out, montaggio{c[0], strings.ReplaceAll(c[1], `\040`, " "), c[2]})
		}
	}
	return out
}

func eRadiceVolume(dir string) bool {
	dir, _ = filepath.Abs(dir)
	return dir != "/" && puntoDiMontaggio(dir) == dir
}

// serialeVolume: per NTFS le ultime 8 cifre dell'UUID sono il numero di serie che mostra Windows.
func serialeVolume(radice string) string {
	punto := puntoDiMontaggio(radice)
	var dev string
	for _, m := range montaggi() {
		if m.punto == punto {
			dev = m.dispositivo
		}
	}
	if dev == "" {
		return ""
	}
	voci, _ := os.ReadDir("/dev/disk/by-uuid")
	for _, v := range voci {
		dest, err := filepath.EvalSymlinks(filepath.Join("/dev/disk/by-uuid", v.Name()))
		if err == nil && dest == dev {
			u := strings.ToUpper(strings.ReplaceAll(v.Name(), "-", ""))
			if len(u) >= 8 {
				return u[len(u)-8:]
			}
		}
	}
	return ""
}

func trovaVolumePerSeriale(seriale string) string {
	if seriale == "" {
		return ""
	}
	for _, m := range montaggi() {
		if strings.HasPrefix(m.dispositivo, "/dev/") && serialeVolume(m.punto) == strings.ToUpper(seriale) {
			return m.punto
		}
	}
	return ""
}

func montaggiEsterni() []montaggio {
	var out []montaggio
	for _, m := range montaggi() {
		if strings.HasPrefix(m.dispositivo, "/dev/") && (strings.HasPrefix(m.punto, "/media/") || strings.HasPrefix(m.punto, "/run/media/")) {
			out = append(out, m)
		}
	}
	return out
}

func ormaDischi() string { return fmt.Sprintf("%v", montaggiEsterni()) }

func elencoVolumi() []Volume {
	var out []Volume
	for _, m := range montaggiEsterni() {
		v := Volume{Radice: m.punto, Seriale: serialeVolume(m.punto), Etichetta: filepath.Base(m.punto), FS: m.fs}
		v.Totale, v.Libero, _ = spazioDisco(m.punto)
		v.Numero, v.Attacco, v.Letti = len(out), "USB", true
		out = append(out, v)
	}
	return out
}

func dettagliDischi(context.Context) (map[string]DettagliDisco, error) { return nil, nil }

// arrivoDisco: su Linux non c'è un nome che cambi a ogni collegamento.
func arrivoDisco(string) string { return "" }

func spazioDisco(dir string) (totale, libero int64, err error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, 0, err
	}
	return int64(s.Blocks) * int64(s.Bsize), int64(s.Bavail) * int64(s.Bsize), nil
}

func apriBrowser(url string) error { return exec.Command("xdg-open", url).Start() }

func apriCartella(p string) error { return exec.Command("xdg-open", filepath.Dir(p)).Start() }

func idMacchina() string {
	if b, err := os.ReadFile("/etc/machine-id"); err == nil {
		return impronta("cloud-gallery:" + strings.TrimSpace(string(b)))[:12]
	}
	return impronta("cloud-gallery:" + nomePC())[:12]
}

func fileAvvio() string {
	casa, _ := os.UserHomeDir()
	return filepath.Join(casa, ".config", "autostart", "cloud-gallery.desktop")
}

func impostaAvvioAutomatico(attivo bool, exe string) error {
	if !attivo {
		err := os.Remove(fileAvvio())
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	testo := fmt.Sprintf("[Desktop Entry]\nType=Application\nName=Cloud Gallery\nExec=\"%s\" --sorveglia\nX-GNOME-Autostart-enabled=true\nNoDisplay=true\n", exe)
	return scriviFileSicuro(fileAvvio(), []byte(testo))
}

func avvioAutomaticoAttivo() bool { return esiste(fileAvvio()) }

func nascondiFile(string) {}

func inventarioSistema(radice string) (Inventario, error) {
	var inv Inventario
	inv.Sistema = "Linux"
	if b, err := os.ReadFile("/etc/os-release"); err == nil {
		for _, r := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(r, "PRETTY_NAME="); ok {
				inv.Sistema = strings.Trim(v, `"`)
			}
		}
	}
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		inv.Versione = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile("/proc/meminfo"); err == nil {
		for _, r := range strings.Split(string(b), "\n") {
			if v, ok := strings.CutPrefix(r, "MemTotal:"); ok {
				kb, _ := strconv.ParseInt(strings.Fields(v)[0], 10, 64)
				inv.RAM = kb * 1024
			}
		}
	}
	inv.VirtFirmware, inv.Hypervisor = true, true // Docker su Linux non usa una macchina virtuale
	inv.SospensioneAC = -1
	inv.Batteria = esiste("/sys/class/power_supply/BAT0") || esiste("/sys/class/power_supply/BAT1")
	if _, lib, err := spazioDisco("/var/lib"); err == nil {
		inv.LiberoSistema = lib
	}
	_, err := exec.LookPath("nvidia-smi")
	inv.NVIDIA = err == nil
	if radice != "" {
		tot, lib, _ := spazioDisco(radice)
		d := &InfoDisco{Totale: tot, Libero: lib, Salute: "Healthy", Stato: "OK"}
		for _, m := range montaggi() {
			if m.punto == puntoDiMontaggio(radice) {
				d.FS, d.Dispositivo = m.fs, m.dispositivo
			}
		}
		inv.Disco = d
	}
	return inv, nil
}

// retiSistema: le reti su Linux sono da fare (fase 3).
func retiSistema(context.Context) ([]Rete, bool, error) { return nil, false, nil }

func senzaPermessi(azione string, dati map[string]any) (map[string]any, error) {
	return nil, errors.New("su Linux questa azione non è ancora pronta (fase 3)")
}

func comeAmministratore(azione string, dati map[string]any) (map[string]any, error) {
	return nil, errors.New("su Linux questa azione non è ancora pronta (fase 3)")
}

func espelliDisco(radice string, _ string) error {
	var dev string
	for _, m := range montaggi() {
		if m.punto == puntoDiMontaggio(radice) {
			dev = m.dispositivo
		}
	}
	if dev == "" {
		return errors.New("non trovo il dispositivo del disco")
	}
	if out, err := exec.Command("udisksctl", "unmount", "-b", dev).CombinedOutput(); err != nil {
		return fmt.Errorf("il disco è ancora in uso: %s", ultimaRiga(string(out)))
	}
	_ = exec.Command("udisksctl", "power-off", "-b", strings.TrimRight(dev, "0123456789")).Run()
	return nil
}

type ErroreEspulsione struct {
	Motivo string
	Chi    []string
}

func (e *ErroreEspulsione) Error() string { return "il disco è ancora in uso: " + e.Motivo }

func accendiDocker(ctx context.Context, avanzamento func(string)) error {
	if dockerVersione(ctx) != "" {
		return nil
	}
	if !dockerInstallato() {
		return errors.New("Docker non è installato")
	}
	avanzamento("Docker è installato ma non risponde: serve avviarlo (fase 3)")
	for i := 0; i < 12; i++ {
		if !aspetta(ctx, 5*time.Second) {
			return ctx.Err()
		}
		if dockerVersione(ctx) != "" {
			return nil
		}
	}
	return errors.New("Docker non risponde")
}

func spegniDocker(ctx context.Context) error  { return nil }
func riavviaDocker(ctx context.Context) error { return errors.New("non disponibile su Linux") }
func cartellaRunDocker() string               { return "" }

func percorsoDocker() string {
	if p, err := exec.LookPath("docker"); err == nil {
		return p
	}
	return "docker"
}

func dockerInstallato() bool {
	_, err := exec.LookPath("docker")
	return err == nil
}

func sorgenteDocker(p string) string { return p }

func sistemaOperativo() string { return "linux" }

func etichettaDi(radice string) string { return filepath.Base(puntoDiMontaggio(radice)) }

func fileBloccati(string) []string { return nil }

// percorsoTailscale: vuoto se Tailscale non è installato.
func percorsoTailscale() string {
	p, err := exec.LookPath("tailscale")
	if err != nil {
		return ""
	}
	return p
}
