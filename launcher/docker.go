package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

func itoa(n int) string { return strconv.Itoa(n) }

func ultimaRiga(s string) string {
	righe := strings.Split(strings.TrimSpace(s), "\n")
	for i := len(righe) - 1; i >= 0; i-- {
		if r := strings.TrimSpace(righe[i]); r != "" {
			return r
		}
	}
	return ""
}

// messaggioErrore sceglie, tra le righe scritte da docker, quelle che spiegano l'errore: da qui si riconoscono i
// problemi già incontrati. Docker chiude spesso con righe che non aiutano (l'avanzamento di compose, "Run 'docker
// run --help'"), e il codice di uscita da solo ("exit status 1") non dice nulla: si usa solo se non c'è altro.
func messaggioErrore(testo string, err error) string {
	var utili []string
	for _, r := range strings.Split(testo, "\n") {
		r = strings.TrimSpace(r)
		scarta := r == "" || strings.HasPrefix(r, "Run 'docker") || strings.Contains(r, "level=warning")
		for _, p := range []string{"Container ", "Network ", "Volume ", "Image "} {
			scarta = scarta || strings.HasPrefix(r, p)
		}
		if !scarta {
			utili = append(utili, r)
		}
	}
	if len(utili) == 0 {
		return err.Error()
	}
	if len(utili) > 3 {
		utili = utili[len(utili)-3:]
	}
	return strings.Join(utili, " | ")
}

// montaHD collega una cartella del computer a un contenitore. Con --mount, se Docker non vede la cartella
// risponde con un errore; con -v ne creerebbe una vuota al suo posto, e le copie finirebbero lì invece che sull'HD.
func montaHD(cartella, dentro string, solaLettura bool) string {
	campo := "source=" + sorgenteDocker(cartella)
	if strings.ContainsAny(campo, ",\"") {
		campo = `"` + strings.ReplaceAll(campo, `"`, `""`) + `"`
	}
	m := "type=bind," + campo + ",target=" + dentro
	if solaLettura {
		m += ",readonly"
	}
	return m
}

// eseguiDocker esegue un comando docker e restituisce l'uscita. In caso di errore, l'uscita è nel messaggio.
func eseguiDocker(ctx context.Context, timeout time.Duration, arg ...string) (string, error) {
	ctx, annulla := context.WithTimeout(ctx, timeout)
	defer annulla()
	var out, errOut bytes.Buffer
	c := comandoCtx(ctx, percorsoDocker(), arg...)
	c.Stdout, c.Stderr = &out, &errOut
	err := c.Run()
	if err != nil {
		testo := strings.TrimSpace(errOut.String())
		if testo == "" {
			testo = strings.TrimSpace(out.String())
		}
		return out.String(), errors.New(messaggioErrore(testo, err))
	}
	return out.String(), nil
}

// dockerVersione: "" se il motore di Docker non risponde. Conta solo la versione del server:
// "docker info" può uscire senza errori anche quando il motore risponde con un errore.
func dockerVersione(ctx context.Context) string {
	out, err := eseguiDocker(ctx, 20*time.Second, "version", "--format", "{{.Server.Version}}")
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

type InfoContenitore struct {
	Nome, Immagine, Stato, Porte string
	Acceso                       bool
}

func elencoContenitori(ctx context.Context) []InfoContenitore {
	out, err := eseguiDocker(ctx, 20*time.Second, "ps", "-a", "--format", "{{.Names}}\t{{.Image}}\t{{.State}}\t{{.Ports}}")
	if err != nil {
		return nil
	}
	var r []InfoContenitore
	for _, riga := range strings.Split(strings.TrimSpace(out), "\n") {
		c := strings.Split(riga, "\t")
		if len(c) < 3 {
			continue
		}
		ic := InfoContenitore{Nome: c[0], Immagine: c[1], Stato: c[2], Acceso: c[2] == "running"}
		if len(c) > 3 {
			ic.Porte = c[3]
		}
		r = append(r, ic)
	}
	return r
}

// statoContenitore: es. "running", "healthy". Stato vuoto se il contenitore non esiste.
func statoContenitore(ctx context.Context, nome string) (stato, salute string) {
	out, err := eseguiDocker(ctx, 15*time.Second, "inspect", "-f", "{{.State.Status}}|{{if .State.Health}}{{.State.Health.Status}}{{end}}", nome)
	if err != nil {
		return "", ""
	}
	p := strings.SplitN(strings.TrimSpace(out), "|", 2)
	if len(p) == 2 {
		return p[0], p[1]
	}
	return p[0], ""
}

func immagineLocale(ctx context.Context, img string) bool {
	_, err := eseguiDocker(ctx, 15*time.Second, "image", "inspect", "--format", "{{.Id}}", img)
	return err == nil
}

func esisteVolume(ctx context.Context, nome string) bool {
	_, err := eseguiDocker(ctx, 15*time.Second, "volume", "inspect", nome)
	return err == nil
}

// flussoDocker esegue docker passando dati in ingresso e/o leggendo l'uscita come flusso.
func flussoDocker(ctx context.Context, ingresso io.Reader, uscita io.Writer, arg ...string) error {
	var errOut bytes.Buffer
	c := comandoCtx(ctx, percorsoDocker(), arg...)
	c.Stdin, c.Stdout, c.Stderr = ingresso, uscita, &errOut
	if err := c.Run(); err != nil {
		return fmt.Errorf("%v: %s", err, ultimaRiga(errOut.String()))
	}
	return nil
}

// flussoDockerErrori come flussoDocker, ma restituisce anche i messaggi di errore anche quando esce bene.
func flussoDockerErrori(ctx context.Context, ingresso io.Reader, uscita io.Writer, arg ...string) (string, error) {
	var errOut bytes.Buffer
	c := comandoCtx(ctx, percorsoDocker(), arg...)
	c.Stdin, c.Stdout, c.Stderr = ingresso, uscita, &errOut
	err := c.Run()
	return errOut.String(), err
}
