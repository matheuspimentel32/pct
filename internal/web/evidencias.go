package web

import (
	"archive/zip"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/csv"
	"fmt"
	"html/template"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
)

// O pacote de evidências reúne o que o sistema guarda sobre uma pessoa em um período. É montado na memória e enviado direto:
// nada passa pelo disco do servidor nem fica guardado depois do download.

// assunto é uma tabela do pacote: vira um CSV e uma parte do resumo.
type assunto struct {
	Chave     string // também dá nome ao arquivo
	Cabecalho []string
	Linhas    [][]string
}

type arquivoPacote struct {
	Nome     string
	conteudo []byte
}

func (a arquivoPacote) Hash() string { return fmt.Sprintf("%x", sha256.Sum256(a.conteudo)) }

// sqlQuem dá o nome de quem fez, pela coluna da conta. A coluna vem sempre do código.
func sqlQuem(coluna string) string {
	return `coalesce((SELECT coalesce(q.nome, k.login) FROM contas k LEFT JOIN pessoas q ON q.id=k.pessoa_id WHERE k.id=` + coluna + `),'')`
}

// sqlMaterial é a versão do material de uma conclusão online: a do andamento que terminou naquele dia.
const sqlMaterial = `(SELECT d.material FROM andamentos d WHERE c.origem='online' AND d.treino_id=c.treino_id AND d.pessoa_id=c.pessoa_id AND (d.concluida_em AT TIME ZONE 'America/Sao_Paulo')::date=c.dia ORDER BY d.id DESC LIMIT 1)`

// escreverCSV protege cada célula contra fórmula. O português separa por ponto e vírgula, como o Excel espera.
func escreverCSV(w io.Writer, i Idioma, linhas [][]string) error {
	if _, err := w.Write([]byte("\xef\xbb\xbf")); err != nil {
		return err
	}
	c := csv.NewWriter(w)
	if i == ptBR {
		c.Comma = ';'
	}
	for _, l := range linhas {
		s := make([]string, len(l))
		for n := range l {
			s[n] = regras.CelulaSegura(l[n])
		}
		if err := c.Write(s); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}

// evidencias lê tudo em uma transação só de leitura, para as tabelas combinarem entre si.
func (p *Pedido) evidencias(tx pgx.Tx, x Pessoa, de, ate time.Time) ([]assunto, error) {
	dia := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return p.Data(t)
	}
	hora := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return p.Hora(t)
	}
	num := func(n *int) string {
		if n == nil {
			return ""
		}
		return strconv.Itoa(*n)
	}
	sim := func(b bool) string {
		if b {
			return p.T("geral.sim")
		}
		return p.T("geral.nao")
	}
	cab := func(chaves ...string) (l []string) {
		for _, k := range chaves {
			l = append(l, p.T(k))
		}
		return
	}
	// os instantes do período, no fuso do sistema
	ini, fim := time.Date(de.Year(), de.Month(), de.Day(), 0, 0, 0, 0, fuso), time.Date(ate.Year(), ate.Month(), ate.Day()+1, 0, 0, 0, 0, fuso)

	area, grupos := "", make([]string, len(x.Grupos))
	if x.Area != nil {
		area = *x.Area
	}
	for i, g := range x.Grupos {
		grupos[i] = p.T("perfil." + g)
	}
	r := []assunto{{"dados", cab("evidencias.campo", "evidencias.valor"), [][]string{
		{p.T("ciclos.pessoa_numero"), strconv.FormatInt(x.ID, 10)}, {p.T("geral.nome_campo"), x.Nome}, {p.T("pessoa.email"), x.Email}, {p.T("geral.departamento"), area},
		{p.T("pessoa.admissao"), dia(x.Admissao)}, {p.T("geral.situacao"), p.T("situacao." + x.Situacao)}, {p.T("usuario.perfis"), strings.Join(grupos, ", ")},
		{p.T("evidencias.ultimo_acesso"), hora(x.UltimoLogin)}, {p.T("evidencias.no_ranking"), sim(x.Participa)}}}}

	type conclusaoLida struct {
		Titulo, Nivel, Origem, Detalhe, Quem string
		Dia, ValidoAte                       time.Time
		Valida                               bool
		Material                             *int
		ExcluidaEm                           *time.Time
		ExcluidaPor                          string
	}
	cs, err := lista[conclusaoLida](p.ctx, tx, `SELECT t.titulo, t.nivel, c.origem, c.detalhe, `+sqlQuem("c.conta_id")+` AS quem, c.dia, c.dia + c.validade AS valido_ate, c.valida, `+sqlMaterial+` AS material, c.excluida_em, `+sqlQuem("c.excluida_por")+` AS excluida_por
		FROM conclusoes c JOIN treinos t ON t.id=c.treino_id WHERE c.pessoa_id=$1 AND c.dia BETWEEN $2 AND $3 ORDER BY c.dia, c.id`, x.ID, de, ate)
	if err != nil {
		return nil, err
	}
	feitos := assunto{Chave: "concluidos", Cabecalho: cab("treino.titulo", "treino.nivel", "relatorio.conclusao", "relatorio.validade", "evidencias.origem", "evidencias.material")}
	presencas := assunto{Chave: "presencas", Cabecalho: cab("treino.titulo", "presenca.quando", "evidencias.origem", "presenca.valida", "presenca.justificativa", "evidencias.registrado_por", "evidencias.excluida_em", "evidencias.excluida_por")}
	for _, c := range cs {
		if c.Valida && c.ExcluidaEm == nil {
			feitos.Linhas = append(feitos.Linhas, []string{c.Titulo, p.T("nivel." + c.Nivel), p.Data(c.Dia), p.Data(c.ValidoAte), p.T("origem." + c.Origem), num(c.Material)})
		}
		if c.Origem != "online" {
			presencas.Linhas = append(presencas.Linhas, []string{c.Titulo, p.Data(c.Dia), p.T("origem." + c.Origem), sim(c.Valida), c.Detalhe, c.Quem, hora(c.ExcluidaEm), c.ExcluidaPor})
		}
	}

	casos, err := p.s.casos(p.ctx, tx, 0, x.ID, p.Hoje, false)
	if err != nil {
		return nil, err
	}
	titulos := map[int64]Treino{}
	ts, err := lista[Treino](p.ctx, tx, sqlTreinos+` WHERE t.ativo`)
	if err != nil {
		return nil, err
	}
	for _, t := range ts {
		titulos[t.ID] = t
	}
	pendentes := assunto{Chave: "pendentes", Cabecalho: cab("treino.titulo", "treino.nivel", "geral.situacao", "relatorio.prazo", "evidencias.ultima")}
	for _, c := range casos {
		if c.Falta() {
			t := titulos[c.TreinoID]
			pendentes.Linhas = append(pendentes.Linhas, []string{t.Titulo, p.T("nivel." + t.Nivel), p.T("estado." + c.Estado), dia(c.Vence), dia(c.Ultima)})
		}
	}

	ds, err := lista[struct {
		Titulo, Texto string
		Quando        time.Time
		Material      int
	}](p.ctx, tx, `SELECT t.titulo, coalesce(d.declaracao,'') AS texto, d.declarada_em AS quando, d.material FROM andamentos d JOIN treinos t ON t.id=d.treino_id
		WHERE d.pessoa_id=$1 AND d.declarada_em >= $2 AND d.declarada_em < $3 ORDER BY d.declarada_em, d.id`, x.ID, ini, fim)
	if err != nil {
		return nil, err
	}
	declaracoes := assunto{Chave: "declaracoes", Cabecalho: cab("treino.titulo", "evidencias.aceita_em", "evidencias.texto", "evidencias.material")}
	for _, d := range ds {
		declaracoes.Linhas = append(declaracoes.Linhas, []string{d.Titulo, p.Segundo(d.Quando), d.Texto, strconv.Itoa(d.Material)})
	}

	ns, err := lista[struct {
		Titulo                           string
		Quando                           time.Time
		Numero, Acertos, Total, Material int
		Aprovada                         bool
	}](p.ctx, tx, `SELECT t.titulo, n.criada_em AS quando, n.numero, n.acertos, n.total, d.material, n.aprovada FROM tentativas n JOIN andamentos d ON d.id=n.andamento_id JOIN treinos t ON t.id=d.treino_id
		WHERE d.pessoa_id=$1 AND n.criada_em >= $2 AND n.criada_em < $3 ORDER BY n.criada_em, n.id`, x.ID, ini, fim)
	if err != nil {
		return nil, err
	}
	notas := assunto{Chave: "notas", Cabecalho: cab("treino.titulo", "geral.data", "evidencias.tentativa", "evidencias.acertos", "evidencias.questoes", "evidencias.nota", "evidencias.aprovada", "evidencias.material")}
	for _, n := range ns {
		notas.Linhas = append(notas.Linhas, []string{n.Titulo, p.Segundo(n.Quando), strconv.Itoa(n.Numero), strconv.Itoa(n.Acertos), strconv.Itoa(n.Total), strconv.Itoa(n.Acertos*100/n.Total) + "%", sim(n.Aprovada), strconv.Itoa(n.Material)})
	}

	ps, err := lista[Ponto](p.ctx, tx, sqlPontos+` WHERE l.pessoa_id=$3 AND l.competencia BETWEEN $4 AND $5 ORDER BY l.id`, p.Agora, 1, x.ID, de, ate)
	if err != nil {
		return nil, err
	}
	es, err := lista[struct{ ID, De int64 }](p.ctx, tx, `SELECT id, estorno_de AS de FROM lancamentos WHERE pessoa_id=$1 AND estorno_de IS NOT NULL`, x.ID)
	if err != nil {
		return nil, err
	}
	estorna := map[int64]string{}
	for _, e := range es {
		estorna[e.ID] = strconv.FormatInt(e.De, 10)
	}
	pontos := assunto{Chave: "pontos", Cabecalho: cab("evidencias.numero", "geral.ocorrencia", "evidencias.registrado_em", "pontos.origem", "evidencias.detalhe", "geral.pontos", "evidencias.estorna", "evidencias.registrado_por", "evidencias.tardio")}
	for _, l := range ps {
		quem := ""
		if l.Conta != nil {
			quem = *l.Conta
		}
		pontos.Linhas = append(pontos.Linhas, []string{strconv.FormatInt(l.ID, 10), p.Data(l.Competencia), p.Hora(l.CriadoEm), l.Rotulo(p.Idioma), l.Detalhe(p.Idioma), strconv.Itoa(l.Valor), estorna[l.ID], quem, sim(l.Tardio)})
	}

	fs, err := lista[struct {
		Nome, Resultado, Origem, Justificativa, Quem string
		Data, CriadoEm                               time.Time
		SubstituidoEm                                *time.Time
	}](p.ctx, tx, `SELECT c.nome, c.data, r.resultado, r.origem, r.justificativa, `+sqlQuem("r.conta_id")+` AS quem, r.criado_em, r.substituido_em FROM resultados r JOIN campanhas c ON c.id=r.campanha_id
		WHERE r.pessoa_id=$1 AND c.data BETWEEN $2 AND $3 ORDER BY c.data, r.id`, x.ID, de, ate)
	if err != nil {
		return nil, err
	}
	phishing := assunto{Chave: "phishing", Cabecalho: cab("alvo.campanha", "geral.data", "alvo.resultado", "evidencias.origem", "presenca.justificativa", "evidencias.registrado_por", "evidencias.registrado_em", "evidencias.substituido_em")}
	for _, f := range fs {
		phishing.Linhas = append(phishing.Linhas, []string{f.Nome, p.Data(f.Data), p.T("resultado." + f.Resultado), p.T("origem." + f.Origem), f.Justificativa, f.Quem, p.Hora(f.CriadoEm), hora(f.SubstituidoEm)})
	}

	rs, err := lista[struct {
		ID                                                     int64
		Tipo, TipoEn, Outro, Descricao, Estado, Resposta, Quem string
		Ocorrido, CriadoEm                                     time.Time
		DecididoEm                                             *time.Time
		Anexo, Hash                                            string
	}](p.ctx, tx, `SELECT r.id, t.nome AS tipo, t.nome_en AS tipo_en, r.outro, r.descricao, r.estado, r.resposta, `+sqlQuem("r.decidido_por")+` AS quem, r.ocorrido, r.criado_em, r.decidido_em, coalesce(a.nome,'') AS anexo, coalesce(encode(a.sha256,'hex'),'') AS hash
		FROM reportes r JOIN tipos_reporte t ON t.id=r.tipo_id LEFT JOIN arquivos a ON a.id=r.anexo_id WHERE r.pessoa_id=$1 AND r.ocorrido BETWEEN $2 AND $3 ORDER BY r.id`, x.ID, de, ate)
	if err != nil {
		return nil, err
	}
	reportes := assunto{Chave: "reportes", Cabecalho: cab("evidencias.numero", "geral.ocorrencia", "evidencias.registrado_em", "evidencias.tipo", "evidencias.descricao", "geral.situacao", "geral.resposta", "evidencias.decidido_por", "evidencias.decidido_em", "evidencias.anexo", "evidencias.anexo_hash")}
	for _, a := range rs {
		tipo := p.Nome(a.Tipo, a.TipoEn)
		if a.Outro != "" {
			tipo += ": " + a.Outro
		}
		reportes.Linhas = append(reportes.Linhas, []string{strconv.FormatInt(a.ID, 10), p.Data(a.Ocorrido), p.Hora(a.CriadoEm), tipo, a.Descricao, p.T("reporte.estado_" + a.Estado), a.Resposta, a.Quem, hora(a.DecididoEm), a.Anexo, a.Hash})
	}

	ks, err := lista[struct {
		ID                             int64
		Lancamento                     *int64
		Fato, CriadaEm                 time.Time
		Motivo, Estado, Resposta, Quem string
		DecididaEm                     *time.Time
		Ajuste                         *int
	}](p.ctx, tx, `SELECT c.id, c.lancamento_id AS lancamento, c.fato, c.criada_em, c.motivo, c.estado, c.resposta, `+sqlQuem("c.decidida_por")+` AS quem, c.decidida_em, (SELECT valor FROM lancamentos l WHERE l.contestacao_id=c.id AND l.estorno_de IS NULL) AS ajuste
		FROM contestacoes c WHERE c.pessoa_id=$1 AND c.fato BETWEEN $2 AND $3 ORDER BY c.id`, x.ID, de, ate)
	if err != nil {
		return nil, err
	}
	contestacoes := assunto{Chave: "contestacoes", Cabecalho: cab("evidencias.numero", "evidencias.lancamento", "geral.ocorrencia", "evidencias.registrado_em", "contestacao.motivo", "geral.situacao", "geral.resposta", "contestacao.ajuste", "evidencias.decidido_por", "evidencias.decidido_em")}
	for _, c := range ks {
		lanc := ""
		if c.Lancamento != nil {
			lanc = strconv.FormatInt(*c.Lancamento, 10)
		}
		contestacoes.Linhas = append(contestacoes.Linhas, []string{strconv.FormatInt(c.ID, 10), lanc, p.Data(c.Fato), p.Hora(c.CriadaEm), c.Motivo, p.T("contestacao.estado_" + c.Estado), c.Resposta, num(c.Ajuste), c.Quem, hora(c.DecididaEm)})
	}
	return append(r, feitos, pendentes, presencas, declaracoes, notas, pontos, phishing, reportes, contestacoes), nil
}

// resumoEvidencias é um arquivo solto: abre fora do sistema, sem depender de nada, e está pronto para imprimir.
var resumoEvidencias = template.Must(template.New("resumo").Parse(`<!doctype html>
<html lang="{{.I}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>{{.I.T "evidencias.titulo"}} | {{.P.Nome}}</title>
<style>:root{color-scheme:light}body{font:14px/1.45 system-ui,"Segoe UI",Roboto,sans-serif;color:#14292b;background:#fff;margin:2rem auto;padding:0 1rem;max-width:70rem}
h1{font-size:1.6rem;margin:0 0 .25rem}h2{font-size:1.15rem;margin:1.75rem 0 .5rem;border-bottom:2px solid #0f5c5a;padding-bottom:.25rem}p{margin:.25rem 0}.nota{color:#4c6062}
.tabela{overflow-x:auto}table{border-collapse:collapse;width:100%;font-size:.86rem}th,td{border:1px solid #cddad6;padding:.35rem .5rem;text-align:left;vertical-align:top;overflow-wrap:anywhere;white-space:pre-line}th{background:#f4f7f5}code{font-size:.78rem;overflow-wrap:anywhere}
@page{size:A4 landscape;margin:12mm}@media print{body{margin:0;padding:0;max-width:none;font-size:10px}.tabela{overflow:visible}h2{break-after:avoid}tr{break-inside:avoid}thead{display:table-header-group}}</style></head><body>
<h1>{{.I.T "evidencias.titulo"}}</h1><p><strong>{{.P.Nome}}</strong>, {{.P.Email}}</p><p>{{.I.T "evidencias.periodo" (.I.Data .De) (.I.Data .Ate)}}</p><p class="nota">{{.I.T "evidencias.gerado" (.I.Hora .Quando) .Quem}}</p><p class="nota">{{.I.T "evidencias.criterio"}}</p>
{{range .Assuntos}}<h2>{{$.I.T (print "evidencias.parte_" .Chave)}}{{if ne .Chave "dados"}} ({{len .Linhas}}){{end}}</h2>{{if eq .Chave "pendentes"}}<p class="nota">{{$.I.T "evidencias.pendentes_hoje" ($.I.Data $.Hoje)}}</p>{{end}}{{if eq .Chave "reportes"}}<p class="nota">{{$.I.T "evidencias.sem_anexos"}}</p>{{end}}
{{if .Linhas}}<div class="tabela"><table><thead><tr>{{range .Cabecalho}}<th>{{.}}</th>{{end}}</tr></thead><tbody>{{range .Linhas}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>{{end}}</tbody></table></div>{{else}}<p>{{$.I.T "evidencias.nada"}}</p>{{end}}
{{end}}<h2>{{.I.T "evidencias.arquivos"}}</h2><div class="tabela"><table><thead><tr><th>{{.I.T "evidencias.arquivo"}}</th><th>SHA-256</th></tr></thead><tbody>{{range .Arquivos}}<tr><td>{{.Nome}}</td><td><code>{{.Hash}}</code></td></tr>{{end}}</tbody></table></div><p class="nota">{{.I.T "evidencias.arquivos_explica"}}</p></body></html>
`))

// montarPacote devolve o ZIP pronto: o resumo, um CSV por assunto e a lista com o hash de cada arquivo.
func (p *Pedido) montarPacote(x Pessoa, as []assunto, de, ate time.Time) ([]byte, int, error) {
	var arqs []arquivoPacote
	for i, a := range as {
		var b bytes.Buffer
		if err := escreverCSV(&b, p.Idioma, append([][]string{a.Cabecalho}, a.Linhas...)); err != nil {
			return nil, 0, err
		}
		arqs = append(arqs, arquivoPacote{fmt.Sprintf("%02d-%s.csv", i+1, p.T("evidencias.arq_"+a.Chave)), b.Bytes()})
	}
	var h bytes.Buffer
	if err := resumoEvidencias.Execute(&h, map[string]any{"I": p.Idioma, "P": x, "De": de, "Ate": ate, "Quando": p.Agora, "Hoje": p.Hoje, "Quem": cmp.Or(p.conta.Nome, p.conta.Rotulo), "Assuntos": as, "Arquivos": arqs}); err != nil {
		return nil, 0, err
	}
	arqs = append([]arquivoPacote{{p.T("evidencias.arq_resumo") + ".html", h.Bytes()}}, arqs...)
	var lista strings.Builder
	for _, a := range arqs {
		lista.WriteString(a.Hash() + "  " + a.Nome + "\n") // o formato do sha256sum, que confere tudo com um comando
	}
	arqs = append(arqs, arquivoPacote{"SHA256SUMS.txt", []byte(lista.String())})
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	for _, a := range arqs {
		f, err := w.CreateHeader(&zip.FileHeader{Name: a.Nome, Method: zip.Deflate, Modified: p.Agora})
		if err != nil {
			return nil, 0, err
		}
		if _, err := f.Write(a.conteudo); err != nil {
			return nil, 0, err
		}
	}
	if err := w.Close(); err != nil {
		return nil, 0, err
	}
	return z.Bytes(), len(arqs), nil
}

func (p *Pedido) gerarEvidencias() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.pessoa(id)
	if err != nil {
		return err
	}
	volta := "/pessoas/" + strconv.FormatInt(id, 10)
	de, err := p.dataPassada("de")
	if err != nil {
		return voltaPara(err, volta)
	}
	ate, err := p.dataPassada("ate")
	if err != nil {
		return voltaPara(err, volta)
	}
	if ate.Before(de) {
		return voltaPara(recusar("evidencias.datas"), volta)
	}
	var as []assunto
	if err := pgx.BeginTxFunc(p.ctx, p.s.Banco, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) (err error) {
		as, err = p.evidencias(tx, x, de, ate)
		return err
	}); err != nil {
		return err
	}
	z, n, err := p.montarPacote(x, as, de, ate)
	if err != nil {
		return err
	}
	// sem o registro na auditoria, o pacote não sai
	if err := p.auditar(p.s.Banco, "evidencias.gerar", alvo("pessoa", id), "ok", fmt.Sprintf("período: %s a %s; arquivos: %d; sha256 do ZIP: %x", emTexto(de), emTexto(ate), n, sha256.Sum256(z))); err != nil {
		return err
	}
	p.baixar(fmt.Sprintf("evidencias-%d-%s-%s.zip", id, emTexto(de), emTexto(ate)), "application/zip")
	p.w.Header().Set("Content-Length", strconv.Itoa(len(z)))
	_, _ = p.w.Write(z)
	return nil
}
