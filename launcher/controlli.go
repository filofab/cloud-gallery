package main

import (
	"fmt"
	"strconv"
	"strings"
)

// Esito di un controllo: ok (verde), attenzione (giallo, si può andare avanti), blocca (rosso).
const (
	EsitoOK         = "ok"
	EsitoAttenzione = "attenzione"
	EsitoBlocca     = "blocca"
	EsitoInfo       = "info"
)

type Controllo struct {
	ID          string `json:"id"`
	Titolo      string `json:"titolo"`
	Esito       string `json:"esito"`
	Valore      string `json:"valore"`
	Spiegazione string `json:"spiegazione"`
	Rimedio     string `json:"rimedio,omitempty"`
	Azione      string `json:"azione,omitempty"` // un pulsante che il launcher sa fare, es. "accendi-docker"
}

const gb = int64(1) << 30

// Valuta trasforma l'inventario in una lista di controlli spiegati. Non cambia nulla: è solo lettura.
func Valuta(inv Inventario) []Controllo {
	var c []Controllo
	add := func(x Controllo) { c = append(c, x) }

	// Sistema
	if strings.Contains(strings.ToLower(inv.Sistema), "windows") {
		build, _ := strconv.Atoi(inv.Build)
		switch {
		case inv.Arch != "" && !strings.Contains(strings.ToUpper(inv.Arch), "64"):
			add(Controllo{ID: "sistema", Titolo: "Sistema", Esito: EsitoBlocca, Valore: inv.Sistema,
				Spiegazione: "Docker e Immich funzionano solo su Windows a 64 bit."})
		case build > 0 && build < 19041:
			add(Controllo{ID: "sistema", Titolo: "Sistema", Esito: EsitoBlocca, Valore: inv.Sistema,
				Spiegazione: "Docker Desktop chiede Windows 10 versione 2004 o più recente.",
				Rimedio:     "Aggiorna Windows da Impostazioni > Windows Update."})
		default:
			add(Controllo{ID: "sistema", Titolo: "Sistema", Esito: EsitoOK, Valore: inv.Sistema})
		}
	} else {
		add(Controllo{ID: "sistema", Titolo: "Sistema", Esito: EsitoOK, Valore: inv.Sistema})
	}

	// Memoria
	ram := float64(inv.RAM) / float64(gb)
	switch {
	case inv.RAM == 0:
		add(Controllo{ID: "ram", Titolo: "Memoria (RAM)", Esito: EsitoAttenzione, Valore: "non si sa",
			Spiegazione: "Non riesco a leggere la memoria del PC. Servono almeno 6 GB per galleria e volti."})
	case ram >= 5.5: // un PC da "6 GB" ne mostra un po' meno
		add(Controllo{ID: "ram", Titolo: "Memoria (RAM)", Esito: EsitoOK, Valore: fmt.Sprintf("%.0f GB", ram),
			Spiegazione: "Bastano per la galleria e per riconoscere volti e luoghi."})
	case ram >= 3.5:
		add(Controllo{ID: "ram", Titolo: "Memoria (RAM)", Esito: EsitoAttenzione, Valore: fmt.Sprintf("%.0f GB", ram),
			Spiegazione: "Bastano per la galleria e il backup del telefono, non per riconoscere i volti: le foto nuove resteranno senza volti finché la galleria non gira su un PC con almeno 6 GB."})
	default:
		add(Controllo{ID: "ram", Titolo: "Memoria (RAM)", Esito: EsitoBlocca, Valore: fmt.Sprintf("%.1f GB", ram),
			Spiegazione: "Immich chiede almeno 4 GB: con meno il PC rallenterebbe fino a bloccarsi.",
			Rimedio:     "Usa un PC con più memoria."})
	}

	// Virtualizzazione (solo Windows: Docker Desktop usa una piccola macchina virtuale)
	if strings.Contains(strings.ToLower(inv.Sistema), "windows") {
		if inv.Hypervisor || inv.VirtFirmware {
			add(Controllo{ID: "virtualizzazione", Titolo: "Virtualizzazione", Esito: EsitoOK, Valore: "attiva"})
		} else {
			add(Controllo{ID: "virtualizzazione", Titolo: "Virtualizzazione", Esito: EsitoBlocca, Valore: "spenta",
				Spiegazione: "Docker ha bisogno della virtualizzazione del processore, che su questo PC è spenta.",
				Rimedio:     "Va accesa nel BIOS del PC (di solito \"Intel VT-x\", \"SVM\" o \"Virtualization\"). Se non sai come, chiedi aiuto: è un'impostazione del produttore del PC."})
		}
	}

	// Spazio sul disco del PC (immagini di Immich, database, anteprime)
	lib := float64(inv.LiberoSistema) / float64(gb)
	switch {
	case inv.LiberoSistema == 0:
		add(Controllo{ID: "spazio-pc", Titolo: "Spazio sul disco del PC", Esito: EsitoAttenzione, Valore: "non si sa"})
	case lib >= 15:
		add(Controllo{ID: "spazio-pc", Titolo: "Spazio sul disco del PC", Esito: EsitoOK, Valore: fmt.Sprintf("%.0f GB liberi", lib),
			Spiegazione: "Sul PC la galleria tiene programmi, database e anteprime: circa 11 GB, o 18 con i volti sulla scheda NVIDIA. Le foto stanno sull'HD."})
	case lib >= 8:
		add(Controllo{ID: "spazio-pc", Titolo: "Spazio sul disco del PC", Esito: EsitoAttenzione, Valore: fmt.Sprintf("%.0f GB liberi", lib),
			Spiegazione: "Basta solo se Docker e Immich sono già sul PC. Per installarli servono circa 15 GB, o 22 con i volti sulla scheda NVIDIA."})
	default:
		add(Controllo{ID: "spazio-pc", Titolo: "Spazio sul disco del PC", Esito: EsitoBlocca, Valore: fmt.Sprintf("%.1f GB liberi", lib),
			Spiegazione: "Troppo poco: con il disco del PC pieno Windows e Docker smettono di funzionare.",
			Rimedio:     "Libera almeno 15 GB sul disco del PC."})
	}

	// Docker
	switch {
	case dockerVecchio(inv.DockerVersione):
		add(Controllo{ID: "docker", Titolo: "Docker", Esito: EsitoBlocca, Valore: "versione " + inv.DockerVersione,
			Spiegazione: "È troppo vecchia: alla galleria serve la 26 o una più recente.",
			Rimedio:     "Aggiorna Docker e riapri il launcher. In Docker Desktop: Impostazioni, Software updates."})
	case inv.DockerVersione != "":
		add(Controllo{ID: "docker", Titolo: "Docker", Esito: EsitoOK, Valore: "acceso, versione " + inv.DockerVersione,
			Spiegazione: "Docker fa girare Immich in contenitori separati dal resto del PC."})
	case inv.DockerInstallato:
		add(Controllo{ID: "docker", Titolo: "Docker", Esito: EsitoAttenzione, Valore: "installato, spento",
			Spiegazione: "Lo accendo io quando avvii la galleria.", Azione: "accendi-docker"})
	default:
		add(Controllo{ID: "docker", Titolo: "Docker", Esito: EsitoBlocca, Valore: "non installato",
			Spiegazione: "Immich gira dentro Docker, che su questo PC non c'è.",
			Rimedio:     "Installa Docker Desktop (gratuito per uso personale) e riapri il launcher. Presto lo potrà installare il launcher dall'HD."})
	}

	// Porta
	switch inv.PortaOccupata {
	case "", "galleria":
		add(Controllo{ID: "porta", Titolo: "Porta della galleria", Esito: EsitoOK, Valore: strconv.Itoa(inv.Porta),
			Spiegazione: "Il telefono si collega a questo numero."})
	default:
		add(Controllo{ID: "porta", Titolo: "Porta della galleria", Esito: EsitoBlocca, Valore: strconv.Itoa(inv.Porta) + " occupata",
			Spiegazione: "Un altro programma usa già la porta della galleria.",
			Rimedio:     "Chiudi quel programma, oppure cambia porta nelle impostazioni (poi va cambiato l'indirizzo sul telefono)."})
	}

	// Un altro Immich
	if len(inv.AltroImmich) > 0 {
		add(Controllo{ID: "altro-immich", Titolo: "Un altro Immich", Esito: EsitoInfo, Valore: strings.Join(inv.AltroImmich, ", "),
			Spiegazione: "Su questo PC c'è un altro Immich. Il launcher non lo tocca mai: nomi, porta e dati sono separati."})
	}

	// Batteria e sospensione
	if inv.Batteria {
		add(Controllo{ID: "batteria", Titolo: "Portatile", Esito: EsitoAttenzione, Valore: "con batteria",
			Spiegazione: "Tienilo alla corrente mentre fa da galleria: a batteria Windows lo addormenta prima e il telefono non lo trova."})
	}
	switch {
	case inv.SospensioneAC > 0:
		add(Controllo{ID: "sospensione", Titolo: "Sospensione", Esito: EsitoAttenzione, Valore: fmt.Sprintf("dopo %d minuti", inv.SospensioneAC/60),
			Spiegazione: "Quando il PC dorme il telefono non trova la galleria e rimanda il backup a dopo.",
			Rimedio:     "Se vuoi che il backup parta appena arrivi a casa: Impostazioni > Sistema > Alimentazione > Sospensione, alla corrente: Mai."})
	case inv.SospensioneAC == 0:
		add(Controllo{ID: "sospensione", Titolo: "Sospensione", Esito: EsitoOK, Valore: "mai, alla corrente"})
	}

	// HD
	c = append(c, valutaDisco(inv.Disco)...)

	// Scheda grafica
	switch {
	case inv.NVIDIA && inv.ImmagineCUDA:
		add(Controllo{ID: "grafica", Titolo: "Scheda grafica", Esito: EsitoOK, Valore: "NVIDIA",
			Spiegazione: "I volti si riconoscono con la scheda NVIDIA, più in fretta."})
	case inv.NVIDIA:
		add(Controllo{ID: "grafica", Titolo: "Scheda grafica", Esito: EsitoInfo, Valore: "NVIDIA",
			Spiegazione: "Per ora i volti si riconoscono con il processore. La versione per NVIDIA pesa 7,5 GB e si scarica solo con internet."})
	}

	if inv.VecchiaAttivita != "" {
		add(Controllo{ID: "vecchia-attivita", Titolo: "Vecchia sorveglianza", Esito: EsitoInfo, Valore: "attiva",
			Spiegazione: "Su questo PC la galleria era accesa da pc\\analizza.ps1. Il passaggio al launcher la sostituisce."})
	}
	return c
}

func valutaDisco(d *InfoDisco) []Controllo {
	if d == nil {
		return []Controllo{{ID: "hd", Titolo: "HD della galleria", Esito: EsitoAttenzione, Valore: "non trovato",
			Spiegazione: "Collega l'HD e riapri i controlli."}}
	}
	var c []Controllo
	stato := strings.ToLower(d.Stato)
	valore := strings.TrimSpace(d.Modello + " " + d.FS)
	switch {
	case strings.Contains(stato, "scan") || strings.Contains(stato, "fix") || strings.Contains(stato, "repair"):
		c = append(c, Controllo{ID: "hd", Titolo: "Salute dell'HD", Esito: EsitoBlocca, Valore: d.Stato,
			Spiegazione: "Windows segna l'HD come da controllare, di solito dopo uno stacco brusco. Scrivere ora potrebbe rovinare altri file.",
			Rimedio:     "In un terminale come amministratore: chkdsk " + strings.TrimSuffix(d.Dispositivo, `\`) + " /scan. Se chiede /spotfix, chiudi Docker Desktop prima di lanciarlo: stacca il disco a forza. Il launcher non ripara da solo."})
	case strings.EqualFold(d.Salute, "Unhealthy") || strings.EqualFold(d.SaluteFisica, "Unhealthy"):
		c = append(c, Controllo{ID: "hd", Titolo: "Salute dell'HD", Esito: EsitoBlocca, Valore: "guasto",
			Spiegazione: "Windows dice che l'HD è guasto. Prima di tutto va fatta una copia delle foto su un altro disco.",
			Rimedio:     "Non scrivere altro sull'HD: copia le foto altrove, poi sostituiscilo."})
	case strings.EqualFold(d.Salute, "Warning") || strings.EqualFold(d.SaluteFisica, "Warning"):
		c = append(c, Controllo{ID: "hd", Titolo: "Salute dell'HD", Esito: EsitoAttenzione, Valore: "da tenere d'occhio",
			Spiegazione: "Windows vede i primi segni di problemi: conviene fare presto una seconda copia delle foto."})
	default:
		c = append(c, Controllo{ID: "hd", Titolo: "Salute dell'HD", Esito: EsitoOK, Valore: valore,
			Spiegazione: "Windows non vede problemi."})
	}
	if a := d.Affidabilita; a != nil {
		switch {
		case a.ErroriLettura > 0 || a.ErroriScrittura > 0:
			c = append(c, Controllo{ID: "hd-errori", Titolo: "Errori dell'HD", Esito: EsitoAttenzione,
				Valore:      fmt.Sprintf("%d in lettura, %d in scrittura", a.ErroriLettura, a.ErroriScrittura),
				Spiegazione: "L'HD ha avuto errori che non ha potuto correggere: fai una seconda copia delle foto."})
		case a.Temperatura >= 55:
			c = append(c, Controllo{ID: "hd-errori", Titolo: "Temperatura dell'HD", Esito: EsitoAttenzione, Valore: fmt.Sprintf("%d °C", a.Temperatura),
				Spiegazione: "È caldo: mettilo in un posto arieggiato, non sopra il PC."})
		default:
			c = append(c, Controllo{ID: "hd-errori", Titolo: "Errori dell'HD", Esito: EsitoOK, Valore: "nessuno"})
		}
	} else if d.PNP != "" {
		c = append(c, Controllo{ID: "hd-errori", Titolo: "Errori dell'HD", Esito: EsitoInfo, Valore: "non leggibili",
			Spiegazione: "Il disco non lascia leggere i contatori degli errori (succede con molti box USB): non vuol dire che sia sano o guasto."})
	}
	if d.Totale > 0 {
		perc := float64(d.Libero) / float64(d.Totale) * 100
		val := fmt.Sprintf("%s liberi su %s", dimensione(d.Libero), dimensione(d.Totale))
		switch {
		case d.Libero < 5*gb:
			c = append(c, Controllo{ID: "hd-spazio", Titolo: "Spazio sull'HD", Esito: EsitoBlocca, Valore: val,
				Spiegazione: "L'HD è quasi pieno: le foto del telefono non entrerebbero."})
		case perc < 10:
			c = append(c, Controllo{ID: "hd-spazio", Titolo: "Spazio sull'HD", Esito: EsitoAttenzione, Valore: val,
				Spiegazione: "Resta meno del 10%: pensa presto a un disco più grande."})
		default:
			c = append(c, Controllo{ID: "hd-spazio", Titolo: "Spazio sull'HD", Esito: EsitoOK, Valore: val})
		}
	}
	switch strings.ToUpper(d.FS) {
	case "FAT32", "FAT", "VFAT":
		c = append(c, Controllo{ID: "hd-fs", Titolo: "Formato dell'HD", Esito: EsitoAttenzione, Valore: d.FS,
			Spiegazione: "FAT32 non accetta file più grandi di 4 GB: i video lunghi del telefono non si salverebbero."})
	case "EXFAT":
		c = append(c, Controllo{ID: "hd-fs", Titolo: "Formato dell'HD", Esito: EsitoInfo, Valore: d.FS,
			Spiegazione: "exFAT non è ancora stato provato dal vero con la galleria."})
	}
	return c
}

// Peggiore: l'esito più grave della lista.
func Peggiore(c []Controllo) string {
	p := EsitoOK
	for _, x := range c {
		switch {
		case x.Esito == EsitoBlocca:
			return EsitoBlocca
		case x.Esito == EsitoAttenzione:
			p = EsitoAttenzione
		}
	}
	return p
}

// dockerVecchio: la galleria collega due cartelle di uno stesso volume, e Docker lo sa fare dalla versione 26.
func dockerVecchio(versione string) bool {
	n, err := strconv.Atoi(strings.SplitN(versione, ".", 2)[0])
	return err == nil && n < 26
}

// VoltiPossibili: con meno di 6 GB la galleria va, i volti no.
func VoltiPossibili(inv Inventario) bool { return inv.RAM == 0 || float64(inv.RAM)/float64(gb) >= 5.5 }
