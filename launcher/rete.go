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
	Scelta      bool   `json:"scelta"`
	Privata     bool   `json:"privata"`
	Indirizzo   string `json:"indirizzo"`
}

// reti: le connessioni del PC, con quella di casa segnata.
func (a *App) reti() []ReteVista {
	a.mu.Lock()
	inv, m := a.inv, a.macchina
	a.mu.Unlock()
	if inv == nil {
		return nil
	}
	var out []ReteVista
	for _, r := range inv.Reti {
		v := ReteVista{Rete: r, DiTailscale: r.Tailscale(), Privata: r.Categoria == "Private" || r.Categoria == ""}
		if m != nil && m.Interfaccia != "" && strings.EqualFold(m.Interfaccia, r.Interfaccia) {
			v.Scelta = true
		}
		if len(r.IPv4) > 0 {
			v.Indirizzo = r.IPv4[0]
		}
		out = append(out, v)
	}
	return out
}

// scegliRete rende privata la rete di casa e apre la porta di Immich solo sulle reti private.
// Chiede il permesso di Windows: la persona vede la finestra e dice sì o no.
func (a *App) scegliRete(ctx context.Context, interfaccia string, passo func(string)) error {
	a.aggiornaInventario(ctx)
	var scelta *Rete
	for _, r := range a.inv.Reti {
		if strings.EqualFold(r.Interfaccia, interfaccia) {
			r := r
			scelta = &r
		}
	}
	if scelta == nil {
		return fmt.Errorf("la rete %q non è più collegata", interfaccia)
	}
	if a.o.Progetto != "" {
		passo("Prova: rete salvata senza toccare rete privata e firewall")
	} else if sistemaOperativo() == "windows" {
		passo("Windows chiede il permesso: rispondi Sì nella finestra che si apre")
		exe := filepath.Join(cartellaLocale(), nomeEseguibileLocale())
		porta := 2284
		if a.cfg != nil {
			porta = a.cfg.Porta
		}
		r, err := comeAmministratore("rete", map[string]any{
			"indice": scelta.Indice, "porta": porta, "mirrored": a.inv.WSLMirrored, "programma": exe,
		})
		if err != nil {
			return err
		}
		if fatti, ok := r["fatto"].([]any); ok {
			for _, f := range fatti {
				passo(fmt.Sprint(f))
			}
		}
	}
	a.mu.Lock()
	a.macchina.ReteCasa, a.macchina.Interfaccia = scelta.Nome, scelta.Interfaccia
	a.mu.Unlock()
	a.salvaMacchina()
	a.segnaPasso("rete")
	logf("rete di casa: %s (%s)", scelta.Nome, scelta.Interfaccia)
	a.fermaMDNS()
	a.avviaMDNS()
	a.aggiornaInventario(ctx)
	return nil
}

// Indirizzi con cui il telefono raggiunge la galleria.
type Indirizzi struct {
	Nome      string   `json:"nome"`      // http://galleria.local:2284
	Casa      []string `json:"casa"`      // http://192.168.1.20:2284
	Tailscale []string `json:"tailscale"` // http://100.x.y.z:2284
	MDNS      bool     `json:"mdns"`
	ReteCasa  string   `json:"reteCasa"`
}

func (a *App) indirizzi() Indirizzi {
	a.mu.Lock()
	defer a.mu.Unlock()
	var ind Indirizzi
	if a.cfg == nil {
		return ind
	}
	porta := a.cfg.Porta
	if a.mdns != nil {
		ind.Nome = fmt.Sprintf("http://%s:%d", strings.TrimSuffix(a.mdns.Nome(), "."), porta)
		ind.MDNS = true
	}
	if a.macchina != nil {
		ind.ReteCasa = a.macchina.ReteCasa
		for _, ip := range indirizziRete(a.macchina.Interfaccia) {
			ind.Casa = append(ind.Casa, fmt.Sprintf("http://%s:%d", ip, porta))
		}
	}
	if a.inv != nil {
		for _, r := range a.inv.Reti {
			if r.Tailscale() {
				for _, ip := range r.IPv4 {
					ind.Tailscale = append(ind.Tailscale, fmt.Sprintf("http://%s:%d", ip, porta))
				}
			}
		}
	}
	return ind
}

// ---------- galleria.local (mDNS) ----------

func (a *App) avviaMDNS() {
	a.mu.Lock()
	if a.mdns != nil || a.macchina == nil || a.macchina.Interfaccia == "" || a.cfg == nil || os.Getenv("CG_NO_MDNS") != "" {
		a.mu.Unlock()
		return
	}
	nome, interfaccia := a.cfg.NomeInRete, a.macchina.Interfaccia
	a.mu.Unlock()
	if nome == "" {
		nome = "galleria"
	}
	m, err := avviaAnnunciatore(nome, interfaccia)
	if err != nil {
		reg.cambio("galleria.local non disponibile: " + err.Error())
		return
	}
	a.mu.Lock()
	a.mdns = m
	a.mu.Unlock()
}

func (a *App) fermaMDNS() {
	a.mu.Lock()
	m := a.mdns
	a.mdns = nil
	a.mu.Unlock()
	if m != nil {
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
	for _, ip := range indirizziRete(m.interfaccia) {
		miei[ip.String()] = true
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
