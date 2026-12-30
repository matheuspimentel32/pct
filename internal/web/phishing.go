package web

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
)

// Campanha é uma simulação de phishing. Quem informou dados também conta como quem clicou.
type Campanha struct {
	ID                                int64
	Nome                              string
	Data                              time.Time
	Total, Reportou, Clicou, Informou int
}

const sqlCampanhas = `SELECT c.id, c.nome, c.data, count(r.id)::int AS total, count(*) FILTER (WHERE r.resultado LIKE '%reportou')::int AS reportou,
	count(*) FILTER (WHERE r.resultado ~ '^(clicou|informou)')::int AS clicou, count(*) FILTER (WHERE r.resultado LIKE 'informou%')::int AS informou
	FROM campanhas c LEFT JOIN resultados r ON r.campanha_id=c.id AND r.substituido_em IS NULL`

func (p *Pedido) telaCampanhas() error {
	l, err := lista[Campanha](p.ctx, p.s.Banco, sqlCampanhas+` GROUP BY c.id ORDER BY c.data DESC, c.id DESC`)
	if err != nil {
		return err
	}
	return p.mostrar("campanhas", p.T("campanhas.titulo"), l)
}

func (p *Pedido) criarCampanha() error {
	nome, err := p.texto("nome", 200, true)
	if err != nil {
		return err
	}
	data, err := p.data("data")
	if err != nil {
		return err
	}
	var id int64
	err = p.tx(func(tx pgx.Tx) error {
		err := p.nomeLivre(tx, `SELECT nome FROM campanhas`, nome)
		if err != nil {
			return err
		}
		if id, err = valor[int64](p.ctx, tx, `INSERT INTO campanhas (nome, data, conta_id) VALUES ($1,$2,$3) RETURNING id`, nome, data, p.conta.ID); err != nil {
			return err
		}
		return p.auditar(tx, "campanha.criar", alvo("campanha", id), "ok")
	})
	return p.seguido(err, fmt.Sprintf("/gestao/phishing/%d", id), "geral.salvo")
}

func (p *Pedido) campanhaDaRota(c Consultor) (Campanha, error) {
	id, err := p.id("id")
	if err != nil {
		return Campanha{}, err
	}
	return um[Campanha](p.ctx, c, sqlCampanhas+` WHERE c.id=$1 GROUP BY c.id`, id)
}

func (p *Pedido) telaCampanha() error {
	c, err := p.campanhaDaRota(p.s.Banco)
	if err != nil {
		return err
	}
	type linha struct {
		Nome, Resultado, Origem, Justificativa, Departamento, Localizacao, Gestor string
	}
	f, err := p.lerFiltroPainel() // o painel abre a campanha com o departamento escolhido lá
	if err != nil {
		return err
	}
	l, err := lista[linha](p.ctx, p.s.Banco, `SELECT p.nome, r.resultado, r.origem, r.justificativa, r.departamento, r.localizacao, r.gestor FROM resultados r JOIN pessoas p ON p.id=r.pessoa_id WHERE r.campanha_id=$1 AND r.substituido_em IS NULL AND ($2::bigint=0 OR coalesce(p.area_id,-1)=$2) ORDER BY simples(p.nome), p.id`, c.ID, f.Area)
	if err != nil {
		return err
	}
	// a própria pessoa não aparece: ninguém registra o próprio resultado
	ps, err := lista[Escolhida](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, NULL::text AS area, false AS marcada, false AS fora FROM pessoas p WHERE p.situacao<>'desligado' AND p.id<>$1 ORDER BY simples(p.nome), p.id`, p.conta.PessoaID)
	if err != nil {
		return err
	}
	if err := p.auditar(p.s.Banco, "campanha.ver", alvo("campanha", c.ID), "ok"); err != nil {
		return err
	}
	usada, err := valor[bool](p.ctx, p.s.Banco, sqlCampanhaUsada, c.ID)
	if err != nil {
		return err
	}
	quantos := map[string]int{}
	for _, x := range l {
		quantos[x.Resultado]++
	}
	return p.mostrar("campanha", p.T("campanha.titulo"), map[string]any{"C": c, "Quantos": quantos, "Linhas": l, "Pessoas": ps, "Resultados": regras.Situacoes, "Futura": c.Data.After(p.Hoje), "PodeExcluir": !usada, "Area": f.NomeDaArea(p.Idioma)})
}

// resultadoPhishing é o que será gravado para uma pessoa.
type resultadoPhishing struct {
	pessoa                            int64
	resultado, origem, justificativa  string
	departamento, localizacao, gestor string
}

// registrarResultado grava o resultado de uma pessoa. O anterior, se houver, é substituído e seus pontos estornados.
func (p *Pedido) registrarResultado(tx pgx.Tx, c Campanha, r Regras, n resultadoPhishing) (bool, error) {
	pessoa := n.pessoa
	if pessoa == p.conta.PessoaID {
		return false, recusar("erro.proprio")
	}
	if err := p.travarPontos(tx, pessoa); err != nil {
		return false, err
	}
	antes, err := um[struct {
		ID        int64
		Resultado string
	}](p.ctx, tx, `SELECT id, resultado FROM resultados WHERE campanha_id=$1 AND pessoa_id=$2 AND substituido_em IS NULL`, c.ID, pessoa)
	if err != nil && err != errNaoExiste {
		return false, err
	}
	if err == nil {
		if antes.Resultado == n.resultado {
			return false, nil
		}
		if _, err := tx.Exec(p.ctx, `UPDATE resultados SET substituido_em=$2 WHERE id=$1`, antes.ID, p.Agora); err != nil {
			return false, err
		}
		if err := p.estornarSe(tx, pessoa, "resultado_id", antes.ID); err != nil {
			return false, err
		}
	}
	id, err := valor[int64](p.ctx, tx, `INSERT INTO resultados (campanha_id, pessoa_id, resultado, origem, justificativa, departamento, localizacao, gestor, conta_id, criado_em) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10) RETURNING id`,
		c.ID, pessoa, n.resultado, n.origem, n.justificativa, n.departamento, n.localizacao, n.gestor, p.conta.ID, p.Agora)
	if err != nil {
		return false, err
	}
	if err := p.auditar(tx, "campanha.resultado", fmt.Sprintf("campanha:%d resultado:%d pessoa:%d", c.ID, id, pessoa), "ok"); err != nil {
		return false, err
	}
	return true, p.lancar(tx, lancamento{pessoa: pessoa, valor: r.Phishing(n.resultado), fato: c.Data, origem: "phishing", resultado: &id})
}

func (p *Pedido) registrarManual() error {
	pessoa, err := p.numeroID("pessoa")
	if err != nil {
		return err
	}
	res, err := p.escolha("resultado", regras.Situacoes...)
	if err != nil {
		return err
	}
	just, err := p.texto("justificativa", 500, true)
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		c, err := p.campanhaDaRota(tx)
		if err != nil {
			return err
		}
		if c.Data.After(p.Hoje) {
			return recusar("campanha.futura")
		}
		ok, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM pessoas WHERE id=$1 AND situacao<>'desligado')`, pessoa)
		if err != nil {
			return err
		}
		if !ok {
			return recusar("erro.selecao")
		}
		r, err := p.regras(tx)
		if err != nil {
			return err
		}
		nova, err := p.registrarResultado(tx, c, r, resultadoPhishing{pessoa: pessoa, resultado: res, origem: "manual", justificativa: just})
		if err == nil && !nova {
			return recusar("campanha.igual")
		}
		return err
	}), p.r.URL.Path, "geral.salvo")
}

// linhaPhishing é a prévia de uma pessoa do arquivo.
type linhaPhishing struct {
	Email        string `json:"e"`
	PessoaID     int64  `json:"p"`
	Nome         string `json:"n,omitempty"`
	Resultado    string `json:"r"`
	Antes        string `json:"a,omitempty"`
	Propria      bool   `json:"x,omitempty"`
	Departamento string `json:"d,omitempty"`
	Localizacao  string `json:"l,omitempty"`
	Gestor       string `json:"g,omitempty"`
}

// previaPhishing é o que fica guardado até a confirmação.
type previaPhishing struct {
	Ignoradas  []regras.Ignorada `json:"ignoradas"`
	SemReceber int               `json:"sem"`
	Linhas     []linhaPhishing   `json:"linhas"`
}

// Vale diz se a linha será registrada.
func (l linhaPhishing) Vale() bool { return l.PessoaID != 0 && !l.Propria && l.Antes != l.Resultado }

func (p *Pedido) importarPhishing() error {
	base := "/gestao/phishing/" + p.r.PathValue("id")
	rec, err := p.receber("arquivo", map[string]int64{"memoria": 5 * mega})
	if err != nil {
		return voltaPara(err, base)
	}
	c, err := p.campanhaDaRota(p.s.Banco)
	if err != nil {
		return err
	}
	if rec == nil {
		return voltaPara(recusar("erro.sem_arquivo"), base)
	}
	if c.Data.After(p.Hoje) {
		return voltaPara(recusar("campanha.futura"), base)
	}
	arq, err := regras.ResultadosPhishing(rec.bytes)
	if err != nil {
		return voltaPara(erroCSV(err), base)
	}
	emails := make([]string, len(arq.Pessoas))
	for i, x := range arq.Pessoas {
		emails[i] = x.Email
	}
	type pessoa struct {
		ID          int64
		Email, Nome string
		Antes       string
	}
	ps, err := lista[pessoa](p.ctx, p.s.Banco, `SELECT p.id, p.email, p.nome, coalesce(r.resultado,'') AS antes FROM pessoas p LEFT JOIN resultados r ON r.pessoa_id=p.id AND r.campanha_id=$2 AND r.substituido_em IS NULL
		WHERE p.email = ANY($1) AND p.situacao<>'desligado'`, emails, c.ID)
	if err != nil {
		return err
	}
	por := map[string]pessoa{}
	for _, x := range ps {
		por[x.Email] = x
	}
	dados := previaPhishing{Ignoradas: arq.Ignoradas, SemReceber: arq.SemReceber}
	for _, x := range arq.Pessoas {
		q := por[x.Email]
		n := linhaPhishing{Email: x.Email, PessoaID: q.ID, Nome: q.Nome, Resultado: x.Situacao(), Antes: q.Antes, Propria: q.ID != 0 && q.ID == p.conta.PessoaID,
			Departamento: x.Departamento, Localizacao: x.Localizacao, Gestor: x.Gestor}
		if n.PessoaID == 0 {
			n.Nome = x.Nome // ajuda a achar quem está com o e-mail errado
		}
		dados.Linhas = append(dados.Linhas, n)
	}
	b, err := json.Marshal(dados)
	if err != nil {
		return err
	}
	var id int64
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.limparPrevias(tx); err != nil {
			return err
		}
		id, err = valor[int64](p.ctx, tx, `INSERT INTO importacoes (campanha_id, tipo, conta_id, linhas, criada_em) VALUES ($1,'phishing',$2,$3,$4) RETURNING id`, c.ID, p.conta.ID, b, p.Agora)
		return err
	})
	return p.seguido(err, fmt.Sprintf("%s/importacoes/%d", base, id), "")
}

func (p *Pedido) lerPreviaPhishing(c Consultor, trava string) (id int64, d previaPhishing, err error) {
	camp, err := p.id("id")
	if err != nil {
		return 0, d, err
	}
	if id, err = p.id("importacao"); err != nil {
		return 0, d, err
	}
	b, err := valor[[]byte](p.ctx, c, `SELECT linhas FROM importacoes WHERE id=$1 AND campanha_id=$2 AND conta_id=$3 AND linhas IS NOT NULL AND confirmada_em IS NULL AND criada_em > $4 `+trava,
		id, camp, p.conta.ID, p.Agora.Add(-prazoImportacao))
	if err != nil {
		return id, d, err
	}
	return id, d, json.Unmarshal(b, &d)
}

func (p *Pedido) telaPreviaPhishing() error {
	c, err := p.campanhaDaRota(p.s.Banco)
	if err != nil {
		return err
	}
	_, d, err := p.lerPreviaPhishing(p.s.Banco, "")
	if err != nil {
		return err
	}
	boas := 0
	for _, x := range d.Linhas {
		if x.Vale() {
			boas++
		}
	}
	return p.mostrar("campanha_previa", p.T("importar.titulo"), map[string]any{"C": c, "P": d, "Boas": boas, "Ignoradas": d.Ignoradas})
}

func (p *Pedido) confirmarPhishing() error {
	base := "/gestao/phishing/" + p.r.PathValue("id")
	novas, iguais := 0, 0
	err := p.tx(func(tx pgx.Tx) error {
		id, d, err := p.lerPreviaPhishing(tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		c, err := p.campanhaDaRota(tx)
		if err != nil {
			return err
		}
		r, err := p.regras(tx)
		if err != nil {
			return err
		}
		slices.SortFunc(d.Linhas, func(a, b linhaPhishing) int { return cmp.Compare(a.PessoaID, b.PessoaID) })
		for _, x := range d.Linhas {
			if x.PessoaID == 0 || x.PessoaID == p.conta.PessoaID {
				continue
			}
			nova, err := p.registrarResultado(tx, c, r, resultadoPhishing{pessoa: x.PessoaID, resultado: x.Resultado, origem: "csv", departamento: x.Departamento, localizacao: x.Localizacao, gestor: x.Gestor})
			if err != nil {
				return err
			}
			if nova {
				novas++
			} else {
				iguais++
			}
		}
		if _, err := tx.Exec(p.ctx, `UPDATE importacoes SET confirmada_em=$2, linhas=NULL WHERE id=$1`, id, p.Agora); err != nil {
			return err
		}
		return p.auditar(tx, "importacao.confirmar", fmt.Sprintf("campanha:%d importacao:%d", c.ID, id), "ok", "resultados de phishing")
	})
	return p.seguido(voltaPara(err, base), base, "presenca.registradas", novas, iguais)
}

// modeloPhishing entrega a planilha com as colunas certas e uma linha de exemplo.
func (p *Pedido) modeloPhishing() error {
	var cab []string
	for _, c := range []string{"nome", "email", "departamento", "localizacao", "gestor", "recebeu", "clicou", "submeteu", "reportou"} {
		cab = append(cab, p.T("modelo."+c))
	}
	sim, nao := p.T("geral.sim"), p.T("geral.nao")
	linhas := [][]string{cab, {"Pessoa Exemplo", "pessoa@exemplo.test", "Financeiro", "São Paulo", "Gestor Exemplo", sim, sim, nao, sim}}
	if p.q("formato") == "csv" {
		return p.csv("modelo-phishing.csv", linhas)
	}
	b, err := regras.Planilha("Phishing", linhas)
	if err != nil {
		return err
	}
	p.baixar("modelo-phishing.xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	_, _ = p.w.Write(b) // quem pediu pode desistir do download
	return nil
}
