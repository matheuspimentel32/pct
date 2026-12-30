package web

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// O fechamento de um ciclo é um ato do Administrador. Cada um grava uma versão que não muda mais:
// o resultado, os valores das ações, as regras, quem fechou, quando e por quê. Reabrir preserva a versão anterior.

// sqlTardio reconhece o ponto que chegou depois do fechamento em vigor do ciclo dele: fica no histórico e não conta no resultado.
// O número do último lançamento separa os dois lados sem depender do relógio; os fechamentos antigos só têm a data.
const sqlTardio = `EXISTS (SELECT 1 FROM ciclos cc JOIN ciclo_fechamentos cf ON cf.ciclo_id=cc.id WHERE l.competencia BETWEEN cc.inicio AND cc.fim
	AND NOT EXISTS (SELECT 1 FROM ciclo_reaberturas co WHERE co.fechamento_id=cf.id)
	AND CASE WHEN cf.regras IS NULL THEN l.criado_em > cf.fechado_em ELSE l.id > (cf.regras->>'ultimo_lancamento')::bigint END)`

// sqlPendencias são o reporte sem decisão e a contestação aberta. Cada um pertence ao ciclo que tem o dia.
const sqlPendencias = `SELECT 'reporte' AS tipo, r.id, r.pessoa_id, r.ocorrido AS dia FROM reportes r WHERE r.estado='em_analise'
	UNION ALL SELECT 'contestacao', x.id, x.pessoa_id, coalesce(l.competencia, x.fato) FROM contestacoes x LEFT JOIN lancamentos l ON l.id=x.lancamento_id WHERE x.estado='aberta'`

type pendencia struct {
	Tipo  string
	ID    int64
	Autor string
	Dia   time.Time
}

func (p *Pedido) pendencias(c Consultor, x Ciclo) ([]pendencia, error) {
	return lista[pendencia](p.ctx, c, `SELECT n.tipo, n.id, p.nome AS autor, n.dia FROM (`+sqlPendencias+`) n JOIN pessoas p ON p.id=n.pessoa_id WHERE n.dia BETWEEN $1 AND $2 ORDER BY n.tipo DESC, n.id`, x.Inicio, x.Fim)
}

// regrasGuardadas é a cópia das regras no dia do fechamento.
type regrasGuardadas struct {
	UltimoLancamento int64          `json:"ultimo_lancamento"`
	PosicoesVisiveis int            `json:"posicoes_visiveis"`
	DiasPreliminar   int            `json:"dias_preliminar"`
	PrazoContestar   int            `json:"prazo_contestar"`
	Pontuacao        []valorPontos  `json:"pontuacao"`
	Acoes            []acaoGuardada `json:"acoes"`
}

type valorPontos struct {
	Campo string `json:"campo"`
	Valor int    `json:"valor"`
}

type acaoGuardada struct {
	ID     int64  `json:"id"`
	Nome   string `json:"nome"`
	NomeEn string `json:"nome_en"`
	Uso    string `json:"uso"`
	Pontos int    `json:"pontos"`
	Teto   *int   `json:"teto"`
	Ativo  bool   `json:"ativo"`
}

func (p *Pedido) copiarRegras(tx pgx.Tx) (g regrasGuardadas, err error) {
	r, err := p.regras(tx)
	if err != nil {
		return g, err
	}
	g = regrasGuardadas{PosicoesVisiveis: posicoesVisiveis, DiasPreliminar: r.DiasPreliminar, PrazoContestar: r.PrazoContestar}
	for _, c := range camposRegra(r) {
		g.Pontuacao = append(g.Pontuacao, valorPontos{c.Campo, c.Valor})
	}
	if g.Acoes, err = lista[acaoGuardada](p.ctx, tx, `SELECT id, nome, nome_en, uso, pontos, teto, ativo FROM tipos_reporte ORDER BY id`); err != nil {
		return g, err
	}
	g.UltimoLancamento, err = valor[int64](p.ctx, tx, `SELECT coalesce(max(id),0) FROM lancamentos`)
	return g, err
}

// cicloDaRota lê o ciclo do endereço, em qualquer situação.
func (p *Pedido) cicloDaRota() (Ciclo, error) {
	id, err := p.id("id")
	if err != nil {
		return Ciclo{}, err
	}
	return um[Ciclo](p.ctx, p.s.Banco, sqlCiclos+` WHERE c.id=$1`, id)
}

func (p *Pedido) telaFecharCiclo() error {
	c, err := p.cicloDaRota()
	if err != nil {
		return err
	}
	if c.Situacao(p.Hoje) != cicloAguardando {
		return p.recusarFechamento(c)
	}
	pend, err := p.pendencias(p.s.Banco, c)
	if err != nil {
		return err
	}
	l, err := lista[linhaRanking](p.ctx, p.s.Banco, sqlRanking+` ORDER BY posicao, simples(p.nome), p.id`, c.Inicio, c.Fim.AddDate(0, 0, 1))
	if err != nil {
		return err
	}
	n, err := um[struct{ Registros, Estornos, Pontos int }](p.ctx, p.s.Banco, `SELECT count(*)::int AS registros, count(estorno_de)::int AS estornos, coalesce(sum(valor),0)::int AS pontos FROM lancamentos WHERE competencia BETWEEN $1 AND $2`, c.Inicio, c.Fim)
	if err != nil {
		return err
	}
	return p.mostrar("ciclo_fechar", p.T("ciclos.fechar"), map[string]any{"C": c, "Pendencias": pend, "Participantes": len(l), "Primeiros": l[:min(3, len(l))], "N": n})
}

func (p *Pedido) recusarFechamento(c Ciclo) error {
	if c.FechamentoID != nil {
		return voltaPara(recusar("ciclos.ja_fechado"), "/gestao/ciclos")
	}
	if c.Versao > 0 {
		return voltaPara(recusar("ciclos.nao_terminou", p.Data(c.Fim)), "/gestao/ciclos")
	}
	return voltaPara(recusar("ciclos.nao_aguarda", p.Data(c.Prazo())), "/gestao/ciclos")
}

// fecharCiclo confere e copia dentro da mesma trava: nenhum ponto entra no meio, e só uma instância fecha.
func (p *Pedido) fecharCiclo() error {
	c, err := p.cicloDaRota()
	if err != nil {
		return err
	}
	if c.Situacao(p.Hoje) != cicloAguardando {
		return p.recusarFechamento(c)
	}
	id := c.ID
	volta := fmt.Sprintf("/gestao/ciclos/%d/fechar", id)
	obs, err := p.texto("observacao", 2000, true)
	if err != nil {
		return voltaPara(err, volta)
	}
	if !p.confirmou() {
		return voltaPara(recusar("ciclos.nao_confirmou"), volta)
	}
	return p.seguido(voltaPara(p.tx(func(tx pgx.Tx) error {
		c, err := p.travarCiclo(tx, id)
		if err != nil {
			return err
		}
		if c.Situacao(p.Hoje) != cicloAguardando { // alguém fechou enquanto este pedido esperava
			return p.recusarFechamento(c)
		}
		pend, err := p.pendencias(tx, c)
		if err != nil {
			return err
		}
		if len(pend) > 0 {
			return recusar("ciclos.ha_pendencias", len(pend))
		}
		g, err := p.copiarRegras(tx)
		if err != nil {
			return err
		}
		regras, err := json.Marshal(g)
		if err != nil {
			return err
		}
		f, err := valor[int64](p.ctx, tx, `INSERT INTO ciclo_fechamentos (ciclo_id, versao, nome, inicio, fim, fechado_em, fechado_por, observacao, regras) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9) RETURNING id`,
			c.ID, c.Versao+1, c.Nome, c.Inicio, c.Fim, p.s.Agora(), p.conta.ID, obs, regras)
		if err != nil {
			return err
		}
		// um comando só, para o ciclo inteiro e os meses saírem do mesmo instante
		var mes []int
		var ini, fim []time.Time
		for _, m := range append([]mesCiclo{{0, c.Inicio, c.Fim.AddDate(0, 0, 1)}}, c.meses()...) {
			mes, ini, fim = append(mes, m.Valor), append(ini, m.Ini), append(fim, m.Fim)
		}
		t, err := tx.Exec(p.ctx, `INSERT INTO ciclo_resultados (fechamento_id, mes, pessoa_id, nome, departamento, posicao, pontos)
			SELECT $1, m.mes, r.pessoa_id, r.nome, r.departamento, r.posicao, r.pontos FROM unnest($2::int[], $3::date[], $4::date[]) m(mes, ini, fim) CROSS JOIN LATERAL (`+sqlRankingEntre("m.ini", "m.fim")+`) r`, f, mes, ini, fim)
		if err != nil {
			return err
		}
		return p.auditar(tx, "ciclo.fechar", alvo("ciclo", c.ID), "ok", fmt.Sprintf("nome: %s; versão: %d; participantes: %d", c.Nome, c.Versao+1, int(t.RowsAffected())/len(mes)))
	}), volta), fmt.Sprintf("/gestao/ciclos/%d/fechamentos", id), "ciclos.fechou")
}

// travarCiclo espera os lançamentos em curso, barra os seguintes e segura a linha do ciclo contra edição.
func (p *Pedido) travarCiclo(tx pgx.Tx, id int64) (Ciclo, error) {
	if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727005)`); err != nil {
		return Ciclo{}, err
	}
	if _, err := tx.Exec(p.ctx, `SELECT 1 FROM ciclos WHERE id=$1 FOR UPDATE`, id); err != nil {
		return Ciclo{}, err
	}
	return um[Ciclo](p.ctx, tx, sqlCiclos+` WHERE c.id=$1`, id)
}

// mudarDatas corrige o período de um ciclo reaberto. As versões fechadas guardam as datas delas e não mudam.
func (p *Pedido) mudarDatas() error {
	c, err := p.cicloDaRota()
	if err != nil {
		return err
	}
	if c.Versao == 0 {
		return voltaPara(recusar("ciclos.nao_reaberto"), "/gestao/ciclos")
	}
	id := c.ID
	volta := fmt.Sprintf("/gestao/ciclos/%d/fechamentos", id)
	return p.seguido(voltaPara(func() error {
		ini, fim, err := p.datasDoCiclo()
		if err != nil {
			return err
		}
		motivo, err := p.texto("justificativa", 2000, true)
		if err != nil {
			return err
		}
		vistas, err := p.numero("mudancas", 0, 1<<30)
		if err != nil {
			return err
		}
		return p.tx(func(tx pgx.Tx) error {
			c, err := p.travarCiclo(tx, id)
			if err != nil {
				return err
			}
			if c.FechamentoID != nil {
				return recusar("ciclos.nao_reaberto")
			}
			feitas, err := valor[int](p.ctx, tx, `SELECT count(*)::int FROM ciclo_datas WHERE ciclo_id=$1`, id)
			if err != nil {
				return err
			}
			if feitas != vistas {
				return recusar("erro.versao")
			}
			var m mudancas
			m.campo("início", c.Inicio, ini)
			m.campo("fim", c.Fim, fim)
			if len(m) == 0 {
				return recusar("ciclos.mesmas_datas")
			}
			if _, err := tx.Exec(p.ctx, `UPDATE ciclos SET inicio=$2, fim=$3 WHERE id=$1`, id, ini, fim); codigoSQL(err) == "23P01" {
				return recusar("ciclos.sobrepoe")
			} else if err != nil {
				return err
			}
			if _, err := tx.Exec(p.ctx, `INSERT INTO ciclo_datas (ciclo_id, inicio_antes, fim_antes, inicio, fim, alterado_em, alterado_por, justificativa) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)`,
				id, c.Inicio, c.Fim, ini, fim, p.s.Agora(), p.conta.ID, motivo); err != nil {
				return err
			}
			return p.auditar(tx, "ciclo.datas", alvo("ciclo", id), "ok", fmt.Sprintf("nome: %s; %s", c.Nome, m.texto()))
		})
	}(), volta), volta, "ciclos.datas_mudaram")
}

// mudancaDeDatas é uma linha do histórico do período.
type mudancaDeDatas struct {
	InicioAntes, FimAntes, Inicio, Fim time.Time
	AlteradoEm                         time.Time
	AlteradoPor, Justificativa         string
}

// reabrirCiclo devolve o ciclo a "Aguardando fechamento". A versão fechada continua guardada, com a justificativa.
func (p *Pedido) reabrirCiclo() error {
	c, err := p.cicloDaRota()
	if err != nil {
		return err
	}
	if c.Versao == 0 {
		return voltaPara(recusar("ciclos.nao_fechado"), "/gestao/ciclos")
	}
	id := c.ID
	volta := fmt.Sprintf("/gestao/ciclos/%d/fechamentos", id)
	motivo, err := p.texto("justificativa", 2000, true)
	if err != nil {
		return voltaPara(err, volta)
	}
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return voltaPara(err, volta)
	}
	return p.seguido(voltaPara(p.tx(func(tx pgx.Tx) error {
		c, err := p.travarCiclo(tx, id)
		if err != nil {
			return err
		}
		if c.FechamentoID == nil || c.Versao != versao {
			return recusar("ciclos.nao_fechado")
		}
		if _, err := tx.Exec(p.ctx, `INSERT INTO ciclo_reaberturas (fechamento_id, reaberto_em, reaberto_por, justificativa) VALUES ($1,$2,$3,$4)`, *c.FechamentoID, p.s.Agora(), p.conta.ID, motivo); err != nil {
			return err
		}
		return p.auditar(tx, "ciclo.reabrir", alvo("ciclo", c.ID), "ok", fmt.Sprintf("nome: %s; versão: %d", c.Nome, c.Versao))
	}), volta), volta, "ciclos.reabriu")
}

// Fechamento é uma versão guardada, com a reabertura, se houve.
type Fechamento struct {
	ID            int64
	Versao        int
	Nome          string
	Inicio, Fim   time.Time
	FechadoEm     time.Time
	FechadoPor    *string // vazio: fechado sozinho por uma versão anterior do sistema
	Observacao    string
	Guardadas     *regrasGuardadas
	ReabertoEm    *time.Time
	ReabertoPor   *string
	Justificativa *string
	Participantes int
}

const sqlFechamentos = `SELECT f.id, f.versao, f.nome, f.inicio, f.fim, f.fechado_em, CASE WHEN f.fechado_por IS NOT NULL THEN coalesce(q.nome, k.login) END AS fechado_por, f.observacao, f.regras AS guardadas,
	o.reaberto_em, CASE WHEN o.reaberto_por IS NOT NULL THEN coalesce(oq.nome, ok.login) END AS reaberto_por, o.justificativa,
	(SELECT count(*) FROM ciclo_resultados r WHERE r.fechamento_id=f.id AND r.mes=0)::int AS participantes
	FROM ciclo_fechamentos f LEFT JOIN contas k ON k.id=f.fechado_por LEFT JOIN pessoas q ON q.id=k.pessoa_id
	LEFT JOIN ciclo_reaberturas o ON o.fechamento_id=f.id LEFT JOIN contas ok ON ok.id=o.reaberto_por LEFT JOIN pessoas oq ON oq.id=ok.pessoa_id`

func (p *Pedido) telaFechamentos() error {
	c, err := p.cicloDaRota()
	if err != nil {
		return err
	}
	l, err := lista[Fechamento](p.ctx, p.s.Banco, sqlFechamentos+` WHERE f.ciclo_id=$1 ORDER BY f.versao DESC`, c.ID)
	if err != nil {
		return err
	}
	if len(l) == 0 {
		return errNaoExiste
	}
	datas, err := lista[mudancaDeDatas](p.ctx, p.s.Banco, `SELECT d.inicio_antes, d.fim_antes, d.inicio, d.fim, d.alterado_em, coalesce(q.nome, k.login) AS alterado_por, d.justificativa
		FROM ciclo_datas d JOIN contas k ON k.id=d.alterado_por LEFT JOIN pessoas q ON q.id=k.pessoa_id WHERE d.ciclo_id=$1 ORDER BY d.id DESC`, c.ID)
	if err != nil {
		return err
	}
	return p.mostrar("ciclo_fechamentos", p.T("ciclos.fechamentos"), map[string]any{"C": c, "Situacao": c.Situacao(p.Hoje), "Linhas": l, "Usos": usosAcao, "Datas": datas})
}

// baixarFechamento entrega a cópia inteira, inclusive de quem já saiu. Por isso é só do Administrador.
func (p *Pedido) baixarFechamento() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	versao, err := p.id("versao")
	if err != nil {
		return err
	}
	f, err := um[Fechamento](p.ctx, p.s.Banco, sqlFechamentos+` WHERE f.ciclo_id=$1 AND f.versao=$2`, id, versao)
	if err != nil {
		return err
	}
	l, err := lista[struct {
		Mes, Posicao       int
		PessoaID, Pontos   int64
		Nome, Departamento string
	}](p.ctx, p.s.Banco, `SELECT mes, posicao, pessoa_id, pontos, nome, departamento FROM ciclo_resultados WHERE fechamento_id=$1 ORDER BY mes, posicao, simples(nome), pessoa_id`, f.ID)
	if err != nil {
		return err
	}
	por := p.T("auditoria.sistema")
	if f.FechadoPor != nil {
		por = *f.FechadoPor
	}
	linhas := [][]string{{p.T("ciclos.um"), p.T("ciclos.versao_titulo"), p.T("ciclos.inicio"), p.T("ciclos.fim"), p.T("ciclos.fechado_em_titulo"), p.T("ciclos.fechado_por_titulo"),
		p.T("ciclos.periodo"), p.T("ranking.posicao"), p.T("ciclos.pessoa_numero"), p.T("alvo.pessoa"), p.T("geral.departamento"), p.T("geral.pontos")}}
	for _, x := range l {
		periodo := p.T("ciclos.inteiro")
		if x.Mes != 0 {
			periodo = fmt.Sprintf("%04d-%02d", x.Mes/100, x.Mes%100)
		}
		linhas = append(linhas, []string{f.Nome, strconv.Itoa(f.Versao), p.ISO(f.Inicio), p.ISO(f.Fim), p.Hora(f.FechadoEm), por,
			periodo, strconv.Itoa(x.Posicao), strconv.FormatInt(x.PessoaID, 10), x.Nome, x.Departamento, strconv.FormatInt(x.Pontos, 10)})
	}
	if err := p.auditar(p.s.Banco, "ciclo.exportar", alvo("ciclo", id), "ok", fmt.Sprintf("versão: %d; participantes: %d", f.Versao, f.Participantes)); err != nil {
		return err
	}
	return p.csv(fmt.Sprintf("ciclo-%d-versao-%d.csv", id, f.Versao), linhas)
}
