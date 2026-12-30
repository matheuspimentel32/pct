package web

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// campoRegra liga o campo da tela à coluna de configuração.
type campoRegra struct {
	Campo, coluna string
	Valor         int
}

// camposRegra são as ações que o próprio sistema registra. A ordem é a da tela.
func camposRegra(r Regras) []campoRegra {
	return []campoRegra{
		{"treino", "pontos_treino", r.PontosTreino}, {"questionario", "pontos_questionario", r.PontosQuestionario},
		{"reportou", "pontos_reportou", r.PontosReportou}, {"ignorou", "pontos_ignorou", r.PontosIgnorou},
		{"clicou", "pontos_clicou", r.PontosClicou}, {"clicou_reportou", "pontos_clicou_reportou", r.PontosClicouReportou},
		{"informou", "pontos_informou", r.PontosInformou}, {"informou_reportou", "pontos_informou_reportou", r.PontosInformouReportou},
	}
}

// Quem registra a ação: a própria pessoa, ao reportar, ou a administração, ao lançar.
const (
	usoReporte       = "reporte"
	usoAdministracao = "administracao"
)

var usosAcao = []string{usoReporte, usoAdministracao}

// Acao é algo que vale pontos, com limite mensal opcional. O uso não muda depois de criada.
type Acao struct {
	ID          int64
	Nome        string
	NomeEn      string
	Pontos      int
	Teto        *int
	Especificar bool
	Ativo       bool
	Uso         string
}

func (p *Pedido) acoes(c Consultor, uso string) ([]Acao, error) {
	return lista[Acao](p.ctx, c, `SELECT * FROM tipos_reporte WHERE uso=$1 ORDER BY id`, uso)
}

func (p *Pedido) telaAcoes() error {
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return err
	}
	type grupo struct {
		Uso    string
		Linhas []Acao
	}
	var gs []grupo
	for _, u := range usosAcao {
		l, err := p.acoes(p.s.Banco, u)
		if err != nil {
			return err
		}
		gs = append(gs, grupo{u, l})
	}
	return p.mostrar("acoes", p.T("acoes.titulo"), map[string]any{"Campos": camposRegra(r), "Grupos": gs})
}

// mudarRegras grava os valores de configuração que mudaram. A auditoria guarda o antigo e o novo.
func (p *Pedido) mudarRegras(tx pgx.Tx, campos []campoRegra, min, max int) error {
	var mudou []string
	for _, c := range campos {
		v, err := p.numero(c.Campo, min, max)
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
	return p.auditar(tx, "regras.salvar", "", "ok", strings.Join(mudou, "; "))
}

// salvarPontos vale para os próximos lançamentos.
func (p *Pedido) salvarPontos() error {
	return p.seguido(voltaPara(p.tx(func(tx pgx.Tx) error {
		r, err := um[Regras](p.ctx, tx, sqlRegras+` FOR UPDATE`)
		if err != nil {
			return err
		}
		return p.mudarRegras(tx, camposRegra(r), -1000, 1000)
	}), "/gestao/acoes"), "/gestao/acoes", "geral.salvo")
}

func (p *Pedido) telaAcaoNova() error {
	uso := p.q("uso")
	if !slices.Contains(usosAcao, uso) {
		uso = usoAdministracao
	}
	return p.mostrar("acao", p.T("acoes.nova"), Acao{Pontos: 10, Ativo: true, Uso: uso})
}

func (p *Pedido) telaAcao() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	t, err := um[Acao](p.ctx, p.s.Banco, `SELECT * FROM tipos_reporte WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return p.mostrar("acao", p.T("acoes.uma"), t)
}

// lerAcao confere os campos. Reporte não tira pontos: ninguém deve perder por avisar.
func (p *Pedido) lerAcao(uso string) (a Acao, err error) {
	a.Uso, a.Especificar, a.Ativo = uso, uso == usoReporte && p.marcado("especificar"), p.marcado("ativo")
	if a.Nome, err = p.texto("nome", 120, true); err != nil {
		return a, err
	}
	if a.NomeEn, err = p.texto("nome_en", 120, false); err != nil {
		return a, err
	}
	menor := 0
	if uso == usoAdministracao {
		menor = -1000
	}
	if a.Pontos, err = p.numero("pontos", menor, 1000); err != nil {
		return a, err
	}
	if strings.TrimSpace(p.form.Get("teto")) != "" {
		n, err := p.numero("teto", 0, 10000)
		if err != nil {
			return a, err
		}
		a.Teto = &n
	}
	return a, nil
}

func (p *Pedido) salvarAcao() error {
	var id int64
	volta := "/gestao/acoes/nova"
	if p.form.Get("id") != "" {
		var err error
		if id, err = p.numeroID("id"); err != nil {
			return voltaPara(err, "/gestao/acoes")
		}
		volta = fmt.Sprintf("/gestao/acoes/%d", id)
	}
	err := p.tx(func(tx pgx.Tx) error {
		var antes Acao
		var err error
		if id == 0 {
			if antes.Uso, err = p.escolha("uso", usosAcao...); err != nil {
				return err
			}
		} else if antes, err = um[Acao](p.ctx, tx, `SELECT * FROM tipos_reporte WHERE id=$1 FOR UPDATE`, id); err != nil {
			return err
		}
		a, err := p.lerAcao(antes.Uso)
		if err != nil {
			return err
		}
		if id == 0 {
			id, err = valor[int64](p.ctx, tx, `INSERT INTO tipos_reporte (nome, nome_en, pontos, teto, especificar, ativo, uso) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`, a.Nome, a.NomeEn, a.Pontos, a.Teto, a.Especificar, a.Ativo, a.Uso)
		} else {
			_, err = tx.Exec(p.ctx, `UPDATE tipos_reporte SET nome=$2, nome_en=$3, pontos=$4, teto=$5, especificar=$6, ativo=$7 WHERE id=$1`, id, a.Nome, a.NomeEn, a.Pontos, a.Teto, a.Especificar, a.Ativo)
		}
		if codigoSQL(err) == "23505" {
			return recusar("acoes.repetida")
		}
		if err != nil {
			return err
		}
		var m mudancas
		m.campo("pontos", antes.Pontos, a.Pontos)
		m.campo("limite", antes.Teto, a.Teto)
		m.campo("ativa", antes.Ativo, a.Ativo)
		return p.auditar(tx, "acao.salvar", alvo("tipo", id), "ok", m.texto())
	})
	return p.seguido(voltaPara(err, volta), "/gestao/acoes", "geral.salvo")
}

// valorDaAcao respeita o limite mensal: o registro que ultrapassa recebe só o que falta. Ação que tira pontos não tem limite.
func (p *Pedido) valorDaAcao(tx pgx.Tx, a Acao, pessoa int64, fato time.Time) (int, error) {
	if err := p.travarPontos(tx, pessoa); err != nil {
		return 0, err
	}
	if a.Teto == nil {
		return a.Pontos, nil
	}
	soma, err := valor[int](p.ctx, tx, `SELECT coalesce(sum(valor),0)::int FROM lancamentos WHERE pessoa_id=$1 AND tipo_id=$2 AND date_trunc('month', competencia)=date_trunc('month', competencia($3,$4))`, pessoa, a.ID, fato, p.Hoje)
	return min(a.Pontos, max(0, *a.Teto-soma)), err
}

func (p *Pedido) telaLancarAcao() error {
	l, err := p.acoes(p.s.Banco, usoAdministracao)
	if err != nil {
		return err
	}
	// a própria pessoa não aparece: ninguém lança pontos para si
	ps, err := lista[Escolhida](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, p.id=$2 AS marcada, false AS fora FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id
		WHERE `+sqlParticipa+` AND p.id<>$1 ORDER BY simples(p.nome), p.id`, p.conta.PessoaID, p.qid("pessoa"))
	if err != nil {
		return err
	}
	return p.mostrar("acao_lancar", p.T("acoes.lancar"), map[string]any{"Acoes": slices.DeleteFunc(l, func(a Acao) bool { return !a.Ativo }), "Pessoas": ps})
}

// nomes junta nomes para uma mensagem curta.
func (p *Pedido) nomes(l []string) string {
	const cabem = 5
	if len(l) > cabem {
		return p.T("geral.e_mais", strings.Join(l[:cabem], ", "), len(l)-cabem)
	}
	return strings.Join(l, ", ")
}

// lancarAcao registra a mesma ação para várias pessoas. Repetir ação, pessoa, data e descrição não soma: protege do clique duplo.
func (p *Pedido) lancarAcao() error {
	id, err := p.numeroID("acao")
	if err != nil {
		return err
	}
	pessoas, err := p.ids("pessoa")
	if err != nil {
		return err
	}
	if len(pessoas) == 0 {
		return recusar("acoes.sem_pessoa")
	}
	fato, err := p.dataPassada("data")
	if err != nil {
		return err
	}
	desc, err := p.texto("descricao", 500, true)
	if err != nil {
		return err
	}
	slices.Sort(pessoas)
	pessoas = slices.Compact(pessoas)
	if slices.Contains(pessoas, p.conta.PessoaID) {
		return recusar("erro.proprio")
	}
	novas, iguais, aviso := 0, 0, "presenca.registradas"
	err = p.tx(func(tx pgx.Tx) error {
		a, err := um[Acao](p.ctx, tx, `SELECT * FROM tipos_reporte WHERE id=$1 AND ativo AND uso='administracao'`, id)
		if err == errNaoExiste {
			return recusar("erro.selecao")
		}
		if err != nil {
			return err
		}
		n, err := valor[int](p.ctx, tx, `SELECT count(*) FROM pessoas WHERE id = ANY($1) AND situacao<>'desligado'`, pessoas)
		if err != nil {
			return err
		}
		if n != len(pessoas) {
			return recusar("erro.selecao")
		}
		fora, err := valor[[]string](p.ctx, tx, `SELECT coalesce(array_agg(p.nome ORDER BY simples(p.nome), p.id), '{}') FROM pessoas p WHERE p.id = ANY($1) AND NOT `+sqlParticipa, pessoas)
		if err != nil {
			return err
		}
		if len(fora) > 0 {
			return recusar("acoes.nao_participam", p.nomes(fora))
		}
		for _, x := range pessoas {
			v, err := p.valorDaAcao(tx, a, x, fato)
			if err != nil {
				return err
			}
			ja, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM lancamentos l WHERE pessoa_id=$1 AND origem='acao' AND tipo_id=$2 AND fato=$3 AND motivo=$4 AND `+sqlVigente+`)`, x, id, fato, desc)
			if err != nil {
				return err
			}
			if ja {
				iguais++
				continue
			}
			if err := p.lancar(tx, lancamento{pessoa: x, valor: v, fato: fato, origem: "acao", tipo: &id, motivo: desc}); err != nil {
				return err
			}
			novas++
		}
		semCiclo, err := p.foraDosCiclos(tx, fato)
		if semCiclo && novas > 0 {
			aviso = "acoes.registradas_fora"
		}
		return err
	})
	return p.seguido(err, "/gestao/acoes", aviso, novas, iguais)
}
