package web

import (
	"context"
	"regexp"
	"strings"
	"testing"
	"time"

	"pct/internal/banco"
	"pct/internal/regras"
)

var campoProvisoria = regexp.MustCompile(`id="provisoria" readonly value="([^"]+)"`)

// provisoria tira da tela a senha que acabou de ser gerada.
func provisoria(t *testing.T, r resposta) string {
	t.Helper()
	m := campoProvisoria.FindStringSubmatch(r.deu(t, 200).corpo)
	if m == nil {
		t.Fatal("a tela não mostrou a senha provisória:", resumo(r.corpo))
	}
	return m[1]
}

// novoUsuario cadastra um usuário local e devolve o número e a senha provisória.
func (a *ambiente) novoUsuario(adm *navegador, nome, email string, perfis ...string) (int, string) {
	a.t.Helper()
	pares := []string{"nome", nome, "email", email}
	for _, p := range perfis {
		pares = append(pares, "perfil", p)
	}
	senha := provisoria(a.t, adm.enviar("/pessoas", pares...))
	return a.conta(`SELECT id FROM pessoas WHERE email=lower($1)`, email), senha
}

// comSenha faz só a primeira parte do login: e-mail e senha.
func (a *ambiente) comSenha(email, senha string) (*navegador, resposta) {
	a.t.Helper()
	n := a.anonimo()
	r := n.enviar("/entrar", "login", email, "senha", senha)
	if r.status == 303 {
		n.renovar()
	}
	return n, r
}

// primeiroAcesso entra com a provisória, define a senha e cadastra o segundo fator.
func (a *ambiente) primeiroAcesso(email, senha string) *navegador {
	a.t.Helper()
	n, r := a.comSenha(email, senha)
	r.deu(a.t, 303)
	n.seguir("/senha", "atual", senha, "nova", senhaBoa, "repetir", senhaBoa).deu(a.t, 200).tem(a.t, "Senha alterada")
	n.cadastrarFator()
	return n
}

func TestUsuarioLocal(t *testing.T) {
	a := novoAmbiente(t)
	a.exec(`INSERT INTO areas (id, nome) VALUES (901,'Vendas')`)
	root := a.entrarComo(0, "emergencia")
	root.ver("/pessoas").tem(t, "/pessoas/nova", "não está ativo").naoTem(t, "/sincronizar", "Não encontrado")
	root.ver("/pessoas/nova").tem(t, "Novo usuário", `value="colaboradores" checked`, "Vendas").naoTem(t, `value="administrador" checked`)
	certo := []string{"nome", "Bia Local", "email", "Bia@Exemplo.test", "area", "901", "admissao", "2025-02-03", "perfil", "colaboradores"}
	trocar := func(campo, valor string) []string {
		l := append([]string{}, certo...)
		for i := 0; i < len(l); i += 2 {
			if l[i] == campo {
				l[i+1] = valor
			}
		}
		return l
	}
	for _, x := range [][3]string{{"nome", "", "Preencha"}, {"email", "sem-arroba", "e-mail válido"}, {"email", "a@b\r\nBcc: x@y.test", ""}, {"area", "999", "inválid"}, {"admissao", "2025-02-31", ""}, {"admissao", "2030-01-01", "não pode ser futura"},
		{"perfil", "emergencia", "inválid"}, {"perfil", "", "inválid"}} {
		r := root.seguir("/pessoas", trocar(x[0], x[1])...).deu(t, 200)
		if a.conta(`SELECT count(*) FROM pessoas`) != 0 {
			t.Fatalf("%s=%q foi aceito: %s", x[0], x[1], resumo(r.corpo))
		}
	}
	root.seguir("/pessoas", certo[:8]...).tem(t, "ao menos um perfil")
	r := root.enviar("/pessoas", certo...)
	senha := provisoria(t, r)
	r.tem(t, "bia@exemplo.test", "somente agora", "7 dias")
	if len(senha) < 20 || r.cab.Get("Cache-Control") != "no-store" {
		t.Error("senha curta ou resposta guardada em cache:", len(senha), r.cab.Get("Cache-Control"))
	}
	id := a.conta(`SELECT id FROM pessoas WHERE email='bia@exemplo.test' AND nome='Bia Local' AND area_id=901 AND admissao='2025-02-03'`)
	ficha := "/pessoas/" + a.txt(`SELECT $1::int::text`, id)
	root.ver(ficha).tem(t, "ainda não trocada", `value="Bia Local"`).naoTem(t, senha, "Entra")
	root.seguir("/pessoas", certo...).tem(t, "Já existe um colaborador")

	// primeiro acesso: a provisória só serve para definir a senha
	a.anonimo().ver("/entrar").tem(t, "Usuário ou e-mail", "Esqueceu a senha?").naoTem(t, "Microsoft")
	bia, r := a.comSenha(" BIA@exemplo.test ", senha)
	r.deu(t, 303)
	for _, c := range []string{"/", "/treinos", "/ranking"} {
		if l := bia.ver(c).deu(t, 303).cab.Get("Location"); l != "/senha" {
			t.Errorf("%s deveria levar à troca, foi para %s", c, l)
		}
	}
	bia.seguir("/senha", "atual", senha, "nova", "curta", "repetir", "curta").tem(t, "não atende à regra")
	bia.seguir("/senha", "atual", senha, "nova", senhaBoa, "repetir", senhaBoa).deu(t, 200).tem(t, "Senha alterada").naoTem(t, `href="/senha"`, "Bia")
	bia.cadastrarFator()
	bia.ver("/").tem(t, `href="/senha"`, `href="/segundo-fator"`)
	bia.ver("/treinos").deu(t, 200)
	bia.ver("/pessoas").deu(t, 404)
	_, r = a.comSenha("bia@exemplo.test", senha)
	r.deu(t, 401)
	root.ver(ficha).tem(t, "Senha definida pelo colaborador")

	// perfis valem na hora
	root.seguir(ficha+"/perfis", "perfil", "colaboradores", "perfil", "administrador").tem(t, "Alterações salvas", "Administrador")
	bia.ver("/pessoas").deu(t, 200)
	if d := a.txt(`SELECT detalhe FROM auditoria WHERE acao='usuario.perfis'`); d != "perfis: colaboradores > colaboradores, administrador" {
		t.Error("auditoria dos perfis:", d)
	}
	root.seguir(ficha+"/perfis").tem(t, "ao menos um perfil")
	// ninguém mexe no próprio acesso
	bia.ver(ficha).naoTem(t, ficha+"/senha", ficha+"/perfis")
	bia.seguir(ficha+"/senha").tem(t, "ninguém decide sobre si mesmo")
	bia.seguir(ficha+"/perfis", "perfil", "colaboradores").tem(t, "ninguém decide sobre si mesmo")

	// esqueceu a senha: outra provisória encerra as sessões e invalida a senha
	outra := provisoria(t, root.enviar(ficha+"/senha"))
	bia.ver("/treinos").deu(t, 303)
	_, r = a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 401)
	// a senha nova não dispensa o código: ele vem antes de tudo
	bia, _ = a.comSenha("bia@exemplo.test", outra)
	if l := bia.ver("/senha").deu(t, 303).cab.Get("Location"); l != "/entrar/codigo" {
		t.Error("com a provisória, o código deveria vir primeiro:", l)
	}
	if l := bia.provarFator("bia@exemplo.test").deu(t, 303).cab.Get("Location"); l != "/senha" {
		t.Error("depois do código, falta trocar a senha:", l)
	}
	bia.seguir("/senha", "atual", outra, "nova", senhaBoa, "repetir", senhaBoa).deu(t, 200).tem(t, "Senha alterada")

	// dados mantidos aqui: o e-mail novo é o usuário novo
	base := []string{"versao", "1", "nome", "Bia Silva", "email", "bia.silva@exemplo.test", "area", "", "admissao", "2025-02-03", "situacao", "ativo", "ranking", "area"}
	root.seguir(ficha, base...).tem(t, "Alterações salvas", "Bia Silva", "bia.silva@exemplo.test")
	_, r = a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 401)
	_, r = a.comSenha("bia.silva@exemplo.test", senhaBoa)
	r.deu(t, 303)
	caio, _ := a.novoUsuario(root, "Caio Local", "caio@exemplo.test", "colaboradores")
	a.exec(`DELETE FROM conta_grupos WHERE conta_id=(SELECT id FROM contas WHERE pessoa_id=$1)`, caio)
	root.seguir("/pessoas/"+a.txt(`SELECT $1::int::text`, caio)+"/senha").tem(t, "ao menos um perfil")
	base[1], base[5] = "2", "caio@exemplo.test"
	root.seguir(ficha, base...).tem(t, "Já existe um colaborador")
	// a auditoria não repete o e-mail antigo nem o novo
	if a.conta(`SELECT count(*) FROM auditoria WHERE detalhe LIKE '%bia%exemplo%'`) != 0 {
		t.Error("e-mail em texto aberto na auditoria")
	}

	// desligamento: perde o acesso na hora
	base[5], base[11] = "bia.silva@exemplo.test", "desligado"
	root.seguir(ficha, base...).tem(t, "Alterações salvas").naoTem(t, ficha+"/senha")
	bia.ver("/").deu(t, 303)
	_, r = a.comSenha("bia.silva@exemplo.test", senhaBoa)
	r.deu(t, 401).tem(t, "Usuário ou senha incorretos")
	root.seguir(ficha+"/senha").tem(t, "Só colaboradores ativos")

	for _, x := range []string{senha, outra, senhaBoa} {
		if strings.Contains(a.log.String(), x) || a.conta(`SELECT count(*) FROM auditoria a WHERE a::text LIKE '%'||$1||'%'`, x) != 0 ||
			a.conta(`SELECT count(*) FROM contas a WHERE a::text LIKE '%'||$1||'%'`, x) != 0 {
			t.Error("a senha foi guardada em texto aberto")
		}
	}
	for _, acao := range []string{"usuario.criar", "senha.redefinir", "login.local"} {
		if a.conta(`SELECT count(*) FROM auditoria WHERE acao=$1 AND resultado='ok'`, acao) == 0 {
			t.Error("faltou na auditoria:", acao)
		}
	}
}

func TestProvisoriaVence(t *testing.T) {
	a := novoAmbiente(t)
	root := a.entrarComo(0, "emergencia")
	id, senha := a.novoUsuario(root, "Bia Local", "bia@exemplo.test", "colaboradores")
	a.andar(prazoProvisoria + time.Minute)
	_, r := a.comSenha("bia@exemplo.test", "errada")
	r.deu(t, 401).naoTem(t, "venceu") // só quem tem a senha certa sabe que ela venceu
	_, r = a.comSenha("bia@exemplo.test", senha)
	r.deu(t, 403).tem(t, "venceu")
	if a.conta(`SELECT count(*) FROM sessoes WHERE conta_id=(SELECT id FROM contas WHERE pessoa_id=$1)`, id) != 0 {
		t.Error("abriu sessão com a senha vencida")
	}
	root = a.entrarComo(0, "emergencia")
	a.primeiroAcesso("bia@exemplo.test", provisoria(t, root.enviar("/pessoas/"+a.txt(`SELECT $1::int::text`, id)+"/senha")))
	a.andar(30 * 24 * time.Hour)
	_, r = a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 303) // a senha definida pela pessoa não vence
}

func TestLimitePorUsuarioEPorOrigem(t *testing.T) {
	a := novoAmbiente(t)
	root := a.entrarComo(0, "emergencia")
	_, senha := a.novoUsuario(root, "Bia Local", "bia@exemplo.test", "colaboradores")
	a.primeiroAcesso("bia@exemplo.test", senha)
	erra := func(login string, vezes, status int) {
		t.Helper()
		for range vezes {
			_, r := a.comSenha(login, "errada")
			r.deu(t, status)
		}
	}
	erra("caio@exemplo.test", limiteFalhas, 401)
	erra("CAIO@exemplo.test", 1, 429)
	_, r := a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 303) // errar o usuário de alguém não trava os outros
	// quem tenta muitos usuários da mesma origem é barrado
	for i := range limiteOrigem - limiteFalhas {
		erra("x"+strings.Repeat("a", i)+"@exemplo.test", 1, 401)
	}
	_, r = a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 429)
	a.andar(janelaDeFalhas + time.Minute)
	_, r = a.comSenha("bia@exemplo.test", senhaBoa)
	r.deu(t, 303)
	if a.conta(`SELECT count(*) FROM falhas_login WHERE encode(origem,'escape') LIKE '%exemplo%'`) != 0 {
		t.Error("o usuário digitado foi guardado em texto aberto")
	}
}

// Ativar o login corporativo desativa todos os usuários locais e preserva o histórico de quem tem o mesmo e-mail.
func TestAtivarSSODesativaUsuarios(t *testing.T) {
	a, s := comSimulador(t)
	root := a.entrarComo(0, "emergencia")
	beto, senha := a.novoUsuario(root, "Beto Local", "beto@exemplo.test", "colaboradores", "administrador")
	fora, _ := a.novoUsuario(root, "Fora do Entra", "fora@exemplo.test", "colaboradores")
	n := a.primeiroAcesso("beto@exemplo.test", senha)
	conta := a.conta(`SELECT id FROM contas WHERE pessoa_id=$1`, beto)
	a.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES ($1,40,'2026-12-26','2026-12-26','ajuste','x',$2,now())`, beto, root.conta)

	root.seguir("/gestao/sso", camposSSO(s)...).tem(t, "Alteração salva")
	root.seguir("/gestao/sso/testar").tem(t, "deixarão de entrar com senha: 2", `name="confirmacao"`)
	n.ver("/").deu(t, 200) // configurar e testar ainda não muda nada
	for _, c := range []string{"", "sim"} {
		root.seguir("/gestao/sso/ativar", "versao", "1", "confirmacao", c).tem(t, "Digite &#34;confirmar&#34;")
	}
	_, r := a.comSenha("beto@exemplo.test", senhaBoa)
	r.deu(t, 303)
	root.seguir("/gestao/sso/ativar", "versao", "1", "confirmacao", "Confirmar").tem(t, "Login corporativo ativado").naoTem(t, `name="confirmacao"`)

	n.ver("/").deu(t, 303)
	if a.conta(`SELECT count(*) FROM contas WHERE pessoa_id IS NOT NULL AND (senha IS NOT NULL OR senha_estado IS NOT NULL OR provisoria_ate IS NOT NULL)`) != 0 ||
		a.conta(`SELECT count(*) FROM conta_grupos g JOIN contas c ON c.id=g.conta_id WHERE c.pessoa_id IS NOT NULL`) != 0 ||
		a.conta(`SELECT count(*) FROM sessoes s JOIN contas c ON c.id=s.conta_id WHERE c.pessoa_id IS NOT NULL`) != 0 ||
		a.conta(`SELECT (SELECT count(*) FROM segundo_fator) + (SELECT count(*) FROM codigos_recuperacao)`) != 0 {
		t.Error("sobrou senha, segundo fator, perfil ou sessão de usuário local")
	}
	if d := a.txt(`SELECT detalhe FROM auditoria WHERE acao='sso.ativar'`); d != "usuários com senha desativados: 2" {
		t.Error(d)
	}
	_, r = a.comSenha("beto@exemplo.test", senhaBoa)
	r.deu(t, 401).tem(t, "Usuário ou senha incorretos").naoTem(t, "Esqueceu a senha?")
	// mesmo que uma senha sobrasse no banco, ela não abriria sessão
	a.exec(`UPDATE contas SET senha=(SELECT senha FROM contas WHERE login='root'), senha_estado='definida' WHERE id=$1`, conta)
	resumoRoot := a.txt(`SELECT senha FROM contas WHERE login='root'`)
	if x, err := (&Pedido{s: a.s, ctx: context.Background()}).procurarConta("beto@exemplo.test"); err != nil || x.ID != 0 || resumoRoot == "" {
		t.Error("com o login corporativo ativo, só a root pode ser encontrada:", x.ID, err)
	}
	a.exec(`UPDATE contas SET senha=NULL, senha_estado=NULL WHERE id=$1`, conta)

	// cadastro, perfis e senha passam a ser do Entra
	ficha := "/pessoas/" + a.txt(`SELECT $1::int::text`, beto)
	root.ver("/pessoas").naoTem(t, "/pessoas/nova").tem(t, "/sincronizar")
	root.ver(ficha).naoTem(t, ficha+"/senha", ficha+"/perfis", `name="email"`)
	root.ver("/pessoas/nova").deu(t, 303)
	root.ver("/pessoas").tem(t, "mantidos no Microsoft Entra ID")
	for _, x := range [][]string{{"/pessoas", "nome", "X", "email", "x@exemplo.test", "perfil", "colaboradores"}, {ficha + "/senha"}, {ficha + "/segundo-fator"}, {ficha + "/perfis", "perfil", "administrador"},
		{ficha, "versao", "1", "nome", "X", "email", "x@exemplo.test", "situacao", "ativo", "ranking", "area"}} {
		root.seguir(x[0], x[1:]...).deu(t, 200).tem(t, "mantidos no Microsoft Entra ID")
	}
	if a.conta(`SELECT count(*) FROM pessoas WHERE email='x@exemplo.test'`) != 0 {
		t.Error("cadastro aceito com o login corporativo ativo")
	}

	// a mesma pessoa, pelo e-mail, volta pela Microsoft com o cadastro e o histórico de antes
	novo, r := a.login(s, oid(2), nil)
	r.deu(t, 303)
	novo.ver("/").deu(t, 200).naoTem(t, `href="/senha"`)
	novo.ver("/senha").deu(t, 404)
	novo.ver("/segundo-fator").deu(t, 404) // o segundo fator é o do Entra
	novo.ver("/pessoas").deu(t, 404)       // o perfil de administrador dado no PCT não sobrevive
	if a.conta(`SELECT id FROM pessoas WHERE entra_id=$1`, oid(2)) != beto || a.conta(`SELECT id FROM contas WHERE pessoa_id=$1`, beto) != conta {
		t.Error("o cadastro deveria ser o mesmo")
	}
	a.espera(beto, "40/1", "entrada pela Microsoft depois da ativação")
	// quem não está no Entra fica como não encontrado, sem travar a sincronização
	root.seguir("/sincronizar").tem(t, "Não encontrados: 1.")
	if a.txt(`SELECT situacao FROM pessoas WHERE id=$1`, fora) != "nao_encontrado" {
		t.Error("usuário local que não existe no Entra")
	}
}

// Muitos usuários locais fora do diretório não parecem um sumiço em massa.
func TestPrimeiraSincronizacaoComUsuariosLocais(t *testing.T) {
	a, s := comSimulador(t)
	a.exec(`INSERT INTO pessoas (nome, email) SELECT 'Local '||n, 'local'||n||'@exemplo.test' FROM generate_series(1,30) n`)
	r := ativarSSOdeTeste(t, a, s)
	r.seguir("/sincronizar").tem(t, "Encontrados: 4. Novos: 4. Não encontrados: 30.")
	// e também não escondem um: quem veio do diretório continua protegido
	a.exec(`UPDATE pessoas SET situacao='ativo'`)
	s.Pessoas = s.Pessoas[:1]
	r.seguir("/sincronizar").tem(t, "Sincronização recusada")
}

// A versão anterior não sabe guardar a senha de uma pessoa: a volta da migração se recusa a deixá-la sem acesso.
func TestVoltaRecusaComUsuarioLocal(t *testing.T) {
	a := novoAmbiente(t)
	a.novoUsuario(a.entrarComo(0, "emergencia"), "Bia Local", "bia@exemplo.test", "colaboradores")
	_, mig := urlsDeTeste()
	volta := func() error { return banco.Migrar(context.Background(), mig, 10, func(string) {}) }
	if err := volta(); err == nil || !strings.Contains(err.Error(), "usuários com senha") {
		t.Fatal("a volta deveria se recusar:", err)
	}
	if a.conta(`SELECT count(*) FROM contas WHERE pessoa_id IS NOT NULL AND senha IS NOT NULL`) != 1 {
		t.Error("a recusa não pode mudar nada")
	}
	a.exec(`UPDATE contas SET senha=NULL, senha_estado=NULL, provisoria_ate=NULL WHERE pessoa_id IS NOT NULL`)
	if err := volta(); err != nil {
		t.Fatal(err)
	}
	if a.conta(`SELECT count(*) FROM pessoas WHERE email='bia@exemplo.test'`) != 1 {
		t.Error("a pessoa continua no cadastro depois da volta")
	}
}

func TestEmailValido(t *testing.T) {
	for e, certo := range map[string]bool{"a@b.test": true, "a.b+c@d-e.test": true, "": false, "a": false, "a@": false, "@b.test": false, "a@b@c.test": false, "a b@c.test": false,
		"a@b.test\n": false, "a@b.test\r\nBcc: x@y.test": false, "Nome <a@b.test>": false, "a,b@c.test": false} {
		if regras.EmailValido(e) != certo {
			t.Errorf("%q: esperava %v", e, certo)
		}
	}
}
