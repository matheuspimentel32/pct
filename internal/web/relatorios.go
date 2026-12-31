package web

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// linhaRelatorio é o total de um departamento ou treinamento.
type linhaRelatorio struct {
	Treino
	Fizeram, Total int
}

// naoConcluiu é a situação de quem não concluiu no ano escolhido.
const naoConcluiu = "nao_concluiu"

// anosDoRelatorio lista os anos com conclusão e o atual, do mais recente para o mais antigo. Zero em treino significa todos.
func (p *Pedido) anosDoRelatorio(treino int64) ([]int, error) {
	l, err := lista[struct{ Ano int }](p.ctx, p.s.Banco, `SELECT DISTINCT extract(year FROM dia)::int AS ano FROM conclusoes WHERE valida AND excluida_em IS NULL AND ($1::bigint=0 OR treino_id=$1)
		UNION SELECT $2 ORDER BY ano DESC`, treino, p.Hoje.Year())
	r := make([]int, len(l))
	for i, x := range l {
		r[i] = x.Ano
	}
	return r, err
}

// anoEscolhido devolve zero, a situação atual, quando o ano não está na lista.
func (p *Pedido) anoEscolhido(anos []int) int {
	n, _ := strconv.Atoi(p.q("ano"))
	if !slices.Contains(anos, n) {
		return 0
	}
	return n
}

// casosDoAno diz quem concluiu naquele ano, pela data da conclusão.
// Entram o público atual admitido até o fim do ano e quem concluiu no ano, mesmo que já tenha saído do público ou da empresa.
func (s *Servidor) casosDoAno(ctx context.Context, c Consultor, treino int64, ano int, hoje time.Time, inativos bool) ([]Caso, error) {
	if ano == 0 {
		return s.casos(ctx, c, treino, 0, hoje, inativos)
	}
	ini := time.Date(ano, 1, 1, 0, 0, 0, 0, time.UTC)
	return s.casosEntre(ctx, c, treino, ini, ini.AddDate(1, 0, -1), hoje, inativos)
}

// casosEntre é a mesma regra para um período qualquer, com os dois dias incluídos.
func (s *Servidor) casosEntre(ctx context.Context, c Consultor, treino int64, ini, fim, hoje time.Time, inativos bool) ([]Caso, error) {
	publico, err := s.casos(ctx, c, treino, 0, hoje, inativos)
	if err != nil {
		return nil, err
	}
	type feita struct {
		TreinoID, PessoaID int64
		Nome               string
		AreaID             *int64
		Area               *string
		Dia                time.Time
		Origem             string
		Validade           int
	}
	fs, err := lista[feita](ctx, c, `SELECT DISTINCT ON (c.treino_id, c.pessoa_id) c.treino_id, c.pessoa_id, p.nome, p.area_id, a.nome AS area, c.dia, c.origem, c.validade
		FROM conclusoes c JOIN treinos t ON t.id=c.treino_id JOIN pessoas p ON p.id=c.pessoa_id LEFT JOIN areas a ON a.id=p.area_id
		WHERE c.valida AND c.excluida_em IS NULL AND c.dia BETWEEN $2 AND $3 AND ($1::bigint=0 OR c.treino_id=$1) AND (t.ativo OR $4) ORDER BY c.treino_id, c.pessoa_id, c.dia DESC, c.id DESC`, treino, ini, fim, inativos)
	if err != nil {
		return nil, err
	}
	type par struct{ treino, pessoa int64 }
	r, vistos := make([]Caso, 0, len(fs)), map[par]bool{}
	for _, f := range fs {
		vistos[par{f.TreinoID, f.PessoaID}] = true
		ate := f.Dia.AddDate(0, 0, f.Validade)
		x := Caso{TreinoID: f.TreinoID, PessoaID: f.PessoaID, Nome: f.Nome, AreaID: f.AreaID, Area: f.Area, Ultima: &f.Dia, Origem: f.Origem}
		x.Estado, x.ValidoAte = "concluido", &ate
		r = append(r, x)
	}
	for _, x := range publico {
		if vistos[par{x.TreinoID, x.PessoaID}] || x.Admissao.After(fim) {
			continue
		}
		y := Caso{TreinoID: x.TreinoID, PessoaID: x.PessoaID, Nome: x.Nome, AreaID: x.AreaID, Area: x.Area}
		y.Estado = naoConcluiu
		r = append(r, y)
	}
	ordenarPor(r, func(x Caso) string { return x.Nome })
	return r, nil
}

func (p *Pedido) telaRelatorios() error {
	l, err := p.todosTreinos(true)
	if err != nil {
		return err
	}
	f, err := p.lerFiltro(l)
	if err != nil {
		return err
	}
	anos, err := p.anosDoRelatorio(0)
	if err != nil {
		return err
	}
	ano := p.anoEscolhido(anos)
	cs, err := p.s.casosDoAno(p.ctx, p.s.Banco, 0, ano, p.Hoje, false)
	if err != nil {
		return err
	}
	fez, total := map[int64]int{}, map[int64]int{}
	for _, c := range cs {
		total[c.TreinoID]++
		if c.Estado == "concluido" {
			fez[c.TreinoID]++
		}
	}
	var r []linhaRelatorio
	for _, t := range l {
		if f.cabe(p.Idioma, t) {
			r = append(r, linhaRelatorio{t, fez[t.ID], total[t.ID]})
		}
	}
	return p.mostrar("relatorios", p.T("relatorios.titulo"), map[string]any{"F": f, "Linhas": r, "Anos": anos, "Ano": ano})
}

// totalDepartamento é quanto um departamento concluiu.
type totalDepartamento struct {
	ID             int64
	Nome           string
	Fizeram, Total int
}

// relatorio reúne os totais por departamento e as pessoas filtradas de um treinamento.
type relatorio struct {
	T             Treino
	Anos          []int
	Ano           int // zero é a situação atual
	Geral         totalDepartamento
	Departamentos []totalDepartamento
	Pessoas       []Caso
	Area          int64
	Falta         bool
	Filtro        string // os mesmos filtros, para o CSV
	Aba, Base     string
	Gestao        bool
}

// porDepartamento soma quem concluiu, no total e em cada departamento.
func (p *Pedido) porDepartamento(l []Caso) (geral totalDepartamento, r []totalDepartamento) {
	for _, c := range l {
		id, nome := deref(c.AreaID), p.T("relatorio.sem_area")
		if c.Area != nil {
			nome = *c.Area
		}
		i := slices.IndexFunc(r, func(d totalDepartamento) bool { return d.ID == id })
		if i < 0 {
			i = len(r)
			r = append(r, totalDepartamento{ID: id, Nome: nome})
		}
		r[i].Total++
		geral.Total++
		if c.Estado == "concluido" {
			r[i].Fizeram++
			geral.Fizeram++
		}
	}
	ordenarPor(r, func(d totalDepartamento) string { return d.Nome })
	return geral, r
}

func (p *Pedido) lerRelatorio(t Treino) (r relatorio, err error) {
	r = relatorio{T: t, Area: p.qid("area"), Falta: p.q("falta") == "sim"}
	if r.Anos, err = p.anosDoRelatorio(t.ID); err != nil {
		return r, err
	}
	r.Ano = p.anoEscolhido(r.Anos)
	todos, err := p.s.casosDoAno(p.ctx, p.s.Banco, t.ID, r.Ano, p.Hoje, true)
	if err != nil {
		return r, err
	}
	r.Geral, r.Departamentos = p.porDepartamento(todos)
	for _, c := range todos {
		if (r.Area == 0 || deref(c.AreaID) == r.Area) && (!r.Falta || c.Estado != "concluido") {
			r.Pessoas = append(r.Pessoas, c)
		}
	}
	q := url.Values{"ano": {p.q("ano")}, "area": {strconv.FormatInt(r.Area, 10)}, "falta": {p.q("falta")}}
	r.Filtro = q.Encode()
	return r, nil
}

func (p *Pedido) mostrarRelatorio(gestao bool) error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	if !gestao && !t.Ativo {
		return errNaoExiste
	}
	r, err := p.lerRelatorio(t)
	if err != nil {
		return err
	}
	r.Aba, r.Gestao, r.Base = "relatorio", gestao, strings.TrimSuffix(p.r.URL.Path, "/")
	return p.mostrar("relatorio", p.T("relatorio.titulo"), r)
}

func (p *Pedido) telaRelatorioGestao() error { return p.mostrarRelatorio(true) }
func (p *Pedido) telaRelatorio() error       { return p.mostrarRelatorio(false) }

func (p *Pedido) exportarRelatorio() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	if !t.Ativo && !p.Pode("conteudo.gerir") {
		return errNaoExiste
	}
	r, err := p.lerRelatorio(t)
	if err != nil {
		return err
	}
	ano, nome := p.T("relatorio.atual"), "relatorio-"+strconv.FormatInt(t.ID, 10)
	if r.Ano != 0 {
		ano = strconv.Itoa(r.Ano)
		nome += "-" + ano
	}
	if err := p.auditar(p.s.Banco, "relatorio.exportar", alvo("treino", t.ID), "ok", fmt.Sprintf("ano: %s; colaboradores: %d", ano, len(r.Pessoas))); err != nil {
		return err
	}
	linhas := [][]string{{p.T("treino.titulo"), p.T("relatorio.ano"), p.T("geral.nome_campo"), p.T("geral.departamento"), p.T("geral.situacao"), p.T("relatorio.conclusao"), p.T("relatorio.validade"), p.T("relatorio.prazo")}}
	vazio := func(d *time.Time) string {
		if d == nil {
			return ""
		}
		return p.Data(d)
	}
	for _, c := range r.Pessoas {
		area := ""
		if c.Area != nil {
			area = *c.Area
		}
		linhas = append(linhas, []string{t.Titulo, ano, c.Nome, area, p.T("estado." + c.Estado), vazio(c.Ultima), vazio(c.ValidoAte), vazio(c.Vence)})
	}
	return p.csv(nome+".csv", linhas)
}
