package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCopiaVerificata(t *testing.T) {
	dir := t.TempDir()
	ctx := context.Background()
	quando := time.Date(2019, 7, 20, 21, 30, 0, 0, time.Local)
	for _, n := range []int{0, 1, 4095, 4096, 4097, 4 << 20, 4<<20 + 1, 9<<20 + 777} {
		b := make([]byte, n)
		rand.New(rand.NewSource(int64(n))).Read(b)
		src, dst := filepath.Join(dir, "a.bin"), filepath.Join(dir, "sotto", "è una copia.bin")
		_ = os.WriteFile(src, b, 0o644)
		_ = os.Chtimes(src, quando, quando)
		var letti int64
		h, err := copiaVerificata(ctx, src, dst, "", func(x int64) { letti += x })
		s := sha1.Sum(b)
		if err != nil || h != hex.EncodeToString(s[:]) || letti != int64(n) {
			t.Fatalf("%d byte: %v %s letti %d", n, err, h, letti)
		}
		c, _ := os.ReadFile(dst)
		st, _ := os.Stat(dst)
		if !bytes.Equal(b, c) || !st.ModTime().Equal(quando) {
			t.Fatalf("%d byte: copia diversa o data sbagliata (%v)", n, st.ModTime())
		}
		if r, err := improntaDalDisco(ctx, dst, nil); err != nil || r != h {
			t.Fatalf("%d byte: riletto male: %v", n, err)
		}
	}
	src, dst := filepath.Join(dir, "a.bin"), filepath.Join(dir, "b.bin")
	if _, err := copiaVerificata(ctx, src, dst, strings.Repeat("0", 40), nil); !errors.Is(err, errOriginaleRovinato) || esiste(dst) || esiste(dst+suffissoProvvisorio) {
		t.Errorf("un originale rovinato non va copiato: %v", err)
	}
	via, annulla := context.WithCancel(ctx)
	annulla()
	if _, err := copiaVerificata(via, src, dst, "", nil); err == nil || esiste(dst) || esiste(dst+suffissoProvvisorio) {
		t.Errorf("interrotta: non deve restare nulla: %v", err)
	}
	_ = os.WriteFile(dst, nil, 0o644)
	if n := nomeLibero(dst); filepath.Base(n) != "b+1.bin" {
		t.Errorf("nome già preso: %s", n)
	}
}

func TestPercorsiLunghi(t *testing.T) {
	dir := t.TempDir()
	lungo := filepath.Join(dir, strings.Repeat("cartella molto lunga/", 14), "foto.jpg")
	if err := os.MkdirAll(filepath.Dir(lungo), 0o755); err != nil {
		t.Skip("questo sistema non accetta percorsi così lunghi")
	}
	_ = os.WriteFile(lungo, []byte("ciao"), 0o644)
	dst := filepath.Join(dir, "copia", strings.Repeat("cartella molto lunga/", 14), "foto.jpg")
	if _, err := copiaVerificata(context.Background(), lungo, dst, "", nil); err != nil || !esisteCon(dst, 4) {
		t.Errorf("percorso lungo %d caratteri: %v", len(dst), err)
	}
}
