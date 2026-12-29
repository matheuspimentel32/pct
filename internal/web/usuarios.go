package web

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
	"pct/internal/seguranca"
)

// Usuários locais entram com e-mail, senha e segundo fator (segundo_fator.go) enquanto não há login corporativo ativo.
// Ativar o login corporativo apaga as senhas deles; a pessoa, os pontos e o histórico ficam.

// prazoProvisoria é por quanto tempo a senha gerada pela administração serve para o primeiro acesso.
const prazoProvisoria = 7 * 24 * time.Hour

const sqlSSOAtivo = `EXISTS (SELECT 1 FROM sso_config WHERE estado='ativa')`

func (p *Pedido) ssoAtivo(c Consultor) (bool, error) {
	return valor[bool](p.ctx, c, `SELECT `+sqlSSOAtivo)
}

// exigirLocal segura a ativação do login corporativo até o fim da transação e recusa se ele já estiver ativo.
func (p *Pedido) exigirLocal(tx pgx.Tx) error {
	if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock_shared(727003)`); err != nil {
		return err
	}
	ativo, err := p.ssoAtivo(tx)
	if err == nil && ativo {
		err = voltaPara(recusar("usuario.com_sso"), "/pessoas")
	}
	return err
}

type dadosUsuario struct {
	nome, email string
	area        *int64
}

func (p *Pedido) lerUsuario() (d dadosUsuario, err error) {
	if d.nome, err = p.texto("nome", 200, true); err != nil {
		return d, err
	}
	if d.email, err = p.texto("email", 254, true); err != nil {
		return d, err
	}
	if d.email = strings.ToLower(d.email); !regras.EmailValido(d.email) {
		return d, recusar("usuario.email_invalido")
	}
	if p.form.Get("area") != "" {
		id, err := p.numeroID("area")
		if err != nil {
			return d, err
		}
		d.area = &id
	}
	return d, nil
}

// erroUsuario traduz o que o banco recusou no cadastro.
func erroUsuario(err error) error {
	switch codigoSQL(err) {
	case "23505":
		return recusar("usuario.email_repetido")
	case "23503":
		return recusar("erro.selecao")
	}
	return err
}

// lerPerfis lê os perfis marcados, na ordem das telas. É preciso ter ao menos um.
func (p *Pedido) lerPerfis() ([]string, error) {
	var l []string
	for _, g := range p.form["perfil"] {
		if !slices.Contains(gruposDoEntra, g) {
			return nil, recusar("erro.selecao")
		}
	}
	for _, g := range gruposDoEntra {
		if slices.Contains(p.form["perfil"], g) {
			l = append(l, g)
		}
	}
	if len(l) == 0 {
		return nil, recusar("usuario.sem_perfil")
	}
	return l, nil
}

func (p *Pedido) telaUsuarioNovo() error {
	ativo, err := p.ssoAtivo(p.s.Banco)
	if err != nil {
		return err
	}
	if ativo {
		p.avisar(true, "usuario.com_sso")
		http.Redirect(p.w, p.r, "/pessoas", http.StatusSeeOther)
		return nil
	}
	areas, err := p.areas()
	if err != nil {
		return err
	}
	return p.mostrar("usuario", p.T("usuario.novo"), map[string]any{"Areas": areas, "Perfis": gruposDoEntra})
}

func (p *Pedido) criarUsuario() error {
	const volta = "/pessoas/nova"
	d, err := p.lerUsuario()
	if err != nil {
		return voltaPara(err, volta)
	}
	perfis, err := p.lerPerfis()
	if err != nil {
		return voltaPara(err, volta)
	}
	var admissao *time.Time
	if p.form.Get("admissao") != "" {
		a, err := p.dataPassada("admissao")
		if err != nil {
			return voltaPara(err, volta)
		}
		admissao = &a
	}
	senha := seguranca.SenhaAleatoria()
	resumo, err := seguranca.CifrarSenha(senha)
	if err != nil {
		return err
	}
	var id int64
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.exigirLocal(tx); err != nil {
			return err
		}
		err := tx.QueryRow(p.ctx, `INSERT INTO pessoas (nome, email, area_id, admissao) VALUES ($1,$2,$3,$4) RETURNING id`, d.nome, d.email, d.area, admissao).Scan(&id)
		if err != nil {
			return erroUsuario(err)
		}
		if _, err := gravarGrupos(p.ctx, tx, id, perfis); err != nil {
			return err
		}
		if err := p.gravarProvisoria(tx, id, resumo); err != nil {
			return err
		}
		return p.auditar(tx, "usuario.criar", alvo("pessoa", id), "ok", "perfis: "+strings.Join(perfis, ", "))
	})
	if err != nil {
		return voltaPara(err, volta)
	}
	return p.mostrarProvisoria(id, d.nome, d.email, senha)
}

// gravarProvisoria troca a senha da pessoa por uma provisória e encerra as sessões dela.
func (p *Pedido) gravarProvisoria(tx pgx.Tx, pessoa int64, resumo string) error {
	conta, err := valor[int64](p.ctx, tx, `UPDATE contas SET senha=$2, senha_estado='provisoria', provisoria_ate=$3 WHERE pessoa_id=$1 RETURNING id`, pessoa, resumo, p.Agora.Add(prazoProvisoria))
	if err != nil {
		return err
	}
	_, err = tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1`, conta)
	return err
}

// mostrarProvisoria responde direto, sem redirecionar: assim a senha não passa pelo banco nem pelo endereço.
func (p *Pedido) mostrarProvisoria(id int64, nome, email, senha string) error {
	return p.mostrarCom(http.StatusOK, "usuario_senha", p.T("usuario.provisoria"), map[string]any{"ID": id, "Nome": nome, "Email": email, "Senha": senha, "Dias": int(prazoProvisoria.Hours() / 24)})
}

// redefinirSenha gera outra provisória, para o primeiro acesso ou para quem esqueceu a senha.
func (p *Pedido) redefinirSenha() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	volta := "/pessoas/" + p.r.PathValue("id")
	senha := seguranca.SenhaAleatoria()
	resumo, err := seguranca.CifrarSenha(senha)
	if err != nil {
		return err
	}
	var x Pessoa
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.exigirLocal(tx); err != nil {
			return err
		}
		if x, err = lerPessoa(p.ctx, tx, id); err != nil {
			return err
		}
		if x.Situacao != "ativo" {
			return recusar("usuario.inativo")
		}
		if len(x.Grupos) == 0 {
			return recusar("usuario.sem_perfil")
		}
		if err := p.gravarProvisoria(tx, id, resumo); err != nil {
			return err
		}
		return p.auditar(tx, "senha.redefinir", alvo("pessoa", id), "ok")
	})
	if err != nil {
		return voltaPara(err, volta)
	}
	return p.mostrarProvisoria(id, x.Nome, x.Email, senha)
}

func (p *Pedido) salvarPerfis() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	volta := "/pessoas/" + p.r.PathValue("id")
	perfis, err := p.lerPerfis()
	if err != nil {
		return voltaPara(err, volta)
	}
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.exigirLocal(tx); err != nil {
			return err
		}
		x, err := lerPessoa(p.ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := gravarGrupos(p.ctx, tx, id, perfis); err != nil {
			return err
		}
		var m mudancas
		m.campo("perfis", strings.Join(x.Grupos, ", "), strings.Join(perfis, ", "))
		return p.auditar(tx, "usuario.perfis", alvo("pessoa", id), "ok", m.texto())
	})
	return p.seguido(voltaPara(err, volta), volta, "geral.salvo")
}

// contarUsuarios diz quantas pessoas entram com senha do PCT.
func contarUsuarios(ctx context.Context, c Consultor) (int, error) {
	return valor[int](ctx, c, `SELECT count(*) FROM contas WHERE pessoa_id IS NOT NULL AND senha IS NOT NULL`)
}

// desativarUsuarios apaga senhas, segundos fatores, sessões e perfis dos usuários locais. Os perfis passam a vir do diretório.
func desativarUsuarios(ctx context.Context, tx pgx.Tx) (int, error) {
	ids, err := lista[struct{ ID int64 }](ctx, tx, `UPDATE contas SET senha=NULL, senha_estado=NULL, provisoria_ate=NULL WHERE pessoa_id IS NOT NULL AND senha IS NOT NULL RETURNING id`)
	if err != nil {
		return 0, err
	}
	// sessão e perfis saem de todos que nunca vieram do diretório, inclusive de quem não chegou a ter senha
	for _, tabela := range []string{"sessoes", "conta_grupos"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+tabela+` WHERE conta_id IN (SELECT c.id FROM contas c JOIN pessoas p ON p.id=c.pessoa_id WHERE p.entra_id IS NULL)`); err != nil {
			return 0, err
		}
	}
	if _, err := tx.Exec(ctx, `DELETE FROM segundo_fator`); err != nil { // só usuários locais têm
		return 0, err
	}
	return len(ids), nil
}
