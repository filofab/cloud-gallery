package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Un Immich finto che risponde a tutto e annota ciò che gli arriva: se qualcosa di vietato passa, si vede.
type immichFinto struct {
	mu       sync.Mutex
	arrivate []*http.Request
	corpi    []string
	risposta func(w http.ResponseWriter, r *http.Request, corpo string) bool
}

func (f *immichFinto) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	f.arrivate, f.corpi = append(f.arrivate, r), append(f.corpi, string(b))
	f.mu.Unlock()
	if f.risposta != nil && f.risposta(w, r, string(b)) {
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Segreto", "interno")
	http.SetCookie(w, &http.Cookie{Name: "immich_access_token", Value: "mai"})
	_, _ = io.WriteString(w, `{"ok":true,"originalPath":"/mnt/archivi/disco/Nome Cognome/a.jpg","password":"segreta","people":[{"name":"X"}],"assets":[{"originalPath":"/data/x","tags":[1],"ownerId":"u"}]}`)
}

func (f *immichFinto) ultima(t *testing.T) (*http.Request, string) {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.arrivate) == 0 {
		t.Fatal("a Immich non è arrivato nulla")
	}
	return f.arrivate[len(f.arrivate)-1], f.corpi[len(f.corpi)-1]
}

func (f *immichFinto) quante() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.arrivate)
}

const (
	albumProva = "0447fca6-1211-4f15-96f6-0ce77c26286f"
	fotoProva  = "9ba52aa3-0e37-4832-abae-be80d3a3657b"
	nomeProva  = "galleria.prova.ts.net"
)

func chiaveProva(n byte) string { return hex.EncodeToString(bytes.Repeat([]byte{n}, 50)) }
func inIndirizzo(n byte) string {
	return base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{n}, 50))
}

type bancoLink struct {
	t       *testing.T
	immich  *immichFinto
	p       *Portale
	uso     map[string]*UsoLink
	nascosa map[string]string
	pieno   error
	usati   int64
	acceso  bool
}

func nuovoPortale(t *testing.T) *bancoLink {
	b := &bancoLink{t: t, immich: &immichFinto{}, uso: map[string]*UsoLink{}, nascosa: map[string]string{}, acceso: true}
	srv := httptest.NewServer(b.immich)
	t.Cleanup(srv.Close)
	link := []LinkImmich{
		{ID: "normale", Chiave: chiaveProva(1), Album: albumProva, Carica: true, Scarica: true, Dati: true},
		{ID: "password", Chiave: chiaveProva(2), Album: albumProva, Carica: true, Scarica: true, Dati: true, Gettone: "abc+/="},
		{ID: "nome", Chiave: chiaveProva(3), Slug: "natale è qui", Album: albumProva, Scarica: true, Dati: true},
		{ID: "chiuso", Chiave: chiaveProva(4), Slug: "segreto", Album: albumProva, Scarica: true},
		{ID: "scaduto", Chiave: chiaveProva(5), Album: albumProva, Scadenza: time.Now().Add(-time.Minute)},
		{ID: "guarda", Chiave: chiaveProva(6), Album: albumProva},
		{ID: "singole", Chiave: chiaveProva(7), Singole: true, Scarica: true, Dati: true},
	}
	var mu sync.Mutex
	b.p = (&Portale{
		Nome: func() string { return nomeProva },
		Immich: func() string {
			if b.acceso {
				return srv.URL
			}
			return ""
		},
		Elenco:  func(context.Context) ([]LinkImmich, error) { return link, nil },
		Aperto:  func(id string) bool { return id != "chiuso" },
		Prenota: func(int64) (func(int64), error) { return func(n int64) { b.usati += n }, b.pieno },
		GiaMia:  func(_ context.Context, _ *LinkImmich, sha1 string) (string, error) { return b.nascosa[sha1], nil },
		Segna: func(id string, f func(*UsoLink)) {
			mu.Lock()
			defer mu.Unlock()
			if b.uso[id] == nil {
				b.uso[id] = &UsoLink{}
			}
			f(b.uso[id])
		},
		Arrivi: t.TempDir(),
		Prova:  "codicediprova",
	}).prepara()
	return b
}

// chiedi manda una richiesta al portale vero, attraverso una vera connessione.
func (b *bancoLink) chiedi(metodo, percorso string, corpo io.Reader, cambia ...func(*http.Request)) (*http.Response, string) {
	b.t.Helper()
	srv := httptest.NewServer(b.p)
	defer srv.Close()
	req, err := http.NewRequest(metodo, srv.URL+percorso, corpo)
	if err != nil {
		b.t.Fatal(err)
	}
	req.Host = nomeProva
	req.Header.Set("User-Agent", "Mozilla/5.0")
	req.Header.Set("Accept-Language", "it-IT,it;q=0.9")
	for _, f := range cambia {
		f(req)
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Do(req)
	if err != nil {
		b.t.Fatalf("%s %s: %v", metodo, percorso, err)
	}
	defer r.Body.Close()
	testo, _ := io.ReadAll(r.Body)
	return r, string(testo)
}

func TestPortaleChiudeTuttoIlResto(t *testing.T) {
	b := nuovoPortale(t)
	k := "key=" + inIndirizzo(1)
	vietate := []struct{ metodo, percorso string }{
		{"GET", "/"}, {"GET", "/auth/login"}, {"GET", "/photos"}, {"GET", "/admin"}, {"GET", "/api"}, {"GET", "/api/"},
		{"POST", "/api/auth/login"}, {"POST", "/api/auth/login?" + k}, {"GET", "/api/users/me?" + k}, {"GET", "/api/users?" + k},
		{"POST", "/api/search/metadata?" + k}, {"GET", "/api/shared-links?" + k}, {"GET", "/api/server/about?" + k}, {"GET", "/api/config"},
		{"GET", "/api/albums?" + k}, {"GET", "/api/albums/11111111-1211-4f15-96f6-0ce77c26286f?" + k}, {"GET", "/api/people?" + k},
		{"DELETE", "/api/assets/" + fotoProva + "?" + k}, {"PUT", "/api/assets/" + fotoProva + "?" + k}, {"PUT", "/api/assets/" + fotoProva + "/original?" + k},
		{"POST", "/api/assets/bulk-upload-check?" + k}, {"GET", "/api/socket.io/?EIO=4&" + k}, {"GET", "/api/timeline/buckets?" + k},
		{"GET", "/api/timeline/buckets?" + k + "&userId=" + albumProva}, {"GET", "/api/timeline/buckets?" + k + "&albumId=11111111-1211-4f15-96f6-0ce77c26286f"},
		{"GET", "/api/timeline/buckets?" + k + "&albumId=" + albumProva + "&albumId=11111111-1211-4f15-96f6-0ce77c26286f"},
		{"GET", "/api/assets/../users/me?" + k}, {"GET", "//api/users/me?" + k}, {"GET", "/api/assets/%2e%2e/users/me?" + k}, {"GET", "/api/assets%2f" + fotoProva + "?" + k},
		{"GET", "/_app/immutable/../../api/users/me"}, {"GET", "/_app/immutable/..%2f..%2fapi/users/me"}, {"GET", "/_app/immutable/%5c..%5cx.js"}, {"GET", "/_app/env.js"},
		{"GET", "/index.html"}, {"GET", "/manifest.json"}, {"GET", "/share/"}, {"GET", "/share/corta"}, {"GET", "/share/" + inIndirizzo(1) + "/altro"}, {"POST", "/share/" + inIndirizzo(1)},
		{"GET", "/s/inventato"}, {"GET", "/.ingresso/"}, {"GET", "/.ingresso/sbagliato"}, {"OPTIONS", "/api/shared-links/me?" + k}, {"GET", "/api/shared-links/login?" + k},
		{"GET", "/api/shared-links/me"}, {"GET", "/api/shared-links/me?" + k + "&" + k}, {"GET", "/api/shared-links/me?" + k + "&slug=segreto"}, {"GET", "/api/shared-links/me?key="},
		{"GET", "/api/assets/" + fotoProva}, {"GET", "/api/assets/" + fotoProva + "/thumbnail"}, {"GET", "/api/assets/" + fotoProva + "/video/stream/main.m3u8?" + k},
	}
	for _, v := range vietate {
		r, _ := b.chiedi(v.metodo, v.percorso, nil)
		if r.StatusCode != 404 {
			t.Errorf("%s %s: risponde %d, doveva essere 404", v.metodo, v.percorso, r.StatusCode)
		}
	}
	if n := b.immich.quante(); n != 0 {
		r, _ := b.immich.ultima(t)
		t.Fatalf("a Immich sono arrivate %d richieste vietate, l'ultima: %s %s", n, r.Method, r.URL)
	}
	for _, nome := range []string{"127.0.0.1:2285", "localhost", "msi.prova.ts.net", nomeProva + ".evil.com", ""} {
		r, _ := b.chiedi("GET", "/share/"+inIndirizzo(1), nil, func(r *http.Request) { r.Host = nome })
		if nome != "" && r.StatusCode != 404 {
			t.Errorf("risponde anche al nome %q (%d)", nome, r.StatusCode)
		}
	}
}

func TestPortaleRiscriveLeRichieste(t *testing.T) {
	b := nuovoPortale(t)
	furbo := func(r *http.Request) {
		for _, h := range []string{"Authorization", "X-Api-Key", "X-Immich-User-Token", "X-Immich-Session-Token", "X-Immich-Share-Key", "X-Immich-Share-Slug", "X-Immich-Checksum", "X-Forwarded-Host", "Origin", "Referer"} {
			r.Header.Set(h, "rubato")
		}
		r.Header.Set("Cookie", "immich_access_token=rubato; immich_auth_type=password; immich_is_authenticated=true")
		r.Header.Set("Range", "bytes=0-99")
	}
	casi := map[string]string{
		"/api/assets/" + fotoProva + "/thumbnail?size=preview&edited=true&c=aB%2B1&apiKey=x&sessionKey=y&slug=&key=" + inIndirizzo(1):                                             "c=aB%2B1&edited=true&key=" + inIndirizzo(1) + "&size=preview",
		"/api/assets/" + fotoProva + "/thumbnail?size=original&key=" + inIndirizzo(1):                                                                                             "key=" + inIndirizzo(1),
		"/api/timeline/bucket?albumId=" + albumProva + "&order=desc&timeBucket=2026-12-01T00:00:00.000Z&visibility=locked&isTrashed=true&withPartners=true&key=" + inIndirizzo(1): "albumId=" + albumProva + "&key=" + inIndirizzo(1) + "&order=desc&timeBucket=2026-12-01T00%3A00%3A00.000Z",
		"/api/assets/" + fotoProva + "/original?key=" + inIndirizzo(1):                                                                                                            "key=" + inIndirizzo(1),
		"/api/assets/" + fotoProva + "?key=" + chiaveProva(1):                                                                                                                     "key=" + inIndirizzo(1), // la chiave scritta nell'altro modo
		"/api/assets/" + fotoProva + "?slug=natale%20%C3%A8%20qui":                                                                                                                "key=" + inIndirizzo(3), // il nome diventa sempre la chiave
	}
	for p, attesi := range casi {
		if strings.Contains(p, "slug=&") { // parametro vuoto in più: rifiutata del tutto
			prima := b.immich.quante()
			if r, _ := b.chiedi("GET", p, nil, furbo); r.StatusCode != 404 || b.immich.quante() != prima {
				t.Errorf("chiave e nome insieme: doveva rifiutare")
			}
			p = strings.Replace(p, "slug=&", "", 1)
		}
		r, _ := b.chiedi("GET", p, nil, furbo)
		if r.StatusCode != 200 {
			t.Errorf("%s: %d", p, r.StatusCode)
			continue
		}
		in, _ := b.immich.ultima(t)
		if in.URL.RawQuery != attesi {
			t.Errorf("%s\n arrivano a Immich %q\n attesi          %q", p, in.URL.RawQuery, attesi)
		}
		for h, v := range in.Header {
			if strings.Contains(strings.Join(v, " "), "rubato") {
				t.Errorf("%s: a Immich arriva %s", p, h)
			}
		}
		if r.Header.Get("X-Segreto") != "" || strings.Contains(strings.Join(r.Header.Values("Set-Cookie"), " "), "access_token") {
			t.Errorf("%s: a chi visita arrivano intestazioni interne", p)
		}
		if !strings.Contains(r.Header.Get("X-Robots-Tag"), "noindex") {
			t.Errorf("%s: i motori di ricerca potrebbero registrarla", p)
		}
	}
}

func TestPortalePassword(t *testing.T) {
	b := nuovoPortale(t)
	k := "?key=" + inIndirizzo(2)
	con := func(v string) func(*http.Request) {
		return func(r *http.Request) { r.Header.Set("Cookie", cookieLink+"="+url.PathEscape(v)) }
	}
	protette := []string{"/api/albums/" + albumProva + k, "/api/timeline/buckets" + k + "&albumId=" + albumProva, "/api/assets/" + fotoProva + k,
		"/api/assets/" + fotoProva + "/thumbnail" + k, "/api/assets/" + fotoProva + "/original" + k, "/api/assets/" + fotoProva + "/video/playback" + k}
	for _, p := range protette {
		for _, falsa := range []string{"", "sbagliata", "abc", "abc+/=x"} {
			if r, _ := b.chiedi("GET", p, nil, con(falsa)); r.StatusCode != 401 {
				t.Errorf("%s con password %q: %d", p, falsa, r.StatusCode)
			}
		}
	}
	for _, p := range []string{"/api/download/info", "/api/download/archive", "/api/assets"} {
		if r, _ := b.chiedi("POST", p+k, strings.NewReader("{}")); r.StatusCode != 401 {
			t.Errorf("%s senza password: %d", p, r.StatusCode)
		}
	}
	if n := b.immich.quante(); n != 0 {
		t.Fatalf("senza password a Immich sono arrivate %d richieste", n)
	}
	for _, p := range protette {
		if r, _ := b.chiedi("GET", p, nil, con("altro,abc+/=")); r.StatusCode != 200 {
			t.Errorf("%s con la password giusta: %d", p, r.StatusCode)
		}
		if in, _ := b.immich.ultima(t); in.Header.Get("Cookie") != "" {
			t.Errorf("%s: il cookie non serve a Immich", p)
		}
	}

	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, corpo string) bool {
		if r.URL.Path != "/api/shared-links/login" {
			return false
		}
		if corpo != `{"password":"giusta"}` {
			w.WriteHeader(401)
			return true
		}
		http.SetCookie(w, &http.Cookie{Name: cookieLink, Value: "abc", Path: "/"})
		w.WriteHeader(201)
		_, _ = io.WriteString(w, `{"password":"giusta","album":{"albumName":"A","albumUsers":[{"user":{"email":"x"}}]}}`)
		return true
	}
	r, testo := b.chiedi("POST", "/api/shared-links/login"+k, strings.NewReader(`{"password":"giusta","altro":1}`))
	if c := r.Header.Get("Set-Cookie"); r.StatusCode != 201 || !strings.Contains(c, "Secure") || !strings.Contains(c, "HttpOnly") || strings.Contains(testo, "giusta") || strings.Contains(testo, "email") {
		t.Errorf("accesso al link: %d %q %q", r.StatusCode, c, testo)
	}
	prima, codici := b.immich.quante(), map[int]int{}
	for i := 0; i < 15; i++ {
		r, _ := b.chiedi("POST", "/api/shared-links/login"+k, strings.NewReader(`{"password":"provo"}`))
		codici[r.StatusCode]++
	}
	if codici[401] != 10 || codici[429] != 5 || b.immich.quante()-prima != 10 {
		t.Errorf("tentativi di password: %v", codici)
	}
	if r, _ := b.chiedi("POST", "/api/shared-links/login"+k, strings.NewReader(`{"password":"giusta"}`), func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.9") }); r.StatusCode != 201 {
		t.Errorf("un altro visitatore resta fuori: %d", r.StatusCode)
	}
}

func TestPortaleNonDiceSeUnLinkEsiste(t *testing.T) {
	b := nuovoPortale(t)
	var prima string
	for i, p := range []string{"/share/" + inIndirizzo(9), "/share/" + inIndirizzo(4), "/share/" + inIndirizzo(5), "/s/segreto", "/s/inventato", "/share/%C3%A8", "/"} {
		r, testo := b.chiedi("GET", p, nil)
		if r.StatusCode != 404 || !strings.Contains(testo, "non è attivo") {
			t.Errorf("%s: %d", p, r.StatusCode)
		}
		if i > 0 && testo != prima {
			t.Errorf("%s: la risposta è diversa dalle altre", p)
		}
		prima = testo
	}
	if b.immich.quante() != 0 {
		t.Error("i link chiusi non devono arrivare a Immich")
	}
	b.acceso = false
	b.p.dimenticaElenco()
	if r, testo := b.chiedi("GET", "/share/"+inIndirizzo(1), nil, func(r *http.Request) { r.Header.Set("Accept-Language", "de-DE") }); r.StatusCode != 503 || !strings.Contains(testo, "offline") {
		t.Errorf("a galleria spenta: %d %s", r.StatusCode, testo)
	}
	b.acceso = true
	codici := map[int]int{}
	for i := 0; i < 40; i++ { // chi prova nomi a caso viene fermato
		r, _ := b.chiedi("GET", "/s/provo"+itoa(i), nil, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.7") })
		codici[r.StatusCode]++
	}
	if codici[404] != massimoIgnoti || codici[429] != 40-massimoIgnoti {
		t.Errorf("nomi provati a caso: %v", codici)
	}
}

func TestPortalePagineEVisite(t *testing.T) {
	b := nuovoPortale(t)
	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html>album</html>")
		return true
	}
	for _, p := range []string{"/s/natale%20%C3%A8%20qui", "/s/natale%20%C3%A8%20qui/photos/" + fotoProva, "/share/" + inIndirizzo(3) + "/"} {
		r, testo := b.chiedi("GET", p, nil)
		in, _ := b.immich.ultima(t)
		if r.StatusCode != 200 || !strings.Contains(testo, "album") || in.URL.String() != "/share/"+inIndirizzo(3) || in.Header.Get("Accept") != "text/html" {
			t.Errorf("%s: %d, a Immich %s", p, r.StatusCode, in.URL)
		}
	}
	b.chiedi("GET", "/share/"+inIndirizzo(3), nil, func(r *http.Request) { r.Header.Set("User-Agent", "WhatsApp/2.23") })
	b.chiedi("GET", "/share/"+inIndirizzo(3), nil, func(r *http.Request) { r.Header.Set("X-Forwarded-For", "203.0.113.5") })
	if v := b.uso["nome"].Visite; v != 2 {
		t.Errorf("visite contate: %d, attese 2", v)
	}
	if r, testo := b.chiedi("GET", "/.ingresso/codicediprova", nil); r.StatusCode != 200 || testo != "codicediprova" {
		t.Error("la prova da internet non risponde")
	}
	if r, _ := b.chiedi("GET", "/_app/immutable/chunks/Ceti1iEo.js", nil); r.StatusCode != 200 {
		t.Error("i file della pagina devono passare")
	}
}

func TestPortaleRipulisce(t *testing.T) {
	b := nuovoPortale(t)
	_, testo := b.chiedi("GET", "/api/shared-links/me?key="+inIndirizzo(1), nil)
	for _, no := range []string{"Cognome", "/data/", "segreta", `"name"`} {
		if strings.Contains(testo, no) {
			t.Errorf("a chi visita arriva %q: %s", no, testo)
		}
	}
	if !strings.Contains(testo, `"ownerId":"u"`) {
		t.Error("il codice del proprietario serve alla pagina")
	}
	if _, testo := b.chiedi("GET", "/api/albums/"+albumProva+"/map-markers?key="+inIndirizzo(6), nil); strings.TrimSpace(testo) != "[]" {
		t.Errorf("la mappa va nascosta se il link non mostra i dati: %s", testo)
	}
	_, testo = b.chiedi("GET", "/api/server/media-types", nil)
	if strings.Contains(testo, ".svg") || !strings.Contains(testo, ".heic") {
		t.Errorf("tipi di file: %s", testo)
	}
}

func TestPortaleScarica(t *testing.T) {
	b := nuovoPortale(t)
	modulo := func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }
	r, _ := b.chiedi("POST", "/api/download/archive?key="+inIndirizzo(1), strings.NewReader("assetIds="+fotoProva+","+albumProva+"&archiveName=Festa&edited=true"), modulo)
	in, corpo := b.immich.ultima(t)
	if r.StatusCode != 200 || corpo != `{"assetIds":["`+fotoProva+`","`+albumProva+`"],"archiveName":"Festa","edited":true}` || in.Header.Get("Content-Type") != "application/json" {
		t.Errorf("archivio: %d %s", r.StatusCode, corpo)
	}
	if u := b.uso["normale"]; u == nil || u.Scaricati != 2 || u.ByteScaricati == 0 {
		t.Errorf("conti degli scaricamenti: %+v", u)
	}
	b.chiedi("POST", "/api/download/info?key="+inIndirizzo(1), strings.NewReader(`{"albumId":"`+albumProva+`","userId":"`+albumProva+`"}`))
	if _, corpo := b.immich.ultima(t); corpo != `{"albumId":"`+albumProva+`"}` {
		t.Errorf("informazioni: %s", corpo)
	}
	prima := b.immich.quante()
	for corpo, atteso := range map[string]int{"assetIds=" + fotoProva + ",../x": 400, "assetIds=": 400, "": 400} {
		if r, _ := b.chiedi("POST", "/api/download/archive?key="+inIndirizzo(1), strings.NewReader(corpo), modulo); r.StatusCode != atteso {
			t.Errorf("%q: %d", corpo, r.StatusCode)
		}
	}
	if r, _ := b.chiedi("POST", "/api/download/info?key="+inIndirizzo(1), strings.NewReader(`{"albumId":"11111111-1211-4f15-96f6-0ce77c26286f"}`)); r.StatusCode != 400 {
		t.Errorf("un altro album: %d", r.StatusCode)
	}
	for _, p := range []string{"/api/download/info", "/api/download/archive"} {
		if r, _ := b.chiedi("POST", p+"?key="+inIndirizzo(6), strings.NewReader(`{"albumId":"`+albumProva+`"}`)); r.StatusCode != 403 {
			t.Errorf("%s con un link solo da guardare: %d", p, r.StatusCode)
		}
	}
	if r, _ := b.chiedi("GET", "/api/assets/"+fotoProva+"/original?key="+inIndirizzo(6), nil); r.StatusCode != 403 {
		t.Errorf("originale con un link solo da guardare: %d", r.StatusCode)
	}
	if b.immich.quante() != prima {
		t.Error("richieste non valide arrivate a Immich")
	}
}

func TestPortaleRinviiEMiniature(t *testing.T) {
	b := nuovoPortale(t)
	dove := "original?key=" + inIndirizzo(1) + "&edited=true"
	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		w.Header().Set("Location", dove)
		w.WriteHeader(302)
		return true
	}
	p := "/api/assets/" + fotoProva + "/thumbnail?size=fullsize&key=" + inIndirizzo(1)
	if r, _ := b.chiedi("GET", p, nil); r.StatusCode != 302 || r.Header.Get("Location") != dove {
		t.Errorf("rinvio all'originale: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	dove = "https://altrove.example/x"
	if r, _ := b.chiedi("GET", p, nil); r.StatusCode != 404 || r.Header.Get("Location") != "" {
		t.Errorf("rinvio fuori: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	volte := 0
	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		volte++
		if volte < 3 {
			w.WriteHeader(404)
		} else {
			_, _ = io.WriteString(w, "miniatura")
		}
		return true
	}
	if r, _ := b.chiedi("GET", p, nil); r.StatusCode != 404 || volte != 1 {
		t.Errorf("una foto vecchia senza miniatura: %d dopo %d richieste", r.StatusCode, volte)
	}
	volte = 0
	b.p.recenti[fotoProva] = time.Now()
	if r, testo := b.chiedi("GET", p, nil); r.StatusCode != 200 || testo != "miniatura" || volte != 3 {
		t.Errorf("foto appena caricata: %d dopo %d richieste", r.StatusCode, volte)
	}
}

// ---------- caricamenti ----------

func fotoJPEG(t *testing.T, lato int) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, lato, lato)), nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func modulo(t *testing.T, nome string, dati []byte, campi map[string]string) (io.Reader, func(*http.Request)) {
	t.Helper()
	var b bytes.Buffer
	m := multipart.NewWriter(&b)
	for k, v := range campi {
		_ = m.WriteField(k, v)
	}
	f, _ := m.CreateFormFile("assetData", nome)
	_, _ = f.Write(dati)
	_ = m.Close()
	return bytes.NewReader(b.Bytes()), func(r *http.Request) {
		r.Header.Set("Content-Type", m.FormDataContentType())
		r.Header.Set("X-Immich-Checksum", "rubato")
	}
}

func TestPortaleCarica(t *testing.T) {
	b := nuovoPortale(t)
	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, _ string) bool {
		_, _ = io.WriteString(w, `{"id":"`+fotoProva+`","status":"duplicate"}`) // Immich dice che c'era già
		return true
	}
	dati := fotoJPEG(t, 64)
	corpo, tipo := modulo(t, `../../C:\x\festa "1".JPG`, dati, map[string]string{"fileCreatedAt": "2026-12-25T10:00:00.000Z", "visibility": "hidden", "isFavorite": "true",
		"livePhotoVideoId": fotoProva, "metadata": "[]", "filename": "altro.svg", "duration": "1"})
	r, testo := b.chiedi("POST", "/api/assets?key="+inIndirizzo(1), corpo, tipo)
	if r.StatusCode != 201 || strings.TrimSpace(testo) != `{"id":"`+fotoProva+`","status":"created"}` {
		t.Fatalf("caricamento: %d %s", r.StatusCode, testo)
	}
	in, arrivato := b.immich.ultima(t)
	if in.URL.RawQuery != "key="+inIndirizzo(1) || in.Header.Get("X-Immich-Checksum") != "" {
		t.Errorf("a Immich: %s, impronta %q", in.URL, in.Header.Get("X-Immich-Checksum"))
	}
	m := multipart.NewReader(strings.NewReader(arrivato), strings.TrimPrefix(in.Header.Get("Content-Type"), "multipart/form-data; boundary="))
	campi := map[string]string{}
	for {
		p, err := m.NextPart()
		if err != nil {
			break
		}
		v, _ := io.ReadAll(p)
		if p.FormName() == "assetData" {
			if !bytes.Equal(v, dati) || p.FileName() != "festa _1_.JPG" {
				t.Errorf("file arrivato: %q, %d byte", p.FileName(), len(v))
			}
			continue
		}
		campi[p.FormName()] = string(v)
	}
	if len(campi) != 3 || campi["isFavorite"] != "false" || campi["fileCreatedAt"] != "2026-12-25T10:00:00Z" {
		t.Errorf("campi arrivati a Immich: %v", campi)
	}
	if u := b.uso["normale"]; u.Caricati != 1 || u.ByteCaricati != int64(len(dati)) || b.usati != int64(len(dati)) {
		t.Errorf("conti: %+v, usati %d", u, b.usati)
	}
	if voci, _ := os.ReadDir(b.p.Arrivi); len(voci) != 0 {
		t.Error("il file appoggiato sul PC va tolto")
	}
	if time.Since(b.p.recenti[fotoProva]) > time.Minute {
		t.Error("la foto appena arrivata va ricordata, per aspettare la sua miniatura")
	}
}

func TestPortaleRifiutaCaricamenti(t *testing.T) {
	b := nuovoPortale(t)
	buona := fotoJPEG(t, 32)
	b.nascosa[improntaSHA1(buona)] = "nascosta"
	var grande bytes.Buffer // un PNG piccolo che dice di essere enorme
	_ = png.Encode(&grande, image.NewRGBA(image.Rect(0, 0, 1, 1)))
	g := grande.Bytes()
	copy(g[16:24], []byte{0, 0, 0xff, 0xff, 0, 0, 0xff, 0xff})
	corretto(g)
	casi := []struct {
		che, nome string
		dati      []byte
		link      byte
		codice    int
	}{
		{"foto protetta della persona", "a.jpg", buona, 1, 400},
		{"SVG", "a.svg", []byte("<svg/>"), 1, 415},
		{"pagina travestita da foto", "a.jpg", []byte("<html><script>alert(1)</script></html>"), 1, 415},
		{"programma", "a.exe", []byte("MZ...."), 1, 415},
		{"video travestito da foto", "a.jpg", []byte("\x00\x00\x00\x18ftypmp42aaaaaaaa"), 1, 415},
		{"nome senza tipo", "foto", buona, 1, 415},
		{"vuoto", "a.jpg", nil, 1, 400},
		{"immagine enorme", "a.png", g, 1, 400},
		{"link senza caricamenti", "a.jpg", fotoJPEG(t, 16), 3, 403},
	}
	for _, c := range casi {
		corpo, tipo := modulo(t, c.nome, c.dati, nil)
		if r, testo := b.chiedi("POST", "/api/assets?key="+inIndirizzo(c.link), corpo, tipo); r.StatusCode != c.codice {
			t.Errorf("%s: %d invece di %d (%s)", c.che, r.StatusCode, c.codice, strings.TrimSpace(testo))
		}
	}
	for _, e := range []errVisita{errLimite, errPosto} {
		b.pieno = e
		corpo, tipo := modulo(t, "a.jpg", fotoJPEG(t, 20), nil)
		r, testo := b.chiedi("POST", "/api/assets?key="+inIndirizzo(1), corpo, tipo)
		var v struct{ Message string }
		if _ = json.Unmarshal([]byte(testo), &v); r.StatusCode != e.codice || v.Message != frasiVisita[e.quale][0] {
			t.Errorf("%s: %d %s", e.quale, r.StatusCode, testo)
		}
	}
	b.pieno = nil
	if b.immich.quante() != 0 {
		t.Error("a Immich non doveva arrivare nulla")
	}
	b.immich.risposta = func(w http.ResponseWriter, r *http.Request, _ string) bool { w.WriteHeader(400); return true }
	corpo, tipo := modulo(t, "a.jpg", fotoJPEG(t, 24), nil)
	if r, _ := b.chiedi("POST", "/api/assets?key="+inIndirizzo(1), corpo, tipo); r.StatusCode != 400 || b.usati != 0 {
		t.Errorf("rifiutata da Immich: %d, usati %d", r.StatusCode, b.usati)
	}
	if voci, _ := os.ReadDir(b.p.Arrivi); len(voci) != 0 {
		t.Error("i file rifiutati vanno tolti dal PC")
	}
}

func TestRiconosci(t *testing.T) {
	for inizio, tipo := range map[string]string{"\x00\x00\x00\x24ftypheic": tipoFoto, "\x00\x00\x00\x14ftypqt  ": tipoVideo, "\x00\x00\x00\x08wide": tipoVideo, "RIFF1234WEBPVP8 ": tipoFoto,
		"RIFF1234WAVE": "", "GIF89a": tipoFoto, "\x1a\x45\xdf\xa3": tipoVideo, "PK\x03\x04": "", "": "", "%PDF-1.7": ""} {
		if r := riconosci([]byte(inizio)); r != tipo {
			t.Errorf("%q: %q invece di %q", inizio, r, tipo)
		}
	}
	for da, a := range map[string]string{"IMG_1.HEIC": "IMG_1.HEIC", `C:\foto\a.jpg`: "a.jpg", "..": "foto.", ".jpg": "foto.jpg", "a\x00b\n.mov": "a_b_.mov", "estate è.jpg": "estate è.jpg", strings.Repeat("x", 300) + ".png": strings.Repeat("x", 120) + ".png"} {
		if r := nomeFoto(da); r != a {
			t.Errorf("%q diventa %q invece di %q", da, r, a)
		}
	}
}
