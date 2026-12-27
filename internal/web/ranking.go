package web

import (
	"slices"
	"time"
)

// posicoesVisiveis é o que todo participante enxerga, além da própria posição.
const posicoesVisiveis = 10

// diasNovo é o tempo de casa em que a pessoa aparece com o selo "novo".
const diasNovo = 90

type linhaRanking struct {
	PessoaID int64
	Nome     string
	Admissao *time.Time
	Pontos   int64
	Posicao  int
	Novo     bool `db:"-"`
	Eu       bool `db:"-"`
}

// $1 e $2 são os limites do período. Empate divide a posição.
const sqlRanking = `SELECT p.id AS pessoa_id, p.nome, p.admissao, coalesce(sum(l.valor),0)::bigint AS pontos, (rank() OVER (ORDER BY coalesce(sum(l.valor),0) DESC))::int AS posicao
	FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id LEFT JOIN lancamentos l ON l.pessoa_id=p.id AND l.competencia >= $1 AND l.competencia < $2
	WHERE ` + sqlParticipa + ` GROUP BY p.id`

// ranking devolve o resultado já fixado, se o ciclo é definitivo, ou calcula na hora. Quem saiu não aparece em nenhum dos dois.
func (p *Pedido) ranking(x periodo) ([]linhaRanking, error) {
	var l []linhaRanking
	var err error
	if x.Ciclo.EncerradoEm != nil {
		l, err = lista[linhaRanking](p.ctx, p.s.Banco, `SELECT r.pessoa_id, p.nome, p.admissao, r.pontos, r.posicao FROM ciclo_ranking r JOIN pessoas p ON p.id=r.pessoa_id
			WHERE r.ciclo_id=$1 AND r.mes=$2 AND p.situacao='ativo' ORDER BY r.posicao, simples(p.nome), p.id`, x.Ciclo.ID, x.Mes)
	} else {
		ini, fim := x.Limites()
		l, err = lista[linhaRanking](p.ctx, p.s.Banco, sqlRanking+` ORDER BY posicao, simples(p.nome), p.id`, ini, fim)
	}
	for i := range l {
		l[i].Eu = l[i].PessoaID == p.conta.PessoaID
		l[i].Novo = l[i].Admissao != nil && l[i].Admissao.After(p.Hoje.AddDate(0, 0, -diasNovo))
	}
	return l, err
}

func (p *Pedido) telaRanking() error {
	x, err := p.lerPeriodo(false)
	if err != nil {
		return err
	}
	if x.Ciclo == nil {
		return p.mostrar("ranking", p.T("ranking.titulo"), map[string]any{"Periodo": x, "Gerir": p.Pode("champions.gerir")})
	}
	l, err := p.ranking(x)
	if err != nil {
		return err
	}
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return err
	}
	total, dentro := len(l), slices.ContainsFunc(l, func(i linhaRanking) bool { return i.Eu })
	completo := p.Pode("ranking.completo")
	if !completo && !r.RankingCompleto {
		l = slices.DeleteFunc(l, func(i linhaRanking) bool { return i.Posicao > posicoesVisiveis && !i.Eu })
	}
	return p.mostrar("ranking", p.T("ranking.titulo"), map[string]any{"Periodo": x, "Linhas": l, "Total": total, "Dentro": dentro, "Situacao": x.Ciclo.Situacao(p.Hoje), "Completo": completo, "Todos": r.RankingCompleto, "Gerir": p.Pode("champions.gerir")})
}
