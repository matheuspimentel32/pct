package web

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"pct/internal/simulador"
)

const (
	gColab = "00000000-0000-4000-8000-0000000000a1"
	gVis   = "00000000-0000-4000-8000-0000000000a2"
	gCont  = "00000000-0000-4000-8000-0000000000a3"
	gAdm   = "00000000-0000-4000-8000-0000000000a4"
)

func oid(n int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", n) }

// comSimulador liga o servidor de teste a um Entra fictício e deixa a root com senha definida.
func comSimulador(t *testing.T) (*ambiente, *simulador.Simulador) {
	a := novoAmbiente(t)
	s := simulador.Novo()
	s.Locatario, s.Cliente, s.Segredo = "20000000-0000-4000-8000-000000000001", "20000000-0000-4000-8000-000000000002", "segredo-de-teste"
	s.Grupos = map[string]string{gColab: "colab", gVis: "vis", gCont: "cont", gAdm: "adm"}
	s.PorPagina = 2
	s.Pessoas = []simulador.Pessoa{
		{ID: oid(1), Nome: "Ana Teste", Email: "Ana@Exemplo.test", Departamento: "Segurança", Admissao: "2020-01-10", Grupos: []string{gColab, gAdm}},
		{ID: oid(2), Nome: "Beto Teste", Email: "beto@exemplo.test", Departamento: "Vendas", Grupos: []string{gColab}},
		{ID: oid(3), Nome: "Caio Teste", Email: "caio@exemplo.test", Departamento: "vendas", Grupos: []string{gColab, gVis}},
		{ID: oid(4), Nome: "Duda Sem Grupo", Email: "duda@exemplo.test"},
		{ID: oid(5), Nome: "Edu Teste", Email: "edu@exemplo.test", Departamento: "Vendas", Grupos: []string{gColab}},
	}
	h := httptest.NewServer(s)
	t.Cleanup(h.Close)
	s.URL, a.s.EntraURL, a.s.GraphURL = h.URL, h.URL, h.URL
	return a, s
}

func camposSSO(s *simulador.Simulador, extra ...string) []string {
	return append([]string{"versao", "0", "locatario", s.Locatario, "cliente", s.Cliente, "segredo", s.Segredo, "vence", "2027-06-30",
		"grupo_colaboradores", gColab, "grupo_visualizador", gVis, "grupo_conteudo", gCont, "grupo_administrador", gAdm}, extra...)
}

func ativarSSOdeTeste(t *testing.T, a *ambiente, s *simulador.Simulador) *navegador {
	r := a.entrarComo(0, "emergencia")
	r.seguir("/gestao/sso", camposSSO(s)...).tem(t, "Alteração salva")
	r.seguir("/gestao/sso/testar").tem(t, "Conexão testada")
	r.seguir("/gestao/sso/ativar", "versao", "1").tem(t, "Login corporativo ativado")
	return r
}

// login percorre o caminho completo: PCT, simulador e volta.
func (a *ambiente) login(s *simulador.Simulador, pessoa string, mexer func(volta *url.URL)) (*navegador, resposta) {
	a.t.Helper()
	n := a.anonimo()
	r := n.ver("/sso/entrar?volta=/pessoas").deu(a.t, 303)
	x := &navegador{a: a, cookies: map[string]string{}}
	ida, err := url.Parse(r.cab.Get("Location"))
	if err != nil || !strings.HasPrefix(ida.String(), s.URL) {
		a.t.Fatal(ida, err)
	}
	q := ida.Query()
	for _, k := range []string{"state", "nonce", "code_challenge"} {
		if len(q.Get(k)) < 40 {
			a.t.Error("login sem", k)
		}
	}
	q.Set("pessoa", pessoa)
	h := a.h.URL
	a.h.URL = s.URL
	r = x.ver(ida.Path + "?" + q.Encode())
	a.h.URL = h
	if r.status != 302 {
		return n, r
	}
	v, _ := url.Parse(r.cab.Get("Location"))
	if mexer != nil {
		mexer(v)
	}
	return n, n.ver(v.RequestURI())
}

func TestLoginCorporativo(t *testing.T) {
	a, s := comSimulador(t)
	n := a.anonimo()
	n.ver("/sso/entrar").deu(t, 409)
	root := a.entrarComo(0, "emergencia")
	root.seguir("/gestao/sso/testar").tem(t, "Não há alteração")
	root.seguir("/gestao/sso", camposSSO(s, "grupo_visualizador", gColab)...) // o primeiro valor vale
	root.seguir("/gestao/sso", camposSSO(s)...).tem(t, "Outra pessoa alterou")
	root.seguir("/gestao/sso/ativar", "versao", "1").tem(t, "Teste a alteração")
	n.ver("/sso/entrar").deu(t, 409)
	root.seguir("/gestao/sso/testar").tem(t, "Conexão testada")
	pg := root.seguir("/gestao/sso/ativar", "versao", "1").tem2(t, "ativado")
	if strings.Contains(pg.corpo, s.Segredo) {
		t.Error("o segredo voltou para a tela")
	}
	if a.conta(`SELECT count(*) FROM sso_config WHERE position('segredo-de-teste'::bytea in segredo) > 0`) != 0 {
		t.Error("o segredo está em texto aberto no banco")
	}

	// com a senha inicial da root, o login corporativo fica bloqueado
	a.exec(`UPDATE contas SET senha_estado='inicial' WHERE login='root'`)
	n.ver("/entrar").naoTem(t, "/sso/entrar")
	n.ver("/sso/entrar").deu(t, 409)
	a.exec(`UPDATE contas SET senha_estado='definida' WHERE login='root'`)
	n.ver("/entrar?volta=/pessoas").tem(t, "/sso/entrar?volta=%2fpessoas")

	ana, r := a.login(s, oid(1), nil)
	r.deu(t, 303)
	if r.cab.Get("Location") != "/pessoas" {
		t.Error("deveria voltar para a tela pedida:", r.cab.Get("Location"))
	}
	ana.ver("/pessoas").deu(t, 200).tem(t, "Ana Teste", "ana@exemplo.test", "Segurança")
	if a.txt(`SELECT admissao::text FROM pessoas WHERE email='ana@exemplo.test'`) != "2020-01-10" {
		t.Error("admissão do diretório")
	}
	beto, _ := a.login(s, oid(2), nil)
	beto.ver("/").deu(t, 200)
	beto.ver("/pessoas").deu(t, 404)

	_, r = a.login(s, oid(4), nil)
	r.deu(t, 403).tem(t, "não tem acesso")
	if a.conta(`SELECT count(*) FROM pessoas WHERE entra_id=$1`, oid(4)) != 0 {
		t.Error("quem não tem grupo não deveria ser cadastrado")
	}

	// papel retirado no Entra vale no próximo login; retirado no PCT, na próxima página
	s.Pessoas[1].Grupos = nil
	_, r = a.login(s, oid(2), nil)
	r.deu(t, 403)
	beto.ver("/").deu(t, 303)

	// desligado no PCT não entra, mesmo ativo no Entra
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE entra_id=$1`, oid(1))
	ana.ver("/").deu(t, 303)
	_, r = a.login(s, oid(1), nil)
	r.deu(t, 403)
	if a.txt(`SELECT situacao FROM pessoas WHERE entra_id=$1`, oid(1)) != "desligado" {
		t.Error("o login desfez o desligamento")
	}
}

func (r resposta) tem2(t *testing.T, p ...string) resposta { t.Helper(); r.tem(t, p...); return r }

func TestAtaquesAoLogin(t *testing.T) {
	a, s := comSimulador(t)
	ativarSSOdeTeste(t, a, s)
	recusado := func(nome string, r resposta, status int) {
		t.Helper()
		if r.status != status {
			t.Errorf("%s: esperava %d, veio %d", nome, status, r.status)
		}
	}
	_, r := a.login(s, oid(1), func(v *url.URL) { q := v.Query(); q.Set("state", "outro"); v.RawQuery = q.Encode() })
	recusado("state trocado", r, 400)
	_, r = a.login(s, oid(1), func(v *url.URL) { q := v.Query(); q.Set("code", "inventado"); v.RawQuery = q.Encode() })
	recusado("código inventado", r, 401)
	_, r = a.login(s, oid(1), func(v *url.URL) {
		q := v.Query()
		q.Del("code")
		q.Set("error", "access_denied")
		v.RawQuery = q.Encode()
	})
	recusado("recusa no Entra", r, 401)
	_, r = a.login(s, oid(1), func(*url.URL) { a.andar(11 * time.Minute) })
	recusado("login demorado", r, 400)
	// o retorno só serve uma vez e só no navegador que começou o login
	var volta string
	n, r := a.login(s, oid(1), func(v *url.URL) { volta = v.RequestURI() })
	recusado("login bom", r, 303)
	recusado("retorno repetido", n.ver(volta), 400)
	recusado("outro navegador", a.anonimo().ver(volta), 400)

	for nome, f := range map[string]func(map[string]any){
		"outro locatário":  func(c map[string]any) { c["tid"] = oid(9) },
		"outro aplicativo": func(c map[string]any) { c["aud"] = oid(9) },
		"outro emissor":    func(c map[string]any) { c["iss"] = "https://outro.test" },
		"nonce trocado":    func(c map[string]any) { c["nonce"] = "x" },
		"sem nonce":        func(c map[string]any) { delete(c, "nonce") },
		"token vencido":    func(c map[string]any) { c["exp"] = time.Now().Add(-time.Hour).Unix() },
		"sem oid":          func(c map[string]any) { delete(c, "oid") },
	} {
		s.Alterar = f
		_, r := a.login(s, oid(1), nil)
		recusado(nome, r, 401)
	}
	s.Alterar = nil
	s.Assinar = func(b []byte) (string, []byte) { return `{"alg":"none"}`, nil }
	_, r = a.login(s, oid(1), nil)
	recusado("sem assinatura", r, 401)
	s.Assinar = func(b []byte) (string, []byte) {
		m := hmac.New(sha256.New, []byte(s.Cliente))
		m.Write(b)
		return `{"alg":"HS256","kid":"teste"}`, m.Sum(nil)
	}
	_, r = a.login(s, oid(1), nil)
	recusado("assinatura com HS256", r, 401)
	s.Assinar = nil
	s.Falhar["checkMemberGroups"] = 500
	_, r = a.login(s, oid(1), nil)
	recusado("diretório fora do ar", r, 502)
	delete(s.Falhar, "checkMemberGroups")
	if l := a.log.String(); strings.Contains(l, s.Segredo) || strings.Contains(l, "ana@") || strings.Contains(l, oid(1)) {
		t.Error("o log tem segredo ou dado pessoal")
	}
}

func TestConfiguracaoSSO(t *testing.T) {
	a, s := comSimulador(t)
	r := a.entrarComo(0, "emergencia")
	trocar := func(k, v string) []string {
		c := camposSSO(s)
		for i := 0; i < len(c); i += 2 {
			if c[i] == k {
				c[i+1] = v
			}
		}
		return c
	}
	r.seguir("/gestao/sso", trocar("locatario", "../../outro")...).tem(t, "ID válido")
	r.seguir("/gestao/sso", trocar("grupo_visualizador", gAdm)...).tem(t, "grupo diferente")
	r.seguir("/gestao/sso", trocar("vence", "2026-12-25")...).tem(t, "já venceu")
	r.seguir("/gestao/sso", trocar("segredo", "")...).tem(t, "Informe o segredo")
	r.seguir("/gestao/sso", trocar("segredo", "errado")...).tem(t, "Alteração salva")
	r.seguir("/gestao/sso/testar").tem(t, "O teste falhou")
	r.seguir("/gestao/sso", append(trocar("versao", "1"), "x", "")...).tem(t, "Alteração salva")
	r.seguir("/gestao/sso/testar").tem(t, "Conexão testada")
	// mudar depois do teste exige testar de novo
	r.seguir("/gestao/sso", trocar("versao", "2")...).tem(t, "Alteração salva")
	r.seguir("/gestao/sso/ativar", "versao", "3").tem(t, "Teste a alteração")
	r.seguir("/gestao/sso/testar").tem(t, "Conexão testada")
	r.seguir("/gestao/sso/ativar", "versao", "3").tem(t, "ativado")
	// o segredo antigo não vale para outro aplicativo
	c := trocar("segredo", "")
	for i := range c {
		if c[i] == s.Cliente {
			c[i] = oid(77)
		}
	}
	r.seguir("/gestao/sso", c...).tem(t, "Informe o segredo")
	r.seguir("/gestao/sso", trocar("segredo", "")...).tem(t, "Alteração salva")
	s.Pessoas[0].Grupos = []string{gColab}
	r.seguir("/gestao/sso/testar").tem(t, "administradores está vazio")
	r.ver("/gestao/perfis").tem(t, gColab, gAdm)
}

func TestSincronizacao(t *testing.T) {
	a, s := comSimulador(t)
	ativarSSOdeTeste(t, a, s)
	adm, _ := a.login(s, oid(1), nil)
	adm.csrf = a.txt(`SELECT csrf FROM sessoes s JOIN contas c ON c.id=s.conta_id WHERE c.pessoa_id IS NOT NULL`)
	adm.seguir("/sincronizar").tem(t, "Encontrados: 4. Novos: 3. Não encontrados: 0.")
	if n := a.conta(`SELECT count(*) FROM areas`); n != 2 {
		t.Error("departamentos iguais com maiúscula diferente deveriam ser um só:", n)
	}
	caio, _ := a.login(s, oid(3), nil)
	caio.ver("/").deu(t, 200)
	// saiu do diretório: perde a sessão e o perfil, e volta quando reaparece
	s.Pessoas[2].Desativada = true
	adm.seguir("/sincronizar").tem(t, "Não encontrados: 1.")
	caio.ver("/").deu(t, 303)
	if a.txt(`SELECT situacao FROM pessoas WHERE entra_id=$1`, oid(3)) != "nao_encontrado" {
		t.Error("deveria constar como não encontrado")
	}
	s.Pessoas[2].Desativada = false
	adm.seguir("/sincronizar").tem(t, "Não encontrados: 0.")
	// desligamento no PCT prevalece
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE entra_id=$1`, oid(5))
	adm.seguir("/sincronizar")
	if a.txt(`SELECT situacao FROM pessoas WHERE entra_id=$1`, oid(5)) != "desligado" {
		t.Error("a sincronização desfez o desligamento")
	}
	// e-mail reaproveitado por outra pessoa não herda o histórico
	antigo := a.conta(`SELECT id FROM pessoas WHERE entra_id=$1`, oid(5))
	s.Pessoas[4].ID = oid(6)
	adm.seguir("/sincronizar")
	if n := a.conta(`SELECT id FROM pessoas WHERE email='edu@exemplo.test'`); n == antigo {
		t.Error("a pessoa nova ficou com o cadastro da antiga")
	}
	// mais da metade sumiu: recusa e não muda nada
	todas := s.Pessoas
	s.Pessoas = todas[:1]
	adm.seguir("/sincronizar").tem(t, "Sincronização recusada")
	if n := a.conta(`SELECT count(*) FROM pessoas WHERE situacao='ativo'`); n != 4 {
		t.Error("a recusa deveria desfazer tudo:", n)
	}
	s.Pessoas = todas
	// página seguinte apontando para outro servidor é recusada
	s.Proximo = func(string) string { return "https://outro.test/v1.0/x" }
	adm.seguir("/sincronizar").tem(t, "Não foi possível ler o diretório")
	s.Proximo = nil
	s.Falhar["transitiveMembers"] = 403
	adm.seguir("/sincronizar").tem(t, "Não foi possível ler o diretório")
	if _, err := a.s.sincronizar(context.Background(), nil); err == nil {
		t.Error("deveria devolver o erro")
	}
}

func TestPessoasEDepartamentos(t *testing.T) {
	a := novoAmbiente(t)
	a.exec(`INSERT INTO areas (id, nome) VALUES (901,'Vendas')`)
	a.exec(`INSERT INTO pessoas (id, nome, email, area_id) VALUES (1,'Ana <b>Teste</b>','ana@exemplo.test',901),(2,'José Teste','jose@exemplo.test',901)`)
	n := a.entrarComo(1, "administrador")
	n.ver("/pessoas?busca=JOSE").deu(t, 200).tem(t, "José Teste")
	n.ver("/pessoas?busca=JOSE").naoTem(t, "/pessoas/1")
	n.ver("/pessoas").tem(t, "Ana &lt;b&gt;Teste")
	n.ver("/pessoas?area=2").tem(t, "Nenhum registro")
	n.ver("/pessoas?busca=%25").tem(t, "Nenhum registro")
	base := []string{"admissao", "2024-03-01", "situacao", "ativo", "ranking", "fora"}
	n.seguir("/pessoas/2", append(base, "versao", "1")...).tem(t, "Alterações salvas", "01/03/2024", "Não participa")
	n.seguir("/pessoas/2", append(base, "versao", "1")...).tem(t, "Outra pessoa alterou")
	n.enviar("/pessoas/999", append(base, "versao", "1")...).deu(t, 404)
	// ninguém altera a própria ficha
	n.seguir("/pessoas/1", append(base, "versao", "1")...).tem(t, "ninguém decide sobre si mesmo")
	n.seguir("/pessoas/1/ausencias", "inicio", "2026-01-01", "fim", "2026-01-10").tem(t, "ninguém decide sobre si mesmo")
	n.enviar("/pessoas/01/ausencias", "inicio", "2026-01-01", "fim", "2026-01-10")
	if a.conta(`SELECT count(*) FROM ausencias`) != 0 {
		t.Error("ausência própria gravada")
	}
	if _, err := a.b.Exec(context.Background(), `INSERT INTO ausencias (pessoa_id, inicio, fim, conta_id) VALUES (1,'2026-01-01','2026-01-02',$1)`, n.conta); codigoSQL(err) != "PCT01" {
		t.Error("o banco deveria recusar a ausência própria:", err)
	}
	n.seguir("/pessoas/2/ausencias", "inicio", "2026-01-10", "fim", "2026-01-01").tem(t, "depois do início")
	n.seguir("/pessoas/2/ausencias", "inicio", "2026-01-01", "fim", "2026-01-10").tem(t, "01/01/2026 a 10/01/2026")
	n.seguir("/pessoas/2/ausencias", "inicio", "2026-01-10", "fim", "2026-01-12").tem(t, "Já existe um período")
	id := a.conta(`SELECT id FROM ausencias`)
	n.enviar(fmt.Sprintf("/pessoas/999/ausencias/%d/excluir", id)).deu(t, 404)
	n.seguir(fmt.Sprintf("/pessoas/2/ausencias/%d/excluir", id)).tem(t, "Nenhum período")

	n.seguir("/areas", "nome", " Novo ", "ativa", "sim").tem(t, "Novo", "Alterações salvas")
	n.seguir("/areas", "nome", "VENDAS").tem(t, "Já existe um departamento")
	n.seguir("/areas", "id", "901", "nome", "Vendas", "fora", "sim").tem(t, "Inativo", "Não participa", "2 colaboradores ativos")
	n.enviar("/areas", "id", "999", "nome", "X").deu(t, 404)
	// desligar encerra a sessão na hora
	outro := a.entrarComo(2, "colaboradores")
	outro.ver("/").deu(t, 200)
	n.seguir("/pessoas/2", "admissao", "", "situacao", "desligado", "ranking", "dentro", "versao", "2").tem(t, "Desligado", "Não participa")
	outro.ver("/").deu(t, 303)
}
