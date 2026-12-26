package main

import (
	"bytes"
	"context"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Caricamenti da fuori: chi ha un link con i caricamenti permessi può aggiungere foto e video all'album. È la parte più
// delicata, perché Immich aprirà file scelti da altri. Perciò ogni file si appoggia prima sul PC, si controlla, e passa a
// Immich solo se è intero, è del tipo che dice di essere e non è una foto che la persona tiene nascosta. Da qui escono solo
// il file e le sue date: tutto il resto della richiesta (visibilità, file aggiuntivi, collegamenti ad altre foto) si butta.

const (
	massimoFile  = int64(4e9)  // un file solo
	massimiPixel = 200_000_000 // un'immagine più grande serve solo a riempire la memoria
	fermoCarico  = time.Minute // se per un minuto non arriva nulla, si chiude
	tipoFoto     = "foto"
	tipoVideo    = "video"
)

// formati accettati: quelli di telefoni e macchine fotografiche. Niente SVG e file grezzi, che si aprono con programmi più
// complicati e hanno già dato problemi di sicurezza.
var formati = map[string]string{
	".jpg": tipoFoto, ".jpeg": tipoFoto, ".jfif": tipoFoto, ".png": tipoFoto, ".gif": tipoFoto, ".webp": tipoFoto,
	".heic": tipoFoto, ".heif": tipoFoto, ".hif": tipoFoto, ".avif": tipoFoto,
	".mp4": tipoVideo, ".m4v": tipoVideo, ".mov": tipoVideo, ".3gp": tipoVideo, ".webm": tipoVideo,
}

// tipiAmmessi: la stessa lista, come la vuole la pagina di Immich. Così la scelta dei file mostra solo quelli buoni.
func tipiAmmessi() []byte {
	v := map[string][]string{"image": {}, "video": {}, "sidecar": {}}
	for e, t := range formati {
		if t == tipoFoto {
			v["image"] = append(v["image"], e)
		} else {
			v["video"] = append(v["video"], e)
		}
	}
	sort.Strings(v["image"])
	sort.Strings(v["video"])
	b, _ := json.Marshal(v)
	return b
}

// riconosci guarda i primi byte: contano più del nome del file.
func riconosci(b []byte) string {
	inizia := func(s string) bool { return bytes.HasPrefix(b, []byte(s)) }
	dopo := func(da int, s string) bool { return len(b) >= da+len(s) && string(b[da:da+len(s)]) == s }
	switch {
	case inizia("\xff\xd8\xff"), inizia("\x89PNG\r\n\x1a\n"), inizia("GIF87a"), inizia("GIF89a"), inizia("RIFF") && dopo(8, "WEBP"):
		return tipoFoto
	case dopo(4, "ftyp") && len(b) >= 12:
		switch string(b[8:12]) {
		case "heic", "heix", "heim", "heis", "hevc", "hevx", "hevm", "hevs", "mif1", "msf1", "avif", "avis":
			return tipoFoto
		}
		return tipoVideo
	case dopo(4, "moov"), dopo(4, "mdat"), dopo(4, "wide"), dopo(4, "free"), dopo(4, "skip"), inizia("\x1a\x45\xdf\xa3"):
		return tipoVideo
	}
	return ""
}

// errVisita: un motivo da dire a chi visita. Il testo è la chiave di frasiVisita.
type errVisita struct {
	codice int
	quale  string
}

func (e errVisita) Error() string { return "caricamento rifiutato: " + e.quale }

var (
	errTipo      = errVisita{http.StatusUnsupportedMediaType, "file"}
	errRifiutato = errVisita{http.StatusBadRequest, "rifiutato"}
	errGrande    = errVisita{http.StatusRequestEntityTooLarge, "grande"}
	errLimite    = errVisita{http.StatusTooManyRequests, "limite"}
	errPosto     = errVisita{http.StatusInsufficientStorage, "posto"}
)

// arrivo: un file ricevuto e controllato, ancora sul PC.
type arrivo struct {
	file, nome  string
	byte        int64
	sha1        string
	creato, mod time.Time
}

func (p *Portale) carica(w http.ResponseWriter, r *http.Request, l *LinkImmich) {
	rifiuta := func(err error) {
		var e errVisita
		if !errors.As(err, &e) {
			if r.Context().Err() == nil {
				avvisof("caricamento da un link non riuscito: %v", err)
			}
			e = errVisita{http.StatusBadGateway, "guasto"}
		}
		w.Header().Set("Connection", "close") // il resto del file non interessa più
		p.avviso(w, r, e.codice, e.quale)
	}
	n := r.ContentLength
	switch {
	case !l.Carica:
		rifiuta(errVisita{http.StatusForbidden, "chiuso"})
		return
	case n <= 0:
		rifiuta(errVisita{http.StatusLengthRequired, "richiesta"})
		return
	case n > massimoFile:
		rifiuta(errGrande)
		return
	}
	select {
	case p.carichi <- struct{}{}:
		defer func() { <-p.carichi }()
	case <-r.Context().Done():
		return
	case <-time.After(45 * time.Second):
		rifiuta(errVisita{http.StatusServiceUnavailable, "occupato"})
		return
	}
	libera, err := p.Prenota(n)
	if err != nil {
		rifiuta(err)
		return
	}
	usati := int64(0)
	defer func() { libera(usati) }()
	f, err := p.ricevi(w, r)
	if f != nil {
		defer os.Remove(f.file)
	}
	if err != nil {
		rifiuta(err)
		return
	}
	com, err := p.GiaMia(r.Context(), l, f.sha1)
	if err != nil {
		rifiuta(err)
		return
	}
	if com == "nascosta" {
		// Immich la aggiungerebbe all'album e la farebbe vedere a chi ha il link: è già successo provandolo
		rifiuta(errRifiutato)
		return
	}
	usati = f.byte
	id, err := p.consegna(r.Context(), l, f)
	if err != nil {
		usati = 0
		rifiuta(err)
		return
	}
	p.mu.Lock()
	for k, t := range p.recenti {
		if time.Since(t) > 5*time.Minute {
			delete(p.recenti, k)
		}
	}
	p.recenti[id] = time.Now()
	p.mu.Unlock()
	p.Segna(l.ID, func(u *UsoLink) { u.Caricati++; u.ByteCaricati += f.byte; u.UltimoCarico = time.Now() })
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	// sempre "created": chi carica una foto che c'era già non deve scoprirlo
	_ = json.NewEncoder(w).Encode(map[string]string{"id": id, "status": "created"})
}

// lettoreVivo: finché arriva qualcosa si aspetta, anche a lungo; se per un minuto non arriva nulla si smette.
type lettoreVivo struct {
	io.ReadCloser
	c *http.ResponseController
}

func (l *lettoreVivo) Read(b []byte) (int, error) {
	_ = l.c.SetReadDeadline(time.Now().Add(fermoCarico))
	return l.ReadCloser.Read(b)
}

// ricevi appoggia il file sul PC mentre arriva e lo controlla. Se restituisce un file, va tolto da chi chiama.
func (p *Portale) ricevi(w http.ResponseWriter, r *http.Request) (*arrivo, error) {
	c := http.NewResponseController(w)
	r.Body = &lettoreVivo{http.MaxBytesReader(w, r.Body, r.ContentLength), c}
	defer func() { _ = c.SetReadDeadline(time.Time{}) }()
	mr, err := r.MultipartReader()
	if err != nil {
		return nil, errVisita{http.StatusBadRequest, "richiesta"}
	}
	var f *arrivo
	date := map[string]time.Time{}
	for parti := 0; ; parti++ {
		parte, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return f, err
		}
		if parti > 20 {
			return f, errVisita{http.StatusBadRequest, "richiesta"}
		}
		switch nome := parte.FormName(); nome {
		case "fileCreatedAt", "fileModifiedAt":
			b, _ := io.ReadAll(io.LimitReader(parte, 64))
			if t, err := time.Parse(time.RFC3339Nano, string(b)); err == nil {
				date[nome] = t
			}
		case "assetData":
			if f != nil || parte.FileName() == "" {
				return f, errVisita{http.StatusBadRequest, "richiesta"}
			}
			if f, err = p.appoggia(parte); err != nil {
				return f, err
			}
		}
	}
	if f == nil {
		return nil, errVisita{http.StatusBadRequest, "richiesta"}
	}
	f.creato, f.mod = dataCredibile(date["fileCreatedAt"]), dataCredibile(date["fileModifiedAt"])
	return f, nil
}

func dataCredibile(t time.Time) time.Time {
	if t.Year() < 1970 || t.After(time.Now().Add(24*time.Hour)) {
		return time.Now()
	}
	return t
}

func (p *Portale) appoggia(parte *multipart.Part) (*arrivo, error) {
	nome := nomeFoto(parte.FileName())
	est := strings.ToLower(filepath.Ext(nome))
	tipo := formati[est]
	if tipo == "" {
		return nil, errTipo
	}
	inizio := make([]byte, 512)
	n, err := io.ReadFull(parte, inizio)
	if err != nil && err != io.ErrUnexpectedEOF {
		if err == io.EOF {
			return nil, errRifiutato // vuoto
		}
		return nil, err
	}
	inizio = inizio[:n]
	if riconosci(inizio) != tipo {
		return nil, errTipo
	}
	if err := os.MkdirAll(p.Arrivi, 0o700); err != nil {
		return nil, err
	}
	f := &arrivo{file: filepath.Join(p.Arrivi, casuale(12)+est), nome: nome}
	out, err := os.OpenFile(f.file, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	h := sha1.New()
	f.byte, err = io.CopyBuffer(io.MultiWriter(out, h), io.MultiReader(bytes.NewReader(inizio), parte), make([]byte, 256<<10))
	if e := out.Close(); err == nil {
		err = e
	}
	if err != nil {
		return f, err
	}
	f.sha1 = hex.EncodeToString(h.Sum(nil))
	if tipo == tipoFoto && enorme(f.file) {
		return f, errRifiutato
	}
	return f, nil
}

// nomeFoto: solo il nome, senza percorsi né caratteri strani.
func nomeFoto(s string) string {
	s = strings.ReplaceAll(s, "\\", "/")
	s = s[strings.LastIndex(s, "/")+1:]
	s = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || strings.ContainsRune(`<>:"|?*%`, c) || c == unicode.ReplacementChar {
			return '_'
		}
		return c
	}, s)
	est := filepath.Ext(s)
	base := []rune(strings.TrimSpace(strings.TrimLeft(strings.TrimSuffix(s, est), ".")))
	if len(base) > 120 {
		base = base[:120]
	}
	if len(base) == 0 {
		base = []rune("foto")
	}
	return string(base) + est
}

// enorme legge solo l'intestazione dell'immagine, dove c'è scritto quanto è grande una volta aperta.
func enorme(file string) bool {
	f, err := os.Open(file)
	if err != nil {
		return true
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	return err == nil && int64(c.Width)*int64(c.Height) > massimiPixel // HEIC e WebP Go non li legge: passano
}

// consegna passa il file a Immich con la chiave del link, che lo mette nell'album. Non si interrompe se intanto chi visita
// chiude la pagina: il file è già tutto qui.
func (p *Portale) consegna(ctx context.Context, l *LinkImmich, f *arrivo) (string, error) {
	base := p.Immich()
	if base == "" {
		return "", errVisita{http.StatusServiceUnavailable, "spenta"}
	}
	ctx, annulla := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Minute)
	defer annulla()
	select { // sull'HD si scrive un paio di file per volta
	case p.inoltri <- struct{}{}:
		defer func() { <-p.inoltri }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	in, err := os.Open(f.file)
	if err != nil {
		return "", err
	}
	defer in.Close()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	_ = m.WriteField("fileCreatedAt", f.creato.UTC().Format(time.RFC3339Nano))
	_ = m.WriteField("fileModifiedAt", f.mod.UTC().Format(time.RFC3339Nano))
	_ = m.WriteField("isFavorite", "false")
	if _, err := m.CreateFormFile("assetData", f.nome); err != nil {
		return "", err
	}
	prima := b.Len()
	_ = m.Close()
	testa, coda := b.Bytes()[:prima], b.Bytes()[prima:]
	indirizzo := base + "/api/assets?" + url.Values{"key": {l.chiaveIndirizzo()}}.Encode()
	req, err := http.NewRequestWithContext(ctx, "POST", indirizzo, io.MultiReader(bytes.NewReader(testa), in, bytes.NewReader(coda)))
	if err != nil {
		return "", err
	}
	req.ContentLength = int64(len(testa)) + f.byte + int64(len(coda))
	req.Header.Set("Content-Type", m.FormDataContentType())
	req.Header.Set("User-Agent", "cloud-gallery")
	r, err := p.cliente.Do(req)
	if err != nil {
		return "", err
	}
	defer r.Body.Close()
	testo, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
	var v struct{ ID string }
	if r.StatusCode >= 300 || json.Unmarshal(testo, &v) != nil || !reUUID.MatchString(v.ID) {
		avvisof("Immich ha rifiutato un file arrivato da un link: %d %s", r.StatusCode, strings.TrimSpace(string(testo[:min(len(testo), 300)])))
		if r.StatusCode >= 500 {
			return "", fmt.Errorf("Immich ha risposto %d", r.StatusCode)
		}
		return "", errRifiutato
	}
	return v.ID, nil
}
