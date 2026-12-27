package web

import (
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

// campoRegra liga o campo da tela à coluna de configuração.
type campoRegra struct {
	Campo, coluna string
	Valor         int
}

func camposRegra(r Regras) []campoRegra {
	return []campoRegra{
		{"treino", "pontos_treino", r.PontosTreino}, {"questionario", "pontos_questionario", r.PontosQuestionario},
		{"reportou", "pontos_reportou", r.PontosReportou}, {"ignorou", "pontos_ignorou", r.PontosIgnorou},
		{"clicou", "pontos_clicou", r.PontosClicou}, {"informou", "pontos_informou", r.PontosInformou},
	}
}

func (p *Pedido) telaRegras() error {
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("regras", p.T("regras.titulo"), map[string]any{"R": r, "Campos": camposRegra(r)})
}

// salvarRegras vale para os próximos lançamentos. A auditoria guarda o valor antigo e o novo.
func (p *Pedido) salvarRegras() error {
	prazo, err := p.numero("prazo", 1, 90)
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		r, err := um[Regras](p.ctx, tx, sqlRegras+` FOR UPDATE`)
		if err != nil {
			return err
		}
		var mudou []string
		for _, c := range camposRegra(r) {
			v, err := p.numero(c.Campo, -1000, 1000)
			if err != nil {
				return err
			}
			if v == c.Valor {
				continue
			}
			if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET `+c.coluna+`=$1`, v); err != nil {
				return err
			}
			mudou = append(mudou, fmt.Sprintf("%s: %d > %d", c.Campo, c.Valor, v))
		}
		if prazo != r.PrazoContestar {
			mudou = append(mudou, fmt.Sprintf("prazo: %d > %d", r.PrazoContestar, prazo))
		}
		completo := p.marcado("completo")
		if completo != r.RankingCompleto {
			mudou = append(mudou, fmt.Sprintf("completo: %t > %t", r.RankingCompleto, completo))
		}
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET prazo_contestar=$1, ranking_completo=$2`, prazo, completo); err != nil {
			return err
		}
		return p.auditar(tx, "regras.salvar", "", "ok", strings.Join(mudou, "; "))
	}), "/gestao/regras", "geral.salvo")
}

// TipoReporte é uma categoria de reporte, com pontos e limite mensal.
type TipoReporte struct {
	ID          int64
	Nome        string
	NomeEn      string
	Pontos      int
	Teto        *int
	Especificar bool
	Ativo       bool
}

func (p *Pedido) tipos(c Consultor) ([]TipoReporte, error) {
	return lista[TipoReporte](p.ctx, c, `SELECT * FROM tipos_reporte ORDER BY id`)
}

func (p *Pedido) telaTipos() error {
	l, err := p.tipos(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("tipos", p.T("tipos.titulo"), l)
}

func (p *Pedido) telaTipoNovo() error {
	return p.mostrar("tipo", p.T("tipo.novo"), TipoReporte{Pontos: 10, Ativo: true})
}

func (p *Pedido) telaTipo() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	t, err := um[TipoReporte](p.ctx, p.s.Banco, `SELECT * FROM tipos_reporte WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return p.mostrar("tipo", p.T("tipo.titulo"), t)
}

func (p *Pedido) salvarTipo() error {
	var id int64
	volta := "/gestao/categorias/nova"
	if p.form.Get("id") != "" {
		var err error
		if id, err = p.numeroID("id"); err != nil {
			return voltaPara(err, "/gestao/categorias")
		}
		volta = fmt.Sprintf("/gestao/categorias/%d", id)
	}
	err := func() error {
		nome, err := p.texto("nome", 120, true)
		if err != nil {
			return err
		}
		en, err := p.texto("nome_en", 120, false)
		if err != nil {
			return err
		}
		pontos, err := p.numero("pontos", 0, 1000)
		if err != nil {
			return err
		}
		var teto *int
		if strings.TrimSpace(p.form.Get("teto")) != "" {
			n, err := p.numero("teto", 0, 10000)
			if err != nil {
				return err
			}
			teto = &n
		}
		return p.tx(func(tx pgx.Tx) error {
			var err error
			if id == 0 {
				id, err = valor[int64](p.ctx, tx, `INSERT INTO tipos_reporte (nome, nome_en, pontos, teto, especificar, ativo) VALUES ($1,$2,$3,$4,$5,$6) RETURNING id`, nome, en, pontos, teto, p.marcado("especificar"), p.marcado("ativo"))
			} else {
				id, err = valor[int64](p.ctx, tx, `UPDATE tipos_reporte SET nome=$2, nome_en=$3, pontos=$4, teto=$5, especificar=$6, ativo=$7 WHERE id=$1 RETURNING id`, id, nome, en, pontos, teto, p.marcado("especificar"), p.marcado("ativo"))
			}
			if codigoSQL(err) == "23505" {
				return recusar("tipo.repetido")
			}
			if err != nil {
				return err
			}
			t := "-"
			if teto != nil {
				t = fmt.Sprint(*teto)
			}
			return p.auditar(tx, "tipo.salvar", alvo("tipo", id), "ok", fmt.Sprintf("pontos: %d; teto: %s", pontos, t))
		})
	}()
	return p.seguido(voltaPara(err, volta), "/gestao/categorias", "geral.salvo")
}
