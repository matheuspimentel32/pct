package seguranca

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestSenha(t *testing.T) {
	h, err := CifrarSenha("uma frase bem longa")
	if err != nil {
		t.Fatal(err)
	}
	if !ConferirSenha(h, "uma frase bem longa") || ConferirSenha(h, "outra") || ConferirSenha("", "conta inexistente") || ConferirSenha("lixo", "x") {
		t.Fatal("conferência de senha errada")
	}
	if h2, _ := CifrarSenha("uma frase bem longa"); h == h2 {
		t.Fatal("o sal deveria variar")
	}
	for s, fraca := range map[string]bool{"curta": true, "aaaaaaaaaaaaaaaaaaaa": true, "uma frase bem longa": true, "Uma frase bem longa": true, "Uma frase bem longa 1": true, "Uma frase longa 1!": false,
		"UMA FRASE LONGA 1!": true, "uma frase longa 1!": true, "Curta 1!": true, "Aa1!Aa1!Aa1!Aa1!": true, strings.Repeat("aB1!cdef", 20): true} {
		if SenhaFraca(s) != fraca {
			t.Errorf("SenhaFraca(%q) deveria ser %v", s, fraca)
		}
	}
}

func TestCofre(t *testing.T) {
	c, err := NovoCofre(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if err != nil {
		t.Fatal(err)
	}
	x := c.Fechar("segredo", "sso")
	if s, err := c.Abrir(x, "sso"); err != nil || s != "segredo" {
		t.Fatal(s, err)
	}
	if _, err := c.Abrir(x, "outro"); err == nil {
		t.Fatal("contexto errado deveria falhar")
	}
	x[len(x)-1] ^= 1
	if _, err := c.Abrir(x, "sso"); err == nil {
		t.Fatal("texto alterado deveria falhar")
	}
	if _, err := NovoCofre("curta"); err == nil {
		t.Fatal("chave curta deveria falhar")
	}
	if !Igual("a", "a") || Igual("", "") || Igual("a", "b") {
		t.Fatal("Igual")
	}
}
