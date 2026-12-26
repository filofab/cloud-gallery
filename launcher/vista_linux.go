//go:build linux

package main

import (
	"context"
	"time"
)

// Su Linux Docker usa i dischi del computer senza una macchina virtuale: per ora collegamenti diretti (fase 3).
func eseguiWSL(context.Context, string, bool, string) (string, error) { return "", errVistaAssente }

func distribuzioniAccese(context.Context) []string { return nil }

func chiTiene(context.Context, string, time.Time) []string { return nil }
