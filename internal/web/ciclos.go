package web

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Ciclo é um período de disputa do Security Champions, com nome e datas livres.
type Ciclo struct {
	ID          int64
	Nome        string
	Inicio, Fim time.Time // os dois dias contam
	EncerradoEm *time.Time
	Preliminar  int // dias entre o fim e o resultado definitivo
}

const sqlCiclos = `SELECT c.id, c.nome, c.inicio, c.fim, c.encerrado_em, g.dias_preliminar AS preliminar FROM ciclos c CROSS JOIN configuracao g`

// Prazo é o último dia para decidir o que está aberto. No dia seguinte o resultado fica definitivo.
func (c Ciclo) Prazo() time.Time { return c.Fim.AddDate(0, 0, c.Preliminar) }

// Situacao diz em que ponto o ciclo está.
func (c Ciclo) Situacao(hoje time.Time) string {
	switch {
	case c.EncerradoEm != nil:
		return "definitivo"
	case hoje.Before(c.Inicio):
		return "futuro"
	case hoje.After(c.Fim):
		return "preliminar"
	}
	return "andamento"
}

// mesCiclo é um mês do ciclo, cortado nas datas dele. Valor é AAAAMM.
type mesCiclo struct {
	Valor    int
	Ini, Fim time.Time // o fim não conta
}

func (c Ciclo) meses() (l []mesCiclo) {
	fim := c.Fim.AddDate(0, 0, 1)
	for d := c.Inicio; d.Before(fim); {
		depois := time.Date(d.Year(), d.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		if depois.After(fim) {
			depois = fim
		}
		l = append(l, mesCiclo{d.Year()*100 + int(d.Month()), d, depois})
		d = depois
	}
	return l
}

// periodo é o recorte de ranking e pontuação: um ciclo inteiro, um mês dele ou, só na pontuação, todo o histórico.
type periodo struct {
	Ciclos []Ciclo // os que já começaram, do mais novo para o mais antigo
	Ciclo  *Ciclo  // vazio: todo o histórico
	Meses  []mesCiclo
	Mes    int
	Tudo   bool // a tela oferece todo o histórico
}

// Limites devolve o primeiro dia e o primeiro dia depois do fim.
func (x periodo) Limites() (time.Time, time.Time) {
	if x.Ciclo == nil {
		return time.Date(1950, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2201, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	for _, m := range x.Meses {
		if m.Valor == x.Mes {
			return m.Ini, m.Fim
		}
	}
	return x.Ciclo.Inicio, x.Ciclo.Fim.AddDate(0, 0, 1)
}

// lerPeriodo abre no ciclo de hoje ou, entre ciclos, no último que começou.
func (p *Pedido) lerPeriodo(tudo bool) (periodo, error) {
	x := periodo{Tudo: tudo}
	var err error
	if x.Ciclos, err = lista[Ciclo](p.ctx, p.s.Banco, sqlCiclos+` WHERE c.inicio <= $1 ORDER BY c.inicio DESC`, p.Hoje); err != nil {
		return x, err
	}
	i := slices.IndexFunc(x.Ciclos, func(c Ciclo) bool { return c.ID == p.qid("ciclo") })
	if i < 0 && !(tudo && p.q("ciclo") == "tudo") {
		i = 0
	}
	if i >= 0 && i < len(x.Ciclos) {
		x.Ciclo = &x.Ciclos[i]
		for _, m := range x.Ciclo.meses() {
			if !m.Ini.After(p.Hoje) {
				x.Meses = append(x.Meses, m)
			}
		}
		if m := int(p.qid("mes")); slices.ContainsFunc(x.Meses, func(c mesCiclo) bool { return c.Valor == m }) {
			x.Mes = m
		}
	}
	return x, nil
}

// cicloResumo é a linha da tela de configuração.
type cicloResumo struct {
	Ciclo
	Registros, Abertas, SemDecisao int
}

func (p *Pedido) telaCiclos() error {
	l, err := lista[cicloResumo](p.ctx, p.s.Banco, `SELECT c.*,
		(SELECT count(*) FROM lancamentos l WHERE l.competencia BETWEEN c.inicio AND c.fim)::int AS registros,
		(SELECT count(*) FROM contestacoes x LEFT JOIN lancamentos l ON l.id=x.lancamento_id WHERE x.estado='aberta' AND coalesce(l.competencia, x.fato) BETWEEN c.inicio AND c.fim)::int AS abertas,
		(SELECT count(*) FROM reportes r WHERE r.estado='em_analise' AND r.ocorrido BETWEEN c.inicio AND c.fim)::int AS sem_decisao
		FROM (`+sqlCiclos+`) c ORDER BY c.inicio DESC`)
	if err != nil {
		return err
	}
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("ciclos", p.T("ciclos.titulo"), map[string]any{"Linhas": l, "R": r})
}

// telaCicloNovo sugere começar no dia seguinte ao fim do último ciclo.
func (p *Pedido) telaCicloNovo() error {
	ini, err := valor[time.Time](p.ctx, p.s.Banco, `SELECT coalesce(max(fim)+1, date_trunc('year', $1::date)::date) FROM ciclos`, p.Hoje)
	if err != nil {
		return err
	}
	return p.mostrar("ciclo", p.T("ciclos.novo"), Ciclo{Inicio: ini, Fim: ini.AddDate(0, 6, -1)})
}

// cicloAberto lê o ciclo da rota. O definitivo não pode ser alterado nem excluído.
func (p *Pedido) cicloAberto() (Ciclo, error) {
	id, err := p.id("id")
	if err != nil {
		return Ciclo{}, err
	}
	return um[Ciclo](p.ctx, p.s.Banco, sqlCiclos+` WHERE c.id=$1 AND c.encerrado_em IS NULL`, id)
}

func (p *Pedido) telaCiclo() error {
	c, err := p.cicloAberto()
	if err != nil {
		return err
	}
	return p.mostrar("ciclo", p.T("ciclos.um"), c)
}

func (p *Pedido) telaExcluirCiclo() error {
	c, err := p.cicloAberto()
	if err != nil {
		return err
	}
	return p.mostrar("ciclo_excluir", p.T("ciclos.excluir"), c)
}

func (p *Pedido) salvarCiclo() error {
	var id int64
	volta := "/gestao/ciclos/novo"
	if p.form.Get("id") != "" {
		var err error
		if id, err = p.numeroID("id"); err != nil {
			return voltaPara(err, "/gestao/ciclos")
		}
		volta = fmt.Sprintf("/gestao/ciclos/%d", id)
	}
	err := func() error {
		nome, err := p.texto("nome", 120, true)
		if err != nil {
			return err
		}
		ini, err := p.data("inicio")
		if err != nil {
			return err
		}
		fim, err := p.data("fim")
		if err != nil {
			return err
		}
		if fim.Before(ini) || fim.Sub(ini) > 1100*dia {
			return recusar("ciclos.datas")
		}
		return p.tx(func(tx pgx.Tx) error {
			r, err := p.regras(tx)
			if err != nil {
				return err
			}
			// um ciclo que já nasce vencido ficaria definitivo em seguida, sem tempo de corrigir
			if fim.AddDate(0, 0, r.DiasPreliminar).Before(p.Hoje) {
				return recusar("ciclos.vencido", p.Data(p.Hoje.AddDate(0, 0, -r.DiasPreliminar)))
			}
			var antes Ciclo
			if id == 0 {
				id, err = valor[int64](p.ctx, tx, `INSERT INTO ciclos (nome, inicio, fim, conta_id) VALUES ($1,$2,$3,$4) RETURNING id`, nome, ini, fim, p.conta.ID)
			} else {
				if antes, err = um[Ciclo](p.ctx, tx, sqlCiclos+` WHERE c.id=$1 AND c.encerrado_em IS NULL FOR UPDATE OF c`, id); err != nil {
					return err
				}
				_, err = tx.Exec(p.ctx, `UPDATE ciclos SET nome=$2, inicio=$3, fim=$4 WHERE id=$1`, id, nome, ini, fim)
			}
			switch codigoSQL(err) {
			case "23505":
				return recusar("ciclos.repetido")
			case "23P01":
				return recusar("ciclos.sobrepoe")
			}
			if err != nil {
				return err
			}
			var m mudancas
			m.campo("nome", antes.Nome, nome)
			m.campo("início", antes.Inicio, ini)
			m.campo("fim", antes.Fim, fim)
			return p.auditar(tx, "ciclo.salvar", alvo("ciclo", id), "ok", m.texto())
		})
	}()
	return p.seguido(voltaPara(err, volta), "/gestao/ciclos", "geral.salvo")
}

// excluirCiclo tira o recorte. Os pontos continuam no histórico de cada pessoa.
func (p *Pedido) excluirCiclo() error {
	if !p.confirmou() {
		return recusar("tema.nao_confirmou")
	}
	id, err := p.id("id")
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		nome, err := valor[string](p.ctx, tx, `DELETE FROM ciclos WHERE id=$1 AND encerrado_em IS NULL RETURNING nome`, id)
		if err != nil {
			return err
		}
		return p.auditar(tx, "ciclo.excluir", alvo("ciclo", id), "ok", "nome: "+nome)
	}), "/gestao/ciclos", "geral.excluido")
}

// salvarRegrasDoRanking cuida dos prazos e de quem vê o ranking completo.
func (p *Pedido) salvarRegrasDoRanking() error {
	return p.seguido(voltaPara(p.tx(func(tx pgx.Tx) error {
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
		return p.mudarRegras(tx, []campoRegra{{"prazo", "prazo_contestar", r.PrazoContestar}, {"preliminar", "dias_preliminar", r.DiasPreliminar}}, 1, 90, m)
	}), "/gestao/ciclos"), "/gestao/ciclos", "geral.salvo")
}

// confirmou confere a palavra digitada antes de uma exclusão. As duas línguas valem.
func (p *Pedido) confirmou() bool {
	c := strings.ToLower(strings.TrimSpace(p.form.Get("confirmacao")))
	return c == "confirmar" || c == "confirm"
}

// encerrarCiclos torna definitivo o ciclo cujo prazo passou. A trava exclusiva espera os lançamentos em curso e barra os seguintes.
func (s *Servidor) encerrarCiclos(ctx context.Context) error {
	hoje := diaDe(s.Agora())
	vencidos := sqlCiclos + ` WHERE c.encerrado_em IS NULL AND c.fim + g.dias_preliminar < $1 ORDER BY c.inicio`
	if l, err := lista[Ciclo](ctx, s.Banco, vencidos, hoje); err != nil || len(l) == 0 {
		return err // na maior parte do tempo não há o que fazer, e a trava nem é pedida
	}
	return pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727005)`); err != nil {
			return err
		}
		l, err := lista[Ciclo](ctx, tx, vencidos+` FOR UPDATE OF c`, hoje) // outra instância pode ter encerrado enquanto esta esperava
		if err != nil {
			return err
		}
		for _, c := range l {
			for _, m := range append([]mesCiclo{{0, c.Inicio, c.Fim.AddDate(0, 0, 1)}}, c.meses()...) {
				if _, err := tx.Exec(ctx, `INSERT INTO ciclo_ranking (ciclo_id, mes, pessoa_id, posicao, pontos) SELECT $3,$4, r.pessoa_id, r.posicao, r.pontos FROM (`+sqlRanking+`) r`, m.Ini, m.Fim, c.ID, m.Valor); err != nil {
					return err
				}
			}
			if _, err := tx.Exec(ctx, `UPDATE ciclos SET encerrado_em=$2 WHERE id=$1`, c.ID, s.Agora()); err != nil {
				return err
			}
			if err := auditar(ctx, tx, nil, "ciclo.encerrar", alvo("ciclo", c.ID), "ok", "nome: "+c.Nome); err != nil {
				return err
			}
		}
		return nil
	})
}
