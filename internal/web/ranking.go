package web

import (
	"slices"
	"time"
)

// posicoesVisiveis é o que todos enxergam. Empatados na última aparecem todos.
const posicoesVisiveis = 10

// diasNovo é o tempo de casa em que a pessoa aparece com o selo "novo".
const diasNovo = 90

type linhaRanking struct {
	PessoaID     int64
	Nome         string
	Departamento string
	Admissao     *time.Time
	Pontos       int64
	Posicao      int
	Novo         bool `db:"-"`
	Eu           bool `db:"-"`
}

// $1 e $2 são os limites do período.
var sqlRanking = sqlRankingEntre("$1", "$2")

// sqlRankingEntre calcula o ranking do primeiro dia até o dia antes do fim. Empate divide a posição. Os limites vêm sempre do código.
func sqlRankingEntre(ini, fim string) string {
	return `SELECT p.id AS pessoa_id, p.nome, coalesce(a.nome,'') AS departamento, p.admissao, coalesce(sum(l.valor),0)::bigint AS pontos, (rank() OVER (ORDER BY coalesce(sum(l.valor),0) DESC))::int AS posicao
	FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id LEFT JOIN lancamentos l ON l.pessoa_id=p.id AND l.competencia >= ` + ini + ` AND l.competencia < ` + fim + `
	WHERE ` + sqlParticipa + ` GROUP BY p.id, a.nome`
}

// ranking devolve a cópia guardada, se o ciclo está fechado, ou calcula na hora. Quem saiu não aparece em nenhum dos dois.
func (p *Pedido) ranking(x periodo) ([]linhaRanking, error) {
	var l []linhaRanking
	var err error
	if x.Ciclo.FechamentoID != nil {
		l, err = lista[linhaRanking](p.ctx, p.s.Banco, `SELECT r.pessoa_id, p.nome, r.departamento, p.admissao, r.pontos, r.posicao FROM ciclo_resultados r JOIN pessoas p ON p.id=r.pessoa_id
			WHERE r.fechamento_id=$1 AND r.mes=$2 AND p.situacao='ativo' ORDER BY r.posicao, simples(p.nome), p.id`, *x.Ciclo.FechamentoID, x.Mes)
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
	total, completo := len(l), p.Pode("ranking.completo")
	var minha *linhaRanking
	if i := slices.IndexFunc(l, func(i linhaRanking) bool { return i.Eu }); i >= 0 {
		eu := l[i]
		minha = &eu
	}
	if !completo { // as demais posições não saem do servidor
		l = slices.DeleteFunc(l, func(i linhaRanking) bool { return i.Posicao > posicoesVisiveis })
	}
	return p.mostrar("ranking", p.T("ranking.titulo"), map[string]any{"Periodo": x, "Linhas": l, "Total": total, "Minha": minha, "Situacao": x.Ciclo.Situacao(p.Hoje), "Completo": completo, "Visiveis": posicoesVisiveis, "Gerir": p.Pode("champions.gerir")})
}
