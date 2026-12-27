package web

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/seguranca"
)

// Conta é quem está usando o sistema neste pedido.
type Conta struct {
	ID          int64
	PessoaID    int64 // zero na conta de emergência
	Nome        string
	Rotulo      string // e-mail ou login, mostrado no menu
	TrocarSenha bool
	Grupos      []string
	permissoes  map[string]bool
	csrf        string
	sessao      []byte
}

type prazoSessao struct{ total, parada time.Duration }

var (
	prazoPessoa = prazoSessao{8 * time.Hour, time.Hour}
	prazoRoot   = prazoSessao{time.Hour, 15 * time.Minute}
)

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
func (s *Servidor) lerSessao(ctx context.Context, r *http.Request, agora time.Time) (*Conta, error) {
	ck, err := r.Cookie(s.nomeCookie())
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
		Local       bool
		TrocarSenha bool
		Valida      bool
		Grupos      []string
		Permissoes  []string
	}](ctx, s.Banco, `SELECT c.id, c.pessoa_id, coalesce(p.nome, c.login) AS nome, coalesce(p.email, c.login) AS rotulo, s.csrf,
		s.criada_em, s.vista_em, c.login IS NOT NULL AS local,
		coalesce(c.senha_estado IN ('inicial','provisoria'), false) AS trocar_senha,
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
	pz := prazoPessoa
	if x.Local {
		pz = prazoRoot
	}
	if !x.Valida || len(x.Permissoes) == 0 || agora.Sub(x.CriadaEm) > pz.total || agora.Sub(x.VistaEm) > pz.parada {
		_, err := s.Banco.Exec(ctx, `DELETE FROM sessoes WHERE id=$1`, id)
		return nil, err
	}
	if agora.Sub(x.VistaEm) > time.Minute {
		if _, err := s.Banco.Exec(ctx, `UPDATE sessoes SET vista_em=$2 WHERE id=$1`, id, agora); err != nil {
			return nil, err
		}
	}
	c := &Conta{ID: x.ID, Nome: x.Nome, Rotulo: x.Rotulo, TrocarSenha: x.TrocarSenha, Grupos: x.Grupos, csrf: x.Csrf, sessao: id, permissoes: map[string]bool{}}
	if x.PessoaID != nil {
		c.PessoaID = *x.PessoaID
	}
	for _, pm := range x.Permissoes {
		c.permissoes[pm] = true
	}
	return c, nil
}

// abrirSessao cria uma sessão nova, com token novo, e apaga as vencidas da mesma conta.
func (p *Pedido) abrirSessao(tx pgx.Tx, conta int64, dura time.Duration) error {
	token := seguranca.Token()
	if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id=$1 AND criada_em < $2`, conta, p.Agora.Add(-prazoPessoa.total)); err != nil {
		return err
	}
	if _, err := tx.Exec(p.ctx, `INSERT INTO sessoes (id, conta_id, csrf, criada_em, vista_em) VALUES ($1,$2,$3,$4,$4)`,
		seguranca.Resumo(token), conta, seguranca.Token(), p.Agora); err != nil {
		return err
	}
	if _, err := tx.Exec(p.ctx, `UPDATE contas SET ultimo_acesso=$2 WHERE id=$1`, conta, p.Agora); err != nil {
		return err
	}
	p.s.gravarCookie(p.w, p.s.nomeCookie(), token, dura)
	return nil
}
