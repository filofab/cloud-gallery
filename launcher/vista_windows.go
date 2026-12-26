//go:build windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// eseguiWSL esegue uno script nella parte Linux di Windows. Lo script passa dall'ingresso: nessun percorso da mettere
// tra virgolette sulla riga di comando. finestre: la distribuzione di servizio che disegna le finestre Linux.
func eseguiWSL(ctx context.Context, distro string, finestre bool, script string) (string, error) {
	ctx, annulla := context.WithTimeout(ctx, 40*time.Second)
	defer annulla()
	arg := []string{"-d", distro, "-u", "root", "-e", "sh", "-s"}
	if finestre {
		arg = append([]string{"--system"}, arg...)
	}
	c := comandoCtx(ctx, "wsl.exe", arg...)
	c.Env = append(os.Environ(), "WSL_UTF8=1")
	c.Stdin = strings.NewReader(strings.ReplaceAll(script, "\r", "") + "\n")
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &out, &errOut
	if err := c.Run(); err != nil {
		testo := ultimaRiga(strings.ReplaceAll(errOut.String()+"\n"+out.String(), "\x00", ""))
		if testo == "" {
			testo = err.Error()
		}
		if distro == "docker-desktop" && !finestre && strings.Contains(testo, "WSL_E_DISTRO_NOT_FOUND") {
			return "", errVistaAssente
		}
		return out.String(), errors.New(testo)
	}
	return out.String(), nil
}

// distribuzioniAccese: solo quelle già in funzione. Chiedere qualcosa a una spenta la accenderebbe.
func distribuzioniAccese(ctx context.Context) []string {
	ctx, annulla := context.WithTimeout(ctx, 20*time.Second)
	defer annulla()
	c := comandoCtx(ctx, "wsl.exe", "-l", "--running", "-q")
	c.Env = append(os.Environ(), "WSL_UTF8=1")
	out, _ := c.Output()
	return leggiDistribuzioni(string(out))
}

// chiTiene: dal registro di Windows, chi ha impedito l'espulsione di un dispositivo da un certo momento in poi.
func chiTiene(ctx context.Context, dispositivo string, da time.Time) []string {
	ctx, annulla := context.WithTimeout(ctx, 20*time.Second)
	defer annulla()
	q := func(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
	ps := fmt.Sprintf(`[Console]::OutputEncoding = [Text.Encoding]::UTF8
Get-WinEvent -FilterHashtable @{ LogName = 'System'; ProviderName = 'Microsoft-Windows-Kernel-PnP'; Id = 225; StartTime = [DateTimeOffset]::FromUnixTimeSeconds(%d).LocalDateTime } -ErrorAction SilentlyContinue |
  Where-Object { "$($_.Properties[4].Value)" -ieq %s } | ForEach-Object { "$($_.Properties[0].Value)|$($_.Properties[2].Value)|$($_.Properties[6].Value)" }`, da.Unix()-1, q(dispositivo))
	out, err := comandoCtx(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", ps).Output()
	if err != nil {
		return nil
	}
	return nomiChiTiene(string(out))
}
