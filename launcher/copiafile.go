package main

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Copiare un file senza rischi: si scrive in un file provvisorio, si rilegge dal disco (non dalla memoria di Windows) e
// solo se è identico gli si dà il suo nome. Un file a metà non resta mai con il nome di quello buono.

const suffissoProvvisorio = ".cg-tmp"

var errOriginaleRovinato = errors.New("l'originale è diverso da come era arrivato: può essere rovinato")

// copiaVerificata copia src in dst. atteso: l'impronta che il file dovrebbe avere, se si conosce ("" altrimenti).
// Restituisce l'impronta SHA-1, la stessa che usa Immich.
func copiaVerificata(ctx context.Context, src, dst, atteso string, letti func(int64)) (string, error) {
	in, err := os.Open(src)
	if err != nil {
		return "", err
	}
	defer in.Close()
	st, err := in.Stat()
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return "", err
	}
	tmp := dst + suffissoProvvisorio
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	buono := false
	defer func() {
		if !buono {
			out.Close()
			os.Remove(tmp)
		}
	}()
	h := sha1.New()
	n, err := copiaPezzi(ctx, io.MultiWriter(out, h), in, letti)
	if err != nil {
		return "", err
	}
	if n != st.Size() {
		return "", fmt.Errorf("letti %d byte invece di %d", n, st.Size())
	}
	if err := out.Sync(); err != nil {
		return "", err
	}
	if err := out.Close(); err != nil {
		return "", err
	}
	impronta := hex.EncodeToString(h.Sum(nil))
	if atteso != "" && !strings.EqualFold(atteso, impronta) {
		return impronta, errOriginaleRovinato
	}
	riletta, err := improntaDalDisco(ctx, tmp, nil)
	if err != nil {
		return "", fmt.Errorf("non riesco a rileggere la copia: %v", err)
	}
	if riletta != impronta {
		return "", errors.New("la copia riletta dal disco è diversa dall'originale")
	}
	if err := copiaDate(src, tmp, st.ModTime()); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return "", err
	}
	buono = true
	return impronta, nil
}

func copiaPezzi(ctx context.Context, out io.Writer, in io.Reader, letti func(int64)) (int64, error) {
	buf := make([]byte, 4<<20)
	var tot int64
	for {
		if err := ctx.Err(); err != nil {
			return tot, err
		}
		n, err := in.Read(buf)
		if n > 0 {
			if _, e := out.Write(buf[:n]); e != nil {
				return tot, e
			}
			tot += int64(n)
			if letti != nil {
				letti(int64(n))
			}
		}
		if err == io.EOF {
			return tot, nil
		}
		if err != nil {
			return tot, err
		}
	}
}

// improntaDalDisco legge un file saltando la memoria del sistema: dice cosa c'è davvero sul disco.
func improntaDalDisco(ctx context.Context, p string, letti func(int64)) (string, error) {
	in, err := apriSenzaMemoria(p)
	if err != nil {
		return "", err
	}
	defer in.Close()
	h := sha1.New()
	if _, err := copiaPezzi(ctx, h, in, letti); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// esisteCon: il file c'è e ha quel peso.
func esisteCon(p string, byte int64) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular() && st.Size() == byte
}

// nomeLibero: se dst è già preso, aggiunge "+1", "+2"... prima dell'estensione, come fa Immich.
func nomeLibero(dst string) string {
	if !esiste(dst) {
		return dst
	}
	est := filepath.Ext(dst)
	base := strings.TrimSuffix(dst, est)
	for i := 1; ; i++ {
		if p := fmt.Sprintf("%s+%d%s", base, i, est); !esiste(p) {
			return p
		}
	}
}

func dataBreve(t time.Time) string { return t.Format("2006-01-02") }
