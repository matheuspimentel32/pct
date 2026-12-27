package web

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCampos(t *testing.T) {
	p := &Pedido{Idioma: Idioma(ptBR), Hoje: time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), form: url.Values{
		"t": {" Olá\r\nmundo\x00\x07 "}, "vazio": {"  "}, "n": {"12"}, "neg": {"-1"}, "l": {"1", "2"}, "lr": {"1", "x"},
		"d": {"2026-12-26"}, "df": {"2026-12-27"}, "dr": {"2026-02-30"}, "e": {"a"}, "s": {"sim"}, "ruim": {"\xff"},
	}}
	if v, err := p.texto("t", 20, true); err != nil || v != "Olá\nmundo" {
		t.Errorf("%q %v", v, err)
	}
	ruins := map[string]error{}
	pegar := func(n string, err error) { ruins[n] = err }
	_, e := p.texto("vazio", 5, true)
	pegar("obrigatório", e)
	_, e = p.texto("t", 3, true)
	pegar("longo", e)
	_, e = p.texto("ruim", 9, false)
	pegar("utf8", e)
	_, e = p.numero("n", 1, 11)
	pegar("fora da faixa", e)
	_, e = p.numeroID("neg")
	pegar("id negativo", e)
	_, e = p.ids("lr")
	pegar("lista", e)
	_, e = p.data("dr")
	pegar("data que não existe", e)
	_, e = p.dataPassada("df")
	pegar("futuro", e)
	_, e = p.escolha("e", "b", "c")
	pegar("escolha", e)
	for n, err := range ruins {
		var f *falha
		if !errors.As(err, &f) {
			t.Errorf("%s: esperava recusa, veio %v", n, err)
		}
	}
	if n, err := p.numero("n", 1, 12); n != 12 || err != nil {
		t.Error(n, err)
	}
	if l, err := p.ids("l"); len(l) != 2 || err != nil {
		t.Error(l, err)
	}
	if _, err := p.dataPassada("d"); err != nil {
		t.Error(err)
	}
	if !p.marcado("s") || p.marcado("e") {
		t.Error("marcado")
	}
	for v, bom := range map[string]bool{"5": true, "0": false, "-3": false, "x": false, "99999999999999999999": false} {
		p.r = mustReq(http.MethodGet, "/")
		p.r.SetPathValue("id", v)
		if _, err := p.id("id"); (err == nil) != bom {
			t.Errorf("id %q: %v", v, err)
		}
	}
	if f := new(falha); !errors.As(voltaPara(recusar("erro.data"), "/x"), &f) || f.volta != "/x" || voltaPara(nil, "/x") != nil {
		t.Error("voltaPara")
	}
	if !strings.Contains(p.T("erro.longo", 3), "3") {
		t.Error("mensagem sem o limite")
	}
}
