package web

import (
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/seguranca"
)

// Conta é quem está usando o sistema neste pedido.
type Conta struct {
	ID          int64
	PessoaID    int64 // zero na conta root
	Nome        string
	Rotulo      string // e-mail ou login, mostrado no menu
	TemSenha    bool   // root e usuários locais; quem entra pela Microsoft não tem
	Local       bool   // pessoa que entra com senha do PCT e, por isso, precisa do segundo fator
	TrocarSenha bool
	// a senha já foi conferida, mas falta o código ou falta cadastrar o aplicativo
	FaltaCodigo   bool
	FaltaCadastro bool
	Grupos        []string
	permissoes    map[string]bool
	csrf          string
	sessao        []byte
}

// prazoSessao é o máximo de uma sessão, mesmo em uso. O tempo parado vem das configurações.
const prazoSessao = 8 * time.Hour

func (s *Servidor) nomeCookie() string {
	if s.seguro {
		return "__Host-pct"
	}
	return "pct"
}

func (s *Servidor) gravarCookie(w http.ResponseWriter, nome, valor string, dura time.Duration) {
	c := &http.Cookie{Name: nome, Value: valor, Path: "/", HttpOnly: true, Secure: s.seguro, SameSite: http.SameSiteLaxMode}
	if dura > 0 {
		c.MaxAge = int(dura.Seconds())
	}
	if valor == "" {
		c.MaxAge = -1
	}
	http.SetCookie(w, c)
}

// lerSessao carrega a conta, os grupos e as permissões a cada pedido.
// Assim, papel retirado e pessoa desligada valem na página seguinte.
func (p *Pedido) lerSessao() (*Conta, error) {
	s, ctx, agora := p.s, p.ctx, p.Agora
	ck, err := p.r.Cookie(s.nomeCookie())
	if err != nil || len(ck.Value) != 43 {
		return nil, nil
	}
	id := seguranca.Resumo(ck.Value)
	x, err := um[struct {
		ID          int64
		PessoaID    *int64
		Nome        string
		Rotulo      string
		Csrf        string
		CriadaEm    time.Time
		VistaEm     time.Time
		Minutos     int
		TemSenha    bool
		TrocarSenha bool
		TemFator    bool
		ComFator    bool
		Valida      bool
		Grupos      []string
		Permissoes  []string
	}](ctx, s.Banco, `SELECT c.id, c.pessoa_id, coalesce(p.nome, c.login) AS nome, coalesce(p.email, c.login) AS rotulo, s.csrf,
		s.criada_em, s.vista_em, (SELECT sessao_minutos FROM configuracao) AS minutos,
		c.senha IS NOT NULL AS tem_senha, coalesce(c.senha_estado IN ('inicial','provisoria'), false) AS trocar_senha,
		`+sqlTemFator+` AS tem_fator, s.segundo_fator AS com_fator,
		(c.pessoa_id IS NULL OR p.situacao = 'ativo') AS valida,
		array(SELECT g.codigo FROM conta_grupos cg JOIN grupos g ON g.codigo = cg.grupo WHERE cg.conta_id = c.id ORDER BY g.ordem) AS grupos,
		array(SELECT DISTINCT pp.permissao FROM conta_grupos cg JOIN grupos g ON g.codigo = cg.grupo JOIN papel_permissoes pp ON pp.papel = g.papel WHERE cg.conta_id = c.id) AS permissoes
		FROM sessoes s JOIN contas c ON c.id = s.conta_id LEFT JOIN pessoas p ON p.id = c.pessoa_id WHERE s.id = $1`, id)
	if err == errNaoExiste {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	local := x.PessoaID != nil && x.TemSenha
	faltaCodigo := local && x.TemFator && !x.ComFator
	motivo := ""
	switch {
	case !x.Valida || len(x.Permissoes) == 0:
		motivo = "acesso retirado"
	case agora.Sub(x.CriadaEm) > prazoSessao:
		motivo = "tempo máximo"
	case faltaCodigo && agora.Sub(x.CriadaEm) > prazoCodigo:
		motivo = "tempo do código"
	case agora.Sub(x.VistaEm) > time.Duration(x.Minutos)*time.Minute:
		motivo = "tempo parado"
	}
	if motivo != "" {
		t, err := s.Banco.Exec(ctx, `DELETE FROM sessoes WHERE id=$1`, id)
		if err != nil || t.RowsAffected() == 0 {
			return nil, err
		}
		return nil, p.auditarComo(s.Banco, &x.ID, "sessao.expirar", alvo("conta", x.ID), "ok", motivo)
	}
	if agora.Sub(x.VistaEm) > time.Minute {
		if _, err := s.Banco.Exec(ctx, `UPDATE sessoes SET vista_em=$2 WHERE id=$1`, id, agora); err != nil {
			return nil, err
		}
	}
	c := &Conta{ID: x.ID, Nome: x.Nome, Rotulo: x.Rotulo, TemSenha: x.TemSenha, Local: local, TrocarSenha: x.TrocarSenha,
		FaltaCodigo: faltaCodigo, FaltaCadastro: local && !x.TemFator, Grupos: x.Grupos, csrf: x.Csrf, sessao: id, permissoes: map[string]bool{}}
	if x.PessoaID != nil {
		c.PessoaID = *x.PessoaID
	}
	for _, pm := range x.Permissoes {
		c.permissoes[pm] = true
	}
	return c, nil
}

type sessaoNova struct {
	id   []byte
	csrf string
}

// abrirSessao cria uma sessão nova, com token novo, e apaga as vencidas da mesma conta.
// O último acesso só muda quando a entrada está completa: usuário local ainda precisa do segundo fator.
func (p *Pedido) abrirSessao(tx pgx.Tx, conta int64, comFator bool) (sessaoNova, error) {
	token := seguranca.Token()
	n := sessaoNova{seguranca.Resumo(token), seguranca.Token()}
	if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1 AND criada_em < $2`, conta, p.Agora.Add(-prazoSessao)); err != nil {
		return n, err
	}
	if _, err := tx.Exec(p.ctx, `INSERT INTO sessoes (id, conta_id, csrf, criada_em, vista_em, segundo_fator) VALUES ($1,$2,$3,$4,$4,$5)`,
		n.id, conta, n.csrf, p.Agora, comFator); err != nil {
		return n, err
	}
	if _, err := tx.Exec(p.ctx, `UPDATE contas SET ultimo_acesso=$2 WHERE id=$1 AND ($3 OR pessoa_id IS NULL OR senha IS NULL)`, conta, p.Agora, comFator); err != nil {
		return n, err
	}
	p.s.gravarCookie(p.w, p.s.nomeCookie(), token, 0)
	return n, nil
}

func (p *Pedido) telaSessao() error {
	n, err := valor[int](p.ctx, p.s.Banco, `SELECT sessao_minutos FROM configuracao`)
	if err != nil {
		return err
	}
	l, err := p.lerLimiteSenha(p.s.Banco, "")
	if err != nil {
		return err
	}
	return p.mostrar("sessao", p.T("sessao.titulo"), map[string]any{"Minutos": n, "Horas": int(prazoSessao.Hours()), "Limite": l})
}

func (p *Pedido) salvarSessao() error {
	n, err := p.numero("minutos", 5, 120)
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		antes, err := valor[int](p.ctx, tx, `SELECT sessao_minutos FROM configuracao FOR UPDATE`)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET sessao_minutos=$1`, n); err != nil {
			return err
		}
		var m mudancas
		m.campo("minutos", antes, n)
		return p.auditar(tx, "sessao.salvar", "", "ok", m.texto())
	}), "/gestao/sessao", "geral.salvo")
}

// limiteSenha diz quantos erros na senha atual bloqueiam a troca de senha, e por quanto tempo.
type limiteSenha struct{ SenhaErros, SenhaMinutos int }

func (p *Pedido) lerLimiteSenha(c Consultor, trava string) (limiteSenha, error) {
	return um[limiteSenha](p.ctx, c, `SELECT senha_erros, senha_minutos FROM configuracao `+trava)
}

func (p *Pedido) salvarLimiteSenha() error {
	const volta = "/gestao/sessao"
	erros, err := p.numero("erros", 3, 50)
	if err != nil {
		return voltaPara(err, volta)
	}
	minutos, err := p.numero("minutos", 5, 1440) // as falhas são apagadas depois de um dia
	if err != nil {
		return voltaPara(err, volta)
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		antes, err := p.lerLimiteSenha(tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET senha_erros=$1, senha_minutos=$2`, erros, minutos); err != nil {
			return err
		}
		var m mudancas
		m.campo("erros", antes.SenhaErros, erros)
		m.campo("minutos", antes.SenhaMinutos, minutos)
		return p.auditar(tx, "senha.limite", "", "ok", m.texto())
	}), volta, "geral.salvo")
}
