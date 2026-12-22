package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Registro: diario degli eventi. Va sul PC sempre e sull'HD quando è collegato, senza password.
// Scrive solo i cambiamenti: un HD a riposo deve poter restare fermo.
type Registro struct {
	mu     sync.Mutex
	locale string
	hd     string
	righe  []string
	ultima string
}

var reg = &Registro{}

func (r *Registro) impostaLocale(p string) {
	r.mu.Lock()
	r.locale = p
	r.mu.Unlock()
}

// impostaHD indica la cartella dei log sull'HD ("" se staccato).
func (r *Registro) impostaHD(cartella, pc string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if cartella == "" {
		r.hd = ""
		return
	}
	r.hd = filepath.Join(cartella, fmt.Sprintf("%s-%s.log", nomeFileSicuro(pc), time.Now().Format("2006-01")))
}

func (r *Registro) scrivi(livello, testo string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	riga := fmt.Sprintf("%s %-7s %s", time.Now().Format("2006-01-02 15:04:05"), livello, testo)
	r.righe = append(r.righe, riga)
	if len(r.righe) > 400 {
		r.righe = r.righe[len(r.righe)-400:]
	}
	for _, p := range []string{r.locale, r.hd} {
		if p == "" {
			continue
		}
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			continue
		}
		_, _ = f.WriteString(riga + "\n")
		f.Close()
	}
}

// cambio scrive solo se il testo è diverso dall'ultimo scritto con cambio: per la sorveglianza.
func (r *Registro) cambio(testo string) {
	r.mu.Lock()
	uguale := r.ultima == testo
	r.ultima = testo
	r.mu.Unlock()
	if !uguale {
		r.scrivi("STATO", testo)
	}
}

func (r *Registro) ultime(n int) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	if n > len(r.righe) {
		n = len(r.righe)
	}
	out := make([]string, n)
	copy(out, r.righe[len(r.righe)-n:])
	return out
}

func logf(formato string, arg ...any)    { reg.scrivi("INFO", fmt.Sprintf(formato, arg...)) }
func avvisof(formato string, arg ...any) { reg.scrivi("AVVISO", fmt.Sprintf(formato, arg...)) }
func erroref(formato string, arg ...any) { reg.scrivi("ERRORE", fmt.Sprintf(formato, arg...)) }

func nomeFileSicuro(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	var b strings.Builder
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-':
			b.WriteRune(c)
		default:
			b.WriteRune('-')
		}
	}
	if b.Len() == 0 {
		return "pc"
	}
	return b.String()
}
