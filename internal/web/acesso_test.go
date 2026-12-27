package web

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPrimeiroAcessoDaRoot(t *testing.T) {
	a := novoAmbiente(t)
	senha, err := CriarRoot(context.Background(), a.b)
	if err != nil || senha == "" {
		t.Fatal(senha, err)
	}
	if s, _ := CriarRoot(context.Background(), a.b); s != "" {
		t.Fatal("a segunda chamada não deveria trocar a senha")
	}
	n := a.anonimo()
	n.ver("/").deu(t, 303)
	n.enviar("/entrar", "login", "root", "senha", "errada").deu(t, 401).tem(t, "Login ou senha incorretos")
	n.enviar("/entrar", "login", "outra", "senha", senha).deu(t, 401).tem(t, "Login ou senha incorretos")
	r := n.enviar("/entrar", "login", "root", "senha", senha).deu(t, 303)
	if c := r.cab.Get("Set-Cookie"); !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") {
		t.Error("cookie sem proteção:", c)
	}
	// senha inicial: tudo leva à troca
	if l := n.ver("/gestao").cab.Get("Location"); l != "/senha" {
		t.Error("deveria exigir a troca, foi para", l)
	}
	csrf := a.txt(`SELECT csrf FROM sessoes`)
	n.csrf = csrf
	n.seguir("/senha", "atual", senha, "nova", "curta", "repetir", "curta").tem(t, "é fraca")
	n.seguir("/senha", "atual", "x", "nova", "uma frase bem longa", "repetir", "uma frase bem longa").tem(t, "atual está incorreta")
	n.seguir("/senha", "atual", senha, "nova", "uma frase bem longa", "repetir", "uma frase bem longe").tem(t, "não são iguais")
	n.seguir("/senha", "atual", senha, "nova", "uma frase bem longa", "repetir", "uma frase bem longa").deu(t, 200).tem(t, "Senha alterada", "Conta de emergência")
	n.ver("/gestao/emergencia").tem(t, "Definida", "root")
	// redefinir derruba a própria sessão e mostra a senha uma vez
	r = n.enviar("/gestao/emergencia/redefinir").deu(t, 200)
	r.tem(t, "não será mostrada de novo")
	n.ver("/gestao").deu(t, 303)
	if a.conta(`SELECT count(*) FROM auditoria WHERE acao='login.root' AND resultado='falha'`) != 2 || a.conta(`SELECT count(*) FROM auditoria WHERE acao='root.redefinir'`) != 1 {
		t.Error("faltou auditoria do login")
	}
	if strings.Contains(a.log.String(), senha) {
		t.Error("a senha foi para o log")
	}
}

func TestLimiteDeLogin(t *testing.T) {
	a := novoAmbiente(t)
	senha, _ := CriarRoot(context.Background(), a.b)
	n := a.anonimo()
	for range limiteFalhas {
		n.enviar("/entrar", "login", "root", "senha", "errada").deu(t, 401)
	}
	n.enviar("/entrar", "login", "root", "senha", senha).deu(t, 429)
	a.andar(janelaDeFalhas + time.Minute)
	n.enviar("/entrar", "login", "root", "senha", senha).deu(t, 303)
}

func TestSessaoExpira(t *testing.T) {
	a := novoAmbiente(t)
	n := a.entrarComo(0, "emergencia")
	n.ver("/gestao").deu(t, 200)
	a.andar(10 * time.Minute)
	n.ver("/gestao").deu(t, 200)
	a.andar(16 * time.Minute)
	n.ver("/gestao").deu(t, 303)
	n = a.entrarComo(0, "emergencia")
	for range 5 {
		a.andar(14 * time.Minute)
		n.ver("/gestao")
	}
	n.ver("/gestao").deu(t, 303) // passou de uma hora, mesmo em uso
	n = a.entrarComo(0, "emergencia")
	n.enviar("/sair").deu(t, 303)
	if a.conta(`SELECT count(*) FROM sessoes`) != 0 {
		t.Error("sair deveria apagar a sessão")
	}
}

func TestCSRFeOrigem(t *testing.T) {
	a := novoAmbiente(t)
	n, outro := a.entrarComo(0, "emergencia"), a.entrarComo(0, "emergencia")
	certo := n.csrf
	for _, c := range []string{"", outro.csrf, "x"} {
		n.csrf = c
		n.enviar("/gestao/emergencia/redefinir").deu(t, 403)
	}
	n.csrf = certo
	n.pedir("POST", "/idioma", "application/x-www-form-urlencoded", strings.NewReader("idioma=en-US&volta=/"), "Sec-Fetch-Site", "cross-site").deu(t, 403)
	n.pedir("POST", "/idioma", "application/x-www-form-urlencoded", strings.NewReader("idioma=en-US&volta=/"), "Origin", "https://outro.test").deu(t, 403)
	n.enviar("/gestao/emergencia/redefinir").deu(t, 200)
}

func TestIdiomaEVolta(t *testing.T) {
	a := novoAmbiente(t)
	n := a.anonimo()
	n.pedir("GET", "/entrar", "", nil, "Accept-Language", "en-GB,en;q=0.9").tem(t, `lang="en-US"`, "Sign in")
	n.pedir("GET", "/entrar", "", nil, "Accept-Language", "de").tem(t, `lang="pt-BR"`)
	n.enviar("/idioma", "idioma", "en-US", "volta", "/entrar").deu(t, 303)
	n.pedir("GET", "/entrar", "", nil, "Accept-Language", "pt-BR").tem(t, `lang="en-US"`)
	for v, certo := range map[string]string{"/treinos?a=1": "/treinos?a=1", "//outro.test": "/", "/\\outro.test": "/", "https://outro.test": "/", "/\t/outro.test": "/", "/a\n": "/", "": "/", "/\x7f": "/"} {
		if g := caminhoLocal(v); g != certo {
			t.Errorf("caminhoLocal(%q) = %q", v, g)
		}
	}
}

func TestCabecalhosEstaticoESaude(t *testing.T) {
	a := novoAmbiente(t)
	n := a.anonimo()
	r := n.ver("/entrar").deu(t, 200)
	for k, v := range map[string]string{"Content-Security-Policy": "default-src 'none'", "X-Content-Type-Options": "nosniff", "X-Frame-Options": "DENY", "Cache-Control": "no-store"} {
		if !strings.Contains(r.cab.Get(k), v) {
			t.Errorf("%s: %q", k, r.cab.Get(k))
		}
	}
	if r.cab.Get("Strict-Transport-Security") != "" {
		t.Error("HSTS só com https")
	}
	s := &Servidor{Opcoes: a.s.Opcoes, seguro: true, origem: a.s.origem}
	g := &gravadorTeste{h: http.Header{}}
	s.proteger(http.HandlerFunc(s.saude)).ServeHTTP(g, mustReq("GET", "/saude"))
	if g.h.Get("Strict-Transport-Security") == "" || s.nomeCookie() != "__Host-pct" {
		t.Error("faltou proteção em https")
	}
	n.ver("/estatico/estilo.css").deu(t, 200).tem(t, "--marca")
	n.ver("/estatico/").deu(t, 404)
	n.ver("/estatico/nada.css").deu(t, 404)
	n.ver("/saude").deu(t, 200).tem(t, `{"ok":true}`)
	n.ver("/nao-existe").deu(t, 404).tem(t, "não existe")
	a.b.Close()
	n.ver("/saude").deu(t, 503).naoTem(t, "pool")
	a.entrarBancoFechado(n)
}

func (a *ambiente) entrarBancoFechado(n *navegador) {
	n.cookies["pct"] = strings.Repeat("a", 43)
	r := n.ver("/")
	r.deu(a.t, 500).naoTem(a.t, "closed pool")
}

func TestOrigemAtrasDeProxy(t *testing.T) {
	a := novoAmbiente(t)
	r := mustReq("GET", "/")
	r.RemoteAddr = "10.0.0.9:1234"
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 203.0.113.7")
	if ip := a.s.ipOrigem(r); ip != "10.0.0.9" {
		t.Error("sem proxy configurado, o cabeçalho não vale:", ip)
	}
	a.s.Proxies = redes(t, "10.0.0.0/8")
	if ip := a.s.ipOrigem(r); ip != "203.0.113.7" {
		t.Error("deveria usar o último endereço antes do proxy:", ip)
	}
}
