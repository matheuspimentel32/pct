package web

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/seguranca"
)

const (
	loginRoot      = "root"
	limiteFalhas   = 10
	janelaDeFalhas = 15 * time.Minute
)

func (p *Pedido) telaEntrar() error {
	if p.conta != nil {
		return p.ir("/", "")
	}
	return p.mostrarEntrar(200, "")
}

func (p *Pedido) mostrarEntrar(status int, chave string, args ...any) error {
	msg := ""
	if chave != "" {
		msg = p.T(chave, args...)
	}
	sso, err := p.s.ssoLiberado(p.ctx)
	if err != nil {
		return err
	}
	volta := ""
	if v := caminhoLocal(p.q("volta")); v != "/" {
		volta = v
	}
	return p.mostrarCom(status, "entrar", p.T("entrar.titulo"), map[string]any{"Falha": msg, "SSO": sso, "Simulado": p.s.Simulado, "Volta": volta})
}

// entrarRoot é o login com usuário e senha. O limite é por origem, para ninguém travar a conta de propósito.
func (p *Pedido) entrarRoot() error {
	origem := seguranca.Resumo("origem:" + p.s.ipOrigem(p.r))
	n, err := valor[int](p.ctx, p.s.Banco, `SELECT count(*) FROM falhas_login WHERE origem=$1 AND quando > $2`, origem, p.Agora.Add(-janelaDeFalhas))
	if err != nil {
		return err
	}
	if n >= limiteFalhas {
		if err := p.auditar(p.s.Banco, "login.root", "", "negado", "limite de tentativas"); err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusTooManyRequests, "entrar.muitas", int(janelaDeFalhas.Minutes()))
	}
	var id int64
	var resumo, estado string
	err = p.s.Banco.QueryRow(p.ctx, `SELECT id, senha, senha_estado FROM contas WHERE login=$1`, p.form.Get("login")).Scan(&id, &resumo, &estado)
	if err != nil && err != pgx.ErrNoRows {
		return err
	}
	if !seguranca.ConferirSenha(resumo, p.form.Get("senha")) {
		err := p.tx(func(tx pgx.Tx) error {
			if _, err := tx.Exec(p.ctx, `DELETE FROM falhas_login WHERE quando < $1`, p.Agora.Add(-24*time.Hour)); err != nil {
				return err
			}
			if _, err := tx.Exec(p.ctx, `INSERT INTO falhas_login (origem, quando) VALUES ($1,$2)`, origem, p.Agora); err != nil {
				return err
			}
			// o texto digitado não é gravado: muita gente digita a senha no lugar do usuário
			if id == 0 {
				return p.auditar(tx, "login.root", "", "falha", "usuário inexistente")
			}
			return p.auditar(tx, "login.root", alvo("conta", id), "falha", "senha incorreta")
		})
		if err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusUnauthorized, "entrar.errado")
	}
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.auditarComo(tx, &id, "login.root", alvo("conta", id), "ok", "senha "+estado); err != nil {
			return err
		}
		return p.abrirSessao(tx, id, 0)
	})
	if err != nil {
		return err
	}
	return p.ir("/", "")
}

func (p *Pedido) trocarIdioma() error {
	l := p.form.Get("idioma")
	if _, ok := textos[l]; !ok {
		l = ptBR
	}
	p.s.gravarCookie(p.w, "idioma", l, 365*24*time.Hour)
	return p.ir(caminhoLocal(p.form.Get("volta")), "")
}

func (p *Pedido) sair() error {
	if err := p.auditar(p.s.Banco, "logout", alvo("conta", p.conta.ID), "ok"); err != nil {
		return err
	}
	if _, err := p.s.Banco.Exec(p.ctx, `DELETE FROM sessoes WHERE id=$1`, p.conta.sessao); err != nil {
		return err
	}
	p.s.gravarCookie(p.w, p.s.nomeCookie(), "", 0)
	return p.ir("/entrar", "")
}

func (p *Pedido) telaSenha() error {
	if p.conta.PessoaID != 0 {
		return errNaoExiste
	}
	return p.mostrar("senha", p.T("senha.titulo"), map[string]any{"Obrigatoria": p.conta.TrocarSenha, "Minimo": seguranca.SenhaMinima})
}

func (p *Pedido) trocarSenha() error {
	if p.conta.PessoaID != 0 {
		return errNaoExiste
	}
	nova := p.form.Get("nova")
	resumo, err := valor[string](p.ctx, p.s.Banco, `SELECT senha FROM contas WHERE id=$1`, p.conta.ID)
	if err != nil {
		return err
	}
	if !seguranca.ConferirSenha(resumo, p.form.Get("atual")) {
		if err := p.auditar(p.s.Banco, "senha.trocar", alvo("conta", p.conta.ID), "falha"); err != nil {
			return err
		}
		return recusar("senha.atual_errada")
	}
	switch {
	case nova != p.form.Get("repetir"):
		return recusar("senha.diferentes")
	case seguranca.SenhaFraca(nova) || nova == p.form.Get("atual"):
		return recusar("senha.fraca", seguranca.SenhaMinima)
	}
	h, err := seguranca.CifrarSenha(nova)
	if err != nil {
		return err
	}
	err = p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `UPDATE contas SET senha=$2, senha_estado='definida' WHERE id=$1`, p.conta.ID, h); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1 AND id<>$2`, p.conta.ID, p.conta.sessao); err != nil {
			return err
		}
		return p.auditar(tx, "senha.trocar", alvo("conta", p.conta.ID), "ok")
	})
	if err != nil {
		return err
	}
	return p.ir("/gestao", "senha.trocada")
}

// senhaInicial é a senha de fábrica da conta root, por decisão do dono do projeto (docs/governance/gate-log.md).
// Enquanto ela valer, a única coisa que a conta consegue fazer é trocá-la.
const senhaInicial = "root"

// definirRoot cria a conta root ou troca a senha dela e encerra as sessões.
func definirRoot(ctx context.Context, tx pgx.Tx, senha, estado string) error {
	h, err := seguranca.CifrarSenha(senha)
	if err != nil {
		return err
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO contas (login, senha, senha_estado) VALUES ($1,$2,$3)
		ON CONFLICT (login) DO UPDATE SET senha=excluded.senha, senha_estado=excluded.senha_estado RETURNING id`, loginRoot, h, estado).Scan(&id)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessoes WHERE conta_id=$1`, id); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO conta_grupos (conta_id, grupo) VALUES ($1,'emergencia') ON CONFLICT DO NOTHING`, id)
	return err
}

// CriarRoot cria a conta root, com a senha de fábrica, se ela ainda não existir.
func CriarRoot(ctx context.Context, b *pgxpool.Pool) (criou bool, err error) {
	err = pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		existe, err := valor[bool](ctx, tx, `SELECT EXISTS (SELECT 1 FROM contas WHERE login=$1)`, loginRoot)
		if err != nil || existe {
			return err
		}
		criou = true
		if err := definirRoot(ctx, tx, senhaInicial, "inicial"); err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "root.criar", "", "ok")
	})
	return criou, err
}

// TrocarRoot redefine a senha pela linha de comando, para quem perdeu a senha. Aqui já pode haver dados: a provisória é aleatória.
func TrocarRoot(ctx context.Context, b *pgxpool.Pool) (senha string, err error) {
	senha = seguranca.SenhaAleatoria()
	return senha, pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		if err := definirRoot(ctx, tx, senha, "provisoria"); err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "root.redefinir", "", "ok", "linha de comando")
	})
}
