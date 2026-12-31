package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/seguranca"
)

const (
	loginRoot      = "root"
	limiteFalhas   = 10 // por usuário e origem
	limiteOrigem   = 50 // por origem, para quem tenta vários usuários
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
	ativo, err := p.ssoAtivo(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrarCom(status, "entrar", p.T("entrar.titulo"), map[string]any{"Falha": msg, "SSO": sso, "Local": !ativo, "Volta": volta})
}

// quem é a conta encontrada pelo usuário digitado: a root pelo nome, as pessoas pelo e-mail.
type quem struct {
	ID            int64
	PessoaID      *int64
	Senha         string
	SenhaEstado   string
	ProvisoriaAte *time.Time
}

// procurarConta só acha usuário local ativo, e só enquanto não há login corporativo ativo.
func (p *Pedido) procurarConta(login string) (quem, error) {
	x, err := um[quem](p.ctx, p.s.Banco, `SELECT c.id, c.pessoa_id, c.senha, c.senha_estado, c.provisoria_ate FROM contas c LEFT JOIN pessoas p ON p.id=c.pessoa_id
		WHERE c.senha IS NOT NULL AND (c.login=$1 OR (p.email=lower($1) AND p.situacao='ativo' AND NOT `+sqlSSOAtivo+`))`, login)
	if err == errNaoExiste {
		err = nil
	}
	return x, err
}

// excedeu conta as falhas recentes. O limite é por usuário e origem, para ninguém travar a conta de outra pessoa de propósito.
func (p *Pedido) excedeu(par, origem []byte) (bool, error) {
	return valor[bool](p.ctx, p.s.Banco, `SELECT count(*) FILTER (WHERE origem=$1) >= $4 OR count(*) FILTER (WHERE origem=$2) >= $5 FROM falhas_login WHERE origem IN ($1,$2) AND quando > $3`,
		par, origem, p.Agora.Add(-janelaDeFalhas), limiteFalhas, limiteOrigem)
}

// entrarComSenha é o login com usuário e senha: a root sempre, e as pessoas enquanto não há login corporativo ativo.
func (p *Pedido) entrarComSenha() error {
	login, err := p.texto("login", 254, false)
	if err != nil {
		login = ""
	}
	acao, ip := "login.local", p.s.ipOrigem(p.r)
	if login == loginRoot {
		acao = "login.root"
	}
	par, origem := p.s.Cofre.Marca("login:"+ip+"|"+strings.ToLower(login)), p.s.Cofre.Marca("login:"+ip)
	if muitas, err := p.excedeu(par, origem); err != nil {
		return err
	} else if muitas {
		if err := p.auditar(p.s.Banco, acao, "", "negado", "limite de tentativas"); err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusTooManyRequests, "entrar.muitas", int(janelaDeFalhas.Minutes()))
	}
	x, err := p.procurarConta(login)
	if err != nil {
		return err
	}
	if !seguranca.ConferirSenha(x.Senha, p.form.Get("senha")) {
		if err := p.registrarFalha(acao, x.ID, par, origem); err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusUnauthorized, "entrar.errado")
	}
	if x.ProvisoriaAte != nil && p.Agora.After(*x.ProvisoriaAte) {
		if err := p.auditarComo(p.s.Banco, &x.ID, acao, alvo("conta", x.ID), "negado", "senha provisória vencida"); err != nil {
			return err
		}
		return p.mostrarEntrar(http.StatusForbidden, "entrar.provisoria_vencida")
	}
	err = p.tx(func(tx pgx.Tx) error {
		// a senha pode ter sido trocada ou apagada enquanto era conferida: nesse caso, não abre sessão
		if _, err := valor[int64](p.ctx, tx, `SELECT id FROM contas WHERE id=$1 AND senha=$2 FOR UPDATE`, x.ID, x.Senha); err != nil {
			return err
		}
		detalhe := "senha " + x.SenhaEstado
		if x.PessoaID != nil {
			temFator, err := valor[bool](p.ctx, tx, `SELECT `+sqlTemFator+` FROM contas c WHERE c.id=$1`, x.ID)
			if err != nil {
				return err
			}
			detalhe += "; falta o código"
			if !temFator {
				detalhe = "senha " + x.SenhaEstado + "; falta cadastrar o segundo fator"
				// outra sessão só com a senha veria o mesmo QR code: o cadastro recomeça e só esta sessão continua
				for _, tabela := range []string{"sessoes", "segundo_fator"} {
					if _, err := tx.Exec(p.ctx, `DELETE FROM `+tabela+` WHERE conta_id=$1`, x.ID); err != nil {
						return err
					}
				}
			}
		}
		if err := p.auditarComo(tx, &x.ID, acao, alvo("conta", x.ID), "ok", detalhe); err != nil {
			return err
		}
		_, err := p.abrirSessao(tx, x.ID, false)
		return err
	})
	if err == errNaoExiste {
		return p.mostrarEntrar(http.StatusUnauthorized, "entrar.errado")
	}
	if err != nil {
		return err
	}
	return p.ir("/", "")
}

func (p *Pedido) registrarFalha(acao string, conta int64, par, origem []byte) error {
	return p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `DELETE FROM falhas_login WHERE quando < $1`, p.Agora.Add(-24*time.Hour)); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `INSERT INTO falhas_login (origem, quando) VALUES ($1,$3),($2,$3)`, par, origem, p.Agora); err != nil {
			return err
		}
		// o texto digitado não é gravado: muita gente digita a senha no lugar do usuário
		if conta == 0 {
			return p.auditar(tx, acao, "", "falha", "usuário inexistente")
		}
		return p.auditar(tx, acao, alvo("conta", conta), "falha", "senha incorreta")
	})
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
	if !p.conta.TemSenha {
		return errNaoExiste
	}
	return p.mostrar("senha", p.T("senha.titulo"), map[string]any{"Obrigatoria": p.conta.TrocarSenha, "Minimo": seguranca.SenhaMinima})
}

// provarSenhaAtual confere a senha de quem quer trocá-la, com limite de erros: uma sessão aberta não pode servir para adivinhar a senha.
// A conta fica travada, para envios simultâneos não passarem do limite. A contagem é da senha em vigor: com senha nova, recomeça.
func (p *Pedido) provarSenhaAtual() (resumo string, r resultado, l limiteSenha, err error) {
	err = p.tx(func(tx pgx.Tx) error {
		if l, err = p.lerLimiteSenha(tx, ""); err != nil {
			return err
		}
		if resumo, err = p.travarConta(tx); err != nil {
			return err
		}
		marca := p.s.Cofre.Marca(fmt.Sprintf("troca:%d|%s", p.conta.ID, resumo))
		erros, err := valor[int](p.ctx, tx, `SELECT count(*) FROM falhas_login WHERE origem=$1 AND quando > $2`, marca, p.Agora.Add(-time.Duration(l.SenhaMinutos)*time.Minute))
		if err != nil {
			return err
		}
		if erros >= l.SenhaErros {
			r = bloqueado
			return p.auditar(tx, "senha.trocar", alvo("conta", p.conta.ID), r.situacao(), "limite de tentativas")
		}
		if seguranca.ConferirSenha(resumo, p.form.Get("atual")) {
			r = aceito
			return nil
		}
		if _, err := tx.Exec(p.ctx, `INSERT INTO falhas_login (origem, quando) VALUES ($1,$2)`, marca, p.Agora); err != nil {
			return err
		}
		return p.auditar(tx, "senha.trocar", alvo("conta", p.conta.ID), r.situacao(), "senha incorreta")
	})
	return resumo, r, l, err
}

func (p *Pedido) trocarSenha() error {
	if !p.conta.TemSenha {
		return errNaoExiste
	}
	nova := p.form.Get("nova")
	resumo, r, limite, err := p.provarSenhaAtual()
	switch {
	case err != nil:
		return p.semSessao(err)
	case r == bloqueado:
		return recusar("senha.muitas", limite.SenhaMinutos)
	case r == recusado:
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
		// só troca se a senha conferida ainda valer: a ativação do login corporativo a apaga
		t, err := tx.Exec(p.ctx, `UPDATE contas SET senha=$2, senha_estado='definida', provisoria_ate=NULL WHERE id=$1 AND senha=$3`, p.conta.ID, h, resumo)
		if err != nil {
			return err
		}
		if t.RowsAffected() == 0 {
			return recusar("senha.atual_errada")
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1 AND id<>$2`, p.conta.ID, p.conta.sessao); err != nil {
			return err
		}
		return p.auditar(tx, "senha.trocar", alvo("conta", p.conta.ID), "ok")
	})
	if err != nil {
		return err
	}
	para := "/"
	if p.conta.PessoaID == 0 {
		para = "/gestao"
	} else if p.conta.FaltaCadastro {
		para = caminhoSegundoFator
	}
	return p.ir(para, "senha.trocada")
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
