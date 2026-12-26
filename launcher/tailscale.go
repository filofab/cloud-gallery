package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Tailscale: l'unica strada da internet verso questo PC. La sua funzione "Funnel" pubblica un indirizzo https e porta le
// richieste fin qui lungo il collegamento che il PC ha già aperto: nessuna porta sul router. Le richieste arrivano solo
// all'ingresso dei link (portale.go), mai direttamente a Immich.

// StatoTailscale: ciò che serve sapere per pubblicare un indirizzo. Problema è la frase per la pagina, vuota se si può.
type StatoTailscale struct {
	Nome     string // galleria.tail1234.ts.net
	Problema string
}

func statoTailscale(ctx context.Context) StatoTailscale {
	if percorsoTailscale() == "" {
		return StatoTailscale{Problema: "Serve Tailscale su questo PC: si scarica gratis da tailscale.com."}
	}
	out, err := eseguiTailscale(ctx, 15*time.Second, "status", "--json")
	if err != nil {
		return StatoTailscale{Problema: "Tailscale non risponde: aprilo dalla sua icona, vicino all'orologio di Windows."}
	}
	return leggiTailscale([]byte(out))
}

func leggiTailscale(b []byte) StatoTailscale {
	var s struct {
		BackendState string
		CertDomains  []string
		Self         struct {
			DNSName string
			CapMap  map[string]json.RawMessage
		}
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return StatoTailscale{Problema: "Non capisco la risposta di Tailscale: prova ad aggiornarlo."}
	}
	st := StatoTailscale{Nome: strings.TrimSuffix(s.Self.DNSName, ".")}
	ha := func(nomi ...string) bool {
		for _, n := range nomi {
			if _, ok := s.Self.CapMap[n]; ok {
				return true
			}
		}
		return false
	}
	switch {
	case s.BackendState == "NeedsLogin" || s.BackendState == "NeedsMachineAuth":
		st.Problema = "In Tailscale non c'è nessun account collegato: entra dalla sua icona, vicino all'orologio."
	case s.BackendState != "Running":
		st.Problema = "Tailscale su questo PC è spento: accendilo dalla sua icona, vicino all'orologio."
	case st.Nome == "":
		st.Problema = "Tailscale non ha ancora dato un nome a questo PC: va acceso MagicDNS, nelle impostazioni DNS del suo sito."
	case !ha("https") && len(s.CertDomains) == 0:
		st.Problema = "In Tailscale mancano i certificati: vanno accesi una volta sola, dal suo sito (DNS, poi HTTPS Certificates)."
	case !ha("funnel", "https://tailscale.com/cap/funnel"):
		st.Problema = "Tailscale non permette ancora a questo PC di pubblicare un indirizzo: la funzione si chiama Funnel e si accende una volta sola, dal suo sito."
	}
	return st
}

// serveTailscale: ciò che Tailscale sta già pubblicando su questo PC, dalla risposta di "funnel status --json".
type serveTailscale struct {
	Web map[string]struct {
		Handlers map[string]struct{ Proxy string }
	}
	TCP         map[string]json.RawMessage
	AllowFunnel map[string]bool
}

// pubblicaVerso dice se su quella porta c'è già il nostro ingresso, e se la porta è occupata da qualcos'altro.
func (s serveTailscale) pubblicaVerso(nome string, porta int, meta string) (nostro, occupata bool) {
	dove := fmt.Sprintf("%s:%d", nome, porta)
	_, tcp := s.TCP[itoa(porta)]
	w, web := s.Web[dove]
	if !web {
		for k := range s.Web { // il PC può aver cambiato nome: la porta è comunque presa
			web = web || strings.HasSuffix(k, ":"+itoa(porta))
		}
		return false, tcp || web
	}
	h := w.Handlers["/"]
	sola := len(w.Handlers) == 1
	return sola && h.Proxy == meta && s.AllowFunnel[dove], !(sola && nostroIngresso(h.Proxy))
}

// nostroIngresso: l'indirizzo locale è uno di quelli che usa il launcher, magari l'ultima volta su un'altra porta.
func nostroIngresso(proxy string) bool {
	for p := portaPortaleBase; p < portaPortaleBase+portePortale; p++ {
		if proxy == fmt.Sprintf("http://127.0.0.1:%d", p) {
			return true
		}
	}
	return false
}

func leggiServe(ctx context.Context) (serveTailscale, error) {
	var s serveTailscale
	out, err := eseguiTailscale(ctx, 15*time.Second, "funnel", "status", "--json")
	if err != nil {
		return s, err
	}
	if strings.TrimSpace(out) == "" {
		return s, nil
	}
	return s, json.Unmarshal([]byte(out), &s)
}

// portePubbliche: le sole che Tailscale lascia usare verso internet. La prima dà l'indirizzo più corto.
var portePubbliche = []int{443, 8443, 10000}

var reIndirizzoAttiva = regexp.MustCompile(`https://login\.tailscale\.com/\S+`)

// accendiFunnel pubblica l'ingresso dei link e restituisce l'indirizzo e la porta. Non tocca altro che la persona
// pubblichi già con Tailscale: se una porta è presa, usa la successiva.
func accendiFunnel(ctx context.Context, nome string, preferita, porta int) (string, int, error) {
	s, err := leggiServe(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("Tailscale non risponde: %v", err)
	}
	meta := fmt.Sprintf("http://127.0.0.1:%d", porta)
	prove := portePubbliche
	if preferita > 0 {
		prove = append([]int{preferita}, prove...)
	}
	for _, p := range prove {
		nostro, occupata := s.pubblicaVerso(nome, p, meta)
		if nostro {
			return indirizzoPubblico(nome, p), p, nil
		}
		if occupata {
			continue
		}
		out, err := eseguiTailscale(ctx, 60*time.Second, "funnel", "--bg", "--yes", fmt.Sprintf("--https=%d", p), meta)
		if u := reIndirizzoAttiva.FindString(out); u != "" {
			return "", 0, fmt.Errorf("Tailscale chiede un permesso, una volta sola: apri %s, conferma e riprova", u)
		}
		if err != nil {
			return "", 0, fmt.Errorf("Tailscale non pubblica l'indirizzo: %v", err)
		}
		if s, err = leggiServe(ctx); err != nil {
			return "", 0, err
		}
		if nostro, _ := s.pubblicaVerso(nome, p, meta); !nostro {
			return "", 0, errors.New("Tailscale ha risposto, ma l'indirizzo non risulta pubblicato")
		}
		return indirizzoPubblico(nome, p), p, nil
	}
	return "", 0, errors.New("con Tailscale stai già pubblicando altre cose su tutte le porte disponibili")
}

func indirizzoPubblico(nome string, porta int) string {
	if porta == 443 {
		return "https://" + nome
	}
	return fmt.Sprintf("https://%s:%d", nome, porta)
}

// spegniFunnel toglie da internet solo la nostra porta.
func spegniFunnel(ctx context.Context, porta int) error {
	if porta == 0 {
		return nil
	}
	out, err := eseguiTailscale(ctx, 30*time.Second, "funnel", fmt.Sprintf("--https=%d", porta), "off")
	if strings.Contains(out, "does not exist") {
		return nil // era già spento
	}
	return err
}

// eseguiTailscale lancia il programma di Tailscale e unisce ciò che scrive: gli avvisi arrivano su tutte e due le uscite.
func eseguiTailscale(ctx context.Context, attesa time.Duration, arg ...string) (string, error) {
	p := percorsoTailscale()
	if p == "" {
		return "", errors.New("Tailscale non è installato")
	}
	ctx, annulla := context.WithTimeout(ctx, attesa)
	defer annulla()
	c := comandoCtx(ctx, p, arg...)
	var out, errOut strings.Builder
	c.Stdout, c.Stderr = &out, &errOut
	if err := c.Run(); err != nil {
		testo := strings.TrimSpace(errOut.String() + "\n" + out.String())
		motivo := primaRigaCon(testo, "error")
		if motivo == "" {
			motivo = ultimaRiga(testo)
		}
		if motivo == "" {
			motivo = err.Error()
		}
		return testo, errors.New(strings.TrimPrefix(motivo, "error: "))
	}
	if len(arg) > 0 && arg[len(arg)-1] == "--json" {
		return out.String(), nil
	}
	return out.String() + errOut.String(), nil
}

// ---------- l'indirizzo si raggiunge davvero da internet? ----------

// provaDaFuori apre l'indirizzo pubblico passando da internet, come farebbe un estraneo. Il nome si chiede a un DNS
// pubblico: quello di Tailscale, da questo PC, darebbe la strada privata.
func provaDaFuori(ctx context.Context, indirizzo, percorso, attesa string) error {
	ctx, annulla := context.WithTimeout(ctx, 25*time.Second)
	defer annulla()
	senza := strings.TrimPrefix(indirizzo, "https://")
	nome, porta, err := net.SplitHostPort(senza)
	if err != nil {
		nome, porta = senza, "443"
	}
	var ip []string
	for _, dns := range []string{"1.1.1.1:53", "8.8.8.8:53"} {
		r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "udp", dns)
		}}
		if v, e := r.LookupIP(ctx, "ip4", nome); e == nil && len(v) > 0 {
			for _, x := range v {
				ip = append(ip, x.String())
			}
			break
		}
	}
	if len(ip) == 0 {
		return errNonPubblicato
	}
	c := http.Client{Transport: &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, rete, _ string) (net.Conn, error) {
		return (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, rete, net.JoinHostPort(ip[0], porta))
	}}}
	req, _ := http.NewRequestWithContext(ctx, "GET", indirizzo+percorso, nil)
	r, err := c.Do(req)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(r.Body, 200))
	if r.StatusCode != http.StatusOK || strings.TrimSpace(string(b)) != attesa {
		return fmt.Errorf("risponde %d, ma non è questo PC", r.StatusCode)
	}
	return nil
}

var errNonPubblicato = errors.New("il nome non è ancora arrivato ai DNS di internet")
