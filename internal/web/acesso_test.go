package web

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"
)

const senhaBoa = "Uma frase longa 1!"

func TestPrimeiroAcessoDaRoot(t *testing.T) {
	a := novoAmbiente(t)
	if criou, err := CriarRoot(context.Background(), a.b); err != nil || !criou {
		t.Fatal(criou, err)
	}
	n := a.anonimo()
	n.ver("/").deu(t, 303)
	n.ver("/entrar").tem(t, `name="login"`, `type="password"`).naoTem(t, "mergência", "Microsoft")
	n.enviar("/entrar", "login", "root", "senha", "errada").deu(t, 401).tem(t, "Usuário ou senha incorretos")
	n.enviar("/entrar", "login", "outra", "senha", "root").deu(t, 401).tem(t, "Usuário ou senha incorretos")
	r := n.enviar("/entrar", "login", "root", "senha", "root").deu(t, 303)
	if c := r.cab.Get("Set-Cookie"); !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Lax") {
		t.Error("cookie sem proteção:", c)
	}
	// senha de fábrica: tudo leva à troca, inclusive um envio direto
	n.csrf = a.txt(`SELECT csrf FROM sessoes`)
	for _, c := range []string{"/gestao", "/", "/auditoria", "/pessoas"} {
		if l := n.ver(c).deu(t, 303).cab.Get("Location"); l != "/senha" {
			t.Error("deveria exigir a troca, foi para", l)
		}
	}
	if l := n.enviar("/gestao/sessao", "minutos", "60").cab.Get("Location"); l != "/senha" || a.conta(`SELECT sessao_minutos FROM configuracao`) != 30 {
		t.Error("nada pode ser alterado antes da troca:", l)
	}
	n.ver("/senha").tem(t, "no mínimo 14 caracteres", "maiúsculas", "minúsculas", "números", "especiais")
	for _, x := range []struct{ atual, nova, repetir, aviso string }{
		{"root", "root", "root", "não atende à regra"}, {"root", "curta", "curta", "não atende à regra"},
		{"root", "uma frase longa 1!", "uma frase longa 1!", "não atende à regra"}, {"root", "Uma frase longa um", "Uma frase longa um", "não atende à regra"},
		{"x", senhaBoa, senhaBoa, "atual está incorreta"}, {"root", senhaBoa, senhaBoa + "x", "não são iguais"},
	} {
		n.seguir("/senha", "atual", x.atual, "nova", x.nova, "repetir", x.repetir).tem(t, x.aviso)
	}
	n.seguir("/senha", "atual", "root", "nova", senhaBoa, "repetir", senhaBoa).deu(t, 200).tem(t, "Senha alterada").naoTem(t, "mergência")
	a.anonimo().enviar("/entrar", "login", "root", "senha", "root").deu(t, 401)
	// reiniciar o sistema não devolve a senha de fábrica
	if criou, _ := CriarRoot(context.Background(), a.b); criou {
		t.Fatal("a segunda chamada não deveria mexer na conta")
	}
	a.anonimo().enviar("/entrar", "login", "root", "senha", "root").deu(t, 401)
	// senha perdida: a provisória é aleatória e derruba as sessões
	nova, err := TrocarRoot(context.Background(), a.b)
	if err != nil || len(nova) < 20 {
		t.Fatal(nova, err)
	}
	n.ver("/gestao").deu(t, 303)
	n.enviar("/entrar", "login", "root", "senha", nova).deu(t, 303)
	if l := n.ver("/gestao").cab.Get("Location"); l != "/senha" {
		t.Error("a provisória também exige troca:", l)
	}
	for _, x := range []string{nova, senhaBoa} {
		if strings.Contains(a.log.String(), x) || a.conta(`SELECT count(*) FROM auditoria a WHERE a::text LIKE '%'||$1||'%'`, x) != 0 {
			t.Error("a senha foi para o log")
		}
	}
}

func TestLimiteDeLogin(t *testing.T) {
	a := novoAmbiente(t)
	if _, err := CriarRoot(context.Background(), a.b); err != nil {
		t.Fatal(err)
	}
	n := a.anonimo()
	for range limiteFalhas {
		n.enviar("/entrar", "login", "root", "senha", "errada").deu(t, 401)
	}
	n.enviar("/entrar", "login", "root", "senha", "root").deu(t, 429)
	a.andar(janelaDeFalhas + time.Minute)
	n.enviar("/entrar", "login", "root", "senha", "root").deu(t, 303)
}

// Quem pega uma sessão aberta não pode usar a troca de senha para adivinhar a senha atual.
func TestLimiteNaTrocaDeSenha(t *testing.T) {
	a := novoAmbiente(t)
	if _, err := CriarRoot(context.Background(), a.b); err != nil {
		t.Fatal(err)
	}
	const outra, muitas = "Outra frase longa 2!", "Muitas tentativas com a senha atual errada"
	entrar := func(senha string) *navegador {
		n, r := a.comSenha("root", senha)
		r.deu(t, 303)
		return n
	}
	trocar := func(n *navegador, atual, nova string) resposta {
		return n.seguir("/senha", "atual", atual, "nova", nova, "repetir", nova)
	}
	trocar(entrar("root"), "root", senhaBoa).tem(t, "Senha alterada")
	n, irma := entrar(senhaBoa), entrar(senhaBoa)
	_, senhaBia := a.novoUsuario(n, "Bia Local", biaEmail, "colaboradores")
	bia, _ := a.comSenha(biaEmail, senhaBia)

	// envios simultâneos, por duas sessões, também não passam do limite
	var g sync.WaitGroup
	const limiteTroca = 10 // o padrão
	for i := range limiteTroca + 6 {
		g.Go(func() {
			[]*navegador{n, irma}[i%2].enviar("/senha", "atual", "errada", "nova", outra, "repetir", outra)
		})
	}
	g.Wait()
	conta := func(resultado string) int {
		return a.conta(`SELECT count(*) FROM auditoria WHERE acao='senha.trocar' AND resultado=$1`, resultado)
	}
	if f, b := conta("falha"), conta("negado"); f != limiteTroca || b != 6 {
		t.Error("conferidas e bloqueadas:", f, b)
	}
	// bloqueada, nem a senha certa troca; o login e as outras contas seguem normais
	for _, x := range []*navegador{n, irma, entrar(senhaBoa)} {
		trocar(x, senhaBoa, outra).tem(t, muitas, "Aguarde 15 minutos").naoTem(t, "Senha alterada")
	}
	trocar(bia, senhaBia, senhaBoa).tem(t, "Senha alterada")
	a.andar(janelaDeFalhas + time.Second)
	trocar(n, "errada", outra).tem(t, "atual está incorreta")
	trocar(n, senhaBoa, outra).tem(t, "Senha alterada")

	// senha redefinida pela administração: a contagem recomeça, e quem foi bloqueado não espera
	for range limiteTroca {
		trocar(n, "errada", senhaBoa).tem(t, "atual está incorreta")
	}
	trocar(n, outra, senhaBoa).tem(t, muitas)
	nova, err := TrocarRoot(context.Background(), a.b)
	if err != nil {
		t.Fatal(err)
	}
	trocar(entrar(nova), nova, senhaBoa).tem(t, "Senha alterada")
	if a.conta(`SELECT count(*) FROM auditoria a WHERE a::text LIKE '%errada%'`) != 0 {
		t.Error("o que foi digitado não pode ir para a auditoria")
	}
}

// Os dois números mudam no painel, valem na hora e ficam na auditoria.
func TestLimiteDaTrocaConfiguravel(t *testing.T) {
	a := novoAmbiente(t)
	if _, err := CriarRoot(context.Background(), a.b); err != nil {
		t.Fatal(err)
	}
	n, _ := a.comSenha("root", "root")
	n.seguir("/senha", "atual", "root", "nova", senhaBoa, "repetir", senhaBoa).tem(t, "Senha alterada")
	n.ver("/gestao/sessao").tem(t, `name="erros" min="3" max="50" value="10"`, `max="1440" value="15"`)
	for _, x := range [][3]string{{"2", "15", "entre 3 e 50"}, {"51", "15", "entre 3 e 50"}, {"", "15", "entre 3 e 50"}, {"5", "4", "entre 5 e 1440"}, {"5", "1441", "entre 5 e 1440"}, {"5", "x", "entre 5 e 1440"}} {
		n.seguir("/gestao/sessao/senha", "erros", x[0], "minutos", x[1]).tem(t, x[2], `value="10"`)
	}
	errar := func(vezes int) {
		for range vezes {
			n.seguir("/senha", "atual", "errada", "nova", senhaBoa, "repetir", senhaBoa).tem(t, "atual está incorreta")
		}
	}
	mudar := func(erros, minutos string) {
		n.seguir("/gestao/sessao/senha", "erros", erros, "minutos", minutos).tem(t, "Alterações salvas", `value="`+erros+`"`, `value="`+minutos+`"`)
	}
	mudar("3", "20")
	errar(3)
	n.seguir("/senha", "atual", senhaBoa, "nova", "x", "repetir", "x").tem(t, "Aguarde 20 minutos")
	mudar("4", "20") // aumentar o limite libera na hora
	errar(1)
	a.andar(16 * time.Minute)
	n.seguir("/senha", "atual", "errada", "nova", "x", "repetir", "x").tem(t, "Aguarde 20 minutos")
	a.andar(5 * time.Minute)
	errar(1)
	if d := a.txt(`SELECT string_agg(detalhe, ' | ' ORDER BY id) FROM auditoria WHERE acao='senha.limite'`); d != "erros: 10 > 3; minutos: 15 > 20 | erros: 3 > 4" {
		t.Error("a auditoria precisa mostrar o antes e o depois:", d)
	}
}

func TestSessaoExpira(t *testing.T) {
	a := novoAmbiente(t)
	a.exec(`INSERT INTO pessoas (id, nome, email) VALUES (901,'Teste Um','um@exemplo.test')`)
	for _, entrar := range []func() *navegador{func() *navegador { return a.entrarComo(0, "emergencia") }, func() *navegador { return a.entrarComo(901, "administrador") }} {
		n := entrar()
		a.andar(29 * time.Minute)
		n.ver("/gestao").deu(t, 200)
		a.andar(31 * time.Minute)
		n.ver("/gestao").deu(t, 303)
		n = entrar()
		for range 19 { // 7 horas e 55 minutos em uso
			a.andar(25 * time.Minute)
			n.ver("/gestao").deu(t, 200)
		}
		a.andar(6 * time.Minute)
		n.ver("/gestao").deu(t, 303)
	}
	if x := a.conta(`SELECT count(*) FROM auditoria WHERE acao='sessao.expirar'`); x != 4 {
		t.Error("as sessões encerradas ficam na auditoria:", x)
	}
	// o tempo é configurável e vale na hora, para todos
	n, outra := a.entrarComo(0, "emergencia"), a.entrarComo(901, "administrador")
	for _, x := range []string{"4", "121", "x", ""} {
		n.seguir("/gestao/sessao", "minutos", x).tem(t, "entre 5 e 120")
	}
	n.seguir("/gestao/sessao", "minutos", "10").tem(t, "Alterações salvas", `value="10"`)
	if a.txt(`SELECT detalhe FROM auditoria WHERE acao='sessao.salvar'`) != "minutos: 30 > 10" {
		t.Error("a auditoria precisa mostrar o antes e o depois")
	}
	a.andar(11 * time.Minute)
	outra.ver("/gestao").deu(t, 303)
	n = a.entrarComo(0, "emergencia")
	n.enviar("/sair").deu(t, 303)
	n.ver("/gestao").deu(t, 303)
}

func TestCSRFeOrigem(t *testing.T) {
	a := novoAmbiente(t)
	n, outro := a.entrarComo(0, "emergencia"), a.entrarComo(0, "emergencia")
	certo := n.csrf
	for _, c := range []string{"", outro.csrf, "x"} {
		n.csrf = c
		n.enviar("/gestao/sessao", "minutos", "10").deu(t, 403)
	}
	if a.conta(`SELECT sessao_minutos FROM configuracao`) != 30 {
		t.Error("envio sem CSRF válido foi gravado")
	}
	n.csrf = certo
	n.pedir("POST", "/idioma", "application/x-www-form-urlencoded", strings.NewReader("idioma=en-US&volta=/"), "Sec-Fetch-Site", "cross-site").deu(t, 403)
	n.pedir("POST", "/idioma", "application/x-www-form-urlencoded", strings.NewReader("idioma=en-US&volta=/"), "Origin", "https://outro.test").deu(t, 403)
	n.enviar("/gestao/sessao", "minutos", "10").deu(t, 303)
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
	if i := n.ver("/favicon.ico").deu(t, 200); i.cab.Get("Content-Type") != "image/x-icon" || i.corpo != n.ver("/estatico/favicon.ico").corpo {
		t.Error("o navegador pede /favicon.ico na raiz")
	}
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
