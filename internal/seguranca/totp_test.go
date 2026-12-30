package seguranca

import (
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

// Vetores do apêndice B da RFC 6238 (SHA-1), com os seis últimos dígitos dos oito publicados.
func TestVetoresDaRFC6238(t *testing.T) {
	const segredo = "12345678901234567890"
	for s, quer := range map[int64]string{59: "287082", 1111111109: "081804", 1111111111: "050471", 1234567890: "005924", 2000000000: "279037", 20000000000: "353130"} {
		agora := time.Unix(s, 0)
		if c := CodigoTOTP(segredo, PassoTOTP(agora)); c != quer {
			t.Errorf("%d: esperava %s, veio %s", s, quer, c)
		}
		if p, ok := ConferirTOTP(segredo, quer, agora, 0); !ok || p != PassoTOTP(agora) {
			t.Error("código certo recusado em", s)
		}
	}
}

func TestConferirTOTP(t *testing.T) {
	s, agora := NovoSegredoTOTP(), time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	p := PassoTOTP(agora)
	for d := int64(-3); d <= 3; d++ {
		if _, ok := ConferirTOTP(s, CodigoTOTP(s, p+d), agora, 0); ok != (d >= -1 && d <= 1) {
			t.Errorf("código de %d intervalos: aceito=%v", d, ok)
		}
	}
	if _, ok := ConferirTOTP(s, CodigoTOTP(s, p), agora, p); ok {
		t.Error("código repetido foi aceito")
	}
	if _, ok := ConferirTOTP(s, CodigoTOTP(s, p-1), agora, p); ok {
		t.Error("código anterior ao último usado foi aceito")
	}
	for _, c := range []string{"", "0", "00000", "0000000", "abcdef", CodigoTOTP(s, p) + " ", CodigoTOTP(NovoSegredoTOTP(), p+9)} {
		if _, ok := ConferirTOTP(s, c, agora, 0); ok {
			t.Errorf("%q foi aceito", c)
		}
	}
	if len(s) != 20 || s == NovoSegredoTOTP() {
		t.Error("segredo curto ou repetido")
	}
}

func TestEnderecoECodigos(t *testing.T) {
	u, err := url.Parse(EnderecoTOTP("PCT", "a&secret=x?/#b@exemplo.test", "12345678901234567890"))
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/PCT:a&secret=x?/#b@exemplo.test" || u.Query().Get("issuer") != "PCT" || u.Fragment != "" {
		t.Error("endereço:", u, err)
	}
	if l := u.Query()["secret"]; len(l) != 1 || l[0] != "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ" {
		t.Error("segredo no endereço:", l)
	}
	vistos := map[string]bool{}
	for _, c := range CodigosDeRecuperacao(200) {
		if !regexp.MustCompile(`^[A-Z2-7]{4}-[A-Z2-7]{4}-[A-Z2-7]{4}$`).MatchString(c) || vistos[c] {
			t.Error("código de recuperação:", c)
		}
		vistos[c] = true
		if LimparCodigo(" "+strings.ToLower(c)+"\n") != strings.ReplaceAll(c, "-", "") {
			t.Error("o código digitado em minúsculas deveria valer:", c)
		}
	}
}
