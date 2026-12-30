package web

import (
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// contestacoesAbertas limita os pedidos sem lançamento, que não têm outro freio.
const contestacoesAbertas = 5

var estadosContestacao = []string{"aberta", "aceita", "recusada"}

// Contestacao é o pedido de revisão de um lançamento, ou de um que faltou.
type Contestacao struct {
	ID           int64
	PessoaID     int64
	Autor        string
	LancamentoID *int64
	Fato         time.Time
	Motivo       string
	Estado       string
	Resposta     string
	CriadaEm     time.Time
	Ajuste       *int
	Ponto        *Ponto `db:"-"`
	Propria      bool   `db:"-"`
}

func (p *Pedido) telaContestacoes() error {
	estado := p.q("estado")
	if !slices.Contains(estadosContestacao, estado) {
		estado = ""
	}
	gerir := p.Pode("champions.gerir")
	f, err := p.filtroDaLista(gerir)
	if err != nil {
		return err
	}
	ini, fim := f.Limites()
	l, err := lista[Contestacao](p.ctx, p.s.Banco, `SELECT c.id, c.pessoa_id, p.nome AS autor, c.lancamento_id, c.fato, c.motivo, c.estado, c.resposta, c.criada_em,
		(SELECT valor FROM lancamentos l WHERE l.contestacao_id=c.id AND l.estorno_de IS NULL) AS ajuste
		FROM contestacoes c JOIN pessoas p ON p.id=c.pessoa_id LEFT JOIN lancamentos o ON o.id=c.lancamento_id WHERE ($1 OR c.pessoa_id=$2) AND ($3='' OR c.estado=$3) AND ($4=0 OR c.id=$4)
		AND coalesce(o.competencia, c.fato) BETWEEN $5 AND $6 AND ($7::bigint=0 OR coalesce(p.area_id,-1)=$7) ORDER BY c.id DESC`, gerir, p.conta.PessoaID, estado, p.qid("numero"), ini, fim, f.Area)
	if err != nil {
		return err
	}
	var ids []int64
	for _, c := range l {
		if c.LancamentoID != nil {
			ids = append(ids, *c.LancamentoID)
		}
	}
	ps, err := lista[Ponto](p.ctx, p.s.Banco, sqlPontos+` WHERE l.id = ANY($3)`, p.Agora, 1, ids)
	if err != nil {
		return err
	}
	for i := range l {
		l[i].Propria = l[i].PessoaID == p.conta.PessoaID
		for j := range ps {
			if l[i].LancamentoID != nil && ps[j].ID == *l[i].LancamentoID {
				l[i].Ponto = &ps[j]
			}
		}
	}
	return p.mostrar("contestacoes", p.T("contestacoes.titulo"), map[string]any{"Linhas": l, "Estado": estado, "Estados": estadosContestacao, "Gerir": gerir, "F": f, "Numero": p.qid("numero")})
}

// contestaveis são os próprios lançamentos dentro do prazo e ainda não contestados.
func (p *Pedido) contestaveis(c Consultor) ([]Ponto, int, error) {
	r, err := p.regras(c)
	if err != nil {
		return nil, 0, err
	}
	l, err := lista[Ponto](p.ctx, c, sqlPontos+` WHERE l.pessoa_id=$3 AND l.criado_em > $1::timestamptz - make_interval(days => $2) ORDER BY l.id DESC`, p.Agora, r.PrazoContestar, p.conta.PessoaID)
	return slices.DeleteFunc(l, func(x Ponto) bool { return !x.Contestavel }), r.PrazoContestar, err
}

func (p *Pedido) telaContestacaoNova() error {
	l, prazo, err := p.contestaveis(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("contestacao_nova", p.T("contestacao.nova"), map[string]any{"Pontos": l, "Prazo": prazo, "Desde": p.Hoje.AddDate(0, 0, -prazo), "Escolhido": p.qid("lancamento")})
}

func (p *Pedido) criarContestacao() error {
	motivo, err := p.texto("motivo", 2000, true)
	if err != nil {
		return voltaPara(err, "/contestacoes/nova")
	}
	var lanc *int64
	var fato time.Time
	if p.form.Get("lancamento") != "" {
		n, err := p.numeroID("lancamento")
		if err != nil {
			return voltaPara(err, "/contestacoes/nova")
		}
		lanc = &n
	} else if fato, err = p.dataPassada("fato"); err != nil {
		return voltaPara(err, "/contestacoes/nova")
	}
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.travarPontos(tx, p.conta.PessoaID); err != nil {
			return err
		}
		if lanc != nil {
			l, _, err := p.contestaveis(tx)
			if err != nil {
				return err
			}
			if !slices.ContainsFunc(l, func(x Ponto) bool { return x.ID == *lanc }) {
				return recusar("contestacao.fora")
			}
			if fato, err = valor[time.Time](p.ctx, tx, `SELECT fato FROM lancamentos WHERE id=$1`, *lanc); err != nil {
				return err
			}
		} else {
			r, err := p.regras(tx)
			if err != nil {
				return err
			}
			if fato.Before(p.Hoje.AddDate(0, 0, -r.PrazoContestar)) {
				return recusar("contestacao.antiga", r.PrazoContestar)
			}
			n, err := valor[int](p.ctx, tx, `SELECT count(*) FROM contestacoes WHERE pessoa_id=$1 AND lancamento_id IS NULL AND estado='aberta'`, p.conta.PessoaID)
			if err != nil {
				return err
			}
			if n >= contestacoesAbertas {
				return recusar("contestacao.muitas", contestacoesAbertas)
			}
		}
		id, err := valor[int64](p.ctx, tx, `INSERT INTO contestacoes (pessoa_id, lancamento_id, fato, motivo, criada_em) VALUES ($1,$2,$3,$4,$5) RETURNING id`, p.conta.PessoaID, lanc, fato, motivo, p.Agora)
		if err != nil {
			return err
		}
		return p.auditar(tx, "contestacao.abrir", alvo("contestacao", id), "ok")
	})
	return p.seguido(voltaPara(err, "/contestacoes/nova"), "/contestacoes", "contestacao.enviada")
}

func (p *Pedido) decidirContestacao() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	err = func() error {
		decisao, err := p.escolha("decisao", "aceita", "recusada")
		if err != nil {
			return err
		}
		resp, err := p.texto("resposta", 2000, true)
		if err != nil {
			return err
		}
		pontos := 0
		if decisao == "aceita" {
			if pontos, err = p.numero("valor", -1000, 1000); err != nil {
				return recusar("contestacao.falta_valor")
			}
		}
		return p.tx(func(tx pgx.Tx) error {
			// o ajuste conta no mesmo ciclo do ponto contestado
			c, err := um[struct {
				PessoaID int64
				Fato     time.Time
				Estado   string
			}](p.ctx, tx, `SELECT c.pessoa_id, coalesce((SELECT competencia FROM lancamentos l WHERE l.id=c.lancamento_id), c.fato) AS fato, c.estado FROM contestacoes c WHERE id=$1 FOR UPDATE`, id)
			if err != nil {
				return err
			}
			if c.PessoaID == p.conta.PessoaID {
				return recusar("erro.proprio")
			}
			if c.Estado != "aberta" {
				return recusar("contestacao.decidida")
			}
			if _, err := tx.Exec(p.ctx, `UPDATE contestacoes SET estado=$2, resposta=$3, decidida_por=$4, decidida_em=$5 WHERE id=$1`, id, decisao, resp, p.conta.ID, p.Agora); err != nil {
				return err
			}
			if err := p.auditar(tx, "contestacao.decidir", fmt.Sprintf("contestacao:%d pessoa:%d", id, c.PessoaID), "ok", "decisão: "+decisao); err != nil {
				return err
			}
			if decisao == "recusada" {
				return nil
			}
			return p.lancar(tx, lancamento{pessoa: c.PessoaID, valor: pontos, fato: c.Fato, origem: "contestacao", contestac: &id})
		})
	}()
	return p.seguido(voltaPara(err, "/contestacoes"), "/contestacoes", "geral.salvo")
}
