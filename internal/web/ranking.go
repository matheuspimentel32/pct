package web

import (
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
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

// ranking devolve o período já fixado, se o semestre foi encerrado, ou calcula na hora. Quem saiu não aparece em nenhum dos dois.
func (p *Pedido) ranking(x periodo) ([]linhaRanking, *time.Time, error) {
	fechado, err := lista[struct{ EncerradoEm time.Time }](p.ctx, p.s.Banco, `SELECT encerrado_em FROM semestres WHERE ano=$1 AND sem=$2`, x.Ano, x.Sem)
	if err != nil {
		return nil, nil, err
	}
	var l []linhaRanking
	var em *time.Time
	if len(fechado) > 0 {
		em = &fechado[0].EncerradoEm
		l, err = lista[linhaRanking](p.ctx, p.s.Banco, `SELECT r.pessoa_id, p.nome, p.admissao, r.pontos, r.posicao FROM semestre_ranking r JOIN pessoas p ON p.id=r.pessoa_id
			WHERE r.ano=$1 AND r.sem=$2 AND r.mes=$3 AND p.situacao='ativo' ORDER BY r.posicao, simples(p.nome), p.id`, x.Ano, x.Sem, x.Mes)
	} else {
		ini, fim := x.Limites()
		l, err = lista[linhaRanking](p.ctx, p.s.Banco, sqlRanking+` ORDER BY posicao, simples(p.nome), p.id`, ini, fim)
	}
	for i := range l {
		l[i].Eu = l[i].PessoaID == p.conta.PessoaID
		l[i].Novo = l[i].Admissao != nil && l[i].Admissao.After(p.Hoje.AddDate(0, 0, -diasNovo))
	}
	return l, em, err
}

func (p *Pedido) telaRanking() error {
	x, err := p.lerPeriodo()
	if err != nil {
		return err
	}
	l, fechado, err := p.ranking(x)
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
	return p.mostrar("ranking", p.T("ranking.titulo"), map[string]any{"Periodo": x, "Linhas": l, "Total": total, "Dentro": dentro, "Fechado": fechado, "Completo": completo, "Todos": r.RankingCompleto, "Gerir": p.Pode("champions.gerir")})
}

// semestre é o resumo de um semestre ainda aberto ou já encerrado.
type semestre struct {
	Ano, Sem    int
	EncerradoEm *time.Time
	ContaID     *int64
	Registros   int
	Abertas     int
	SemDecisao  int
	Libera      time.Time `db:"-"` // primeiro dia em que dá para encerrar
	Pode        bool      `db:"-"`
}

const sqlSemestres = `WITH d AS (
	SELECT extract(year FROM competencia)::int AS ano, CASE WHEN extract(month FROM competencia) <= 6 THEN 1 ELSE 2 END AS sem, 1 AS registro, 0 AS aberta, 0 AS sem_decisao FROM lancamentos
	UNION ALL SELECT extract(year FROM d.dia)::int, CASE WHEN extract(month FROM d.dia) <= 6 THEN 1 ELSE 2 END, 0, 1, 0
		FROM (SELECT coalesce(l.competencia, c.fato) AS dia FROM contestacoes c LEFT JOIN lancamentos l ON l.id=c.lancamento_id WHERE c.estado='aberta') d
	UNION ALL SELECT extract(year FROM ocorrido)::int, CASE WHEN extract(month FROM ocorrido) <= 6 THEN 1 ELSE 2 END, 0, 0, 1 FROM reportes WHERE estado='em_analise'
	UNION ALL SELECT $1::int, $2::int, 0, 0, 0 UNION ALL SELECT ano, sem, 0, 0, 0 FROM semestres)
	SELECT d.ano, d.sem, s.encerrado_em, s.conta_id, sum(registro)::int AS registros, sum(aberta)::int AS abertas, sum(sem_decisao)::int AS sem_decisao
	FROM d LEFT JOIN semestres s ON s.ano=d.ano AND s.sem=d.sem GROUP BY d.ano, d.sem, s.encerrado_em, s.conta_id ORDER BY d.ano DESC, d.sem DESC`

func (p *Pedido) semestres(c Consultor) ([]semestre, error) {
	r, err := p.regras(c)
	if err != nil {
		return nil, err
	}
	ano, sem := semestreDe(p.Hoje)
	l, err := lista[semestre](p.ctx, c, sqlSemestres, ano, sem)
	for i := range l {
		l[i].Libera = inicioDe(l[i].Ano, l[i].Sem*6+1).AddDate(0, 0, r.PrazoContestar)
		l[i].Pode = l[i].EncerradoEm == nil && l[i].Abertas == 0 && !p.Hoje.Before(l[i].Libera)
	}
	return l, err
}

func (p *Pedido) telaSemestres() error {
	l, err := p.semestres(p.s.Banco)
	if err != nil {
		return err
	}
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("semestres", p.T("semestres.titulo"), map[string]any{"Linhas": l, "R": r})
}

// salvarRegrasDoRanking cuida do prazo de contestação e de quem vê o ranking completo.
func (p *Pedido) salvarRegrasDoRanking() error {
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		r, err := um[Regras](p.ctx, tx, sqlRegras+` FOR UPDATE`)
		if err != nil {
			return err
		}
		var m mudancas
		completo := p.marcado("completo")
		m.campo("completo", r.RankingCompleto, completo)
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET ranking_completo=$1`, completo); err != nil {
			return err
		}
		return p.mudarRegras(tx, []campoRegra{{"prazo", "prazo_contestar", r.PrazoContestar}}, 1, 90, m)
	}), "/gestao/semestres", "geral.salvo")
}

// encerrarSemestre fixa o ranking do semestre e de cada mês. A trava exclusiva espera os lançamentos em curso e barra os seguintes.
func (p *Pedido) encerrarSemestre() error {
	var ano, sem int
	if n, err := fmt.Sscanf(p.form.Get("semestre"), "%d-S%d", &ano, &sem); err != nil || n != 2 || fmt.Sprintf("%d-S%d", ano, sem) != p.form.Get("semestre") {
		return recusar("erro.selecao")
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727005)`); err != nil {
			return err
		}
		l, err := p.semestres(tx)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(l, func(s semestre) bool { return s.Ano == ano && s.Sem == sem })
		if i < 0 {
			return recusar("erro.selecao")
		}
		if !l[i].Pode {
			return recusar("semestres.ainda_nao")
		}
		if _, err := tx.Exec(p.ctx, `INSERT INTO semestres (ano, sem, encerrado_em, conta_id) VALUES ($1,$2,$3,$4)`, ano, sem, p.Agora, p.conta.ID); err != nil {
			return err
		}
		for _, mes := range append([]int{0}, mesesDe(sem)...) {
			ini, fim := periodo{Ano: ano, Sem: sem, Mes: mes}.Limites()
			if _, err := tx.Exec(p.ctx, `INSERT INTO semestre_ranking (ano, sem, mes, pessoa_id, posicao, pontos) SELECT $3,$4,$5, r.pessoa_id, r.posicao, r.pontos FROM (`+sqlRanking+`) r`, ini, fim, ano, sem, mes); err != nil {
				return err
			}
		}
		return p.auditar(tx, "semestre.encerrar", "", "ok", fmt.Sprintf("%d-%d", ano, sem))
	}), "/gestao/semestres", "semestres.encerrado_ok")
}
