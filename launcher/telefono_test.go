package main

import (
	"regexp"
	"strconv"
	"strings"
	"testing"

	"rsc.io/qr"
)

// Il disegno del QR deve corrispondere punto per punto al codice generato, con 4 moduli di margine bianco.
func TestDisegnoQR(t *testing.T) {
	for _, testo := range []string{linkAppStore, linkGooglePlay, "http://galleria.local:2284", "http://192.168.8.244:2284"} {
		s, err := svgQR(testo)
		if err != nil {
			t.Fatal(err)
		}
		c, _ := qr.Encode(testo, qr.M)
		if !strings.Contains(s, "viewBox=\"0 0 "+strconv.Itoa(c.Size+8)+" "+strconv.Itoa(c.Size+8)+"\"") {
			t.Errorf("%s: margine sbagliato", testo)
		}
		nero := map[[2]int]bool{}
		for _, m := range regexp.MustCompile(`M(\d+) (\d+)h(\d+)v1h-(\d+)z`).FindAllStringSubmatch(s, -1) {
			x, _ := strconv.Atoi(m[1])
			y, _ := strconv.Atoi(m[2])
			n, _ := strconv.Atoi(m[3])
			for i := 0; i < n; i++ {
				nero[[2]int{x + i - 4, y - 4}] = true
			}
		}
		for y := 0; y < c.Size; y++ {
			for x := 0; x < c.Size; x++ {
				if nero[[2]int{x, y}] != c.Black(x, y) {
					t.Fatalf("%s: modulo %d,%d diverso", testo, x, y)
				}
			}
		}
	}
}
