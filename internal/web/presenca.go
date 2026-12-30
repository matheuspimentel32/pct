package web

import (
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
)

// baixar prepara a resposta para um arquivo gerado na hora. O nome vem sempre do código.
func (p *Pedido) baixar(nome, tipo string) {
	h := p.w.Header()
	h.Set("Content-Type", tipo)
	h.Set("Content-Disposition", `attachment; filename="`+nome+`"`)
}

// csv envia uma planilha, com as células protegidas contra fórmula.
func (p *Pedido) csv(nome string, linhas [][]string) error {
	p.baixar(nome, "text/csv; charset=utf-8")
	if _, err := p.w.Write([]byte("\xef\xbb\xbf")); err != nil {
		return nil // quem pediu desistiu do download
	}
	w := csv.NewWriter(p.w)
	if p.Idioma == ptBR {
		w.Comma = ';' // o Excel em português separa por ponto e vírgula
	}
	for _, l := range linhas {
		for i := range l {
			l[i] = regras.CelulaSegura(l[i])
		}
		if err := w.Write(l); err != nil {
			return nil
		}
	}
	w.Flush()
	return nil
}

func (p *Pedido) telaPresenca() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	type linha struct {
		ID      int64
		Pessoa  int64
		Nome    string
		Dia     time.Time
		Origem  string
		Valida  bool
		Detalhe string
		Conta   string
		Fora    bool
	}
	l, err := lista[linha](p.ctx, p.s.Banco, `SELECT c.id, p.id AS pessoa, p.nome, c.dia, c.origem, c.valida, c.detalhe, (SELECT coalesce(q.nome, k.login) FROM contas k LEFT JOIN pessoas q ON q.id=k.pessoa_id WHERE k.id=c.conta_id) AS conta,
		NOT EXISTS (SELECT 1 FROM publico b WHERE b.treino_id=c.treino_id AND b.pessoa_id=p.id) AS fora
		FROM conclusoes c JOIN pessoas p ON p.id=c.pessoa_id WHERE c.treino_id=$1 AND c.origem <> 'online' AND c.excluida_em IS NULL ORDER BY c.dia DESC, simples(p.nome), c.id`, t.ID)
	if err != nil {
		return err
	}
	// a própria pessoa não aparece: ninguém registra a própria presença
	ps, err := lista[Escolhida](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, false AS marcada,
		NOT EXISTS (SELECT 1 FROM publico b WHERE b.treino_id=$1 AND b.pessoa_id=p.id) AS fora
		FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id WHERE p.situacao='ativo' AND p.id<>$2 ORDER BY simples(p.nome), p.id`, t.ID, p.conta.PessoaID)
	if err != nil {
		return err
	}
	quando := t.Data
	if quando.After(p.Hoje) {
		quando = p.Hoje
	}
	return p.mostrar("presenca", p.T("presenca.titulo"), map[string]any{"T": t, "Linhas": l, "Pessoas": ps, "Quando": quando, "Eu": p.conta.PessoaID, "Aba": "presenca"})
}

// desdeATurma recusa presença de antes da turma. Sem isto, a mesma pessoa pontuaria também por uma data que não existiu.
func (p *Pedido) desdeATurma(t Treino, dia time.Time) error {
	if dia.Before(t.Data) {
		return recusar("presenca.antes", p.Data(t.Data))
	}
	return nil
}

func (p *Pedido) registrarPresenca() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	ids, err := p.ids("pessoa")
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return recusar("presenca.ninguem")
	}
	slices.Sort(ids) // sempre na mesma ordem: dois registros juntos não travam um ao outro
	dia, err := p.dataPassada("quando")
	if err != nil {
		return err
	}
	just, err := p.texto("justificativa", 500, true)
	if err != nil {
		return err
	}
	novas, repetidas := 0, 0
	err = p.tx(func(tx pgx.Tx) error {
		t, err := lerTreino(p.ctx, tx, id)
		if err != nil {
			return err
		}
		if err := p.desdeATurma(t, dia); err != nil {
			return err
		}
		for _, x := range ids {
			if x == p.conta.PessoaID {
				return recusar("erro.proprio")
			}
			ok, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM pessoas WHERE id=$1 AND situacao='ativo')`, x)
			if err != nil {
				return err
			}
			if !ok {
				return recusar("erro.selecao")
			}
			nova, err := p.concluir(tx, conclusao{t, x, dia, "manual", true, just})
			if err != nil {
				return err
			}
			if nova {
				novas++
			} else {
				repetidas++
			}
		}
		return nil
	})
	return p.seguido(err, p.r.URL.Path, "presenca.registradas", novas, repetidas)
}

// excluirPresenca guarda a linha com a marca de exclusão, para o histórico.
func (p *Pedido) excluirPresenca() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	con, err := p.id("conclusao")
	if err != nil {
		return err
	}
	volta := "/gestao/treinos/" + p.r.PathValue("id") + "/presenca"
	err = p.tx(func(tx pgx.Tx) error {
		pessoa, err := valor[int64](p.ctx, tx, `SELECT pessoa_id FROM conclusoes WHERE id=$1 AND treino_id=$2 AND origem<>'online' AND excluida_em IS NULL FOR UPDATE`, con, id)
		if err != nil {
			return err
		}
		if pessoa == p.conta.PessoaID {
			return recusar("erro.proprio")
		}
		if _, err := tx.Exec(p.ctx, `UPDATE conclusoes SET excluida_em=$2, excluida_por=$3 WHERE id=$1`, con, p.Agora, p.conta.ID); err != nil {
			return err
		}
		if err := p.estornarSe(tx, pessoa, "conclusao_id", con); err != nil {
			return err
		}
		return p.auditar(tx, "presenca.excluir", fmt.Sprintf("conclusao:%d treino:%d", con, id), "ok")
	})
	return p.seguido(voltaPara(err, volta), volta, "geral.excluido")
}

const prazoImportacao = time.Hour

// limparPrevias apaga os e-mails guardados em prévias que não servem mais.
func (p *Pedido) limparPrevias(tx pgx.Tx) error {
	_, err := tx.Exec(p.ctx, `UPDATE importacoes SET linhas=NULL WHERE linhas IS NOT NULL AND (conta_id=$1 OR criada_em < $2)`, p.conta.ID, p.Agora.Add(-prazoImportacao))
	return err
}

// linhaImportada é o resultado da prévia para uma pessoa. O que não achou cadastro fica só com o e-mail.
type linhaImportada struct {
	Email    string `json:"e"`
	PessoaID int64  `json:"p"`
	Nome     string `json:"n"`
	Segundos int    `json:"s,omitempty"`
	Acertos  int    `json:"a,omitempty"`
	Total    int    `json:"t,omitempty"`
	Valida   bool   `json:"v"`
	Fora     bool   `json:"f,omitempty"`
	Propria  bool   `json:"x,omitempty"`
	// Ignorada só vem numa linha que não pôde ser lida; os outros campos ficam vazios.
	Ignorada *regras.Ignorada `json:"i,omitempty"`
}

// Minutos arredonda para baixo.
func (l linhaImportada) Minutos() int { return l.Segundos / 60 }

func erroCSV(err error) error {
	switch {
	case errors.Is(err, regras.ErrColunas):
		return recusar("importar.colunas")
	case errors.Is(err, regras.ErrVazio):
		return recusar("importar.vazio")
	case errors.Is(err, regras.ErrAntigo):
		return recusar("importar.antigo")
	}
	return recusar("importar.ilegivel")
}

func (p *Pedido) importarTeams() error { return p.importar("teams", "/presenca") }
func (p *Pedido) importarNotas() error { return p.importar("notas", "/questionario") }

// importar lê o arquivo e mostra a prévia. Nada é registrado antes da confirmação.
func (p *Pedido) importar(tipo, aba string) error {
	base := "/gestao/treinos/" + p.r.PathValue("id")
	rec, err := p.receber("arquivo", map[string]int64{"memoria": 5 * mega})
	if err != nil {
		return voltaPara(err, base+aba)
	}
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	if rec == nil {
		return voltaPara(recusar("erro.sem_arquivo"), base+aba)
	}
	var linhas []linhaImportada
	var fora []regras.Ignorada
	if tipo == "teams" {
		l, ig, err := regras.PresencasTeams(rec.bytes)
		if err != nil {
			return voltaPara(erroCSV(err), base+aba)
		}
		fora = ig
		for _, x := range l {
			// vale quem ficou pelo menos metade da duração do treinamento
			linhas = append(linhas, linhaImportada{Email: x.Email, Segundos: x.Segundos, Valida: x.Segundos*2 >= t.Duracao*60})
		}
	} else {
		l, ig, err := regras.Notas(rec.bytes)
		if err != nil {
			return voltaPara(erroCSV(err), base+aba)
		}
		fora = ig
		for _, x := range l {
			linhas = append(linhas, linhaImportada{Email: x.Email, Acertos: x.Acertos, Total: x.Total, Valida: x.Acertos*100 >= t.QMinimo*x.Total})
		}
	}
	emails := make([]string, len(linhas))
	for i, l := range linhas {
		emails[i] = l.Email
	}
	type pessoa struct {
		ID    int64
		Email string
		Nome  string
		Fora  bool
	}
	ps, err := lista[pessoa](p.ctx, p.s.Banco, `SELECT p.id, p.email, p.nome, NOT EXISTS (SELECT 1 FROM publico b WHERE b.treino_id=$2 AND b.pessoa_id=p.id) AS fora
		FROM pessoas p WHERE p.email = ANY($1) AND p.situacao <> 'desligado'`, emails, t.ID)
	if err != nil {
		return err
	}
	por := map[string]pessoa{}
	for _, x := range ps {
		por[x.Email] = x
	}
	for i := range linhas {
		if x, ok := por[linhas[i].Email]; ok {
			linhas[i].PessoaID, linhas[i].Nome, linhas[i].Fora, linhas[i].Propria = x.ID, x.Nome, x.Fora, x.ID == p.conta.PessoaID
		}
	}
	for _, x := range fora {
		linhas = append(linhas, linhaImportada{Ignorada: &x})
	}
	b, err := json.Marshal(linhas)
	if err != nil {
		return err
	}
	var id int64
	err = p.tx(func(tx pgx.Tx) error {
		if err := p.limparPrevias(tx); err != nil {
			return err
		}
		var err error
		id, err = valor[int64](p.ctx, tx, `INSERT INTO importacoes (treino_id, tipo, conta_id, linhas, criada_em) VALUES ($1,$2,$3,$4,$5) RETURNING id`, t.ID, tipo, p.conta.ID, b, p.Agora)
		return err
	})
	if err != nil {
		return err
	}
	return p.ir(base+"/importacoes/"+strconv.FormatInt(id, 10), "")
}

type importacao struct {
	ID     int64
	Tipo   string
	Linhas []byte
}

// lerImportacao só devolve a prévia a quem enviou, uma vez e por tempo limitado. As linhas ignoradas vêm separadas.
func (p *Pedido) lerImportacao(c Consultor, trava string) (importacao, []linhaImportada, []regras.Ignorada, error) {
	treino, err := p.id("id")
	if err != nil {
		return importacao{}, nil, nil, err
	}
	id, err := p.id("importacao")
	if err != nil {
		return importacao{}, nil, nil, err
	}
	x, err := um[importacao](p.ctx, c, `SELECT id, tipo, linhas FROM importacoes WHERE id=$1 AND treino_id=$2 AND conta_id=$3 AND linhas IS NOT NULL AND confirmada_em IS NULL AND criada_em > $4 `+trava,
		id, treino, p.conta.ID, p.Agora.Add(-prazoImportacao))
	if err != nil {
		return x, nil, nil, err
	}
	var todas, l []linhaImportada
	var fora []regras.Ignorada
	if err := json.Unmarshal(x.Linhas, &todas); err != nil {
		return x, nil, nil, err
	}
	for _, i := range todas {
		if i.Ignorada != nil {
			fora = append(fora, *i.Ignorada)
		} else {
			l = append(l, i)
		}
	}
	return x, l, fora, nil
}

func (p *Pedido) telaImportacao() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	x, l, fora, err := p.lerImportacao(p.s.Banco, "")
	if err != nil {
		return err
	}
	boas := 0
	for _, i := range l {
		if i.PessoaID != 0 && !i.Propria && i.Valida {
			boas++
		}
	}
	quando := t.Data
	if quando.After(p.Hoje) {
		quando = p.Hoje
	}
	aba := "presenca"
	if x.Tipo == "notas" {
		aba = "questionario"
	}
	return p.mostrar("importacao", p.T("importar.titulo"), map[string]any{"T": t, "I": x, "Linhas": l, "Ignoradas": fora, "Boas": boas, "Quando": quando, "Aba": aba})
}

func (p *Pedido) confirmarImportacao() error {
	base := "/gestao/treinos/" + p.r.PathValue("id")
	dia, err := p.dataPassada("quando")
	if err != nil {
		return voltaPara(err, base+"/importacoes/"+p.r.PathValue("importacao"))
	}
	novas, repetidas := 0, 0
	volta := base + "/presenca"
	err = p.tx(func(tx pgx.Tx) error {
		x, l, fora, err := p.lerImportacao(tx, "FOR UPDATE")
		if err != nil {
			return err
		}
		tid, _ := p.id("id")
		t, err := lerTreino(p.ctx, tx, tid)
		if err != nil {
			return err
		}
		if x.Tipo == "teams" { // notas são resultados antigos e podem ser de antes da turma
			if err := p.desdeATurma(t, dia); err != nil {
				return voltaPara(err, base+"/importacoes/"+p.r.PathValue("importacao"))
			}
		}
		slices.SortFunc(l, func(a, b linhaImportada) int { return cmp.Compare(a.PessoaID, b.PessoaID) })
		for _, i := range l {
			// quem importou não registra o próprio resultado
			if i.PessoaID == 0 || i.PessoaID == p.conta.PessoaID {
				continue
			}
			det := p.T("importar.detalhe_teams", i.Minutos())
			if x.Tipo == "notas" {
				det = p.T("importar.detalhe_notas", i.Acertos, i.Total)
				if !i.Valida {
					continue // nota abaixo do mínimo não vira registro
				}
			}
			nova, err := p.concluir(tx, conclusao{t, i.PessoaID, dia, x.Tipo, i.Valida, det})
			if err != nil {
				return err
			}
			if nova {
				novas++
			} else {
				repetidas++
			}
		}
		if _, err := tx.Exec(p.ctx, `UPDATE importacoes SET confirmada_em=$2, linhas=NULL WHERE id=$1`, x.ID, p.Agora); err != nil {
			return err
		}
		return p.auditar(tx, "importacao.confirmar", fmt.Sprintf("treino:%d importacao:%d", tid, x.ID), "ok", fmt.Sprintf("tipo: %s; registros novos: %d; repetidos: %d; linhas ignoradas: %d", x.Tipo, novas, repetidas, len(fora)))
	})
	return p.seguido(voltaPara(err, volta), volta, "presenca.registradas", novas, repetidas)
}
