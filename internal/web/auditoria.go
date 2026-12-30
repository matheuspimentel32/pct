package web

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"
)

const porPagina = 100

// registroLido é a linha da auditoria pronta para a tela e para o SIEM.
type registroLido struct {
	ID        int64
	Quando    time.Time
	ContaID   *int64
	Nome      *string
	Usuario   *string // e-mail ou login
	Acao      string
	Alvo      string
	Detalhe   string
	Resultado string
	IP        string
	Navegador string
	Rota      string
	Pedido    string
	Posicao   int64 // lugar na trilha
	Hash      []byte
}

// Gravidade vai de 1 a 10.
func (r registroLido) Gravidade() int { return gravidade(r.Acao, r.Resultado) }

const sqlAuditoria = `SELECT a.id, a.quando, a.conta_id, coalesce(p.nome, c.login) AS nome, coalesce(p.email, c.login) AS usuario,
	a.acao, a.alvo, a.detalhe, a.resultado, a.ip, a.navegador, a.rota, a.pedido, coalesce(e.posicao,0) AS posicao, e.hash
	FROM auditoria a LEFT JOIN auditoria_elos e ON e.auditoria_id=a.id LEFT JOIN contas c ON c.id=a.conta_id LEFT JOIN pessoas p ON p.id=c.pessoa_id`

// tabelasAlvo diz onde achar o nome de cada tipo de alvo. Os outros tipos aparecem só com o número.
var tabelasAlvo = map[string]string{
	"pessoa": `SELECT id, nome FROM pessoas`, "treino": `SELECT id, titulo AS nome FROM treinos`, "area": `SELECT id, nome FROM areas`,
	"tema": `SELECT id, nome FROM temas`, "campanha": `SELECT id, nome FROM campanhas`, "tipo": `SELECT id, nome FROM tipos_reporte`, "ciclo": `SELECT id, nome FROM ciclos`, "arquivo": `SELECT id, nome FROM arquivos`,
	"conta": `SELECT c.id, coalesce(p.nome, c.login) AS nome FROM contas c LEFT JOIN pessoas p ON p.id=c.pessoa_id`,
}

// partesAlvo separa "treino:3 pessoa:5" em tipo e número. O que não tiver essa forma volta inteiro no tipo.
func partesAlvo(alvo string) (l []struct {
	Tipo string
	ID   int64
}) {
	for _, x := range strings.Fields(alvo) {
		t, n, _ := strings.Cut(x, ":")
		id, err := strconv.ParseInt(n, 10, 64)
		if _, ok := textos[ptBR]["alvo."+t]; err != nil || !ok {
			t, id = x, 0
		}
		l = append(l, struct {
			Tipo string
			ID   int64
		}{t, id})
	}
	return
}

// nomesDosAlvos troca os números pelos nomes atuais, com uma consulta por tipo.
func nomesDosAlvos(ctx context.Context, c Consultor, i Idioma, linhas []registroLido) (map[int64]string, error) {
	ids := map[string][]int64{}
	for _, l := range linhas {
		for _, x := range partesAlvo(l.Alvo) {
			if tabelasAlvo[x.Tipo] != "" {
				ids[x.Tipo] = append(ids[x.Tipo], x.ID)
			}
		}
	}
	nomes := map[string]string{}
	for t, l := range ids {
		type par struct {
			ID   int64
			Nome string
		}
		ps, err := lista[par](ctx, c, `SELECT * FROM (`+tabelasAlvo[t]+`) x WHERE id = ANY($1)`, l)
		if err != nil {
			return nil, err
		}
		for _, x := range ps {
			nomes[alvo(t, x.ID)] = x.Nome
		}
	}
	r := map[int64]string{}
	for _, l := range linhas {
		var ts []string
		for _, x := range partesAlvo(l.Alvo) {
			switch n := nomes[alvo(x.Tipo, x.ID)]; {
			case x.ID == 0:
				ts = append(ts, x.Tipo)
			case n != "":
				ts = append(ts, i.T("alvo."+x.Tipo)+": "+n)
			default:
				ts = append(ts, i.T("alvo."+x.Tipo)+" #"+strconv.FormatInt(x.ID, 10))
			}
		}
		r[l.ID] = strings.Join(ts, ", ")
	}
	return r, nil
}

// acoesAuditadas lista as ações que têm nome no dicionário, em ordem alfabética do nome.
func (i Idioma) acoesAuditadas() (l [][2]string) {
	for k, v := range textos[string(i)] {
		if a, ok := strings.CutPrefix(k, "acao."); ok {
			l = append(l, [2]string{a, v})
		}
	}
	slices.SortFunc(l, func(a, b [2]string) int { return strings.Compare(a[1], b[1]) })
	return
}

func (p *Pedido) telaAuditoria() error {
	f := map[string]string{}
	for _, k := range []string{"acao", "quem", "resultado", "de", "ate"} {
		f[k] = p.q(k)
	}
	dia := func(k string, mais int) *time.Time {
		d, err := time.ParseInLocation("2006-01-02", f[k], fuso)
		if err != nil {
			f[k] = ""
			return nil
		}
		d = d.AddDate(0, 0, mais)
		return &d
	}
	de, ate := dia("de", 0), dia("ate", 1)
	l, err := lista[registroLido](p.ctx, p.s.Banco, sqlAuditoria+`
		WHERE ($1 = '' OR a.acao = $1) AND ($2::bigint = 0 OR a.id < $2) AND ($3 = '' OR a.resultado = $3)
		AND ($4 = '' OR strpos(simples(coalesce(p.nome, '')||' '||coalesce(p.email, c.login, '')||' '||a.ip), simples($4)) > 0)
		AND ($5::timestamptz IS NULL OR a.quando >= $5) AND ($6::timestamptz IS NULL OR a.quando < $6)
		ORDER BY a.id DESC LIMIT $7`, f["acao"], p.qid("antes"), f["resultado"], f["quem"], de, ate, porPagina)
	if err != nil {
		return err
	}
	alvos, err := nomesDosAlvos(p.ctx, p.s.Banco, p.Idioma, l)
	if err != nil {
		return err
	}
	mais := ""
	if len(l) == porPagina {
		q := p.r.URL.Query()
		q.Set("antes", strconv.FormatInt(l[len(l)-1].ID, 10))
		mais = "/auditoria?" + q.Encode()
	}
	v, err := p.ultimaVerificacao()
	if err != nil {
		return err
	}
	return p.mostrar("auditoria", p.T("auditoria.titulo"), map[string]any{"Verificacao": v, "Linhas": l, "Alvos": alvos, "F": f, "Acoes": p.acoesAuditadas(), "Mais": mais})
}

// Acao devolve o nome da ação, ou o código de uma ação antiga que não existe mais.
func (i Idioma) Acao(codigo string) string {
	if v, ok := textos[string(i)]["acao."+codigo]; ok {
		return v
	}
	return codigo
}
