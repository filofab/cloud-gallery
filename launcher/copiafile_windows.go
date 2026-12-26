//go:build windows

package main

import (
	"io"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const flagSenzaMemoria = 0x20000000 // FILE_FLAG_NO_BUFFERING
const flagInSequenza = 0x08000000   // FILE_FLAG_SEQUENTIAL_SCAN

// lettoreDiretto legge dal disco a blocchi allineati, come vuole Windows quando si salta la sua memoria.
type lettoreDiretto struct {
	f    *os.File
	buf  []byte
	da   int
	a    int
	fine bool
}

func apriSenzaMemoria(p string) (io.ReadCloser, error) {
	q, err := windows.UTF16PtrFromString(percorsoLungo(p))
	if err != nil {
		return nil, err
	}
	h, err := windows.CreateFile(q, windows.GENERIC_READ, windows.FILE_SHARE_READ, nil, windows.OPEN_EXISTING, flagSenzaMemoria|flagInSequenza, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: p, Err: err}
	}
	const blocco, allineato = 4 << 20, 1 << 16
	grezzo := make([]byte, blocco+allineato)
	scarto := int(uintptr(unsafe.Pointer(&grezzo[0])) % allineato)
	if scarto != 0 {
		scarto = allineato - scarto
	}
	return &lettoreDiretto{f: os.NewFile(uintptr(h), p), buf: grezzo[scarto : scarto+blocco]}, nil
}

func (l *lettoreDiretto) Read(p []byte) (int, error) {
	if l.da == l.a {
		if l.fine {
			return 0, io.EOF
		}
		n, err := l.f.Read(l.buf)
		if err != nil && err != io.EOF {
			return 0, err
		}
		if n < len(l.buf) {
			l.fine = true // l'ultimo pezzo: dopo, la posizione non sarebbe più allineata
		}
		l.da, l.a = 0, n
		if n == 0 {
			return 0, io.EOF
		}
	}
	n := copy(p, l.buf[l.da:l.a])
	l.da += n
	return n, nil
}

func (l *lettoreDiretto) Close() error { return l.f.Close() }

// percorsoLungo: oltre 260 caratteri Windows vuole il percorso scritto in un altro modo.
func percorsoLungo(p string) string {
	if len(p) < 240 || len(p) < 3 || p[1] != ':' || p[:2] == `\\` {
		return p
	}
	return `\\?\` + p
}

// copiaDate mette sulla copia le date dell'originale, compresa quella di creazione.
func copiaDate(src, dst string, modifica time.Time) error {
	apri := func(p string, accesso uint32) (windows.Handle, error) {
		q, err := windows.UTF16PtrFromString(percorsoLungo(p))
		if err != nil {
			return 0, err
		}
		return windows.CreateFile(q, accesso, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.OPEN_EXISTING, 0, 0)
	}
	var creata, letta, scritta windows.Filetime
	if h, err := apri(src, windows.GENERIC_READ); err == nil {
		err = windows.GetFileTime(h, &creata, &letta, &scritta)
		windows.CloseHandle(h)
		if err == nil {
			if d, err := apri(dst, windows.FILE_WRITE_ATTRIBUTES); err == nil {
				defer windows.CloseHandle(d)
				return windows.SetFileTime(d, &creata, &letta, &scritta)
			}
		}
	}
	return os.Chtimes(dst, modifica, modifica)
}

var pSetThreadExecutionState = kernel32.NewProc("SetThreadExecutionState")

// tieniSveglio dice a Windows che c'è del lavoro in corso: il PC non va in sospensione per i prossimi minuti.
func tieniSveglio() { _, _, _ = pSetThreadExecutionState.Call(1) } // ES_SYSTEM_REQUIRED
