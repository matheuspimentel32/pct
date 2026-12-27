package web

import "time"

const porPagina = 300

func (p *Pedido) telaAuditoria() error {
	acao, antes := p.q("acao"), p.qid("antes")
	type linha struct {
		ID        int64
		Quando    time.Time
		ContaID   *int64
		Acao      string
		Alvo      string
		Resultado string
	}
	l, err := lista[linha](p.ctx, p.s.Banco, `SELECT id, quando, conta_id, acao, alvo, resultado FROM auditoria
		WHERE ($1 = '' OR starts_with(acao, $1)) AND ($2::bigint = 0 OR id < $2) ORDER BY id DESC LIMIT $3`, acao, antes, porPagina)
	if err != nil {
		return err
	}
	var mais int64
	if len(l) == porPagina {
		mais = l[len(l)-1].ID
	}
	return p.mostrar("auditoria", p.T("auditoria.titulo"), map[string]any{"Linhas": l, "Acao": acao, "Mais": mais})
}
