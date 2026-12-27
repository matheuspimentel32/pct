package main

import (
	"context"
	"testing"
)

func TestSoLocal(t *testing.T) {
	for e, quer := range map[string]bool{"127.0.0.1:8091": true, "[::1]:8091": true, "0.0.0.0:8091": false, ":8091": false, "192.168.0.10:8091": false, "exemplo.test:80": false, "x": false} {
		if (soLocal(e) == nil) != quer {
			t.Error(e)
		}
	}
	t.Setenv("PCT_AMBIENTE", "producao")
	if rodar(context.Background(), []string{"servir"}) == nil {
		t.Error("fora do ambiente de teste, o simulador não pode subir")
	}
}
