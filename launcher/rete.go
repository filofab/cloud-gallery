package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"golang.org/x/net/dns/dnsmessage"
	"golang.org/x/net/ipv4"
)

// ---------- reti ----------

type ReteVista struct {
	Rete
	DiTailscale bool   `json:"tailscale"`
	Autorizzata bool   `json:"autorizzata"` // scelta dalla persona, e Windows la considera privata
	Privata     bool   `json:"privata"`
	Indirizzo   string `json:"indirizzo"`
}

// reti: le reti a cui il PC è collegato adesso.
func (a *App) reti() []ReteVista {
	a.mu.Lock()
	defer a.mu.Unlock()
	return vediReti(a.retiPC, a.macchina)
}

func vediReti(reti []Rete, m *Macchina) []ReteVista {
	out := []ReteVista{}
	for _, r := range reti {
		v := ReteVista{Rete: r, DiTailscale: r.Tailscale(), Privata: r.Privata()}
		v.Autorizzata = !v.DiTailscale && v.Privata && m != nil && m.conosceRete(r.Nome)
		if len(r.IPv4) > 0 {
			v.Indirizzo = r.IPv4[0]
		}
		out = append(out, v)
	}
	return out
}

// aggiornaReti chiede al sistema a quali reti è collegato il PC: un secondo, contro i dieci dell'inventario intero.
func (a *App) aggiornaReti(ctx context.Context) error {
	orma := ormaReti()
	reti, mirrored, err := retiSistema(ctx)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.retiOra = time.Now()
	if err != nil {
		return err
	}
	a.retiPC, a.mirrored, a.retiOrma = reti, mirrored, orma
	return nil
}

// seguiReti si accorge che il PC ha cambiato rete, per esempio un portatile portato in un'altra casa.
// Windows impiega un po' a riconoscere la rete nuova: dopo un cambio si riguarda per qualche giro.
func (a *App) seguiReti(ctx context.Context) {
	orma := ormaReti()
	a.mu.Lock()
	if orma != a.retiOrma {
		a.retiRiguarda = 3
	}
	serve := a.retiRiguarda > 0 || time.Since(a.retiOra) > 10*time.Minute
	if a.retiRiguarda > 0 {
		a.retiRiguarda--
	}
	a.mu.Unlock()
	if !serve || a.aggiornaReti(ctx) != nil {
		return
	}
	a.mu.Lock()
	frase := descriviReti(vediReti(a.retiPC, a.macchina))
	nuova := frase != a.retiDette
	a.retiDette = frase
	a.mu.Unlock()
	if nuova {
		logf("rete del PC: %s", frase)
	}
}

// retiFuori: se il PC è collegato solo a reti non autorizzate, dice quali e se Windows le considera private.
func retiFuori(reti []ReteVista) (nomi []string, privata bool) {
	for _, r := range reti {
		switch {
		case r.DiTailscale:
		case r.Autorizzata:
			return nil, false
		default:
			nomi = append(nomi, r.Nome)
			privata = privata || r.Privata
		}
	}
	return nomi, privata
}

func descriviReti(reti []ReteVista) string {
	var out []string
	for _, r := range reti {
		if r.DiTailscale {
			continue
		}
		stato := "non autorizzata"
		if r.Autorizzata {
			stato = "autorizzata"
		}
		out = append(out, r.Nome+" ("+stato+")")
	}
	if len(out) == 0 {
		return "nessuna"
	}
	return strings.Join(out, ", ")
}

// autorizzaRete aggiunge una rete a quelle di casa. Le altre restano valide: sul PC se ne possono autorizzare quante si vuole.
func (a *App) autorizzaRete(ctx context.Context, interfaccia string, passo func(string)) error {
	if err := a.aggiornaReti(ctx); err != nil {
		return fmt.Errorf("non riesco a leggere le reti di questo PC: %v", err)
	}
	var scelta *Rete
	a.mu.Lock()
	for _, r := range a.retiPC {
		if strings.EqualFold(r.Interfaccia, interfaccia) {
			r := r
			scelta = &r
		}
	}
	a.mu.Unlock()
	if scelta == nil {
		return fmt.Errorf("la rete %q non è più collegata", interfaccia)
	}
	if scelta.Tailscale() {
		return errors.New("Tailscale è già un collegamento privato: non serve autorizzarlo")
	}
	if a.o.Progetto != "" {
		passo("Prova: rete salvata senza toccare rete privata e firewall")
	} else if sistemaOperativo() == "windows" {
		if err := a.apriRete(*scelta, passo); err != nil {
			return err
		}
	}
	a.mu.Lock()
	if a.macchina == nil {
		a.mu.Unlock()
		return errNessunDisco
	}
	a.macchina.aggiungiRete(scelta.Nome, time.Now())
	acceso := a.immich == "acceso"
	a.mu.Unlock()
	a.salvaMacchina()
	a.segnaPasso("rete")
	logf("rete autorizzata: %s (%s)", scelta.Nome, scelta.Interfaccia)
	_ = a.aggiornaReti(ctx)
	if acceso {
		a.aggiornaMDNS()
	}
	passo("Fatto: " + scelta.Nome + " è autorizzata. Le reti autorizzate prima restano valide.")
	return nil
}

// apriRete guarda senza permessi se rete e firewall sono già a posto, e chiede quello di Windows solo se manca qualcosa.
func (a *App) apriRete(r Rete, passo func(string)) error {
	a.mu.Lock()
	porta, mirrored := 2284, a.mirrored
	if a.cfg != nil {
		porta = a.cfg.Porta
	}
	a.mu.Unlock()
	dati := func() map[string]any {
		return map[string]any{"indice": r.Indice, "porta": porta, "mirrored": mirrored,
			"programma": filepath.Join(cartellaLocale(), nomeEseguibileLocale())}
	}
	if e, err := senzaPermessi("controlla-rete", dati()); err == nil {
		manca := frasi(e, "manca")
		if len(manca) == 0 {
			passo("Windows la considera già privata e la galleria è già aperta solo lì: non serve il permesso")
			return nil
		}
		logf("  da sistemare: %s", strings.Join(manca, "; "))
	}
	passo("Windows chiede il permesso: rispondi Sì nella finestra che si apre")
	e, err := comeAmministratore("rete", dati())
	for _, f := range frasi(e, "fatto") { // anche se poi qualcosa non è riuscito
		passo(f)
	}
	return err
}

// frasi legge un elenco di testi dalla risposta di uno script.
func frasi(r map[string]any, chiave string) []string {
	var out []string
	voci, _ := r[chiave].([]any)
	for _, v := range voci {
		out = append(out, fmt.Sprint(v))
	}
	return out
}

// Indirizzi con cui il telefono raggiunge la galleria.
type Indirizzi struct {
	Nome      string   `json:"nome"`      // http://galleria.local:2284
	Casa      []string `json:"casa"`      // http://192.168.1.20:2284, solo dalle reti autorizzate
	Tailscale []string `json:"tailscale"` // http://100.x.y.z:2284
	MDNS      bool     `json:"mdns"`
	Reti      []string `json:"reti"`    // reti autorizzate a cui il PC è collegato adesso
	Fuori     []string `json:"fuori"`   // se non ce n'è nessuna: le reti, non autorizzate, a cui è collegato
	Privata   bool     `json:"privata"` // tra quelle di Fuori ce n'è una che Windows considera già privata
}

func (a *App) indirizzi() Indirizzi {
	a.mu.Lock()
	defer a.mu.Unlock()
	var ind Indirizzi
	if a.cfg == nil {
		return ind
	}
	porta := a.cfg.Porta
	for _, m := range a.mdns {
		nome := fmt.Sprintf("http://%s:%d", strings.TrimSuffix(m.Nome(), "."), porta)
		if ind.Nome == "" || nome < ind.Nome {
			ind.Nome, ind.MDNS = nome, true
		}
	}
	reti := vediReti(a.retiPC, a.macchina)
	for _, r := range reti {
		ips := indirizziRete(r.Interfaccia)
		switch {
		case r.DiTailscale:
			for _, ip := range r.IPv4 {
				ind.Tailscale = append(ind.Tailscale, fmt.Sprintf("http://%s:%d", ip, porta))
			}
		case r.Autorizzata:
			ind.Reti = append(ind.Reti, r.Nome)
			for _, ip := range ips {
				ind.Casa = append(ind.Casa, fmt.Sprintf("http://%s:%d", ip, porta))
			}
		}
	}
	ind.Fuori, ind.Privata = retiFuori(reti)
	return ind
}

// ---------- galleria.local (mDNS) ----------

// aggiornaMDNS annuncia galleria.local su ogni rete autorizzata a cui il PC è collegato adesso, e smette sulle altre.
// Se cambia l'indirizzo del PC si ricomincia: Windows dimentica l'iscrizione al gruppo mDNS.
func (a *App) aggiornaMDNS() {
	a.mdnsMu.Lock()
	defer a.mdnsMu.Unlock()
	voglio := map[string]string{} // rete e indirizzi -> interfaccia
	nome := "galleria"
	a.mu.Lock()
	if a.cfg != nil && os.Getenv("CG_NO_MDNS") == "" {
		if a.cfg.NomeInRete != "" {
			nome = a.cfg.NomeInRete
		}
		for _, r := range vediReti(a.retiPC, a.macchina) {
			if ips := indirizziRete(r.Interfaccia); r.Autorizzata && len(ips) > 0 {
				voglio[fmt.Sprint(r.Interfaccia, " ", r.Nome, " ", ips)] = r.Interfaccia
			}
		}
	}
	ora := a.mdns
	a.mu.Unlock()

	dopo := map[string]*Annunciatore{}
	for chiave, m := range ora {
		if _, resta := voglio[chiave]; resta {
			dopo[chiave] = m
		} else {
			m.Ferma()
		}
	}
	for chiave, interfaccia := range voglio {
		if dopo[chiave] != nil {
			continue
		}
		m, err := avviaAnnunciatore(nome, interfaccia)
		if err != nil {
			reg.cambio("galleria.local non disponibile: " + err.Error())
			continue
		}
		dopo[chiave] = m
	}
	a.mu.Lock()
	a.mdns = dopo
	a.mu.Unlock()
}

func (a *App) fermaMDNS() {
	a.mdnsMu.Lock()
	defer a.mdnsMu.Unlock()
	a.mu.Lock()
	ora := a.mdns
	a.mdns = nil
	a.mu.Unlock()
	for _, m := range ora {
		m.Ferma()
	}
}

var gruppoMDNS = &net.UDPAddr{IP: net.IPv4(224, 0, 0, 251), Port: 5353}

// Annunciatore risponde alle domande "chi è galleria.local?" sulla rete di casa.
// Così il telefono trova la galleria anche se il router cambia l'indirizzo del PC.
type Annunciatore struct {
	mu          sync.Mutex
	nome        dnsmessage.Name
	testo       string
	interfaccia string
	conn        *net.UDPConn
	pc          *ipv4.PacketConn
	fine        chan struct{}
	finito      sync.WaitGroup
}

func (m *Annunciatore) Nome() string { return m.testo }

func avviaAnnunciatore(base, interfaccia string) (*Annunciatore, error) {
	ifi := interfacciaPerNome(interfaccia)
	if ifi == nil {
		return nil, fmt.Errorf("rete %q non trovata", interfaccia)
	}
	if len(indirizziRete(interfaccia)) == 0 {
		return nil, fmt.Errorf("la rete %q non ha un indirizzo", interfaccia)
	}
	conn, err := net.ListenMulticastUDP("udp4", ifi, gruppoMDNS)
	if err != nil {
		return nil, err
	}
	pc := ipv4.NewPacketConn(conn)
	_ = pc.SetMulticastInterface(ifi)
	_ = pc.SetMulticastTTL(255)
	_ = pc.SetMulticastLoopback(true) // per provarlo anche da questo PC
	m := &Annunciatore{interfaccia: interfaccia, conn: conn, pc: pc, fine: make(chan struct{})}
	// Se il nome è già usato da un altro apparecchio, prova galleria-2, galleria-3...
	scelto := base
	for i := 2; i <= 9 && m.nomeOccupato(scelto); i++ {
		avvisof("%s.local è già usato da un altro apparecchio della rete", scelto)
		scelto = fmt.Sprintf("%s-%d", base, i)
	}
	m.testo = scelto + ".local."
	m.nome = dnsmessage.MustNewName(m.testo)
	m.finito.Add(1)
	go m.ascolta()
	m.annuncia(120)
	go func() {
		if aspettaCanale(m.fine, time.Second) {
			m.annuncia(120)
		}
	}()
	logf("galleria raggiungibile come %s sulla rete %s", strings.TrimSuffix(m.testo, "."), interfaccia)
	return m, nil
}

func aspettaCanale(fine chan struct{}, d time.Duration) bool {
	select {
	case <-fine:
		return false
	case <-time.After(d):
		return true
	}
}

// nomeOccupato chiede tre volte "chi è <nome>.local?" e guarda se risponde qualcun altro.
func (m *Annunciatore) nomeOccupato(base string) bool {
	nome := dnsmessage.MustNewName(base + ".local.")
	miei := map[string]bool{}
	ifs, _ := net.Interfaces() // tutte: con cavo e Wi-Fi insieme può rispondere questo stesso PC, dall'altra rete
	for _, ifi := range ifs {
		for _, ip := range indirizziRete(ifi.Name) {
			miei[ip.String()] = true
		}
	}
	b := dnsmessage.NewBuilder(nil, dnsmessage.Header{})
	_ = b.StartQuestions()
	_ = b.Question(dnsmessage.Question{Name: nome, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET})
	q, err := b.Finish()
	if err != nil {
		return false
	}
	buf := make([]byte, 9000)
	for i := 0; i < 3; i++ {
		_, _ = m.conn.WriteTo(q, gruppoMDNS)
		fine := time.Now().Add(250 * time.Millisecond)
		for time.Now().Before(fine) {
			_ = m.conn.SetReadDeadline(fine)
			n, _, err := m.conn.ReadFrom(buf)
			if err != nil {
				break
			}
			for _, ip := range risposteA(buf[:n], nome) {
				if !miei[ip] {
					return true
				}
			}
		}
	}
	_ = m.conn.SetReadDeadline(time.Time{})
	return false
}

func risposteA(msg []byte, nome dnsmessage.Name) []string {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || !h.Response {
		return nil
	}
	_ = p.SkipAllQuestions()
	var out []string
	for {
		rh, err := p.AnswerHeader()
		if err != nil {
			break
		}
		if rh.Type == dnsmessage.TypeA && strings.EqualFold(rh.Name.String(), nome.String()) {
			r, err := p.AResource()
			if err != nil {
				break
			}
			out = append(out, net.IP(r.A[:]).String())
			continue
		}
		if err := p.SkipAnswer(); err != nil {
			break
		}
	}
	return out
}

func (m *Annunciatore) ascolta() {
	defer m.finito.Done()
	buf := make([]byte, 9000)
	for {
		n, da, err := m.conn.ReadFromUDP(buf)
		if err != nil {
			select {
			case <-m.fine:
				return
			default:
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			time.Sleep(100 * time.Millisecond)
			continue
		}
		m.rispondi(buf[:n], da)
	}
}

const classeUnicast = 0x8000 // nella domanda: "rispondimi direttamente"; nella risposta: "dimentica i vecchi indirizzi"

func (m *Annunciatore) rispondi(msg []byte, da *net.UDPAddr) {
	var p dnsmessage.Parser
	h, err := p.Start(msg)
	if err != nil || h.Response || h.OpCode != 0 {
		return
	}
	qs, err := p.AllQuestions()
	if err != nil {
		return
	}
	legacy := da.Port != 5353 // un risolutore semplice: vuole la risposta a sé, con la domanda e lo stesso ID
	for _, q := range qs {
		if !strings.EqualFold(q.Name.String(), m.nome.String()) {
			continue
		}
		if q.Type != dnsmessage.TypeA && q.Type != dnsmessage.TypeALL && q.Type != dnsmessage.TypeAAAA {
			continue
		}
		unicast := legacy || q.Class&classeUnicast != 0
		risposta, err := m.costruisci(h.ID, q, legacy, 120)
		if err != nil {
			return
		}
		if unicast {
			_, _ = m.conn.WriteToUDP(risposta, da)
		} else {
			_, _ = m.conn.WriteToUDP(risposta, gruppoMDNS)
		}
		return
	}
}

// costruisci prepara la risposta: un indirizzo A per ogni IPv4 della rete di casa,
// più un NSEC che dice "non ho indirizzi IPv6", così il telefono non li aspetta.
func (m *Annunciatore) costruisci(id uint16, q dnsmessage.Question, legacy bool, ttl uint32) ([]byte, error) {
	hdr := dnsmessage.Header{Response: true, Authoritative: true}
	classe := dnsmessage.ClassINET | classeUnicast
	if legacy {
		hdr.ID = id
		classe = dnsmessage.ClassINET
		if ttl > 10 {
			ttl = 10
		}
	}
	b := dnsmessage.NewBuilder(nil, hdr)
	b.EnableCompression()
	if legacy {
		_ = b.StartQuestions()
		q.Class = dnsmessage.ClassINET
		if err := b.Question(q); err != nil {
			return nil, err
		}
	}
	if err := b.StartAnswers(); err != nil {
		return nil, err
	}
	ips := indirizziRete(m.interfaccia)
	if len(ips) == 0 {
		return nil, errors.New("nessun indirizzo")
	}
	for _, ip := range ips {
		var a [4]byte
		copy(a[:], ip.To4())
		if err := b.AResource(dnsmessage.ResourceHeader{Name: m.nome, Class: classe, TTL: ttl}, dnsmessage.AResource{A: a}); err != nil {
			return nil, err
		}
	}
	if err := b.StartAdditionals(); err != nil {
		return nil, err
	}
	nsec := append(nomeGrezzo(m.testo), 0x00, 0x01, 0x40) // finestra 0, 1 byte, solo il tipo A
	_ = b.UnknownResource(dnsmessage.ResourceHeader{Name: m.nome, Type: dnsmessage.Type(47), Class: classe, TTL: ttl}, dnsmessage.UnknownResource{Type: dnsmessage.Type(47), Data: nsec})
	return b.Finish()
}

// nomeGrezzo scrive un nome DNS senza compressione (serve dentro il NSEC).
func nomeGrezzo(nome string) []byte {
	var out []byte
	for _, l := range strings.Split(strings.TrimSuffix(nome, "."), ".") {
		out = append(out, byte(len(l)))
		out = append(out, l...)
	}
	return append(out, 0)
}

// annuncia manda la risposta senza domanda: chi aveva in memoria un vecchio indirizzo lo aggiorna.
// Con ttl 0 dice "non ci sono più".
func (m *Annunciatore) annuncia(ttl uint32) {
	msg, err := m.costruisci(0, dnsmessage.Question{Name: m.nome, Type: dnsmessage.TypeA, Class: dnsmessage.ClassINET}, false, ttl)
	if err == nil {
		_, _ = m.conn.WriteToUDP(msg, gruppoMDNS)
	}
}

func (m *Annunciatore) Ferma() {
	m.mu.Lock()
	defer m.mu.Unlock()
	select {
	case <-m.fine:
		return
	default:
	}
	m.annuncia(0)
	close(m.fine)
	m.conn.Close()
	m.finito.Wait()
}
