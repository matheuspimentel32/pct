package web

import (
	"fmt"
	"html/template"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
	"pct/internal/seguranca"
)

// Usuários locais entram com senha e com o código de um aplicativo autenticador. A root entra só com senha,
// por decisão do dono do projeto, e o segundo fator de quem entra pela Microsoft é o do Entra.

const (
	prazoCodigo         = 5 * time.Minute // entre a senha certa e o código
	limiteFator         = 10              // códigos errados por conta, em janelaDeFalhas, de qualquer origem
	codigosRecuperacao  = 10
	emissorFator        = "PCT"
	tamanhoRecuperacao  = 12
	sqlTemFator         = `EXISTS (SELECT 1 FROM segundo_fator f WHERE f.conta_id=c.id AND f.segredo IS NOT NULL)`
	caminhoCodigo       = "/entrar/codigo"
	caminhoSegundoFator = "/segundo-fator"
)

// Pendente diz se o usuário local ainda não provou o segundo fator. Até lá, a tela não mostra nome nem menu.
func (c *Conta) Pendente() bool { return c.FaltaCodigo || c.FaltaCadastro }

// falta devolve a única tela que a conta pode abrir por enquanto, ou vazio se ela está liberada.
func (c *Conta) falta() string {
	switch {
	case c.FaltaCodigo:
		return caminhoCodigo
	case c.TrocarSenha:
		return "/senha"
	case c.FaltaCadastro:
		return caminhoSegundoFator
	}
	return ""
}

func contextoFator(conta int64) string { return fmt.Sprintf("fator:%d", conta) }

func (p *Pedido) marcaRecuperacao(conta int64, codigo string) []byte {
	return p.s.Cofre.Marca(fmt.Sprintf("recuperacao:%d|%s", conta, seguranca.LimparCodigo(codigo)))
}

// resultado de uma conferência. A recusa também é gravada, então não pode ser um erro, que desfaria a transação.
type resultado int

const (
	recusado resultado = iota
	aceito
	bloqueado
)

type fator struct {
	Segredo     []byte
	Novo        []byte
	UltimoPasso int64
}

// travarConta põe em fila tudo o que mexe no segundo fator de uma conta, e confere se a sessão deste pedido ainda vale.
func (p *Pedido) travarConta(tx pgx.Tx) (senha string, err error) {
	senha, err = valor[string](p.ctx, tx, `SELECT senha FROM contas WHERE id=$1 AND senha IS NOT NULL FOR UPDATE`, p.conta.ID)
	if err != nil {
		return "", err
	}
	_, err = valor[bool](p.ctx, tx, `SELECT true FROM sessoes WHERE id=$1`, p.conta.sessao)
	return senha, err
}

func (p *Pedido) lerFator(tx pgx.Tx) (fator, error) {
	f, err := um[fator](p.ctx, tx, `SELECT segredo, novo, ultimo_passo FROM segundo_fator WHERE conta_id=$1`, p.conta.ID)
	if err == errNaoExiste {
		err = nil
	}
	return f, err
}

func (p *Pedido) fatorBloqueado(tx pgx.Tx) (bool, error) {
	return valor[bool](p.ctx, tx, `SELECT count(*) >= $3 FROM falhas_login WHERE origem=$1 AND quando > $2`,
		p.s.Cofre.Marca(contextoFator(p.conta.ID)), p.Agora.Add(-janelaDeFalhas), limiteFator)
}

func (p *Pedido) falhaDeFator(tx pgx.Tx) error {
	_, err := tx.Exec(p.ctx, `INSERT INTO falhas_login (origem, quando) VALUES ($1,$2)`, p.s.Cofre.Marca(contextoFator(p.conta.ID)), p.Agora)
	return err
}

// provar confere o código do aplicativo ou um de recuperação, e o gasta. O detalhe vai para a auditoria.
// A conta precisa estar travada, para dois envios do mesmo código não valerem os dois.
func (p *Pedido) provar(tx pgx.Tx, senhaCerta bool) (resultado, string, error) {
	if b, err := p.fatorBloqueado(tx); err != nil {
		return recusado, "", err
	} else if b {
		return bloqueado, "limite de tentativas", nil
	}
	f, err := p.lerFator(tx)
	if err != nil {
		return recusado, "", err
	}
	if len(f.Segredo) == 0 {
		return recusado, "", errNaoExiste
	}
	codigo := seguranca.LimparCodigo(p.form.Get("codigo"))
	switch {
	case !senhaCerta:
		return recusado, "senha incorreta", p.falhaDeFator(tx)
	case len(codigo) == tamanhoRecuperacao:
		t, err := tx.Exec(p.ctx, `UPDATE codigos_recuperacao SET usado_em=$3 WHERE conta_id=$1 AND codigo=$2 AND usado_em IS NULL`, p.conta.ID, p.marcaRecuperacao(p.conta.ID, codigo), p.Agora)
		if err != nil {
			return recusado, "", err
		}
		if t.RowsAffected() == 0 {
			return recusado, "código de recuperação incorreto", p.falhaDeFator(tx)
		}
		n, err := p.restantes(tx)
		return aceito, fmt.Sprintf("código de recuperação, restam %d", n), err
	}
	segredo, err := p.s.Cofre.Abrir(f.Segredo, contextoFator(p.conta.ID))
	if err != nil {
		return recusado, "", err
	}
	passo, ok := seguranca.ConferirTOTP(segredo, codigo, p.Agora, f.UltimoPasso)
	if !ok {
		return recusado, "código incorreto", p.falhaDeFator(tx)
	}
	_, err = tx.Exec(p.ctx, `UPDATE segundo_fator SET ultimo_passo=$2 WHERE conta_id=$1`, p.conta.ID, passo)
	return aceito, "aplicativo", err
}

func (p *Pedido) restantes(c Consultor) (int, error) {
	return valor[int](p.ctx, c, `SELECT count(*) FROM codigos_recuperacao WHERE conta_id=$1 AND usado_em IS NULL`, p.conta.ID)
}

// situacao traduz a conferência para a coluna resultado da auditoria.
func (r resultado) situacao() string { return [...]string{"falha", "ok", "negado"}[r] }

func (p *Pedido) recusaDeFator(r resultado, chave string) error {
	if r == bloqueado {
		return recusar("fator.muitas", int(janelaDeFalhas.Minutes()))
	}
	return recusar(chave)
}

// semSessao manda para o login quem perdeu a sessão enquanto o pedido esperava a vez.
func (p *Pedido) semSessao(err error) error {
	if err == errNaoExiste {
		return p.ir("/entrar", "")
	}
	return err
}

func (p *Pedido) telaCodigo() error {
	if !p.conta.FaltaCodigo {
		return p.ir("/", "")
	}
	return p.mostrar("codigo", p.T("fator.titulo"), nil)
}

func (p *Pedido) conferirCodigo() error {
	if !p.conta.FaltaCodigo {
		return p.ir("/", "")
	}
	var r resultado
	var nova sessaoNova
	resta := -1
	err := p.tx(func(tx pgx.Tx) error {
		_, err := p.travarConta(tx)
		if err != nil {
			return err
		}
		var detalhe string
		if r, detalhe, err = p.provar(tx, true); err != nil {
			return err
		}
		if err := p.auditar(tx, "fator.conferir", alvo("conta", p.conta.ID), r.situacao(), detalhe); err != nil || r != aceito {
			return err
		}
		if detalhe != "aplicativo" {
			if resta, err = p.restantes(tx); err != nil {
				return err
			}
		}
		// uma troca de aparelho abandonada não sobrevive a outro login
		if _, err := tx.Exec(p.ctx, `UPDATE segundo_fator SET novo=NULL WHERE conta_id=$1`, p.conta.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE id=$1`, p.conta.sessao); err != nil {
			return err
		}
		nova, err = p.abrirSessao(tx, p.conta.ID, true)
		return err
	})
	if err != nil {
		return p.semSessao(err)
	}
	if r != aceito {
		return p.recusaDeFator(r, "fator.codigo_errado")
	}
	p.usarSessao(nova)
	if resta >= 0 {
		return p.ir(p.depoisDoFator(), "fator.restam", resta)
	}
	return p.ir(p.depoisDoFator(), "")
}

// usarSessao faz o resto deste pedido usar a sessão que acabou de ser aberta, já com o segundo fator provado.
func (p *Pedido) usarSessao(n sessaoNova) {
	p.conta.sessao, p.conta.csrf, p.conta.FaltaCodigo, p.conta.FaltaCadastro = n.id, n.csrf, false, false
}

func (p *Pedido) depoisDoFator() string {
	if f := p.conta.falta(); f != "" {
		return f
	}
	return "/"
}

func (p *Pedido) telaSegundoFator() error {
	if !p.conta.Local {
		return errNaoExiste
	}
	var f fator
	err := p.tx(func(tx pgx.Tx) error {
		if _, err := p.travarConta(tx); err != nil {
			return err
		}
		if p.conta.FaltaCadastro { // recarregar a página mostra o mesmo QR code
			if _, err := tx.Exec(p.ctx, `INSERT INTO segundo_fator (conta_id, novo) VALUES ($1,$2) ON CONFLICT DO NOTHING`, p.conta.ID, p.segredoNovo()); err != nil {
				return err
			}
		}
		var err error
		f, err = p.lerFator(tx)
		return err
	})
	if err != nil {
		return p.semSessao(err)
	}
	d := map[string]any{"Obrigatorio": p.conta.FaltaCadastro, "Chave": "", "QR": nil}
	if len(f.Novo) > 0 {
		segredo, err := p.s.Cofre.Abrir(f.Novo, contextoFator(p.conta.ID))
		if err != nil {
			return err
		}
		endereco := seguranca.EnderecoTOTP(emissorFator, p.conta.Rotulo, segredo)
		d["Chave"], d["Endereco"] = seguranca.ChaveTOTP(segredo), template.URL(endereco) //nolint:gosec // montado aqui, com cada parte escapada
		if qr, err := regras.NovoQR(endereco); err == nil {                              // e-mail longo demais não cabe: sobra a chave em texto
			d["QR"] = qr
		}
	} else if d["Restam"], err = p.restantes(p.s.Banco); err != nil {
		return err
	}
	return p.mostrar("segundo_fator", p.T("fator.titulo"), d)
}

func (p *Pedido) segredoNovo() []byte {
	return p.s.Cofre.Fechar(seguranca.NovoSegredoTOTP(), contextoFator(p.conta.ID))
}

func (p *Pedido) salvarSegundoFator() error {
	if !p.conta.Local {
		return errNaoExiste
	}
	acao, err := p.escolha("acao", "confirmar", "trocar", "codigos", "cancelar")
	if err != nil {
		return err
	}
	if p.conta.FaltaCadastro && acao != "confirmar" {
		return recusar("erro.selecao")
	}
	switch acao {
	case "confirmar":
		err = p.confirmarFator()
	case "trocar":
		err = p.trocarAparelho()
	case "codigos":
		err = p.renovarCodigos()
	case "cancelar":
		err = p.cancelarTroca()
	}
	return p.semSessao(err)
}

// confirmarFator ativa o segredo novo quando a pessoa mostra que o aplicativo já gera o código certo.
func (p *Pedido) confirmarFator() error {
	var r resultado
	var nova sessaoNova
	var codigos []string
	err := p.tx(func(tx pgx.Tx) error {
		if _, err := p.travarConta(tx); err != nil {
			return err
		}
		f, err := p.lerFator(tx)
		if err != nil {
			return err
		}
		if len(f.Novo) == 0 || (len(f.Segredo) == 0) != p.conta.FaltaCadastro {
			return recusar("fator.sem_pendencia")
		}
		detalhe := "código incorreto"
		if b, err := p.fatorBloqueado(tx); err != nil {
			return err
		} else if b {
			r, detalhe = bloqueado, "limite de tentativas"
		}
		segredo, err := p.s.Cofre.Abrir(f.Novo, contextoFator(p.conta.ID))
		if err != nil {
			return err
		}
		passo, ok := seguranca.ConferirTOTP(segredo, seguranca.LimparCodigo(p.form.Get("codigo")), p.Agora, 0)
		if r != bloqueado && ok {
			r, detalhe = aceito, ""
		}
		if r == recusado {
			if err := p.falhaDeFator(tx); err != nil {
				return err
			}
		}
		if p.conta.FaltaCadastro {
			err = p.auditar(tx, "fator.cadastrar", alvo("conta", p.conta.ID), r.situacao(), detalhe)
		} else {
			err = p.auditar(tx, "fator.trocar", alvo("conta", p.conta.ID), r.situacao(), detalhe)
		}
		if err != nil || r != aceito {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE segundo_fator SET segredo=novo, novo=NULL, ultimo_passo=$2, ativado_em=$3 WHERE conta_id=$1`, p.conta.ID, passo, p.Agora); err != nil {
			return err
		}
		if codigos, err = p.gravarCodigos(tx); err != nil {
			return err
		}
		// quem estava dentro com o aparelho antigo, ou só com a senha, sai
		if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1`, p.conta.ID); err != nil {
			return err
		}
		nova, err = p.abrirSessao(tx, p.conta.ID, true)
		return err
	})
	if err != nil {
		return err
	}
	if r != aceito {
		return p.recusaDeFator(r, "fator.confirma_errado")
	}
	p.usarSessao(nova)
	return p.mostrarCodigos(codigos)
}

// gravarCodigos troca todos os códigos de recuperação. No banco fica só o resumo com chave.
func (p *Pedido) gravarCodigos(tx pgx.Tx) ([]string, error) {
	if _, err := tx.Exec(p.ctx, `DELETE FROM codigos_recuperacao WHERE conta_id=$1`, p.conta.ID); err != nil {
		return nil, err
	}
	l := seguranca.CodigosDeRecuperacao(codigosRecuperacao)
	for _, c := range l {
		if _, err := tx.Exec(p.ctx, `INSERT INTO codigos_recuperacao (conta_id, codigo) VALUES ($1,$2)`, p.conta.ID, p.marcaRecuperacao(p.conta.ID, c)); err != nil {
			return nil, err
		}
	}
	return l, nil
}

// mostrarCodigos responde direto, sem redirecionar: assim os códigos não passam pelo banco nem pelo endereço.
func (p *Pedido) mostrarCodigos(l []string) error {
	return p.mostrarCom(http.StatusOK, "segundo_fator_codigos", p.T("fator.codigos"), l)
}

// trocarAparelho gera o segredo do aparelho novo. O antigo continua valendo até o novo ser confirmado.
func (p *Pedido) trocarAparelho() error {
	var r resultado
	err := p.tx(func(tx pgx.Tx) error {
		senha, err := p.travarConta(tx)
		if err != nil {
			return err
		}
		var detalhe string
		if r, detalhe, err = p.provar(tx, seguranca.ConferirSenha(senha, p.form.Get("senha"))); err != nil {
			return err
		}
		if err := p.auditar(tx, "fator.trocar", alvo("conta", p.conta.ID), r.situacao(), "início", detalhe); err != nil || r != aceito {
			return err
		}
		_, err = tx.Exec(p.ctx, `UPDATE segundo_fator SET novo=$2 WHERE conta_id=$1`, p.conta.ID, p.segredoNovo())
		return err
	})
	if err != nil {
		return err
	}
	if r != aceito {
		return p.recusaDeFator(r, "fator.prova_errada")
	}
	return p.ir(caminhoSegundoFator, "")
}

func (p *Pedido) renovarCodigos() error {
	var r resultado
	var codigos []string
	err := p.tx(func(tx pgx.Tx) error {
		senha, err := p.travarConta(tx)
		if err != nil {
			return err
		}
		var detalhe string
		if r, detalhe, err = p.provar(tx, seguranca.ConferirSenha(senha, p.form.Get("senha"))); err != nil {
			return err
		}
		if err := p.auditar(tx, "fator.codigos", alvo("conta", p.conta.ID), r.situacao(), detalhe); err != nil || r != aceito {
			return err
		}
		codigos, err = p.gravarCodigos(tx)
		return err
	})
	if err != nil {
		return err
	}
	if r != aceito {
		return p.recusaDeFator(r, "fator.prova_errada")
	}
	return p.mostrarCodigos(codigos)
}

func (p *Pedido) cancelarTroca() error {
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if _, err := p.travarConta(tx); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE segundo_fator SET novo=NULL WHERE conta_id=$1 AND segredo IS NOT NULL`, p.conta.ID); err != nil {
			return err
		}
		return p.auditar(tx, "fator.trocar", alvo("conta", p.conta.ID), "ok", "cancelada")
	}), caminhoSegundoFator, "fator.cancelada")
}

// redefinirFator serve a quem perdeu o celular e os códigos: a pessoa cadastra outro no próximo login.
func (p *Pedido) redefinirFator() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	volta := "/pessoas/" + p.r.PathValue("id")
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.exigirLocal(tx); err != nil {
			return err
		}
		if _, err := lerPessoa(p.ctx, tx, id); err != nil {
			return err
		}
		conta, err := valor[int64](p.ctx, tx, `SELECT id FROM contas WHERE pessoa_id=$1 AND senha IS NOT NULL FOR UPDATE`, id)
		if err == errNaoExiste {
			return recusar("fator.nao_cadastrado")
		}
		if err != nil {
			return err
		}
		t, err := tx.Exec(p.ctx, `DELETE FROM segundo_fator WHERE conta_id=$1`, conta)
		if err != nil {
			return err
		}
		if t.RowsAffected() == 0 {
			return recusar("fator.nao_cadastrado")
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1`, conta); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM falhas_login WHERE origem=$1`, p.s.Cofre.Marca(contextoFator(conta))); err != nil {
			return err
		}
		return p.auditar(tx, "fator.redefinir", alvo("pessoa", id), "ok")
	})
	return p.seguido(voltaPara(err, volta), volta, "fator.redefinida")
}
