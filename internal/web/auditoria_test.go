package web

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

// Toda ação auditada tem nome nos dicionários, e todo nome corresponde a uma ação.
func TestAcoesTemNome(t *testing.T) {
	acao := regexp.MustCompile(`(?:\bacao(?:, ip)? :?= |[aA]uditar(?:Como)?\([^"\n]*|eventoAvulso\(|lerReporte\()"([a-z]+(?:\.[a-z]+)?)"`)
	usadas := map[string]bool{"ciclo.encerrar": true} // só em registros antigos: o ciclo deixou de fechar sozinho
	fontes, _ := filepath.Glob("*.go")
	for _, f := range fontes {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range acao.FindAllStringSubmatch(string(b), -1) {
			if strings.Contains(m[0], " acao, ") { // a ação está na variável, conferida onde ela recebe o valor
				continue
			}
			usadas[m[1]] = true
			if textos[ptBR]["acao."+m[1]] == "" {
				t.Errorf("%s: a ação %s não tem nome", f, m[1])
			}
		}
	}
	for _, x := range Idioma(ptBR).acoesAuditadas() {
		if !usadas[x[0]] {
			t.Error("nome sem uso:", x[0])
		}
	}
	if len(usadas) < 40 {
		t.Error("o teste deixou de achar as ações:", len(usadas))
	}
}

func TestAuditoriaDizQuemOndeEOQue(t *testing.T) {
	a := escola(t)
	a.s.Proxies = redes(t, "127.0.0.1/32")
	ana := a.entrarComo(1, "administrador")
	token := ana.cookies["pct"]
	mandar := func(n *navegador, caminho, corpo string) resposta {
		return n.pedir("POST", caminho, "application/x-www-form-urlencoded", strings.NewReader("csrf="+n.csrf+"&"+corpo), "X-Forwarded-For", "203.0.113.7", "User-Agent", "Navegador <b>de teste</b>\t1.0")
	}
	mandar(ana, "/pessoas/3", "admissao=2020-01-02&situacao=ativo&ranking=fora&versao=1").deu(t, 303)
	var r struct{ quem, alvo, detalhe, ip, nav, rota, pedido string }
	if err := a.dono.QueryRow(context.Background(), `SELECT p.email, a.alvo, a.detalhe, a.ip, a.navegador, a.rota, a.pedido FROM auditoria a JOIN contas c ON c.id=a.conta_id JOIN pessoas p ON p.id=c.pessoa_id WHERE acao='pessoa.alterar'`).
		Scan(&r.quem, &r.alvo, &r.detalhe, &r.ip, &r.nav, &r.rota, &r.pedido); err != nil {
		t.Fatal(err)
	}
	if r.alvo != "pessoa:3" || r.ip != "203.0.113.7" || !strings.Contains(r.nav, "de teste") || r.rota != "POST /pessoas/{id}" || len(r.pedido) != 16 ||
		!strings.Contains(r.detalhe, "ranking: area > fora") || !strings.Contains(r.detalhe, "admissão: ") || strings.Contains(r.detalhe, "situação") {
		t.Errorf("%+v", r)
	}
	tela := ana.ver("/auditoria").tem(t, "Colaborador alterado", "Colaborador: Caio Colab", "ranking: area &gt; fora", "203.0.113.7", "Ana Adm", r.quem, "Navegador &lt;b&gt;de teste", r.pedido)
	if strings.Contains(tela.corpo, "<b>de teste") {
		t.Error("o navegador informado saiu como HTML")
	}
	// filtros
	for f, tem := range map[string]bool{"quem=ana": true, "quem=203.0.113": true, "quem=ningu%C3%A9m": false, "acao=pessoa.alterar": true, "acao=logout": false, "resultado=falha": false, "de=2000-01-01": true, "ate=2000-01-01": false, "de=lixo": true} {
		if x := ana.ver("/auditoria?"+f).deu(t, 200); strings.Contains(x.corpo, "ranking: area &gt; fora") != tem {
			t.Errorf("filtro %s: esperava %v", f, tem)
		}
	}
	// tentativa de entrar: diz que falhou, sem guardar o que foi digitado
	mandar(a.anonimo(), "/entrar", "login=minha-senha-secreta&senha=outra-secreta").deu(t, 401)
	ana.ver("/auditoria?acao=login.local").tem(t, "Não identificado", "usuário inexistente", "203.0.113.7")
	csrf := ana.csrf
	for _, x := range []string{"secreta", token, csrf} {
		if a.conta(`SELECT count(*) FROM auditoria a WHERE a::text LIKE '%'||$1||'%'`, x) != 0 {
			t.Error("a auditoria guardou um segredo:", x)
		}
	}
	// páginas
	a.exec(`INSERT INTO auditoria (acao, resultado) SELECT 'logout','ok' FROM generate_series(1,150)`)
	m := regexp.MustCompile(`href="(/auditoria\?[^"]*antes=\d+[^"]*)"`).FindStringSubmatch(ana.ver("/auditoria?acao=logout").corpo)
	if m == nil {
		t.Fatal("faltou o link para os mais antigos")
	}
	if n := strings.Count(ana.ver(strings.ReplaceAll(m[1], "&amp;", "&")).corpo, "<code>logout</code>"); n != 50 {
		t.Error("segunda página:", n)
	}
}

// coletor é um SIEM de teste por HTTPS.
type coletor struct {
	mu     sync.Mutex
	corpos []string
	chaves []string
	codigo int
	h      *httptest.Server
}

func novoColetor(t *testing.T) *coletor {
	c := &coletor{codigo: 200}
	c.h = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		c.mu.Lock()
		defer c.mu.Unlock()
		if c.codigo == 200 {
			c.corpos, c.chaves = append(c.corpos, string(b)), append(c.chaves, r.Header.Get("Authorization"))
		}
		w.WriteHeader(c.codigo)
	}))
	t.Cleanup(c.h.Close)
	return c
}

func (c *coletor) tudo() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.Join(c.corpos, "")
}

func (c *coletor) responder(n int) { c.mu.Lock(); defer c.mu.Unlock(); c.codigo = n }

func TestEnvioAoSIEM(t *testing.T) {
	a := escola(t)
	ctx := context.Background()
	a.s.Simulado = true // aceita destino local
	c, novo := novoColetor(t), novoColetor(t)
	ca := string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.h.Certificate().Raw}))
	root := a.entrarComo(0, "emergencia")
	campos := func(mais ...string) []string {
		v := map[string]string{"transporte": "https", "formato": "splunk", "porta": "6514", "url": c.h.URL + "/coletor?chave=naendereco", "cabecalho1": "Authorization", "valor1": "Splunk segredo-do-siem", "certificado": ca, "ativo": "sim",
			"versao": fmt.Sprint(a.conta(`SELECT versao FROM siem`))}
		for i := 0; i+1 < len(mais); i += 2 {
			v[mais[i]] = mais[i+1]
		}
		var l []string
		for k, x := range v {
			l = append(l, k, x)
		}
		return l
	}
	root.ver("/gestao/siem").tem(t, "Desligado", "LEEF 2.0 (IBM QRadar)").naoTem(t, "Enviar registro de teste")
	for _, x := range [][2]string{{"url", "http://siem.exemplo.test"}, {"url", "https://u:s@siem.exemplo.test"}, {"url", ""}, {"certificado", "lixo"}, {"cabecalho1", "Host"}, {"cabecalho1", "a b"}, {"cabecalho1", ""}, {"valor1", ""}, {"porta", "0"}, {"formato", "x"}, {"versao", "9"}} {
		root.seguir("/gestao/siem", campos(x[0], x[1])...).tem(t, `class="falha"`)
	}
	root.seguir("/gestao/siem", campos("transporte", "syslog", "host", "https://x/")...).tem(t, "sem https nem porta")
	if a.conta(`SELECT versao FROM siem`) != 1 || a.conta(`SELECT count(*) FROM siem_fila`) != 0 {
		t.Fatal("nada deveria ter sido gravado")
	}
	root.seguir("/gestao/siem", campos()...).tem(t, "Alterações salvas", "Ligado").naoTem(t, "segredo-do-siem")
	if a.conta(`SELECT count(*) FROM siem s WHERE s::text LIKE '%segredo%' OR encode(segredo,'escape') LIKE '%segredo%'`) != 0 {
		t.Error("a chave precisa ficar cifrada")
	}
	root.seguir("/gestao/siem/testar").tem(t, "Registro de teste entregue")

	// login da root chega como gravidade 9, com origem e sem a senha
	h := a.entrarComo(0, "emergencia")
	senha, err := TrocarRoot(ctx, a.b)
	if err != nil {
		t.Fatal(err)
	}
	a.anonimo().enviar("/entrar", "login", "root", "senha", senha).deu(t, 303)
	a.exec(`UPDATE contas SET senha_estado='definida' WHERE login='root'`)
	if err := a.s.enviarSIEM(ctx); err != nil {
		t.Fatal(err)
	}
	x := c.tudo()
	for _, p := range []string{`"action":"login.root"`, `"severity":9`, `"user":"root"`, `"src_ip":"127.0.0.1"`, `"action":"siem.salvar"`, `"sourcetype":"pct:audit"`} {
		if !strings.Contains(x, p) {
			t.Errorf("faltou %s em %s", p, x)
		}
	}
	if strings.Contains(x, senha) || strings.Contains(x, "segredo-do-siem") || strings.Contains(x, "naendereco") || c.chaves[0] != "Splunk segredo-do-siem" {
		t.Error("segredo no registro, ou chave errada no envio")
	}
	if a.conta(`SELECT count(*) FROM siem_fila`) != 0 {
		t.Error("a fila deveria ter esvaziado")
	}

	// SIEM fora do ar: a fila espera, não perde nada e avisa na tela
	c.responder(503)
	root = a.entrarComo(0, "emergencia")
	root.enviar("/gestao/sessao", "minutos", "40").deu(t, 303)
	if a.s.enviarSIEM(ctx) == nil {
		t.Error("deveria acusar a falha")
	}
	root.ver("/gestao/siem").tem(t, "código 503", "<dd>1</dd>")
	c.responder(200)
	if err := a.s.enviarSIEM(ctx); err != nil || a.conta(`SELECT count(*) FROM siem_fila`) != 1 {
		t.Error("espera um minuto antes de tentar de novo:", err)
	}
	a.andar(2 * time.Minute)
	if err := a.s.enviarSIEM(ctx); err != nil || a.conta(`SELECT count(*) FROM siem_fila`) != 0 || strings.Count(c.tudo(), `"detail":"minutos: 30`) != 1 {
		t.Error("depois da volta, entrega uma vez:", err)
	}
	// duas instâncias juntas não repetem
	a.exec(`INSERT INTO auditoria (acao, resultado, detalhe) SELECT 'logout','ok','n'||i||'.' FROM generate_series(1,450) i`)
	var g sync.WaitGroup
	for range 4 {
		g.Go(func() { _ = a.s.enviarSIEM(ctx) })
	}
	g.Wait()
	if err := a.s.enviarSIEM(ctx); err != nil {
		t.Fatal(err)
	}
	if x := c.tudo(); strings.Count(x, `"detail":"n`) != 450 || strings.Index(x, `"n2."`) > strings.Index(x, `"n449."`) {
		t.Error("registros repetidos, perdidos ou fora de ordem:", strings.Count(x, `"detail":"n`))
	}

	// mudar o endereço exige a chave de novo e avisa o destino antigo; desligar também deixa rastro
	root.seguir("/gestao/siem", campos("url", novo.h.URL, "valor1", "")...).tem(t, "Informe de novo o valor")
	antes := strings.Count(c.tudo(), `"siem.salvar"`)
	root.seguir("/gestao/siem", campos("url", novo.h.URL, "certificado", ca)...).tem(t, "Alterações salvas")
	if strings.Count(c.tudo(), `"siem.salvar"`) != antes+1 {
		t.Error("o destino antigo precisa saber da mudança")
	}
	root.seguir("/gestao/siem", campos("url", novo.h.URL, "valor1", "", "ativo", "")...).tem(t, "Desligado")
	if err := a.s.enviarSIEM(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(novo.tudo(), "ativo: sim > não") {
		t.Error("o desligamento precisa chegar ao SIEM:", novo.tudo())
	}
	h.ver("/gestao")
	if a.conta(`SELECT count(*) FROM siem_fila`) != 0 {
		t.Error("desligado não enfileira")
	}
}

func TestGravidade(t *testing.T) {
	for x, g := range map[[2]string]int{{"login.root", "ok"}: 9, {"root.redefinir", "ok"}: 9, {"login.root", "falha"}: 6, {"login.sso", "ok"}: 3, {"login.sso", "negado"}: 6, {"acesso.negado", "negado"}: 6, {"siem.salvar", "ok"}: 8, {"auditoria.verificar", "falha"}: 10, {"auditoria.verificar", "ok"}: 3, {"fator.redefinir", "ok"}: 8, {"fator.conferir", "ok"}: 3, {"fator.conferir", "falha"}: 6, {"fator.conferir", "negado"}: 6, {"treino.concluir", "ok"}: 3} {
		if gravidade(x[0], x[1]) != g {
			t.Error(x, gravidade(x[0], x[1]))
		}
	}
}
