package web

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
)

const dia = 24 * time.Hour

// Regras são os valores de pontuação em vigor.
type Regras struct {
	PontosTreino           int
	PontosQuestionario     int
	PontosReportou         int
	PontosIgnorou          int
	PontosClicou           int
	PontosClicouReportou   int
	PontosInformou         int
	PontosInformouReportou int
	PrazoContestar         int
	RankingCompleto        bool
	JanelaRenovacao        int
}

func (p *Pedido) regras(c Consultor) (Regras, error) {
	return um[Regras](p.ctx, c, sqlRegras)
}

const sqlRegras = `SELECT pontos_treino, pontos_questionario, pontos_reportou, pontos_ignorou, pontos_clicou, pontos_clicou_reportou, pontos_informou, pontos_informou_reportou, prazo_contestar, ranking_completo, janela_renovacao FROM configuracao`

// Phishing devolve os pontos de um resultado de campanha.
func (r Regras) Phishing(resultado string) int {
	return map[string]int{"reportou": r.PontosReportou, "ignorou": r.PontosIgnorou, "clicou": r.PontosClicou, "clicou_reportou": r.PontosClicouReportou,
		"informou": r.PontosInformou, "informou_reportou": r.PontosInformouReportou}[resultado]
}

// lancamento é um registro de pontos a gravar. Só um dos vínculos é usado, conforme a origem.
type lancamento struct {
	pessoa                                                    int64
	valor                                                     int
	fato                                                      time.Time
	origem                                                    string
	conclusao, tentativa, resultado, reporte, tipo, contestac *int64
	motivo                                                    string
	online                                                    bool // a própria pessoa concluiu; ninguém registrou por ela
}

// travarPontos vem antes de qualquer leitura que decide um lançamento. Espera um encerramento em curso e faz fila por pessoa.
func (p *Pedido) travarPontos(tx pgx.Tx, pessoa int64) error {
	if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock_shared(727005)`); err != nil {
		return err
	}
	_, err := tx.Exec(p.ctx, `SELECT 1 FROM pessoas WHERE id=$1 FOR NO KEY UPDATE`, pessoa)
	return err
}

// lancar grava pontos no mês do fato, ou no mês vigente se o semestre do fato já foi encerrado.
func (p *Pedido) lancar(tx pgx.Tx, l lancamento) error {
	if err := p.travarPontos(tx, l.pessoa); err != nil {
		return err
	}
	conta := &p.conta.ID
	if l.online {
		conta = nil
	}
	id, err := valor[int64](p.ctx, tx, `INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, conclusao_id, tentativa_id, resultado_id, reporte_id, tipo_id, contestacao_id, motivo, conta_id, criado_em)
		VALUES ($1,$2,$3,competencia($3,$4),$5,$6,$7,$8,$9,$10,$11,$12,$13,$14) RETURNING id`,
		l.pessoa, l.valor, l.fato, p.Hoje, l.origem, l.conclusao, l.tentativa, l.resultado, l.reporte, l.tipo, l.contestac, l.motivo, conta, p.Agora)
	if err != nil {
		return err
	}
	return p.auditar(tx, "pontos.lancar", fmt.Sprintf("lancamento:%d pessoa:%d", id, l.pessoa), "ok")
}

const sqlVigente = `l.estorno_de IS NULL AND NOT EXISTS (SELECT 1 FROM lancamentos e WHERE e.estorno_de=l.id)`

// estornar anula um lançamento com outro de valor contrário. O original continua no histórico.
func (p *Pedido) estornar(tx pgx.Tx, pessoa, id int64) error {
	if err := p.travarPontos(tx, pessoa); err != nil {
		return err
	}
	novo, err := valor[int64](p.ctx, tx, `INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, estorno_de, conclusao_id, tentativa_id, resultado_id, reporte_id, tipo_id, contestacao_id, motivo, conta_id, criado_em)
		SELECT pessoa_id, -valor, fato, competencia(competencia, $2), origem, id, conclusao_id, tentativa_id, resultado_id, reporte_id, tipo_id, contestacao_id, motivo, $3, $4
		FROM lancamentos l WHERE id=$1 AND `+sqlVigente+` RETURNING id`, id, p.Hoje, p.conta.ID, p.Agora)
	if err != nil {
		return err
	}
	return p.auditar(tx, "pontos.estornar", fmt.Sprintf("lancamento:%d estorno:%d pessoa:%d", id, novo, pessoa), "ok")
}

// estornarSe estorna o lançamento vigente ligado a um registro, se houver. A coluna vem sempre do código.
func (p *Pedido) estornarSe(tx pgx.Tx, pessoa int64, coluna string, id int64) error {
	if err := p.travarPontos(tx, pessoa); err != nil {
		return err
	}
	l, err := valor[int64](p.ctx, tx, `SELECT id FROM lancamentos l WHERE `+coluna+`=$1 AND `+sqlVigente, id)
	if err == errNaoExiste {
		return nil
	}
	if err != nil {
		return err
	}
	return p.estornar(tx, pessoa, l)
}

// pontuarTreino dá pontos uma vez por renovação. Registrar a mesma pessoa em dois dias da mesma validade não soma.
func (p *Pedido) pontuarTreino(tx pgx.Tx, id int64, c conclusao) error {
	if !c.valida || !c.treino.Champions {
		return nil
	}
	if err := p.travarPontos(tx, c.pessoa); err != nil {
		return err
	}
	r, err := p.regras(tx)
	if err != nil {
		return err
	}
	type outra struct{ Dia time.Time }
	ja, err := lista[outra](p.ctx, tx, `SELECT c.dia FROM conclusoes c JOIN lancamentos l ON l.conclusao_id=c.id AND l.origem='treino' WHERE c.treino_id=$1 AND c.pessoa_id=$2 AND `+sqlVigente, c.treino.ID, c.pessoa)
	if err != nil {
		return err
	}
	for _, x := range ja {
		antes, depois := x.Dia, c.dia
		if antes.After(depois) {
			antes, depois = depois, antes
		}
		if depois.Before(regras.InicioRenovacao(antes.Add(time.Duration(c.treino.Validade)*dia), c.treino.Validade, r.JanelaRenovacao)) {
			return nil
		}
	}
	return p.lancar(tx, lancamento{pessoa: c.pessoa, valor: r.PontosTreino, fato: c.dia, origem: "treino", conclusao: &id, online: c.origem == "online"})
}

// Ponto é um lançamento na tela.
type Ponto struct {
	ID          int64
	Valor       int
	Competencia time.Time
	CriadoEm    time.Time
	ContaID     *int64
	Origem      string
	Estorno     bool
	Motivo      string
	Resultado   *string
	Treino      *string
	Campanha    *string
	ReporteID   *int64
	Tipo        *string
	TipoEn      *string
	Contestacao *int64
	Contestavel bool
}

// Rotulo diz de onde vieram os pontos.
func (x Ponto) Rotulo(l Idioma) string {
	r := l.T("pontos.origem_" + x.Origem)
	if x.Resultado != nil {
		r = l.T("pontos.phishing", strings.ToLower(l.T("resultado."+*x.Resultado)))
	}
	if x.Estorno {
		return l.T("pontos.estorno", r)
	}
	return r
}

// Detalhe identifica o treinamento, a campanha, o reporte ou o motivo.
func (x Ponto) Detalhe(l Idioma) string {
	switch {
	case x.Treino != nil:
		return *x.Treino
	case x.Campanha != nil:
		return *x.Campanha
	case x.ReporteID != nil:
		return "#" + strconv.FormatInt(*x.ReporteID, 10) + " " + l.Nome(*x.Tipo, *x.TipoEn)
	case x.Origem == "acao":
		return l.Nome(*x.Tipo, *x.TipoEn) + ": " + x.Motivo
	case x.Contestacao != nil:
		return "#" + strconv.FormatInt(*x.Contestacao, 10)
	}
	return x.Motivo
}

// $1 é o instante e $2 o prazo em dias. Resultado de contestação e lançamento estornado não podem ser contestados.
const sqlPontos = `SELECT l.id, l.valor, l.competencia, l.criado_em, l.conta_id, l.origem, l.estorno_de IS NOT NULL AS estorno, l.motivo, r.resultado, t.titulo AS treino, k.nome AS campanha,
	l.reporte_id, y.nome AS tipo, y.nome_en AS tipo_en, l.contestacao_id AS contestacao,
	(` + sqlVigente + ` AND l.origem <> 'contestacao' AND NOT EXISTS (SELECT 1 FROM contestacoes x WHERE x.lancamento_id=l.id) AND l.criado_em > $1::timestamptz - make_interval(days => $2)) AS contestavel
	FROM lancamentos l LEFT JOIN resultados r ON r.id=l.resultado_id LEFT JOIN campanhas k ON k.id=r.campanha_id LEFT JOIN tentativas n ON n.id=l.tentativa_id LEFT JOIN andamentos d ON d.id=n.andamento_id
	LEFT JOIN conclusoes c ON c.id=l.conclusao_id LEFT JOIN treinos t ON t.id=coalesce(c.treino_id, d.treino_id) LEFT JOIN tipos_reporte y ON y.id=l.tipo_id`

// periodo é o recorte de ranking e pontuação: um semestre inteiro ou um mês dele.
type periodo struct {
	Ano, Sem, Mes int
	Anos          []int
	Meses         []int
}

func semestreDe(d time.Time) (int, int) { return d.Year(), (int(d.Month())-1)/6 + 1 }

func mesesDe(sem int) []int {
	m := make([]int, 6)
	for i := range m {
		m[i] = (sem-1)*6 + i + 1
	}
	return m
}

func inicioDe(ano, mes int) time.Time {
	return time.Date(ano, time.Month(mes), 1, 0, 0, 0, 0, time.UTC)
}

// Limites devolve o primeiro dia e o primeiro dia depois do fim.
func (x periodo) Limites() (time.Time, time.Time) {
	if x.Mes > 0 {
		return inicioDe(x.Ano, x.Mes), inicioDe(x.Ano, x.Mes+1)
	}
	return inicioDe(x.Ano, x.Sem*6-5), inicioDe(x.Ano, x.Sem*6+1)
}

func (p *Pedido) lerPeriodo() (periodo, error) {
	var x periodo
	x.Ano, x.Sem = semestreDe(p.Hoje)
	primeiro, err := valor[int](p.ctx, p.s.Banco, `SELECT coalesce(min(extract(year FROM competencia))::int, $1) FROM lancamentos`, x.Ano)
	if err != nil {
		return x, err
	}
	for a := x.Ano; a >= primeiro; a-- {
		x.Anos = append(x.Anos, a)
	}
	if a := int(p.qid("ano")); a >= primeiro && a <= x.Ano && a > 0 {
		x.Ano = a
	}
	if s := int(p.qid("sem")); s == 1 || s == 2 {
		x.Sem = s
	}
	x.Meses = mesesDe(x.Sem)
	if m := int(p.qid("mes")); m >= x.Meses[0] && m <= x.Meses[5] {
		x.Mes = m
	}
	return x, nil
}

func (p *Pedido) pontosDe(pessoa int64) (periodo, []Ponto, int, error) {
	x, err := p.lerPeriodo()
	if err != nil {
		return x, nil, 0, err
	}
	r, err := p.regras(p.s.Banco)
	if err != nil {
		return x, nil, 0, err
	}
	ini, fim := x.Limites()
	l, err := lista[Ponto](p.ctx, p.s.Banco, sqlPontos+` WHERE l.pessoa_id=$3 AND l.competencia >= $4 AND l.competencia < $5 ORDER BY l.id DESC`, p.Agora, r.PrazoContestar, pessoa, ini, fim)
	total := 0
	for _, i := range l {
		total += i.Valor
	}
	return x, l, total, err
}

func (p *Pedido) telaPontos() error {
	x, l, total, err := p.pontosDe(p.conta.PessoaID)
	if err != nil {
		return err
	}
	return p.mostrar("pontos", p.T("pontos.titulo"), map[string]any{"Periodo": x, "Linhas": l, "Total": total, "Pessoa": nil})
}

func (p *Pedido) telaPontosPessoa() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	pes, err := p.pessoa(id)
	if err != nil {
		return err
	}
	x, l, total, err := p.pontosDe(id)
	if err != nil {
		return err
	}
	if err := p.auditar(p.s.Banco, "pontos.ver", alvo("pessoa", id), "ok"); err != nil {
		return err
	}
	return p.mostrar("pontos", p.T("pontos.de"), map[string]any{"Periodo": x, "Linhas": l, "Total": total, "Pessoa": pes, "Propria": id == p.conta.PessoaID})
}

func (p *Pedido) ajustarPontos() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	if id == p.conta.PessoaID {
		return recusar("erro.proprio")
	}
	v, err := p.numero("valor", -1000, 1000)
	if err != nil {
		return err
	}
	if v == 0 {
		return recusar("pontos.zero")
	}
	fato, err := p.dataPassada("data")
	if err != nil {
		return err
	}
	motivo, err := p.texto("motivo", 500, true)
	if err != nil {
		return err
	}
	if _, err := p.pessoa(id); err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		return p.lancar(tx, lancamento{pessoa: id, valor: v, fato: fato, origem: "ajuste", motivo: motivo})
	}), p.r.URL.Path, "pontos.lancado")
}
