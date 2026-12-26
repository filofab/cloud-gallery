package main

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config sta sull'HD (_cloud-gallery/config.json) e viaggia con il disco. Nessun segreto qui.
type Config struct {
	Versione     int               `json:"versione"`
	NomeDisco    string            `json:"nome_disco"`
	Seriale      string            `json:"seriale_volume"`
	Immich       string            `json:"versione_immich"`
	Destinazione string            `json:"destinazione"`     // relativa alla radice dell'HD, di solito "immich"
	Escluse      []string          `json:"cartelle_escluse"` // relative alla radice, con * e ?
	Porta        int               `json:"porta"`
	NomeInRete   string            `json:"nome_in_rete"` // diventa <nome>.local
	Video        string            `json:"video"`        // "no": i video li legge un'altra macchina
	Impostazioni map[string]string `json:"impostazioni_immich"`
	// Nomi di Docker di questo HD: due HD sullo stesso PC hanno database separati.
	Progetto string `json:"progetto"`
	Prefisso string `json:"prefisso_contenitori"`
	Raccolta string `json:"raccolta,omitempty"` // id della raccolta di Immich che legge l'HD
	Galleria string `json:"galleria,omitempty"` // uguale su tutti gli HD della stessa galleria
	Soglia   int64  `json:"soglia,omitempty"`   // spazio da lasciare libero prima di passare al prossimo HD
}

// Segreti sta sull'HD in un file a parte: chi ha l'HD ha già le foto, ma non va mai su GitHub né in chat.
type Segreti struct {
	DBPassword string `json:"db_password"`
	ChiaveAPI  string `json:"chiave_api,omitempty"`
}

// Macchina: un file per PC in _cloud-gallery/macchine, con le scelte fatte su quel PC.
type Macchina struct {
	ID              string     `json:"id"`
	Nome            string     `json:"nome"`
	Sistema         string     `json:"sistema"`
	Reti            []ReteNota `json:"reti,omitempty"`
	ReteCasa        string     `json:"rete_casa,omitempty"` // fino al 24/12/2026 la rete era una sola: sistemaReti la porta in Reti
	Interfaccia     string     `json:"interfaccia,omitempty"`
	AvvioAutomatico bool       `json:"avvio_automatico"`
	Volti           string     `json:"volti,omitempty"` // "cuda", "cpu", "no"
	PrimoUso        time.Time  `json:"primo_uso"`
	UltimoUso       time.Time  `json:"ultimo_uso"`
	Passi           []string   `json:"passi_fatti,omitempty"`
}

// ReteNota: una rete autorizzata su questo PC. Qui c'è la scelta della persona; ad aprire la porta è Windows,
// che la tiene aperta solo sulle reti private.
type ReteNota struct {
	Nome string    `json:"nome"`
	Dal  time.Time `json:"dal"`
}

func (m *Macchina) conosceRete(nome string) bool {
	for _, r := range m.Reti {
		if strings.EqualFold(r.Nome, nome) {
			return true
		}
	}
	return false
}

func (m *Macchina) aggiungiRete(nome string, dal time.Time) {
	if nome != "" && !m.conosceRete(nome) {
		m.Reti = append(m.Reti, ReteNota{Nome: nome, Dal: dal})
	}
}

// sistemaReti porta nella lista l'unica rete che si poteva scegliere nelle prime versioni.
func (m *Macchina) sistemaReti() {
	m.aggiungiRete(m.ReteCasa, m.PrimoUso)
	m.ReteCasa, m.Interfaccia = "", ""
}

// StatoDB descrive l'ultima copia del database sull'HD (_cloud-gallery/stato/database.json).
type StatoDB struct {
	Generazione int       `json:"generazione"`
	File        string    `json:"file"`
	PC          string    `json:"pc"`
	NomePC      string    `json:"nome_pc"`
	Ora         time.Time `json:"ora"`
	Byte        int64     `json:"byte"`
	SHA256      string    `json:"sha256"`
	Impronta    Impronta  `json:"impronta"`
	Motivo      string    `json:"motivo"`
}

// StatoLocale resta sul PC: quale copia del database ha il PC e cosa è cambiato dopo.
type StatoLocale struct {
	Seriale         string    `json:"seriale_volume"`
	Radice          string    `json:"ultima_radice"`
	Generazione     int       `json:"generazione_db"`
	DiscoDB         string    `json:"disco_del_database"` // l'ultimo HD usato con il database di questo PC
	GalleriaDB      string    `json:"galleria_del_database,omitempty"`
	Impronta        Impronta  `json:"impronta_copia"`
	OraCopia        time.Time `json:"ora_copia"`
	CopieOggi       int       `json:"copie_oggi"`
	GiornoCopie     string    `json:"giorno_copie"`
	AnteprimeFino   time.Time `json:"anteprime_fino"`
	UltimaAnteprima string    `json:"ultima_anteprima,omitempty"` // l'ultimo anteprime-*.tar dell'HD che questo PC ha già
	FermatoAMano    bool      `json:"fermato_a_mano"`
	Staccato        bool      `json:"staccato_in_sicurezza"`
	Vista           string    `json:"vista,omitempty"` // come Docker vede gli HD su questo PC: "wsl" o "diretta"

	AnteprimeHD map[string]CopiaAnteprime `json:"anteprime_per_hd,omitempty"`
}

// CopiaAnteprime: fin dove arriva la copia delle anteprime su un HD. Ogni HD della galleria ha la sua.
type CopiaAnteprime struct {
	Fino   time.Time `json:"fino"`
	Ultima string    `json:"ultima,omitempty"` // l'ultimo anteprime-*.tar di quell'HD che questo PC ha già
}

// Impronta riassume il contenuto del database: se non cambia, non serve una copia nuova.
type Impronta struct {
	Foto     int    `json:"foto"`
	Video    int    `json:"video"`
	Persone  int    `json:"persone"`
	Nomi     int    `json:"persone_con_nome"`
	Album    int    `json:"album"`
	Utenti   int    `json:"utenti"`
	Ultima   string `json:"ultima_modifica"`
	Caricate int    `json:"dal_telefono"`
}

func (i Impronta) Vuota() bool { return i.Utenti == 0 && i.Foto == 0 && i.Video == 0 }

// Percorsi dell'HD e del PC.
type Percorsi struct {
	Radice string // es. D:\ oppure /media/persona/Disco
	Locale string // %LOCALAPPDATA%\CloudGallery oppure ~/.local/share/cloud-gallery
}

func (p Percorsi) CG(parti ...string) string {
	return filepath.Join(append([]string{p.Radice, "_cloud-gallery"}, parti...)...)
}

func (p Percorsi) Loc(parti ...string) string {
	return filepath.Join(append([]string{p.Locale}, parti...)...)
}

func (p Percorsi) Destinazione(c *Config) string {
	d := "immich"
	if c != nil && c.Destinazione != "" {
		d = c.Destinazione
	}
	if filepath.IsAbs(d) {
		return d
	}
	return filepath.Join(p.Radice, filepath.FromSlash(d))
}

func configPredefinita() *Config {
	return &Config{
		Versione:     1,
		Immich:       "v4.0.0",
		Destinazione: "immich",
		Porta:        2284,
		NomeInRete:   "galleria",
		Impostazioni: impostazioniImmichPredefinite(),
	}
}

// impostazioniImmichPredefinite: le regole già provate sul PC, più la protezione dell'HD.
func impostazioniImmichPredefinite() map[string]string {
	return map[string]string{
		// La lettura dei dischi la avvia il launcher: quella automatica, con il disco staccato, svuoterebbe la galleria.
		"IMMICH_CONFIG_LIBRARY_SCAN_ENABLED": "false",
		// Nessuna copia ridotta dei video: riempirebbe il PC.
		"IMMICH_CONFIG_FFMPEG_TRANSCODE": "disabled",
		// Un file alla volta dall'HD: più letture insieme paralizzano un hard disk.
		"IMMICH_CONFIG_JOB_METADATA_EXTRACTION_CONCURRENCY":  "1",
		"IMMICH_CONFIG_JOB_THUMBNAIL_GENERATION_CONCURRENCY": "1",
		// Funziona anche senza internet.
		"IMMICH_CONFIG_NEW_VERSION_CHECK_ENABLED": "false",
	}
}

func leggiJSON(percorso string, v any) error {
	b, err := os.ReadFile(percorso)
	if err != nil {
		return err
	}
	return json.Unmarshal(bytes.TrimPrefix(b, []byte("\xef\xbb\xbf")), v)
}

// scriviJSON scrive in un file temporaneo e poi lo rinomina: un file a metà non resta mai.
func scriviJSON(percorso string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	return scriviFileSicuro(percorso, append(b, '\n'))
}

func scriviFileSicuro(percorso string, dati []byte) error {
	if err := os.MkdirAll(filepath.Dir(percorso), 0o755); err != nil {
		return err
	}
	tmp := percorso + ".tmp"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := f.Write(dati); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, percorso)
}

func esiste(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func cartellaEsiste(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.IsDir()
}

func casuale(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func impronta(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func stessoPercorso(a, b string) bool {
	pa, _ := filepath.Abs(a)
	pb, _ := filepath.Abs(b)
	return strings.EqualFold(filepath.Clean(pa), filepath.Clean(pb))
}

// copiaSeDiversa copia src in dst solo se il contenuto è diverso.
func copiaSeDiversa(src, dst string) error {
	a, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	if b, err := os.ReadFile(dst); err == nil && bytes.Equal(a, b) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp := dst + ".nuovo"
	if err := os.WriteFile(tmp, a, 0o755); err != nil {
		return err
	}
	// Su Windows un programma in uso non si sovrascrive, ma si può spostare da parte.
	if esiste(dst) {
		vecchio := dst + ".vecchio"
		_ = os.Remove(vecchio)
		if err := os.Rename(dst, vecchio); err != nil {
			os.Remove(tmp)
			return err
		}
	}
	return os.Rename(tmp, dst)
}

func copiaFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst + ".tmp")
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(dst+".tmp", dst)
}

var errNessunDisco = errors.New("l'HD della galleria non è collegato")

// piuNuova confronta due versioni del tipo 2026.12.22-1530: vero se a è più recente di b.
func piuNuova(a, b string) bool {
	if a == b {
		return false
	}
	if strings.Contains(a, "sviluppo") {
		return true
	}
	if strings.Contains(b, "sviluppo") {
		return false
	}
	return a > b
}
