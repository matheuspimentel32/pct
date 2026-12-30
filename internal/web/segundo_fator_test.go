package web

import (
	"context"
	"encoding/base32"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/banco"
	"pct/internal/seguranca"
)

var (
	base32SemPreenchimento = base32.StdEncoding.WithPadding(base32.NoPadding)
	campoChave             = regexp.MustCompile(`id="chave" readonly value="([A-Z2-7]{32})"`)
	campoRecuperacao       = regexp.MustCompile(`<code>([A-Z2-7-]{14})</code>`)
)

// renovar lê o CSRF da sessão que está no cookie: ela muda quando o segundo fator é provado.
func (n *navegador) renovar() {
	n.a.t.Helper()
	n.csrf = n.a.txt(`SELECT csrf FROM sessoes WHERE id=$1`, seguranca.Resumo(n.cookies["pct"]))
}

// segredo abre o segredo guardado, como só o sistema consegue fazer.
func (a *ambiente) segredo(email, coluna string) string {
	a.t.Helper()
	var id int64
	var b []byte
	if err := a.dono.QueryRow(context.Background(), `SELECT c.id, f.`+coluna+` FROM segundo_fator f JOIN contas c ON c.id=f.conta_id JOIN pessoas p ON p.id=c.pessoa_id WHERE p.email=lower($1)`, email).Scan(&id, &b); err != nil {
		a.t.Fatal(err)
	}
	s, err := a.s.Cofre.Abrir(b, contextoFator(id))
	if err != nil {
		a.t.Fatal(err)
	}
	return s
}

// codigo é o que o celular mostra. Anda o relógio antes, para o código ainda não ter sido usado.
func (a *ambiente) codigo(email string) string {
	a.t.Helper()
	a.andar(time.Minute)
	return seguranca.CodigoTOTP(a.segredo(email, "segredo"), seguranca.PassoTOTP(a.relogio()))
}

func (n *navegador) provarFator(email string) resposta {
	n.a.t.Helper()
	r := n.enviar("/entrar/codigo", "codigo", n.a.codigo(email))
	if r.status == 303 {
		n.renovar()
	}
	return r
}

// cadastrarFator lê a chave da tela, como o celular faria, e devolve os códigos de recuperação.
func (n *navegador) cadastrarFator() []string {
	n.a.t.Helper()
	m := campoChave.FindStringSubmatch(n.ver("/segundo-fator").deu(n.a.t, 200).corpo)
	if m == nil {
		n.a.t.Fatal("a tela não mostrou a chave")
	}
	return n.confirmarChave(m[1])
}

func (n *navegador) confirmarChave(chave string) []string {
	n.a.t.Helper()
	r := n.enviar("/segundo-fator", "acao", "confirmar", "codigo", codigoDaChave(n.a.t, chave, n.a.relogio())).deu(n.a.t, 200)
	n.renovar()
	return codigosDaTela(n.a.t, r)
}

func codigosDaTela(t *testing.T, r resposta) (l []string) {
	t.Helper()
	for _, m := range campoRecuperacao.FindAllStringSubmatch(r.deu(t, 200).corpo, -1) {
		l = append(l, m[1])
	}
	if len(l) != codigosRecuperacao || r.cab.Get("Cache-Control") != "no-store" {
		t.Fatal("códigos de recuperação na tela:", len(l), r.cab.Get("Cache-Control"))
	}
	return l
}

func codigoDaChave(t *testing.T, chave string, quando time.Time) string {
	t.Helper()
	s, err := base32SemPreenchimento.DecodeString(chave)
	if err != nil {
		t.Fatal(err)
	}
	return seguranca.CodigoTOTP(string(s), seguranca.PassoTOTP(quando))
}

// comBia prepara uma pessoa com senha e segundo fator, já dentro do sistema.
func comBia(t *testing.T, perfis ...string) (a *ambiente, root, bia *navegador, ficha string) {
	a = novoAmbiente(t)
	root = a.entrarComo(0, "emergencia")
	id, senha := a.novoUsuario(root, "Bia Local", "bia@exemplo.test", append([]string{"colaboradores"}, perfis...)...)
	return a, root, a.primeiroAcesso("bia@exemplo.test", senha), "/pessoas/" + a.txt(`SELECT $1::int::text`, id)
}

const biaEmail = "bia@exemplo.test"

func TestCadastroDoSegundoFator(t *testing.T) {
	a := novoAmbiente(t)
	root := a.entrarComo(0, "emergencia")
	id, senha := a.novoUsuario(root, "Bia Local", biaEmail, "colaboradores")
	ficha := "/pessoas/" + a.txt(`SELECT $1::int::text`, id)
	root.ver("/segundo-fator").deu(t, 404) // a root não usa
	root.ver("/gestao").naoTem(t, `href="/segundo-fator"`)
	bia, _ := a.comSenha(biaEmail, senha)
	bia.seguir("/senha", "atual", senha, "nova", senhaBoa, "repetir", senhaBoa).tem(t, "Senha alterada", "QR code", "Microsoft Authenticator", `action="/sair"`).naoTem(t, "Bia Local", "<nav", "ZgotmplZ")
	tela := bia.ver("/segundo-fator")
	tela.tem(t, `<svg class="qr"`, `href="otpauth://totp/PCT:bia@exemplo.test?secret=`)
	chave := campoChave.FindStringSubmatch(tela.corpo)[1]
	if c := campoChave.FindStringSubmatch(bia.ver("/segundo-fator").corpo)[1]; c != chave {
		t.Error("recarregar não pode trocar a chave que a pessoa acabou de ler")
	}
	bia.seguir("/segundo-fator", "acao", "confirmar", "codigo", "000000").tem(t, "O código não confere")
	for _, acao := range []string{"trocar", "codigos", "cancelar", "", "x"} { // sem cadastro, só dá para confirmar
		bia.seguir("/segundo-fator", "acao", acao, "senha", senhaBoa, "codigo", "000000").tem(t, "Selecione uma opção")
	}
	root.ver(ficha).tem(t, "ainda não cadastrada").naoTem(t, "Redefinir verificação")
	if a.conta(`SELECT count(*) FROM contas WHERE pessoa_id=$1 AND ultimo_acesso IS NOT NULL`, id) != 0 {
		t.Error("a entrada ainda não terminou: o último acesso não deveria mudar")
	}

	// outro login só com a senha recomeça o cadastro: quem viu o primeiro QR code não fica com a chave que vale
	outra, _ := a.comSenha(biaEmail, senhaBoa)
	bia.ver("/segundo-fator").deu(t, 303)
	if c := campoChave.FindStringSubmatch(outra.ver("/segundo-fator").corpo)[1]; c == chave {
		t.Error("a chave do cadastro abandonado foi reaproveitada")
	}
	antigo := outra.cookies["pct"]
	codigos := outra.cadastrarFator()
	if outra.cookies["pct"] == antigo || a.conta(`SELECT count(*) FROM sessoes WHERE conta_id=(SELECT id FROM contas WHERE pessoa_id=$1)`, id) != 1 {
		t.Error("ao se completar, a sessão deveria trocar de token e ser a única")
	}
	outra.ver("/").deu(t, 200).tem(t, `href="/segundo-fator"`, biaEmail)
	outra.ver("/segundo-fator").tem(t, "está ativa", "disponíveis: 10").naoTem(t, `id="chave"`, "<svg class=\"qr\"")
	outra.seguir("/segundo-fator", "acao", "confirmar", "codigo", "000000").tem(t, "Não há cadastro para confirmar")
	root.ver(ficha).tem(t, "Verificação em duas etapas ativa", "Redefinir verificação")

	// nada do segundo fator fica em texto aberto
	segredo := a.segredo(biaEmail, "segredo")
	for _, x := range []string{seguranca.ChaveTOTP(segredo), codigos[0], strings.ReplaceAll(codigos[0], "-", "")} {
		if strings.Contains(a.log.String(), x) || a.conta(`SELECT count(*) FROM auditoria a WHERE a::text LIKE '%'||$1||'%'`, x) != 0 {
			t.Error("o segundo fator foi para o log ou para a auditoria")
		}
	}
	if a.conta(`SELECT count(*) FROM segundo_fator WHERE position($1::bytea in segredo) > 0`, []byte(segredo)) != 0 || a.conta(`SELECT count(*) FROM codigos_recuperacao WHERE position($1::bytea in codigo) > 0`, []byte(strings.ReplaceAll(codigos[0], "-", ""))) != 0 {
		t.Error("o segundo fator foi guardado em texto aberto")
	}
}

// Só com a senha, nenhuma rota do sistema responde além do código, do cadastro e da saída.
func TestSessaoIncompletaNaoAbreNada(t *testing.T) {
	a, root, bia, _ := comBia(t, "administrador")
	bia.ver("/pessoas").deu(t, 200)
	semCodigo, _ := a.comSenha(biaEmail, senhaBoa)
	_, senha := a.novoUsuario(root, "Caio Local", "caio@exemplo.test", "colaboradores", "administrador")
	semCadastro, _ := a.comSenha("caio@exemplo.test", senha)
	semCadastro.seguir("/senha", "atual", senha, "nova", senhaBoa, "repetir", senhaBoa).tem(t, "Senha alterada")
	param := regexp.MustCompile(`\{[^}]+\}`)
	antes := a.txt(`SELECT count(*)::text FROM auditoria`)
	vistas := 0
	for _, x := range []struct {
		n    *navegador
		unic string
	}{{semCodigo, "/entrar/codigo"}, {semCadastro, "/segundo-fator"}} {
		for _, r := range Rotas() {
			c := param.ReplaceAllString(strings.Replace(r.Caminho, "{$}", "", 1), "1")
			if r.Perm == publica || c == x.unic || c == "/sair" {
				continue
			}
			vistas++
			y := x.n.pedir(r.Metodo, c, "application/x-www-form-urlencoded", strings.NewReader("csrf="+x.n.csrf))
			if y.status != 303 || y.cab.Get("Location") != x.unic {
				t.Errorf("%s %s com a sessão incompleta: %d para %q", r.Metodo, c, y.status, y.cab.Get("Location"))
			}
		}
		if y := x.n.ver("/nao-existe").deu(t, 404); strings.Contains(y.corpo, "<nav") || strings.Contains(y.corpo, "exemplo.test") {
			t.Error("a página de erro mostrou o menu ou a conta")
		}
		x.n.ver(x.unic).deu(t, 200).tem(t, `action="/sair"`).naoTem(t, "<nav", "Local")
	}
	if vistas < 200 || a.txt(`SELECT count(*)::text FROM auditoria`) != antes {
		t.Error("poucas rotas conferidas, ou alguma fez algo:", vistas)
	}
	// sair funciona, e o código sem CSRF não
	c := semCodigo.csrf
	semCodigo.csrf = ""
	semCodigo.enviar("/entrar/codigo", "codigo", a.codigo(biaEmail)).deu(t, 403)
	semCodigo.csrf = c
	semCodigo.enviar("/sair").deu(t, 303)
	semCodigo.ver("/entrar/codigo").deu(t, 303)
	a.anonimo().ver("/entrar/codigo").deu(t, 303)
}

func TestCodigoNoLogin(t *testing.T) {
	a, _, bia, _ := comBia(t)
	conta := a.conta(`SELECT id FROM contas WHERE pessoa_id IS NOT NULL`)
	bia.ver("/entrar/codigo").deu(t, 303) // quem já entrou não precisa
	a.andar(time.Hour)
	n, _ := a.comSenha(biaEmail, senhaBoa)
	antigo := n.cookies["pct"]
	acesso := a.txt(`SELECT ultimo_acesso::text FROM contas WHERE id=$1`, conta)
	cod := a.codigo(biaEmail)
	if a.txt(`SELECT ultimo_acesso::text FROM contas WHERE id=$1`, conta) != acesso {
		t.Error("a senha sozinha não conta como acesso")
	}
	n.seguir("/entrar/codigo", "codigo", "123").tem(t, "incorreto ou já utilizado")
	n.enviar("/entrar/codigo", "codigo", cod[:3]+" "+cod[3:]).deu(t, 303)
	if n.cookies["pct"] == antigo {
		t.Error("a sessão completa deveria ter outro token")
	}
	n.ver("/").deu(t, 200)
	velho := a.anonimo()
	velho.cookies["pct"] = antigo
	if l := velho.ver("/").deu(t, 303).cab.Get("Location"); l != "/entrar" {
		t.Error("o token de antes do código ainda existe:", l)
	}
	if a.txt(`SELECT ultimo_acesso::text FROM contas WHERE id=$1`, conta) == acesso {
		t.Error("o último acesso deveria mudar com o código")
	}
	// o mesmo código não serve de novo, nem o anterior
	n, _ = a.comSenha(biaEmail, senhaBoa)
	n.seguir("/entrar/codigo", "codigo", cod).tem(t, "já utilizado")
	n.seguir("/entrar/codigo", "codigo", seguranca.CodigoTOTP(a.segredo(biaEmail, "segredo"), seguranca.PassoTOTP(a.relogio())-1)).tem(t, "já utilizado")
	// a espera pelo código vale poucos minutos, mesmo com a página aberta
	a.andar(prazoCodigo - time.Minute)
	n.ver("/entrar/codigo").deu(t, 200)
	a.andar(time.Minute + time.Second)
	n.ver("/entrar/codigo").deu(t, 303)
	if a.txt(`SELECT detalhe FROM auditoria WHERE acao='sessao.expirar' ORDER BY id DESC LIMIT 1`) != "tempo do código" {
		t.Error("a sessão incompleta deveria vencer")
	}
	// o código de outra pessoa não serve
	root := a.entrarComo(0, "emergencia")
	_, senha := a.novoUsuario(root, "Caio Local", "caio@exemplo.test", "colaboradores")
	a.primeiroAcesso("caio@exemplo.test", senha)
	n, _ = a.comSenha(biaEmail, senhaBoa)
	n.seguir("/entrar/codigo", "codigo", a.codigo("caio@exemplo.test")).tem(t, "incorreto")
	// o segredo de uma conta não abre com a chave de outra
	a.exec(`UPDATE segundo_fator SET segredo=(SELECT segredo FROM segundo_fator WHERE conta_id<>$1) WHERE conta_id=$1`, conta)
	n.enviar("/entrar/codigo", "codigo", a.codigo("caio@exemplo.test")).deu(t, 500)
}

func TestLimiteDeCodigos(t *testing.T) {
	a, root, bia, ficha := comBia(t)
	n, _ := a.comSenha(biaEmail, senhaBoa)
	for i := range limiteFator {
		if i == 5 { // sair e entrar de novo não zera a conta
			n, _ = a.comSenha(biaEmail, senhaBoa)
		}
		n.seguir("/entrar/codigo", "codigo", "000000").tem(t, "incorreto")
	}
	n.seguir("/entrar/codigo", "codigo", a.codigo(biaEmail)).tem(t, "Muitos códigos incorretos", "15 minutos")
	bia.ver("/").deu(t, 200) // quem já estava dentro continua
	bia.seguir("/segundo-fator", "acao", "trocar", "senha", senhaBoa, "codigo", a.codigo(biaEmail)).tem(t, "Muitos códigos")
	if a.conta(`SELECT count(*) FROM auditoria WHERE acao='fator.conferir' AND resultado='negado'`) != 1 || a.conta(`SELECT count(*) FROM auditoria WHERE acao='fator.conferir' AND resultado='falha'`) != limiteFator {
		t.Error("as falhas e o bloqueio deveriam estar na auditoria")
	}
	a.andar(janelaDeFalhas + time.Minute)
	n, _ = a.comSenha(biaEmail, senhaBoa)
	n.provarFator(biaEmail).deu(t, 303)
	n.ver("/").deu(t, 200)
	// a senha errada na troca de aparelho conta no mesmo limite
	for range limiteFator {
		n.seguir("/segundo-fator", "acao", "trocar", "senha", "errada", "codigo", a.codigo(biaEmail)[:6]).tem(t, "Senha ou código incorretos")
		a.andar(-time.Minute)
	}
	n.seguir("/segundo-fator", "acao", "codigos", "senha", senhaBoa, "codigo", a.codigo(biaEmail)).tem(t, "Muitos códigos")
	// redefinir também desfaz o bloqueio
	root.seguir(ficha+"/segundo-fator").tem(t, "redefinida")
	n, _ = a.comSenha(biaEmail, senhaBoa)
	n.cadastrarFator()
}

// Um pedido que esperava a vez não continua se outro login encerrou a sessão dele: veria a chave do cadastro novo.
func TestPedidoAtrasadoPerdeAVez(t *testing.T) {
	a, _, bia, _ := comBia(t)
	conta := a.conta(`SELECT id FROM contas WHERE pessoa_id IS NOT NULL`)
	p := &Pedido{s: a.s, ctx: context.Background(), conta: &Conta{ID: int64(conta), sessao: seguranca.Resumo(bia.cookies["pct"])}}
	trava := func() error { return p.tx(func(tx pgx.Tx) error { _, err := p.travarConta(tx); return err }) }
	if err := trava(); err != nil {
		t.Fatal(err)
	}
	bia.enviar("/sair").deu(t, 303)
	if err := trava(); err != errNaoExiste {
		t.Error("a sessão já não existe:", err)
	}
}

// Dois envios ao mesmo tempo: o mesmo código nunca abre duas sessões, e as falhas não escapam da contagem.
func TestCodigosAoMesmoTempo(t *testing.T) {
	a, _, _, _ := comBia(t)
	abertas := func(codigo string) int {
		var l []*navegador
		for range 6 {
			n, _ := a.comSenha(biaEmail, senhaBoa)
			l = append(l, n)
		}
		var g sync.WaitGroup
		for _, n := range l {
			g.Go(func() { n.enviar("/entrar/codigo", "codigo", codigo) })
		}
		g.Wait()
		dentro := 0
		for _, n := range l {
			if n.ver("/").status == 200 {
				dentro++
			}
		}
		return dentro
	}
	if n := abertas(a.codigo(biaEmail)); n != 1 {
		t.Error("o mesmo código do aplicativo abriu sessões:", n)
	}
	a.andar(janelaDeFalhas + time.Minute)
	n, _ := a.comSenha(biaEmail, senhaBoa)
	n.provarFator(biaEmail)
	rec := codigosDaTela(t, n.enviar("/segundo-fator", "acao", "codigos", "senha", senhaBoa, "codigo", a.codigo(biaEmail)))
	if n := abertas(rec[0]); n != 1 {
		t.Error("o mesmo código de recuperação abriu sessões:", n)
	}
	a.andar(janelaDeFalhas + time.Minute)
	antes := a.conta(`SELECT count(*) FROM auditoria WHERE acao='fator.conferir' AND resultado='falha'`)
	for range 3 {
		abertas("000000")
	}
	if f := a.conta(`SELECT count(*) FROM auditoria WHERE acao='fator.conferir' AND resultado='falha'`) - antes; f != limiteFator {
		t.Error("palpites simultâneos passaram do limite:", f)
	}
}

func TestCodigosDeRecuperacao(t *testing.T) {
	a, _, bia, _ := comBia(t)
	rec := codigosDaTela(t, bia.enviar("/segundo-fator", "acao", "codigos", "senha", senhaBoa, "codigo", a.codigo(biaEmail)))
	entra := func(c string) resposta {
		n, _ := a.comSenha(biaEmail, senhaBoa)
		return n.seguir("/entrar/codigo", "codigo", c)
	}
	entra(strings.ToLower(rec[0])).deu(t, 200).tem(t, "disponíveis: 9")
	entra(rec[0]).tem(t, "incorreto")
	entra(strings.ReplaceAll(rec[1], "-", " ")).deu(t, 200).tem(t, "disponíveis: 8")
	if d := a.txt(`SELECT detalhe FROM auditoria WHERE acao='fator.conferir' AND resultado='ok' ORDER BY id DESC LIMIT 1`); d != "código de recuperação, restam 8" {
		t.Error("auditoria:", d)
	}
	// gerar outros exige senha e código, e invalida os anteriores
	bia.seguir("/segundo-fator", "acao", "codigos", "senha", "errada", "codigo", a.codigo(biaEmail)).tem(t, "Senha ou código incorretos")
	bia.seguir("/segundo-fator", "acao", "codigos", "senha", senhaBoa, "codigo", "000000").tem(t, "Senha ou código incorretos")
	bia.ver("/segundo-fator").tem(t, "disponíveis: 8")
	novos := codigosDaTela(t, bia.enviar("/segundo-fator", "acao", "codigos", "senha", senhaBoa, "codigo", a.codigo(biaEmail)))
	entra(rec[2]).tem(t, "incorreto")
	entra(novos[0]).deu(t, 200).tem(t, "disponíveis: 9")
}

func TestTrocaDeAparelho(t *testing.T) {
	a, _, bia, _ := comBia(t)
	antigo := a.segredo(biaEmail, "segredo")
	bia.seguir("/segundo-fator", "acao", "trocar", "senha", senhaBoa, "codigo", "000000").tem(t, "Senha ou código incorretos").naoTem(t, `id="chave"`)
	inicia := func() string {
		r := bia.seguir("/segundo-fator", "acao", "trocar", "senha", senhaBoa, "codigo", a.codigo(biaEmail)).tem(t, "Cadastre o novo aplicativo", "Cancelar a troca")
		return campoChave.FindStringSubmatch(r.corpo)[1]
	}
	// cancelada ou abandonada, a troca não muda nada
	inicia()
	bia.seguir("/segundo-fator", "acao", "cancelar").tem(t, "Troca cancelada", "está ativa")
	inicia()
	outra, _ := a.comSenha(biaEmail, senhaBoa)
	outra.provarFator(biaEmail).deu(t, 303) // o aparelho antigo vale até o novo ser confirmado
	outra.ver("/segundo-fator").tem(t, "está ativa").naoTem(t, `id="chave"`)
	if a.segredo(biaEmail, "segredo") != antigo {
		t.Error("o segredo mudou sem confirmação")
	}
	// confirmada, encerra as outras sessões e o aparelho antigo deixa de valer
	chave := inicia()
	bia.seguir("/segundo-fator", "acao", "confirmar", "codigo", a.codigo(biaEmail)).tem(t, "O código não confere") // o do aparelho antigo
	bia.confirmarChave(chave)
	bia.ver("/").deu(t, 200)
	outra.ver("/").deu(t, 303)
	a.andar(time.Minute)
	n, _ := a.comSenha(biaEmail, senhaBoa)
	n.seguir("/entrar/codigo", "codigo", seguranca.CodigoTOTP(antigo, seguranca.PassoTOTP(a.relogio()))).tem(t, "incorreto")
	n.enviar("/entrar/codigo", "codigo", codigoDaChave(t, chave, a.relogio())).deu(t, 303)
	n.ver("/").deu(t, 200)
}

func TestRedefinirSegundoFator(t *testing.T) {
	a, root, bia, ficha := comBia(t, "administrador")
	bia.ver(ficha).naoTem(t, ficha+"/segundo-fator")
	bia.seguir(ficha+"/segundo-fator").tem(t, "ninguém decide sobre si mesmo")
	bia.ver("/").deu(t, 200)
	comum := a.entrarComo(0, "emergencia")
	comum.enviar("/pessoas/999999/segundo-fator").deu(t, 404)
	root.seguir(ficha+"/segundo-fator").tem(t, "redefinida", "ainda não cadastrada")
	if l := bia.ver("/").deu(t, 303).cab.Get("Location"); l != "/entrar" { // senão, quem estivesse com a sessão cadastraria o próprio aparelho
		t.Error("a sessão aberta deveria ter sido encerrada:", l)
	}
	if a.conta(`SELECT (SELECT count(*) FROM segundo_fator) + (SELECT count(*) FROM codigos_recuperacao)`) != 0 {
		t.Error("sobrou segundo fator ou código de recuperação")
	}
	root.seguir(ficha+"/segundo-fator").tem(t, "não tem verificação em duas etapas")
	n, _ := a.comSenha(biaEmail, senhaBoa)
	n.ver("/").deu(t, 303)
	n.cadastrarFator()
	n.ver("/").deu(t, 200)
	for _, acao := range []string{"fator.cadastrar", "fator.redefinir"} {
		if a.conta(`SELECT count(*) FROM auditoria WHERE acao=$1 AND resultado='ok'`, acao) == 0 {
			t.Error("faltou na auditoria:", acao)
		}
	}
}

// Quem estava dentro quando o segundo fator chegou precisa cadastrá-lo, e a volta não deixa sessão incompleta valer.
func TestMigracaoDoSegundoFator(t *testing.T) {
	a, _, bia, _ := comBia(t)
	_, mig := urlsDeTeste()
	incompleta, _ := a.comSenha(biaEmail, senhaBoa)
	pessoas := a.conta(`SELECT count(*) FROM contas`)
	for _, v := range []int{11, -1} {
		if err := banco.Migrar(context.Background(), mig, v, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if v == 11 && a.conta(`SELECT count(*) FROM sessoes`) != 0 {
			t.Error("a volta deixou sessão de conta com senha")
		}
	}
	if a.conta(`SELECT count(*) FROM contas`) != pessoas {
		t.Error("a migração mexeu nas contas")
	}
	incompleta.ver("/").deu(t, 303)
	bia.ver("/").deu(t, 303)
	n, _ := a.comSenha(biaEmail, senhaBoa)
	if l := n.ver("/").deu(t, 303).cab.Get("Location"); l != "/segundo-fator" {
		t.Error("deveria pedir o cadastro:", l)
	}
	n.cadastrarFator()
}

// Um e-mail que não cabe no QR code não impede o cadastro: a chave em texto continua na tela.
func TestSegundoFatorSemQR(t *testing.T) {
	a := novoAmbiente(t)
	email := strings.Repeat("%", 200) + "@exemplo.test"
	a.exec(`INSERT INTO pessoas (nome, email) VALUES ('Bia Local',$1)`, email)
	n := a.entrarComo(int64(a.conta(`SELECT id FROM pessoas`)), "colaboradores")
	a.exec(`UPDATE contas SET senha='x', senha_estado='definida' WHERE id=$1`, n.conta)
	n.ver("/segundo-fator").deu(t, 200).naoTem(t, "<svg class=\"qr\"")
	n.cadastrarFator()
}
