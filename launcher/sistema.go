package main

import (
	"context"
	"net"
	"os"
	"runtime"
	"strings"
	"time"
)

// Rete è una connessione del PC (Wi-Fi, cavo, Tailscale).
type Rete struct {
	Nome        string   `json:"nome"`
	Interfaccia string   `json:"interfaccia"`
	Indice      int      `json:"indice"`
	Categoria   string   `json:"categoria"` // Private, Public, DomainAuthenticated; su Linux ""
	IPv4        []string `json:"ipv4"`
	Internet    string   `json:"internet"`
}

func (r Rete) Tailscale() bool {
	if strings.Contains(strings.ToLower(r.Interfaccia+" "+r.Nome), "tailscale") {
		return true
	}
	for _, ip := range r.IPv4 {
		if indirizzoTailscale(ip) {
			return true
		}
	}
	return false
}

// Privata: le regole del firewall aprono la galleria solo sulle reti di questo tipo. Su Linux il tipo non c'è.
func (r Rete) Privata() bool { return r.Categoria == "Private" || r.Categoria == "" }

// ormaReti cambia quando il PC cambia rete: costa quasi nulla, quindi si può guardare ogni minuto.
func ormaReti() string {
	var b strings.Builder
	ifs, _ := net.Interfaces()
	for _, ifi := range ifs {
		if ifi.Flags&net.FlagUp == 0 || ifi.Flags&net.FlagLoopback != 0 {
			continue
		}
		b.WriteString(ifi.Name)
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil {
				b.WriteString(" " + n.String())
			}
		}
		b.WriteString("; ")
	}
	return b.String()
}

// indirizzoTailscale: Tailscale usa 100.64.0.0/10.
func indirizzoTailscale(s string) bool {
	ip := net.ParseIP(s).To4()
	return ip != nil && ip[0] == 100 && ip[1]&0xC0 == 64
}

type Affidabilita struct {
	Temperatura     int   `json:"temperatura"`
	ErroriLettura   int64 `json:"erroriLettura"`
	ErroriScrittura int64 `json:"erroriScrittura"`
	OreAccensione   int64 `json:"oreAccensione"`
}

// InfoDisco descrive l'HD come lo vede il sistema.
type InfoDisco struct {
	Etichetta    string        `json:"etichetta"`
	FS           string        `json:"fs"`
	Totale       int64         `json:"totale"`
	Libero       int64         `json:"libero"`
	Salute       string        `json:"salute"` // Healthy, Warning, Unhealthy
	Stato        string        `json:"stato"`  // OK, Scan Needed, Spot Fix Needed, Full Repair Needed
	Modello      string        `json:"modello"`
	Bus          string        `json:"bus"`
	SaluteFisica string        `json:"saluteFisica"`
	PNP          string        `json:"pnp"`
	Dispositivo  string        `json:"dispositivo"`
	Affidabilita *Affidabilita `json:"affidabilita"`
}

type Regola struct {
	Nome      string `json:"nome"`
	Abilitata string `json:"abilitata"`
	Profili   string `json:"profili"`
	Porte     string `json:"porte"`
}

// Inventario: tutto ciò che serve ai controlli. Raccolto in sola lettura.
type Inventario struct {
	Sistema         string     `json:"sistema"`
	Versione        string     `json:"versione"`
	Build           string     `json:"build"`
	Arch            string     `json:"arch"`
	Processore      string     `json:"processore"`
	RAM             int64      `json:"ram"`
	Hypervisor      bool       `json:"hypervisor"`
	VirtFirmware    bool       `json:"virtFirmware"`
	Batteria        bool       `json:"batteria"`
	SospensioneAC   int        `json:"sospensioneAC"` // secondi, 0 = mai, -1 = non si sa
	LiberoSistema   int64      `json:"liberoSistema"`
	NVIDIA          bool       `json:"nvidia"`
	WSLMirrored     bool       `json:"wslMirrored"`
	Reti            []Rete     `json:"reti"`
	Disco           *InfoDisco `json:"disco"`
	RegoleHyperV    []Regola   `json:"regoleHyperV"`
	RegoleFirewall  []Regola   `json:"regoleFirewall"`
	VecchiaAttivita string     `json:"vecchiaAttivita"`

	// riempiti dal launcher
	DockerInstallato bool     `json:"dockerInstallato"`
	DockerVersione   string   `json:"dockerVersione"`
	AltroImmich      []string `json:"altroImmich"`
	Porta            int      `json:"porta"`
	PortaOccupata    string   `json:"portaOccupata"` // "", "galleria", "altro"
	ImmagineCUDA     bool     `json:"immagineCuda"`
	Errori           []string `json:"errori,omitempty"`
}

// raccogliInventario mette insieme sistema, Docker e porta. Non cambia nulla.
func raccogliInventario(ctx context.Context, radice string, porta int, prefisso string, versioneImmich string) Inventario {
	inv, err := inventarioSistema(radice)
	if err != nil {
		inv.Errori = append(inv.Errori, "sistema: "+err.Error())
	}
	if inv.Arch == "" {
		inv.Arch = runtime.GOARCH
	}
	if inv.Disco != nil && inv.Disco.Dispositivo == "" && radice != "" {
		inv.Disco.Dispositivo = strings.TrimRight(radice, `\/`)
	}
	inv.Porta = porta
	inv.DockerInstallato = dockerInstallato()
	if inv.DockerInstallato {
		inv.DockerVersione = dockerVersione(ctx)
	}
	if inv.DockerVersione != "" {
		for _, c := range elencoContenitori(ctx) {
			if strings.HasPrefix(c.Nome, prefisso+"_") {
				if c.Acceso && strings.Contains(c.Porte, ":"+itoa(porta)+"->") {
					inv.PortaOccupata = "galleria"
				}
				continue
			}
			if strings.Contains(strings.ToLower(c.Nome+" "+c.Immagine), "immich") {
				inv.AltroImmich = append(inv.AltroImmich, c.Nome)
			}
		}
		inv.ImmagineCUDA = immagineLocale(ctx, "ghcr.io/immich-app/immich-machine-learning:"+versioneImmich+"-cuda")
	}
	if inv.PortaOccupata == "" && !portaLibera(porta) {
		inv.PortaOccupata = "altro"
	}
	return inv
}

func portaLibera(porta int) bool {
	l, err := net.Listen("tcp", ":"+itoa(porta))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func nomePC() string {
	n, err := os.Hostname()
	if err != nil || n == "" {
		return "pc"
	}
	return n
}

// indirizziRete restituisce gli IPv4 attuali dell'interfaccia con quel nome (Go li legge dal sistema).
func indirizziRete(interfaccia string) []net.IP {
	var out []net.IP
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for _, ifi := range ifs {
		if !strings.EqualFold(ifi.Name, interfaccia) {
			continue
		}
		addrs, _ := ifi.Addrs()
		for _, a := range addrs {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && !n.IP.IsLinkLocalUnicast() {
				out = append(out, n.IP.To4())
			}
		}
	}
	return out
}

func interfacciaPerNome(nome string) *net.Interface {
	ifs, err := net.Interfaces()
	if err != nil {
		return nil
	}
	for i := range ifs {
		if strings.EqualFold(ifs[i].Name, nome) {
			return &ifs[i]
		}
	}
	return nil
}

func aspetta(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
