package web

import (
	"context"
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

var limitesMaterial = map[string]int64{tipoVideo: 500 * mega, tipoPDF: 50 * mega}

func (p *Pedido) todosTreinos(soAtivos bool) ([]Treino, error) {
	return lista[Treino](p.ctx, p.s.Banco, sqlTreinos+` WHERE (t.ativo OR NOT $1) ORDER BY t.data DESC, simples(t.titulo), t.id`, soAtivos)
}

func (p *Pedido) telaCatalogo() error {
	l, err := p.todosTreinos(false)
	if err != nil {
		return err
	}
	f, err := p.lerFiltro(l)
	if err != nil {
		return err
	}
	l = slices.DeleteFunc(l, func(t Treino) bool { return !f.cabe(p.Idioma, t) })
	return p.mostrar("catalogo", p.T("catalogo.titulo"), map[string]any{"F": f, "Linhas": l})
}

// Escolhida é uma pessoa na lista de seleção.
type Escolhida struct {
	ID      int64
	Nome    string
	Email   string
	Area    *string
	Marcada bool
	Fora    bool // fora do público-alvo
}

func (p *Pedido) mostrarCadastro(t Treino, novo bool) error {
	temas, err := p.temas()
	if err != nil {
		return err
	}
	type opcao struct {
		ID   int64
		Nome string
	}
	var ot []opcao
	pais := map[int64]Tema{}
	for _, x := range temas {
		if x.PaiID == nil {
			pais[x.ID] = x
		}
		if !x.Ativo && x.ID != t.TemaID {
			continue
		}
		n := p.Nome(x.Nome, x.NomeEn)
		if x.PaiID != nil {
			q := pais[*x.PaiID]
			n = p.Nome(q.Nome, q.NomeEn) + " › " + n
		}
		ot = append(ot, opcao{x.ID, n})
	}
	areas, err := p.areas()
	if err != nil {
		return err
	}
	marcadas, err := lista[struct{ AreaID int64 }](p.ctx, p.s.Banco, `SELECT area_id FROM treino_areas WHERE treino_id=$1`, t.ID)
	if err != nil {
		return err
	}
	para := map[int64]bool{}
	for _, m := range marcadas {
		para[m.AreaID] = true
	}
	areas = slices.DeleteFunc(areas, func(a Area) bool { return !a.Ativa && a.ID != t.AreaID && !para[a.ID] })
	pessoas, err := lista[Escolhida](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, x.pessoa_id IS NOT NULL AS marcada, false AS fora
		FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id LEFT JOIN treino_pessoas x ON x.pessoa_id=p.id AND x.treino_id=$1
		WHERE p.situacao='ativo' OR x.pessoa_id IS NOT NULL ORDER BY simples(p.nome), p.id`, t.ID)
	if err != nil {
		return err
	}
	return p.mostrar("cadastro", p.T("cadastro.titulo"), map[string]any{"T": t, "Novo": novo, "Temas": ot, "Departamentos": areas, "Para": para, "Pessoas": pessoas, "Aba": "editar"})
}

func (p *Pedido) telaTreinoNovo() error {
	return p.mostrarCadastro(Treino{Nivel: "recomendado", Prazo: 30, Validade: 365, Duracao: 60, Data: p.Hoje, Publico: "todos", Ativo: true}, true)
}

func (p *Pedido) treinoDaRota() (Treino, error) {
	id, err := p.id("id")
	if err != nil {
		return Treino{}, err
	}
	return lerTreino(p.ctx, p.s.Banco, id)
}

func (p *Pedido) telaCadastro() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	return p.mostrarCadastro(t, false)
}

type cadastro struct {
	t       Treino
	areas   []int64
	pessoas []int64
}

func (p *Pedido) lerCadastro() (c cadastro, err error) {
	t := &c.t
	if t.Titulo, err = p.texto("titulo", 200, true); err != nil {
		return
	}
	if t.Descricao, err = p.texto("descricao", 5000, false); err != nil {
		return
	}
	if t.TemaID, err = p.numeroID("tema"); err != nil {
		return
	}
	if t.Nivel, err = p.escolha("nivel", "obrigatorio", "recomendado", "opcional"); err != nil {
		return
	}
	if t.Prazo, err = p.numero("prazo", 1, 30); err != nil {
		return
	}
	if t.Validade, err = p.numero("validade", 1, 3650); err != nil {
		return
	}
	if t.Data, err = p.data("data"); err != nil {
		return
	}
	if t.Duracao, err = p.numero("duracao", 1, 1440); err != nil {
		return
	}
	if t.AreaID, err = p.numeroID("area"); err != nil {
		return
	}
	if t.Publico, err = p.escolha("publico", "todos", "areas", "pessoas"); err != nil {
		return
	}
	switch t.Publico {
	case "areas":
		c.areas, err = p.ids("para")
	case "pessoas":
		c.pessoas, err = p.ids("pessoa")
	}
	if err == nil && t.Publico != "todos" && len(c.areas)+len(c.pessoas) == 0 {
		err = recusar("cadastro.sem_publico")
	}
	t.SoPresenca, t.Ativo = p.marcado("so_presenca"), p.marcado("ativo")
	return
}

func (p *Pedido) gravarPublico(tx pgx.Tx, id int64, c cadastro) error {
	for _, sql := range []string{`DELETE FROM treino_areas WHERE treino_id=$1`, `DELETE FROM treino_pessoas WHERE treino_id=$1`} {
		if _, err := tx.Exec(p.ctx, sql, id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(p.ctx, `INSERT INTO treino_areas SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, c.areas); err != nil {
		return err
	}
	_, err := tx.Exec(p.ctx, `INSERT INTO treino_pessoas SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, id, c.pessoas)
	return err
}

func selecao(err error) error {
	if codigoSQL(err) == "23503" { // categoria, departamento ou pessoa que não existe
		return recusar("erro.selecao")
	}
	return err
}

func (p *Pedido) criarTreino() (err error) {
	rec, err := p.receber("arquivo", limitesMaterial)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			p.descartar(rec)
		}
	}()
	c, err := p.lerCadastro()
	if err != nil {
		return err
	}
	var id int64
	err = p.tx(func(tx pgx.Tx) error {
		var video, pdf *int64
		if rec != nil {
			a, err := p.registrarArquivo(tx, rec)
			if err != nil {
				return err
			}
			if rec.tipo == tipoVideo {
				video = &a
			} else {
				pdf = &a
			}
		}
		t := c.t
		err := tx.QueryRow(p.ctx, `INSERT INTO treinos (titulo, descricao, tema_id, nivel, prazo, validade, data, duracao, area_id, publico, champions, so_presenca, ativo, video_id, pdf_id)
			VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15) RETURNING id`, t.Titulo, t.Descricao, t.TemaID, t.Nivel, t.Prazo, t.Validade, t.Data, t.Duracao, t.AreaID, t.Publico,
			p.Pode("champions.gerir") && p.marcado("champions"), t.SoPresenca, t.Ativo, video, pdf).Scan(&id)
		if err != nil {
			return err
		}
		if err := p.gravarPublico(tx, id, c); err != nil {
			return err
		}
		return p.auditar(tx, "treino.criar", alvo("treino", id), "ok", "título: "+t.Titulo)
	})
	if err != nil {
		return selecao(err)
	}
	return p.ir("/gestao/treinos/"+strconv.FormatInt(id, 10), "geral.salvo")
}

func (p *Pedido) salvarTreino() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return err
	}
	c, err := p.lerCadastro()
	if err != nil {
		return err
	}
	err = p.tx(func(tx pgx.Tx) error {
		t := c.t
		if err := p.conferirVersao(tx, id, versao); err != nil {
			return err
		}
		// só quem gerencia o Security Champions muda essa marca; para os demais, fica como está
		antes, err := lerTreino(p.ctx, tx, id)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE treinos SET titulo=$2, descricao=$3, tema_id=$4, nivel=$5, prazo=$6, validade=$7, data=$8, duracao=$9, area_id=$10, publico=$11,
			champions=CASE WHEN $12 THEN $13 ELSE champions END, so_presenca=$14, ativo=$15, versao=versao+1 WHERE id=$1`, id, t.Titulo, t.Descricao, t.TemaID, t.Nivel, t.Prazo, t.Validade, t.Data,
			t.Duracao, t.AreaID, t.Publico, p.Pode("champions.gerir"), p.marcado("champions"), t.SoPresenca, t.Ativo); err != nil {
			return err
		}
		if err := p.gravarPublico(tx, id, c); err != nil {
			return err
		}
		var m mudancas
		m.campo("título", antes.Titulo, t.Titulo)
		m.longo("descrição", antes.Descricao != t.Descricao)
		m.campo("categoria", antes.TemaID, t.TemaID)
		m.campo("obrigatoriedade", antes.Nivel, t.Nivel)
		m.campo("prazo", antes.Prazo, t.Prazo)
		m.campo("validade", antes.Validade, t.Validade)
		m.campo("data", antes.Data, t.Data)
		m.campo("duração", antes.Duracao, t.Duracao)
		m.campo("departamento responsável", antes.AreaID, t.AreaID)
		m.campo("público", antes.Publico, t.Publico)
		m.campo("só presença", antes.SoPresenca, t.SoPresenca)
		m.campo("disponível", antes.Ativo, t.Ativo)
		if p.Pode("champions.gerir") {
			m.campo("Security Champions", antes.Champions, p.marcado("champions"))
		}
		return p.auditar(tx, "treino.alterar", alvo("treino", id), "ok", m.texto())
	})
	return p.seguido(selecao(err), p.r.URL.Path, "geral.salvo")
}

func (p *Pedido) conferirVersao(tx pgx.Tx, id int64, versao int) error {
	v, err := valor[int](p.ctx, tx, `SELECT versao FROM treinos WHERE id=$1 FOR UPDATE`, id)
	if err != nil {
		return err
	}
	if v != versao {
		return recusar("erro.versao")
	}
	return nil
}

func (p *Pedido) telaMaterial() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	return p.mostrar("material", p.T("material.titulo"), map[string]any{"T": t, "Aba": "video"})
}

func (p *Pedido) enviarMaterial() (err error) {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	rec, err := p.receber("arquivo", limitesMaterial)
	if err != nil {
		return err
	}
	if _, err := lerTreino(p.ctx, p.s.Banco, id); err != nil {
		p.descartar(rec)
		return err
	}
	if rec == nil {
		return recusar("erro.sem_arquivo")
	}
	var velho string
	err = p.tx(func(tx pgx.Tx) error {
		a, err := p.registrarArquivo(tx, rec)
		if err != nil {
			return err
		}
		velho, err = p.trocarMaterial(p.ctx, tx, id, rec.tipo == tipoVideo, &a)
		return err
	})
	if err != nil {
		p.descartar(rec)
		return err
	}
	p.s.apagarArquivo(velho)
	return p.ir(p.r.URL.Path, "material.enviado")
}

// trocarMaterial muda o arquivo e a versão do material. Quem não concluiu recomeça.
func (p *Pedido) trocarMaterial(ctx context.Context, tx pgx.Tx, id int64, video bool, novo *int64) (string, error) {
	col := "pdf_id"
	if video {
		col = "video_id"
	}
	antes, err := valor[*int64](ctx, tx, `SELECT `+col+` FROM treinos WHERE id=$1 FOR UPDATE`, id)
	if err != nil {
		return "", err
	}
	if antes == nil && novo == nil {
		return "", errNaoExiste
	}
	if _, err := tx.Exec(ctx, `UPDATE treinos SET `+col+`=$2, material=material+1, versao=versao+1 WHERE id=$1`, id, novo); err != nil {
		return "", err
	}
	if err := p.auditar(tx, "treino.material", alvo("treino", id), "ok"); err != nil {
		return "", err
	}
	return aposentarArquivo(ctx, tx, antes)
}

func (p *Pedido) removerMaterial() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	var velho string
	err = p.tx(func(tx pgx.Tx) (err error) {
		velho, err = p.trocarMaterial(p.ctx, tx, id, strings.HasSuffix(p.r.URL.Path, "/video/remover"), nil)
		return err
	})
	if err != nil {
		return err
	}
	p.s.apagarArquivo(velho)
	return p.ir("/gestao/treinos/"+p.r.PathValue("id")+"/video", "geral.excluido")
}

const (
	maxQuestoes     = 30
	maxAlternativas = 4
)

func (p *Pedido) telaQuestoes() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	qs, err := p.questoes(p.s.Banco, t.ID)
	if err != nil {
		return err
	}
	if len(qs) < maxQuestoes {
		qs = append(qs, Questao{})
	}
	for i := range qs {
		for len(qs[i].Alternativas) < maxAlternativas {
			qs[i].Alternativas = append(qs[i].Alternativas, Alternativa{})
		}
	}
	return p.mostrar("questoes", p.T("quest.titulo"), map[string]any{"T": t, "Questoes": qs, "Aba": "questionario"})
}

func mesmaQuestao(a, b Questao) bool {
	return a.Enunciado == b.Enunciado && slices.EqualFunc(a.Alternativas, b.Alternativas, func(x, y Alternativa) bool { return x.Texto == y.Texto && x.Certa == y.Certa })
}

// salvarQuestoes nunca altera uma questão: a que mudou é desativada e outra entra no lugar, para o histórico fazer sentido.
func (p *Pedido) salvarQuestoes() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return err
	}
	minimo, err := p.numero("minimo", 1, 100)
	if err != nil {
		return err
	}
	tent, err := p.numero("tentativas", 1, 20)
	if err != nil {
		return err
	}
	var novas []Questao
	for i := range maxQuestoes {
		n := strconv.Itoa(i)
		q := Questao{}
		if q.Enunciado, err = p.texto("e"+n, 500, false); err != nil {
			return err
		}
		if q.Enunciado == "" {
			continue
		}
		certas := 0
		for j := range maxAlternativas {
			a, err := p.texto("a"+n+"_"+strconv.Itoa(j), 300, false)
			if err != nil {
				return err
			}
			if a == "" {
				continue
			}
			x := Alternativa{Texto: a, Certa: p.form.Get("c"+n) == strconv.Itoa(j)}
			if x.Certa {
				certas++
			}
			q.Alternativas = append(q.Alternativas, x)
		}
		if len(q.Alternativas) < 2 || certas != 1 {
			return recusar("quest.questao_incompleta", i+1)
		}
		novas = append(novas, q)
	}
	if p.marcado("ativo") && len(novas) == 0 {
		return recusar("quest.sem_questoes")
	}
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.conferirVersao(tx, id, versao); err != nil {
			return err
		}
		antigas, err := p.questoes(tx, id)
		if err != nil {
			return err
		}
		mantidas := []int64{}
		for ordem, q := range novas {
			i := slices.IndexFunc(antigas, func(a Questao) bool { return mesmaQuestao(a, q) && !slices.Contains(mantidas, a.ID) })
			if i >= 0 {
				mantidas = append(mantidas, antigas[i].ID)
				if _, err := tx.Exec(p.ctx, `UPDATE questoes SET ordem=$2 WHERE id=$1`, antigas[i].ID, ordem); err != nil {
					return err
				}
				continue
			}
			qid, err := valor[int64](p.ctx, tx, `INSERT INTO questoes (treino_id, ordem, enunciado) VALUES ($1,$2,$3) RETURNING id`, id, ordem, q.Enunciado)
			if err != nil {
				return err
			}
			mantidas = append(mantidas, qid)
			for j, a := range q.Alternativas {
				if _, err := tx.Exec(p.ctx, `INSERT INTO alternativas (questao_id, ordem, texto, certa) VALUES ($1,$2,$3,$4)`, qid, j, a.Texto, a.Certa); err != nil {
					return err
				}
			}
		}
		if _, err := tx.Exec(p.ctx, `UPDATE questoes SET ativa=false WHERE treino_id=$1 AND ativa AND id <> ALL($2)`, id, mantidas); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE treinos SET q_ativo=$2, q_minimo=$3, q_tentativas=$4, versao=versao+1 WHERE id=$1`, id, p.marcado("ativo"), minimo, tent); err != nil {
			return err
		}
		return p.auditar(tx, "treino.questoes", alvo("treino", id), "ok", fmt.Sprintf("questões: %d; mínimo: %d%%; tentativas: %d; ativo: %s", len(mantidas), minimo, tent, emTexto(p.marcado("ativo"))))
	})
	return p.seguido(err, p.r.URL.Path, "geral.salvo")
}

// linhaRelatorio é o total de um departamento ou treinamento.
type linhaRelatorio struct {
	Treino
	Fizeram, Total int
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
	cs, err := p.s.casos(p.ctx, p.s.Banco, 0, 0, p.Hoje, false)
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
	return p.mostrar("relatorios", p.T("relatorios.titulo"), map[string]any{"F": f, "Linhas": r})
}

// dadosRelatorio devolve os totais por departamento e as pessoas filtradas.
func (p *Pedido) dadosRelatorio(t Treino) (map[string]any, []Caso, error) {
	todos, err := p.s.casos(p.ctx, p.s.Banco, t.ID, 0, p.Hoje, true)
	if err != nil {
		return nil, nil, err
	}
	area, falta := p.qid("area"), p.q("falta") == "sim"
	type total struct {
		ID             int64
		Nome           string
		Fizeram, Total int
	}
	var deps []total
	var pessoas []Caso
	for _, c := range todos {
		id, nome := deref(c.AreaID), p.T("relatorio.sem_area")
		if c.Area != nil {
			nome = *c.Area
		}
		i := slices.IndexFunc(deps, func(d total) bool { return d.ID == id })
		if i < 0 {
			i = len(deps)
			deps = append(deps, total{ID: id, Nome: nome})
		}
		deps[i].Total++
		if c.Estado == "concluido" {
			deps[i].Fizeram++
		}
		if (area == 0 || id == area) && (!falta || c.Estado != "concluido") {
			pessoas = append(pessoas, c)
		}
	}
	ordenarPor(deps, func(d total) string { return d.Nome })
	q := url.Values{"area": {strconv.FormatInt(area, 10)}, "falta": {p.q("falta")}}
	return map[string]any{"T": t, "Departamentos": deps, "Pessoas": pessoas, "Area": area, "Falta": falta, "Filtro": q.Encode()}, pessoas, nil
}

func (p *Pedido) mostrarRelatorio(gestao bool) error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	if !gestao && !t.Ativo {
		return errNaoExiste
	}
	d, _, err := p.dadosRelatorio(t)
	if err != nil {
		return err
	}
	d["Aba"], d["Gestao"], d["Base"] = "relatorio", gestao, strings.TrimSuffix(p.r.URL.Path, "/")
	return p.mostrar("relatorio", p.T("relatorio.titulo"), d)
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
	_, l, err := p.dadosRelatorio(t)
	if err != nil {
		return err
	}
	if err := p.auditar(p.s.Banco, "relatorio.exportar", alvo("treino", t.ID), "ok", fmt.Sprintf("colaboradores: %d", len(l))); err != nil {
		return err
	}
	linhas := [][]string{{p.T("geral.nome_campo"), p.T("geral.departamento"), p.T("geral.situacao"), p.T("relatorio.conclusao"), p.T("relatorio.validade"), p.T("relatorio.prazo")}}
	vazio := func(d *time.Time) string {
		if d == nil {
			return ""
		}
		return p.Data(d)
	}
	for _, c := range l {
		area := ""
		if c.Area != nil {
			area = *c.Area
		}
		linhas = append(linhas, []string{c.Nome, area, p.T("estado." + c.Estado), vazio(c.Ultima), vazio(c.ValidoAte), vazio(c.Vence)})
	}
	return p.csv("relatorio-"+strconv.FormatInt(t.ID, 10)+".csv", linhas)
}
