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

// entrarRoot é o login local de emergência. O limite é por origem, para ninguém travar a conta de propósito.
func (p *Pedido) entrarRoot() error {
	origem := seguranca.Resumo("origem:" + p.s.ipOrigem(p.r))
	n, err := valor[int](p.ctx, p.s.Banco, `SELECT count(*) FROM falhas_login WHERE origem=$1 AND quando > $2`, origem, p.Agora.Add(-janelaDeFalhas))
	if err != nil {
		return err
	}
	if n >= limiteFalhas {
		if err := p.auditar(p.s.Banco, "login.root", "", "negado"); err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusTooManyRequests, "entrar.muitas", int(janelaDeFalhas.Minutes()))
	}
	var id int64
	var resumo string
	err = p.s.Banco.QueryRow(p.ctx, `SELECT id, senha FROM contas WHERE login=$1`, p.form.Get("login")).Scan(&id, &resumo)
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
			return p.auditar(tx, "login.root", "", "falha")
		})
		if err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusUnauthorized, "entrar.errado")
	}
	err = p.tx(func(tx pgx.Tx) error {
		if err := auditar(p.ctx, tx, &id, "login.root", alvo("conta", id), "ok"); err != nil {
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

func (p *Pedido) telaEmergencia() error { return p.mostrarEmergencia("") }

func (p *Pedido) mostrarEmergencia(senha string) error {
	x, err := um[struct {
		Login        string
		SenhaEstado  string
		UltimoAcesso *time.Time
		Sessoes      int
	}](p.ctx, p.s.Banco, `SELECT login, senha_estado, ultimo_acesso,
		(SELECT count(*) FROM sessoes s WHERE s.conta_id=c.id AND s.criada_em > $2 AND s.vista_em > $3) AS sessoes
		FROM contas c WHERE login=$1`, loginRoot, p.Agora.Add(-prazoRoot.total), p.Agora.Add(-prazoRoot.parada))
	if err != nil {
		return err
	}
	return p.mostrar("emergencia", p.T("emergencia.titulo"), map[string]any{"C": x, "Senha": senha})
}

// redefinirRoot mostra a senha provisória uma única vez, na resposta deste envio.
func (p *Pedido) redefinirRoot() error {
	var senha string
	err := p.tx(func(tx pgx.Tx) (err error) {
		if senha, err = DefinirRoot(p.ctx, tx, "provisoria"); err != nil {
			return err
		}
		return p.auditar(tx, "root.redefinir", "conta:root", "ok")
	})
	if err != nil {
		return err
	}
	if p.conta.PessoaID == 0 { // a própria root perdeu a sessão ao redefinir
		p.conta = nil
		p.s.gravarCookie(p.w, p.s.nomeCookie(), "", 0)
	}
	return p.mostrarEmergencia(senha)
}

// DefinirRoot cria a conta de emergência ou troca a senha dela, encerra as sessões e devolve a senha nova.
func DefinirRoot(ctx context.Context, tx pgx.Tx, estado string) (string, error) {
	senha := seguranca.SenhaAleatoria()
	h, err := seguranca.CifrarSenha(senha)
	if err != nil {
		return "", err
	}
	var id int64
	err = tx.QueryRow(ctx, `INSERT INTO contas (login, senha, senha_estado) VALUES ($1,$2,$3)
		ON CONFLICT (login) DO UPDATE SET senha=excluded.senha, senha_estado=excluded.senha_estado RETURNING id`, loginRoot, h, estado).Scan(&id)
	if err != nil {
		return "", err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM sessoes WHERE conta_id=$1`, id); err != nil {
		return "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO conta_grupos (conta_id, grupo) VALUES ($1,'emergencia') ON CONFLICT DO NOTHING`, id)
	return senha, err
}

// CriarRoot cria a conta root se ela ainda não existir. Devolve vazio quando já existe.
func CriarRoot(ctx context.Context, b *pgxpool.Pool) (senha string, err error) {
	err = pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		existe, err := valor[bool](ctx, tx, `SELECT EXISTS (SELECT 1 FROM contas WHERE login=$1)`, loginRoot)
		if err != nil || existe {
			return err
		}
		if senha, err = DefinirRoot(ctx, tx, "inicial"); err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "root.criar", "conta:root", "ok")
	})
	return senha, err
}

// TrocarRoot redefine a senha pela linha de comando, para quando ninguém mais consegue entrar.
func TrocarRoot(ctx context.Context, b *pgxpool.Pool) (senha string, err error) {
	err = pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		if senha, err = DefinirRoot(ctx, tx, "provisoria"); err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "root.redefinir", "linha de comando", "ok")
	})
	return senha, err
}
