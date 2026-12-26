//go:build linux

package main

import (
	"io"
	"os"
	"time"

	"golang.org/x/sys/unix"
)

// apriSenzaMemoria: prima si chiede a Linux di dimenticare ciò che ha in memoria di quel file.
func apriSenzaMemoria(p string) (io.ReadCloser, error) {
	f, err := os.Open(p)
	if err != nil {
		return nil, err
	}
	_ = unix.Fadvise(int(f.Fd()), 0, 0, unix.FADV_DONTNEED)
	return f, nil
}

func copiaDate(_, dst string, modifica time.Time) error { return os.Chtimes(dst, modifica, modifica) }

func tieniSveglio() {}
