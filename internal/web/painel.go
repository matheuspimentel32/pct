package web

import (
	"cmp"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"time"
)

const semDepartamento = -1

// filtroPainel vale para o painel e para as listas que ele abre. Por isso cada número bate com a sua lista.
type filtroPainel struct {
	De, Ate  *time.Time // vazios: sem limite
	Area     int64      // zero é todos; semDepartamento é quem não tem
	Areas    []Area
	Invalido bool // datas que não formam um período: o painel mostra a situação de hoje e avisa
}

// lerFiltroPainel lê de, ate e area do endereço.
func (p *Pedido) lerFiltroPainel() (f filtroPainel, err error) {
	dia := func(campo string) *time.Time {
		v := p.q(campo)
		if v == "" {
			return nil
		}
		d, err := time.Parse(time.DateOnly, v)
		if err != nil || d.Year() < 1950 || d.Year() > 2200 {
			f.Invalido = true
			return nil
		}
		return &d
	}
	f.De, f.Ate = dia("de"), dia("ate")
	if f.De != nil && f.Ate != nil && f.Ate.Before(*f.De) {
		f.Invalido = true
	}
	if f.Invalido {
		f.De, f.Ate = nil, nil
	}
	if f.Areas, err = p.areas(); err != nil {
		return f, err
	}
	if id := p.qid("area"); slices.ContainsFunc(f.Areas, func(a Area) bool { return a.ID == id }) {
		f.Area = id
	} else if p.q("area") == strconv.Itoa(semDepartamento) {
		f.Area = semDepartamento
	}
	return f, nil
}

// filtroDaLista lê os filtros em uma lista que também é de quem não administra: para essa pessoa, não há filtro.
func (p *Pedido) filtroDaLista(gerir bool) (filtroPainel, error) {
	if !gerir {
		return filtroPainel{}, nil
	}
	return p.lerFiltroPainel()
}

// Periodo diz se há recorte de datas.
func (f filtroPainel) Periodo() bool { return f.De != nil || f.Ate != nil }

// Limites devolve o primeiro e o último dia, os dois incluídos.
func (f filtroPainel) Limites() (time.Time, time.Time) {
	ini, fim := time.Date(1950, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2200, 12, 31, 0, 0, 0, 0, time.UTC)
	if f.De != nil {
		ini = *f.De
	}
	if f.Ate != nil {
		fim = *f.Ate
	}
	return ini, fim
}

// Q monta o endereço de uma lista com os mesmos filtros.
func (f filtroPainel) Q(caminho string, pares ...string) string {
	q := url.Values{}
	if f.De != nil {
		q.Set("de", f.De.Format(time.DateOnly))
	}
	if f.Ate != nil {
		q.Set("ate", f.Ate.Format(time.DateOnly))
	}
	if f.Area != 0 {
		q.Set("area", strconv.FormatInt(f.Area, 10))
	}
	for i := 0; i+1 < len(pares); i += 2 {
		if pares[i+1] == "" {
			q.Del(pares[i])
		} else {
			q.Set(pares[i], pares[i+1])
		}
	}
	if len(q) == 0 {
		return caminho
	}
	return caminho + "?" + q.Encode()
}

// QArea é o endereço da lista de um departamento.
func (f filtroPainel) QArea(caminho string, area int64) string {
	return f.Q(caminho, "area", strconv.FormatInt(cmp.Or(area, semDepartamento), 10))
}

// NomeDaArea é vazio quando não há filtro de departamento.
func (f filtroPainel) NomeDaArea(l Idioma) string {
	for _, a := range f.Areas {
		if a.ID == f.Area {
			return a.Nome
		}
	}
	if f.Area == semDepartamento {
		return l.T("relatorio.sem_area")
	}
	return ""
}

func (f filtroPainel) cabe(area *int64) bool {
	return f.Area == 0 || deref(area) == f.Area || (area == nil && f.Area == semDepartamento)
}

// obrigatorio é uma pessoa em um treinamento obrigatório: a unidade contada no painel e a linha da lista.
type obrigatorio struct {
	Caso
	Titulo string
}

// obrigatorios devolve os pares do filtro. Sem período, a situação de hoje; com período, quem concluiu nele.
func (p *Pedido) obrigatorios(f filtroPainel, porPeriodo bool) ([]obrigatorio, error) {
	ts, err := lista[struct {
		ID     int64
		Titulo string
	}](p.ctx, p.s.Banco, `SELECT id, titulo FROM treinos WHERE ativo AND nivel='obrigatorio'`)
	if err != nil {
		return nil, err
	}
	titulos := map[int64]string{}
	for _, t := range ts {
		titulos[t.ID] = t.Titulo
	}
	var cs []Caso
	if porPeriodo && f.Periodo() {
		ini, fim := f.Limites()
		cs, err = p.s.casosEntre(p.ctx, p.s.Banco, 0, ini, fim, p.Hoje, false)
	} else {
		cs, err = p.s.casos(p.ctx, p.s.Banco, 0, 0, p.Hoje, false)
	}
	if err != nil {
		return nil, err
	}
	var r []obrigatorio
	for _, c := range cs {
		if t, ok := titulos[c.TreinoID]; ok && f.cabe(c.AreaID) {
			r = append(r, obrigatorio{c, t})
		}
	}
	return r, nil
}

// Recentes são as mesmas campanhas, da mais nova para a mais antiga.
func (x painel) Recentes() []Campanha {
	l := slices.Clone(x.Campanhas)
	slices.Reverse(l)
	return l
}

// painel são os indicadores da tela inicial da administração.
type painel struct {
	F                      filtroPainel
	Geral                  totalDepartamento
	Departamentos          []totalDepartamento
	Atrasados, Total       int        // sempre a situação de hoje
	Campanhas              []Campanha // da mais antiga para a mais nova
	Grafico                grafico
	Reportes, Contestacoes int
	Ciclos                 []Ciclo
}

func (p *Pedido) podeVerPainel() bool { return p.Pode("pessoas.gerir") && p.Pode("champions.gerir") }

// sqlSemDecisao são as pendências de decisão no período, pela data da ocorrência, com o departamento atual da pessoa.
const sqlSemDecisao = `SELECT count(*) FILTER (WHERE n.tipo='reporte')::int AS reportes, count(*) FILTER (WHERE n.tipo='contestacao')::int AS contestacoes
	FROM (` + sqlPendencias + `) n JOIN pessoas p ON p.id=n.pessoa_id WHERE n.dia BETWEEN $1 AND $2 AND ($3::bigint=0 OR coalesce(p.area_id,-1)=$3)`

func (p *Pedido) montarPainel() (x painel, err error) {
	if x.F, err = p.lerFiltroPainel(); err != nil {
		return x, err
	}
	hoje, err := p.obrigatorios(x.F, false)
	if err != nil {
		return x, err
	}
	x.Total = len(hoje)
	for _, o := range hoje {
		if o.Estado == "atrasado" {
			x.Atrasados++
		}
	}
	feitos := hoje
	if x.F.Periodo() {
		if feitos, err = p.obrigatorios(x.F, true); err != nil {
			return x, err
		}
	}
	cs := make([]Caso, len(feitos))
	for i, o := range feitos {
		cs[i] = o.Caso
	}
	x.Geral, x.Departamentos = p.porDepartamento(cs)

	ini, fim := x.F.Limites()
	if x.Campanhas, err = lista[Campanha](p.ctx, p.s.Banco, sqlCampanhas+` LEFT JOIN pessoas p ON p.id=r.pessoa_id
		WHERE c.data BETWEEN $1 AND $2 AND ($3::bigint=0 OR coalesce(p.area_id,-1)=$3) GROUP BY c.id HAVING count(r.id) > 0 ORDER BY c.data, c.id`, ini, fim, x.F.Area); err != nil {
		return x, err
	}
	x.Grafico = p.desenhar(x.Campanhas)
	n, err := um[struct{ Reportes, Contestacoes int }](p.ctx, p.s.Banco, sqlSemDecisao, ini, fim, x.F.Area)
	if err != nil {
		return x, err
	}
	x.Reportes, x.Contestacoes = n.Reportes, n.Contestacoes
	todos, err := lista[Ciclo](p.ctx, p.s.Banco, sqlCiclos+` ORDER BY c.inicio DESC`)
	if err != nil {
		return x, err
	}
	for _, c := range todos {
		if s := c.Situacao(p.Hoje); s != cicloFuturo && s != cicloFechado {
			x.Ciclos = append(x.Ciclos, c)
		}
	}
	return x, nil
}

// porCento arredonda para o inteiro mais próximo, sem mostrar 100% a quem não chegou lá nem 0% a quem começou.
func porCento(n, total int) int {
	if total == 0 {
		return 0
	}
	v := (n*200 + total) / (2 * total)
	if v == 100 && n < total {
		return 99
	}
	if v == 0 && n > 0 {
		return 1
	}
	return v
}

// PorCento é usado nas telas. Com total zero, quem mostra é que deve dizer que não há dados.
func (p *Pedido) PorCento(n, total int) string { return strconv.Itoa(porCento(n, total)) + "%" }

// grafico tem as posições já prontas: em porcentagem na horizontal, para caber em qualquer tela, e em pontos na vertical.
type grafico struct {
	Series []serie
	Marcas []marca
	Linhas []marca // 0%, 50% e 100%
}

type marca struct{ X, Y, Texto string }

type segmento struct{ X1, Y1, X2, Y2 string }

type serie struct {
	Nome, Classe string
	Pontos       []marca
	Segmentos    []segmento
}

const (
	topoGrafico, alturaGrafico = 12.0, 176.0
	esquerda, direita          = 13.0, 91.0 // porcentagem da largura
	maxRotulos                 = 5          // datas embaixo do gráfico; mais que isso não cabe no celular
)

func (p *Pedido) desenhar(l []Campanha) (g grafico) {
	x := func(i int) string {
		if len(l) == 1 {
			return fmt.Sprintf("%.2f%%", (esquerda+direita)/2)
		}
		return fmt.Sprintf("%.2f%%", esquerda+(direita-esquerda)*float64(i)/float64(len(l)-1))
	}
	y := func(n, total int) string {
		return fmt.Sprintf("%.1f", topoGrafico+alturaGrafico*(1-float64(n)/float64(total)))
	}
	for _, v := range []int{0, 50, 100} {
		g.Linhas = append(g.Linhas, marca{Y: y(v, 100), Texto: strconv.Itoa(v) + "%"})
	}
	salto := (len(l) + maxRotulos - 1) / maxRotulos
	for i, c := range l {
		if (len(l)-1-i)%max(salto, 1) == 0 { // a mais recente sempre aparece
			g.Marcas = append(g.Marcas, marca{X: x(i), Texto: c.Data.Format("01/2006")})
		}
	}
	for _, s := range []struct {
		chave, classe string
		n             func(Campanha) int
	}{
		{"campanha.clicou", "s1", func(c Campanha) int { return c.Clicou }},
		{"campanha.informou", "s2", func(c Campanha) int { return c.Informou }},
		{"campanha.reportou", "s3", func(c Campanha) int { return c.Reportou }},
	} {
		z := serie{Nome: p.T(s.chave), Classe: s.classe}
		for i, c := range l {
			z.Pontos = append(z.Pontos, marca{x(i), y(s.n(c), c.Total), fmt.Sprintf("%s, %s: %s %s (%d/%d)", c.Nome, p.Data(c.Data), z.Nome, p.PorCento(s.n(c), c.Total), s.n(c), c.Total)})
			if i > 0 {
				a := z.Pontos[i-1]
				z.Segmentos = append(z.Segmentos, segmento{a.X, a.Y, z.Pontos[i].X, z.Pontos[i].Y})
			}
		}
		g.Series = append(g.Series, z)
	}
	return g
}

var situacoesObrigatorio = []string{"concluido", "falta", "atrasado"}

// telaObrigatorios é a lista por trás dos números de conclusão e de atraso.
func (p *Pedido) telaObrigatorios() error {
	f, err := p.lerFiltroPainel()
	if err != nil {
		return err
	}
	situacao := p.q("situacao")
	if !slices.Contains(situacoesObrigatorio, situacao) {
		situacao = ""
	}
	// atraso é sempre o de hoje: o período não se aplica
	todos, err := p.obrigatorios(f, situacao != "atrasado")
	if err != nil {
		return err
	}
	todos = slices.DeleteFunc(todos, func(o obrigatorio) bool {
		switch situacao {
		case "concluido":
			return o.Estado != "concluido"
		case "falta":
			return o.Estado == "concluido"
		case "atrasado":
			return o.Estado != "atrasado"
		}
		return false
	})
	total, pagina := len(todos), max(1, int(min(p.qid("pagina"), 1<<20)))
	paginas := max(1, (total+porPagina-1)/porPagina)
	pagina = min(pagina, paginas)
	todos = todos[(pagina-1)*porPagina : min(total, pagina*porPagina)]
	d := map[string]any{"F": f, "Linhas": todos, "Total": total, "Situacao": situacao, "Situacoes": situacoesObrigatorio, "Pagina": pagina, "Paginas": paginas, "Anterior": "", "Proxima": ""}
	if pagina > 1 {
		d["Anterior"] = f.Q("/painel/obrigatorios", "situacao", situacao, "pagina", strconv.Itoa(pagina-1))
	}
	if pagina < paginas {
		d["Proxima"] = f.Q("/painel/obrigatorios", "situacao", situacao, "pagina", strconv.Itoa(pagina+1))
	}
	return p.mostrar("obrigatorios", p.T("painel.lista"), d)
}
