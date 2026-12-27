package web

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
)

// saldo soma os pontos de uma pessoa e conta os lançamentos.
func (a *ambiente) saldo(pessoa int) string {
	a.t.Helper()
	return a.txt(`SELECT coalesce(sum(valor),0)||'/'||count(*) FROM lancamentos WHERE pessoa_id=$1`, pessoa)
}

func (a *ambiente) espera(pessoa int, quer, quando string) {
	a.t.Helper()
	if s := a.saldo(pessoa); s != quer {
		a.t.Errorf("%s: saldo/lançamentos da pessoa %d: esperava %s, veio %s", quando, pessoa, quer, s)
	}
}

// reportar envia um reporte sem anexo e devolve o número.
func (n *navegador) reportar(pares ...string) int {
	n.a.t.Helper()
	p := map[string]string{"categoria": "1", "ocorrido": "2026-12-24", "descricao": "Mensagem estranha"}
	for i := 0; i+1 < len(pares); i += 2 {
		p[pares[i]] = pares[i+1]
	}
	var l []string
	for k, v := range p {
		l = append(l, k, v)
	}
	r := n.subirCampo("anexo", "/reportes/novo", "", "", l...)
	if r.status != 303 || strings.HasSuffix(r.cab.Get("Location"), "novo") {
		n.a.t.Fatalf("reporte: %d %s", r.status, resumo(n.ver("/reportes/novo").corpo))
	}
	return n.a.conta(`SELECT max(id) FROM reportes`)
}

func (n *navegador) decidir(id int, estado, categoria, resposta string) resposta {
	n.a.t.Helper()
	v := fmt.Sprint(n.a.conta(`SELECT versao FROM reportes WHERE id=$1`, id))
	return n.seguir(fmt.Sprintf("/reportes/%d/decidir", id), "versao", v, "estado", estado, "categoria", categoria, "resposta", resposta)
}

func TestPontosDeTreinamento(t *testing.T) {
	a := escola(t)
	ana, bia := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo")
	// só o administrador diz que o treinamento vale pontos
	id := a.treino(bia, "", "", "champions", "sim")
	if a.conta(`SELECT count(*) FROM treinos WHERE champions`) != 0 {
		t.Error("conteúdo não deveria poder marcar o Security Champions")
	}
	vale := a.treino(ana, "", "", "champions", "sim", "titulo", "Vale pontos")
	a.perguntas(bia, id)
	a.perguntas(bia, vale)
	caio, duda := a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	fazer := func(n *navegador, treino, acertos int) resposta {
		return n.seguir(fmt.Sprintf("/treinos/%d/questionario", treino), a.respostasDe(treino, acertos)...)
	}
	fazer(caio, id, 2)
	a.espera(3, "0/0", "treinamento que não vale")
	fazer(caio, vale, 2)
	a.espera(3, "20/2", "primeira tentativa com 100%")
	fazer(duda, vale, 1)
	a.espera(4, "0/0", "reprovada")
	fazer(duda, vale, 2)
	a.espera(4, "10/1", "segunda tentativa não dá bônus")
	caio.ver("/pontos").tem(t, "20", "Questionário, com 100% de acertos", "Vale pontos", "Dezembro 2026", "Contestar").naoTem(t, "Conta #")

	// presença: uma vez por validade, e a exclusão estorna
	u := fmt.Sprintf("/gestao/treinos/%d/presenca", vale)
	bia.seguir(u, "pessoa", "6", "quando", "2026-12-20", "justificativa", "x")
	bia.seguir(u, "pessoa", "6", "quando", "2026-12-22", "justificativa", "x")
	bia.seguir(u, "pessoa", "6", "quando", "2026-12-01", "justificativa", "x")
	a.espera(6, "10/1", "três presenças na mesma validade")
	bia.seguir(fmt.Sprintf("%s/%d/excluir", u, a.conta(`SELECT conclusao_id FROM lancamentos WHERE pessoa_id=6`)))
	a.espera(6, "0/2", "presença excluída")
	bia.seguir(u, "pessoa", "6", "quando", "2026-12-23", "justificativa", "x")
	a.espera(6, "10/3", "presença refeita")

	// renovação dá pontos de novo
	a.em("2027-12-01 10:00")
	caio = a.entrarComo(3, "colaboradores")
	fazer(caio, vale, 2)
	a.espera(3, "40/4", "renovação")
	if m := a.txt(`SELECT string_agg(DISTINCT competencia::text, ' ' ORDER BY competencia::text) FROM lancamentos WHERE pessoa_id=3`); m != "2026-12-01 2027-12-01" {
		t.Error("meses:", m)
	}
}

func TestReportes(t *testing.T) {
	a := escola(t)
	ana, caio, duda := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	conteudo := a.entrarComo(2, "conteudo")
	base := []string{"categoria", "17", "ocorrido", "2026-12-24", "descricao", "Papel na <impressora>"}
	r := caio.subirCampo("anexo", "/reportes/novo", "..\\foto.png", "\x89PNG\r\n\x1a\nresto", append(base, "pessoa", "4")...).deu(t, 303)
	id := a.conta(`SELECT max(id) FROM reportes`)
	u := fmt.Sprintf("/reportes/%d", id)
	if r.cab.Get("Location") != u || a.conta(`SELECT pessoa_id FROM reportes WHERE id=$1`, id) != 3 {
		t.Error("colaborador não registra em nome de outro:", r.cab.Get("Location"))
	}
	caio.ver(u).tem(t, "Papel na &lt;impressora&gt;", "foto.png", "Novo").naoTem(t, "Decisão da administração", "registrado pela")
	x := caio.ver(u+"/anexo").deu(t, 200)
	if !strings.HasPrefix(x.cab.Get("Content-Disposition"), "attachment") || x.cab.Get("X-Content-Type-Options") != "nosniff" {
		t.Error("anexo:", x.cab)
	}
	// ninguém além do autor e dos administradores
	for _, n := range []*navegador{duda, conteudo, a.entrarComo(5, "visualizador")} {
		n.ver(u).deu(t, 404)
		n.ver(u+"/anexo").deu(t, 404)
		n.ver("/reportes").naoTem(t, "impressora", "Caio")
		n.enviar(u+"/decidir", "versao", "1", "estado", "validado", "categoria", "17").deu(t, 404)
	}
	caio.enviar(u+"/decidir", "versao", "1", "estado", "validado", "categoria", "17").deu(t, 404)
	ana.ver(u).tem(t, "Decisão da administração", "Caio Colab")
	if a.conta(`SELECT count(*) FROM auditoria WHERE acao='reporte.ver'`) != 1 {
		t.Error("a leitura pelo administrador precisa ficar na auditoria")
	}
	// anexos e campos recusados
	for nome, c := range map[string]string{"x.png": "<html>não é imagem\x00", "x.svg": "\x00\x01", "x.txt": "a\x00b", "x.mp4": mp4Teste(10)} {
		if r := caio.subirCampo("anexo", "/reportes/novo", nome, c, base...); r.cab.Get("Location") != "/reportes/novo" {
			t.Error(nome, "deveria ser recusado:", r.cab.Get("Location"))
		}
		caio.ver("/reportes/novo").tem(t, "tipo de arquivo não é aceito")
	}
	caio.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "20", "ocorrido", "2026-12-24", "descricao", "x")
	caio.ver("/reportes/novo").tem(t, "Especifique qual")
	caio.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "1", "ocorrido", "2026-12-27", "descricao", "x")
	caio.ver("/reportes/novo").tem(t, "não pode ser futura")
	if n := a.conta(`SELECT count(*) FROM arquivos`); n != 1 {
		t.Error("arquivos registrados:", n)
	}

	// decisão, pontos e estorno
	ana.decidir(id, "recusado", "17", "").tem(t, "Escreva a resposta")
	ana.decidir(id, "validado", "17", "Obrigado").tem(t, "Alterações salvas")
	a.espera(3, "10/1", "validado")
	ana.decidir(id, "validado", "17", "Obrigado mesmo")
	a.espera(3, "10/1", "só a resposta mudou")
	ana.seguir(u+"/decidir", "versao", "1", "estado", "recusado", "categoria", "17", "resposta", "x").tem(t, "Outra pessoa alterou")
	ana.decidir(id, "validado", "4", "")
	a.espera(3, "20/3", "tipo trocado")
	ana.decidir(id, "duplicado", "4", "Já recebido")
	a.espera(3, "0/4", "saiu de validado")
	caio.ver(u).tem(t, "Já recebido", "Duplicado")
	caio.ver("/pontos").tem(t, "Estorno: Reporte validado")
	ana.decidir(id, "validado", "4", "")
	a.espera(3, "20/5", "voltou a validado")

	// limite mensal: 25 pontos no tipo 1
	for range 6 {
		ana.decidir(caio.reportar(), "validado", "1", "")
	}
	a.espera(3, "45/11", "limite do mês")
	ana.decidir(caio.reportar("ocorrido", "2026-11-30"), "validado", "1", "")
	a.espera(3, "50/12", "outro mês")
	a.exec(`UPDATE tipos_reporte SET teto=8 WHERE id=1`)
	ana.decidir(duda.reportar(), "validado", "1", "")
	ana.decidir(duda.reportar(), "validado", "1", "")
	a.espera(4, "8/2", "o segundo recebe só o que falta")

	// administrador: em nome de outra pessoa e o próprio reporte
	outro := ana.reportar("pessoa", "6")
	ana.ver(fmt.Sprintf("/reportes/%d", outro)).tem(t, "Fábio Outro", "registrado pela administração")
	meu := ana.reportar()
	ana.ver(fmt.Sprintf("/reportes/%d", meu)).tem(t, "Outro administrador precisa decidir").naoTem(t, `name="estado"`)
	ana.decidir(meu, "validado", "1", "").tem(t, "ninguém decide sobre si mesmo")
	if _, err := a.b.Exec(context.Background(), `UPDATE reportes SET estado='validado', decidido_por=$2 WHERE id=$1`, meu, ana.conta); codigoSQL(err) != "PCT01" {
		t.Error("o banco deveria recusar a decisão sobre si mesmo:", err)
	}
	// limite diário
	for a.conta(`SELECT count(*) FROM reportes WHERE pessoa_id=4 AND registrado_por IS NULL`) < reportesPorDia {
		duda.reportar()
	}
	duda.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "1", "ocorrido", "2026-12-24", "descricao", "x")
	duda.ver("/reportes/novo").tem(t, "Limite de 20 reportes")
}

func TestPhishing(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	ana.seguir("/gestao/phishing", "nome", "Falso <aviso>", "data", "2026-12-18").tem(t, "Falso &lt;aviso&gt;")
	id := a.conta(`SELECT max(id) FROM campanhas`)
	u := fmt.Sprintf("/gestao/phishing/%d", id)
	arq := "E-mail;Resultado\ncaio@exemplo.test;Informou dados\nCAIO@exemplo.test;reportou\nduda@exemplo.test;reportou\nana@exemplo.test;reportou\nninguem@exemplo.test;clicou\nfabio@exemplo.test;ignorou\nedu@exemplo.test;dormiu\n"
	ana.subirEVer(u+"/importar", "r.csv", arq).tem(t, "3 de 5 resultados", "1 linha não foi entendida", "Sem cadastro", "Outro administrador registra", "Informou dados")
	prev := fmt.Sprintf("%s/importacoes/%d", u, a.conta(`SELECT max(id) FROM importacoes`))
	a.entrarComo(2, "administrador").ver(prev).deu(t, 404) // só quem enviou
	a.espera(3, "0/0", "prévia")
	ana.seguir(prev).tem(t, "Registros novos: 3")
	ana.enviar(prev).deu(t, 404)
	a.espera(3, "0/1", "informou dados")
	a.espera(4, "15/1", "reportou")
	a.espera(6, "5/1", "ignorou")
	a.espera(1, "0/0", "a própria pessoa fica de fora")
	caio.ver("/pontos").tem(t, "Phishing simulado: informou dados", "Falso &lt;aviso&gt;", "&#43;0")
	for _, n := range []*navegador{caio, a.entrarComo(2, "conteudo"), a.entrarComo(5, "visualizador")} {
		n.ver(u).deu(t, 404)
		n.ver("/gestao/phishing").deu(t, 404)
	}
	// troca manual estorna
	ana.seguir(u, "pessoa", "3", "resultado", "reportou").tem(t, "campos obrigatórios")
	ana.seguir(u, "pessoa", "3", "resultado", "reportou", "justificativa", "Reportou por telefone").tem(t, "Reportou por telefone")
	a.espera(3, "15/3", "resultado trocado")
	ana.seguir(u, "pessoa", "3", "resultado", "reportou", "justificativa", "x").tem(t, "já é o resultado")
	ana.seguir(u, "pessoa", "1", "resultado", "reportou", "justificativa", "x").tem(t, "ninguém decide sobre si mesmo")
	ana.ver("/gestao/phishing").tem(t, "18/12/2026")
	ana.subir(u+"/importar", "r.csv", "a,b\n1,2\n")
	ana.ver(u).tem(t, "colunas obrigatórias")
	ana.seguir("/gestao/phishing", "nome", "Futura", "data", "2027-01-10").tem(t, "a partir da data da campanha")
	f := fmt.Sprintf("/gestao/phishing/%d", a.conta(`SELECT max(id) FROM campanhas`))
	ana.seguir(f, "pessoa", "3", "resultado", "reportou", "justificativa", "x").tem(t, "a partir da data da campanha")
	// mudar a regra não mexe no passado
	ana.seguir("/gestao/regras", "treino", "10", "questionario", "10", "reportou", "99", "ignorou", "5", "clicou", "-5", "informou", "-10", "prazo", "15").tem(t, "Alterações salvas")
	a.espera(4, "15/1", "regra nova")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='regras.salvar'`); s != "reportou: 15 > 99; clicou: 0 > -5; informou: 0 > -10" {
		t.Error("auditoria das regras:", s)
	}
}

func TestContestacoes(t *testing.T) {
	a := escola(t)
	ana, caio, duda := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	ajuste := func(p int, v string) resposta {
		return ana.seguir(fmt.Sprintf("/gestao/pessoas/%d/pontos", p), "valor", v, "data", "2026-12-10", "motivo", "Apoio na campanha")
	}
	ajuste(3, "7").tem(t, "Ajuste registrado", "Apoio na campanha", fmt.Sprintf("Conta #%d", ana.conta))
	ajuste(3, "0").tem(t, "diferente de zero")
	ajuste(1, "50").tem(t, "ninguém decide sobre si mesmo")
	l := fmt.Sprint(a.conta(`SELECT id FROM lancamentos WHERE pessoa_id=3`))
	caio.ver("/contestacoes/nova?lancamento="+l).tem(t, "selected>Ajuste manual · Apoio na campanha · &#43;7", "15 dias")
	duda.seguir("/contestacoes", "lancamento", l, "motivo", "x").tem(t, "não pode ser contestado")
	caio.seguir("/contestacoes", "lancamento", l, "motivo", "").tem(t, "campos obrigatórios")
	caio.seguir("/contestacoes", "lancamento", l, "motivo", "Faltaram <b>").tem(t, "Contestação enviada", "Faltaram &lt;b&gt;", "Aberta")
	caio.seguir("/contestacoes", "lancamento", l, "motivo", "de novo").tem(t, "não pode ser contestado")
	caio.ver("/pontos").naoTem(t, ">Contestar</a>")
	duda.ver("/contestacoes").tem(t, "Nenhuma contestação")
	c := fmt.Sprintf("/contestacoes/%d/decidir", a.conta(`SELECT max(id) FROM contestacoes`))
	caio.enviar(c, "decisao", "aceita", "valor", "9", "resposta", "x").deu(t, 404)
	ana.seguir(c, "decisao", "aceita", "resposta", "ok").tem(t, "informe o ajuste")
	ana.seguir(c, "decisao", "aceita", "valor", "3", "resposta", "Tem razão").tem(t, "Aceita", "Ajuste: &#43;3")
	a.espera(3, "10/2", "contestação aceita")
	ana.seguir(c, "decisao", "recusada", "resposta", "x").tem(t, "já foi respondida")
	caio.ver("/contestacoes").tem(t, "Tem razão")
	// o ajuste que veio de contestação não abre outra
	caio.ver("/contestacoes/nova").naoTem(t, "Contestação aceita")
	// sem lançamento
	caio.seguir("/contestacoes", "fato", "2026-12-28", "motivo", "x").tem(t, "não pode ser futura")
	for range contestacoesAbertas {
		caio.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "Não registrado").tem(t, "Pontuação não registrada", "20/12/2026")
	}
	caio.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "x").tem(t, "já tem 5 contestações")
	// administrador e a própria contestação
	ana.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "Minha").tem(t, "Outro administrador precisa decidir")
	ana.seguir(fmt.Sprintf("/contestacoes/%d/decidir", a.conta(`SELECT max(id) FROM contestacoes`)), "decisao", "aceita", "valor", "9", "resposta", "x").tem(t, "ninguém decide sobre si mesmo")
	// prazo
	ajuste(4, "5")
	a.em("2027-01-10 15:01")
	duda = a.entrarComo(4, "colaboradores")
	l = fmt.Sprint(a.conta(`SELECT id FROM lancamentos WHERE pessoa_id=4`))
	duda.ver("/contestacoes/nova").naoTem(t, "Apoio na campanha")
	duda.seguir("/contestacoes", "lancamento", l, "motivo", "x").tem(t, "não pode ser contestado")
}

func TestRankingESemestre(t *testing.T) {
	a := escola(t)
	a.exec(`INSERT INTO pessoas (id, nome, email, area_id, admissao) SELECT 100+n, 'Pessoa '||n, 'p'||n||'@exemplo.test', 902, '2020-01-01' FROM generate_series(1,12) n`)
	ana := a.entrarComo(1, "administrador")
	ponto := func(pessoa, valor int, dia string) {
		t.Helper()
		ana.seguir(fmt.Sprintf("/gestao/pessoas/%d/pontos", pessoa), "valor", fmt.Sprint(valor), "data", dia, "motivo", "x").tem(t, "Ajuste registrado")
	}
	for n := 1; n <= 12; n++ {
		ponto(100+n, 100-(n/2)*2, "2026-12-10")
	}
	ponto(3, 1, "2026-11-10")
	a.exec(`UPDATE pessoas SET admissao='2026-11-01' WHERE id=101`)
	caio, edu := a.entrarComo(3, "colaboradores"), a.entrarComo(5, "visualizador")
	r := caio.ver("/ranking").tem(t, "Pessoa 1 <", "novo", `class="eu"`, "Caio Colab", "18 participantes", "dez primeiras posições e a sua", "2º")
	r.naoTem(t, "Pessoa 12", "Duda Colab", "/gestao/pessoas")
	if n := strings.Count(r.corpo, "<tr"); n != 1+11+1 { // título, 11 pessoas até a 10ª posição (empate) e a própria
		t.Error("linhas visíveis:", n)
	}
	edu.ver("/ranking").tem(t, "Pessoa 12", "Duda Colab").naoTem(t, "/gestao/pessoas")
	ana.ver("/ranking").tem(t, "/gestao/pessoas/101/pontos")
	caio.ver("/ranking?ano=2026&sem=2&mes=11").tem(t, "1º")
	caio.ver("/ranking?ano=1&sem=9&mes=99").deu(t, 200)
	// quem não participa
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=101`)
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=102`)
	edu.ver("/ranking").tem(t, "16 participantes").naoTem(t, "Pessoa 1<", "Pessoa 2<")
	a.exec(`UPDATE pessoas SET ranking='area' WHERE id=102`)
	a.exec(`UPDATE configuracao SET ranking_completo=true`)
	caio.ver("/ranking").tem(t, "Pessoa 12", "lista completa")

	// encerramento: só depois do prazo e sem contestação aberta
	fechar := func() resposta { t.Helper(); return ana.seguir("/gestao/semestres", "semestre", "2026-S2") }
	fechar().tem(t, "ainda não pode ser encerrado", "a partir de 16/01/2027")
	caio.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "x")
	a.em("2027-01-16 09:00")
	ana = a.entrarComo(1, "administrador")
	ana.ver("/gestao/semestres").tem(t, "responder antes", "1º semestre de 2027")
	fechar().tem(t, "ainda não pode")
	ana.seguir(fmt.Sprintf("/contestacoes/%d/decidir", a.conta(`SELECT max(id) FROM contestacoes`)), "decisao", "recusada", "resposta", "não")
	rep := a.entrarComo(4, "colaboradores").reportar("ocorrido", "2026-12-20")
	ana.seguir("/gestao/semestres", "semestre", "2026-S3").tem(t, "opção válida")
	fechar().tem(t, "Semestre encerrado. O ranking está fixado", "Encerrado em 16/01/2027")
	fechar().tem(t, "ainda não pode")
	// depois de fechado: ponto novo vai para o mês vigente, estorno também
	ponto(112, 500, "2026-12-15")
	ana.decidir(rep, "validado", "4", "")
	if s := a.txt(`SELECT string_agg(competencia::text, ' ' ORDER BY id) FROM lancamentos WHERE criado_em > '2027-01-01'`); s != "2027-01-01 2027-01-01" {
		t.Error("competência depois do encerramento:", s)
	}
	edu = a.entrarComo(5, "visualizador")
	edu.ver("/ranking?ano=2026&sem=2").tem(t, "Semestre encerrado em 16/01/2027", "88").naoTem(t, "588")
	edu.ver("/ranking?ano=2027&sem=1").tem(t, "500")
	antes := a.txt(`SELECT md5(string_agg(r::text, '' ORDER BY r::text)) FROM semestre_ranking r`)
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=102`)
	edu.ver("/ranking?ano=2026&sem=2").naoTem(t, "Pessoa 2<").tem(t, "Pessoa 3<")
	if a.txt(`SELECT md5(string_agg(r::text, '' ORDER BY r::text)) FROM semestre_ranking r`) != antes {
		t.Error("o resultado fixado mudou")
	}
	// barreiras do banco, valendo até para o dono das tabelas
	ctx := context.Background()
	for sql, cod := range map[string]string{
		`UPDATE lancamentos SET valor=9`: "PCT02", `DELETE FROM lancamentos`: "PCT02", `TRUNCATE lancamentos CASCADE`: "PCT02", `UPDATE semestre_ranking SET pontos=1`: "PCT02",
		`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (3,1,'2026-12-01','2026-12-01','ajuste','x',(SELECT id FROM contas WHERE pessoa_id=1),now())`: "PCT03",
		`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (1,1,'2027-01-01','2027-01-01','ajuste','x',(SELECT id FROM contas WHERE pessoa_id=1),now())`: "PCT01",
	} {
		if _, err := a.dono.Exec(ctx, sql); codigoSQL(err) != cod {
			t.Errorf("%s: esperava %s, veio %v", sql, cod, err)
		}
	}
}

// Tudo ao mesmo tempo: um reporte pontua uma vez, e o ranking fixado bate com os lançamentos.
func TestPontosAoMesmoTempo(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	copia := func(n *navegador) *navegador {
		return &navegador{a: a, cookies: map[string]string{"pct": n.cookies["pct"]}, csrf: n.csrf}
	}
	id := caio.reportar("categoria", "4")
	var g sync.WaitGroup
	for range 8 {
		g.Go(func() {
			copia(ana).enviar(fmt.Sprintf("/reportes/%d/decidir", id), "versao", "1", "estado", "validado", "categoria", "4").deu(t, 303)
		})
	}
	g.Wait()
	a.espera(3, "20/1", "oito validações juntas")
	var ids []int
	for range 6 {
		ids = append(ids, caio.reportar())
	}
	for _, i := range ids {
		g.Go(func() {
			copia(ana).enviar(fmt.Sprintf("/reportes/%d/decidir", i), "versao", "1", "estado", "validado", "categoria", "1").deu(t, 303)
		})
	}
	g.Wait()
	a.espera(3, "45/7", "limite do mês com validações juntas")

	a.em("2027-01-20 10:00")
	ana = a.entrarComo(1, "administrador")
	for i := range 12 {
		g.Go(func() {
			if i == 5 {
				copia(ana).enviar("/gestao/semestres", "semestre", "2026-S2").deu(t, 303)
				return
			}
			copia(ana).enviar(fmt.Sprintf("/gestao/pessoas/%d/pontos", 3+i%2), "valor", "1", "data", "2026-12-30", "motivo", "x").deu(t, 303)
		})
	}
	g.Wait()
	if n := a.conta(`SELECT count(*) FROM lancamentos WHERE origem='ajuste'`); n != 11 {
		t.Error("ajustes:", n)
	}
	if n := a.conta(`SELECT count(*) FROM semestres`); n != 1 {
		t.Fatal("semestre não encerrou:", n)
	}
	if n := a.conta(`SELECT count(*) FROM semestre_ranking r WHERE mes=0 AND pontos <> (SELECT coalesce(sum(valor),0) FROM lancamentos l WHERE l.pessoa_id=r.pessoa_id AND competencia BETWEEN '2026-07-01' AND '2026-12-31')`); n != 0 {
		t.Error("o ranking fixado não bate com os lançamentos:", n)
	}
}

func TestTiposDeReporte(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	ana.ver("/gestao/categorias").tem(t, "Phishing por e-mail", "Limite mensal: 25", "Outros")
	caio.ver("/reportes/novo").tem(t, "Compartilhamento de senha").naoTem(t, "Em nome de")
	ana.seguir("/gestao/categorias", "id", "12", "nome", "Compartilhamento de senha", "pontos", "10").tem(t, "Inativo")
	caio.ver("/reportes/novo").naoTem(t, "Compartilhamento de senha")
	caio.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "12", "ocorrido", "2026-12-24", "descricao", "x")
	caio.ver("/reportes/novo").tem(t, "opção válida")
	ana.seguir("/gestao/categorias", "nome", "OUTROS", "pontos", "1").tem(t, "Já existe um tipo")
	ana.seguir("/gestao/categorias", "nome", "Crachá perdido", "nome_en", "Lost badge", "pontos", "3", "teto", "6", "ativo", "sim").tem(t, "Crachá perdido", "Limite mensal: 6")
	ana.seguir("/gestao/categorias", "nome", "X", "pontos", "-1").tem(t, "entre 0 e 1000")
	ana.enviar("/gestao/categorias", "id", "999", "nome", "X", "pontos", "1").deu(t, 404)
}
