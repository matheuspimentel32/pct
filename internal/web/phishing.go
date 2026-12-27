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

var resultadosPhishing = []string{"reportou", "ignorou", "clicou", "informou"}

// Campanha é uma simulação de phishing, com a contagem dos resultados.
type Campanha struct {
	ID                                  int64
	Nome                                string
	Data                                time.Time
	Reportou, Ignorou, Clicou, Informou int
}

const sqlCampanhas = `SELECT c.id, c.nome, c.data, count(*) FILTER (WHERE r.resultado='reportou')::int AS reportou, count(*) FILTER (WHERE r.resultado='ignorou')::int AS ignorou,
	count(*) FILTER (WHERE r.resultado='clicou')::int AS clicou, count(*) FILTER (WHERE r.resultado='informou')::int AS informou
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
		var err error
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
		Nome, Resultado, Origem, Justificativa string
	}
	l, err := lista[linha](p.ctx, p.s.Banco, `SELECT p.nome, r.resultado, r.origem, r.justificativa FROM resultados r JOIN pessoas p ON p.id=r.pessoa_id WHERE r.campanha_id=$1 AND r.substituido_em IS NULL ORDER BY simples(p.nome), p.id`, c.ID)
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
	return p.mostrar("campanha", p.T("campanha.titulo"), map[string]any{"C": c, "Linhas": l, "Pessoas": ps, "Resultados": resultadosPhishing, "Futura": c.Data.After(p.Hoje)})
}

// registrarResultado grava o resultado de uma pessoa. O anterior, se houver, é substituído e seus pontos estornados.
func (p *Pedido) registrarResultado(tx pgx.Tx, c Campanha, r Regras, pessoa int64, resultado, origem, justificativa string) (bool, error) {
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
		if antes.Resultado == resultado {
			return false, nil
		}
		if _, err := tx.Exec(p.ctx, `UPDATE resultados SET substituido_em=$2 WHERE id=$1`, antes.ID, p.Agora); err != nil {
			return false, err
		}
		if err := p.estornarSe(tx, pessoa, "resultado_id", antes.ID); err != nil {
			return false, err
		}
	}
	id, err := valor[int64](p.ctx, tx, `INSERT INTO resultados (campanha_id, pessoa_id, resultado, origem, justificativa, conta_id, criado_em) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
		c.ID, pessoa, resultado, origem, justificativa, p.conta.ID, p.Agora)
	if err != nil {
		return false, err
	}
	if err := p.auditar(tx, "campanha.resultado", fmt.Sprintf("campanha:%d resultado:%d pessoa:%d", c.ID, id, pessoa), "ok"); err != nil {
		return false, err
	}
	return true, p.lancar(tx, lancamento{pessoa: pessoa, valor: r.Phishing(resultado), fato: c.Data, origem: "phishing", resultado: &id})
}

func (p *Pedido) registrarManual() error {
	pessoa, err := p.numeroID("pessoa")
	if err != nil {
		return err
	}
	res, err := p.escolha("resultado", resultadosPhishing...)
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
		nova, err := p.registrarResultado(tx, c, r, pessoa, res, "manual", just)
		if err == nil && !nova {
			return recusar("campanha.igual")
		}
		return err
	}), p.r.URL.Path, "geral.salvo")
}

// linhaPhishing é a prévia de uma linha do CSV.
type linhaPhishing struct {
	Email     string `json:"e"`
	PessoaID  int64  `json:"p"`
	Nome      string `json:"n,omitempty"`
	Resultado string `json:"r"`
	Antes     string `json:"a,omitempty"`
	Propria   bool   `json:"x,omitempty"`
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
	l, ruins, err := regras.ResultadosPhishing(rec.bytes)
	if err != nil {
		return voltaPara(erroCSV(err), base)
	}
	emails := make([]string, len(l))
	for i, x := range l {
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
	dados := struct {
		Ruins  int             `json:"ruins"`
		Linhas []linhaPhishing `json:"linhas"`
	}{Ruins: ruins}
	for _, x := range l {
		q := por[x.Email]
		dados.Linhas = append(dados.Linhas, linhaPhishing{Email: x.Email, PessoaID: q.ID, Nome: q.Nome, Resultado: x.Resultado, Antes: q.Antes, Propria: q.ID != 0 && q.ID == p.conta.PessoaID})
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

func (p *Pedido) lerPreviaPhishing(c Consultor, trava string) (id int64, ruins int, l []linhaPhishing, err error) {
	camp, err := p.id("id")
	if err != nil {
		return 0, 0, nil, err
	}
	if id, err = p.id("importacao"); err != nil {
		return 0, 0, nil, err
	}
	b, err := valor[[]byte](p.ctx, c, `SELECT linhas FROM importacoes WHERE id=$1 AND campanha_id=$2 AND conta_id=$3 AND linhas IS NOT NULL AND confirmada_em IS NULL AND criada_em > $4 `+trava,
		id, camp, p.conta.ID, p.Agora.Add(-prazoImportacao))
	if err != nil {
		return id, 0, nil, err
	}
	var d struct {
		Ruins  int             `json:"ruins"`
		Linhas []linhaPhishing `json:"linhas"`
	}
	err = json.Unmarshal(b, &d)
	return id, d.Ruins, d.Linhas, err
}

func (p *Pedido) telaPreviaPhishing() error {
	c, err := p.campanhaDaRota(p.s.Banco)
	if err != nil {
		return err
	}
	_, ruins, l, err := p.lerPreviaPhishing(p.s.Banco, "")
	if err != nil {
		return err
	}
	boas := 0
	for _, x := range l {
		if x.Vale() {
			boas++
		}
	}
	return p.mostrar("campanha_previa", p.T("importar.titulo"), map[string]any{"C": c, "Linhas": l, "Boas": boas, "Ruins": ruins})
}

func (p *Pedido) confirmarPhishing() error {
	base := "/gestao/phishing/" + p.r.PathValue("id")
	novas, iguais := 0, 0
	err := p.tx(func(tx pgx.Tx) error {
		id, _, l, err := p.lerPreviaPhishing(tx, "FOR UPDATE")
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
		slices.SortFunc(l, func(a, b linhaPhishing) int { return cmp.Compare(a.PessoaID, b.PessoaID) })
		for _, x := range l {
			if x.PessoaID == 0 || x.PessoaID == p.conta.PessoaID {
				continue
			}
			nova, err := p.registrarResultado(tx, c, r, x.PessoaID, x.Resultado, "csv", "")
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
