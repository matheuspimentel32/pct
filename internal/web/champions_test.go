package web

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"pct/internal/regras"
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
	caio.ver("/pontos").tem(t, "20", "Questionário, com 100% de acertos", "Vale pontos", "Dezembro 2026", "Contestar").naoTem(t, "Registrado")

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
	if m := a.txt(`SELECT string_agg(DISTINCT competencia::text, ' ' ORDER BY competencia::text) FROM lancamentos WHERE pessoa_id=3`); m != "2026-12-26 2027-12-01" {
		t.Error("dias:", m)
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
	caio.ver(u).tem(t, "Papel na &lt;impressora&gt;", "foto.png", "Em análise").naoTem(t, "Decisão da administração", "registrado pela")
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
	for nome, c := range map[string]string{"x.png": "<html>não é imagem\x00", "x.svg": "\x00\x01", "x.txt": "a\x00b", "x.mp4": mp4Teste(10),
		"falso.pdf": "texto comum", "fatura.bat": "@echo off", "nota.txt.ps1": "Write-Host", "x.BAT": "@echo off", "x.bat ": "@echo off", "x.bat.": "@echo off", "pagina.html": "<b>oi</b>", "foto.jpg": pdfTeste} {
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
	arq, err := regras.Planilha("Resultados", [][]string{
		{"Nome", "E-mail", "Departamento", "Localização", "Gestor", "Recebeu o phishing", "Clicou", "Submeteu dados", "Reportou"},
		{"Caio", "caio@exemplo.test", "Comercial <x>", "Recife", "Rui Gestor", "sim", "sim", "sim", "não"},
		{"", "duda@exemplo.test", "", "", "", "sim", "não", "não", "sim"},
		{"", "ana@exemplo.test", "", "", "", "sim", "não", "não", "sim"},
		{"Zé Ninguém", "ninguem@exemplo.test", "", "", "", "sim", "sim", "", ""},
		{"", "fabio@exemplo.test", "", "", "", "sim", "", "", ""},
		{"", "edu@exemplo.test", "", "", "", "não", "", "", ""},
		{"", "bia@exemplo.test", "", "", "", "sim", "talvez", "", ""},
	})
	if err != nil {
		t.Fatal(err)
	}
	ana.subirEVer(u+"/importar", "r.xlsx", string(arq)).tem(t, "3 de 5 resultados", "1 linha do arquivo não foi entendida", "1 pessoa não recebeu", "Zé Ninguém", "Sem cadastro", "Outro administrador registra", "Informou dados", "Comercial &lt;x&gt;", "Recife", "Rui Gestor")
	prev := fmt.Sprintf("%s/importacoes/%d", u, a.conta(`SELECT max(id) FROM importacoes`))
	a.entrarComo(2, "administrador").ver(prev).deu(t, 404) // só quem enviou
	a.espera(3, "0/0", "prévia")
	ana.seguir(prev).tem(t, "Registros novos: 3")
	ana.enviar(prev).deu(t, 404)
	a.espera(3, "0/1", "informou dados")
	a.espera(4, "15/1", "reportou")
	a.espera(6, "5/1", "ignorou")
	a.espera(1, "0/0", "a própria pessoa fica de fora")
	ana.ver(u).tem(t, "Comercial &lt;x&gt;", "Recife", "Rui Gestor")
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
	for corpo, quer := range map[string]string{"a,b\n1,2\n": "colunas obrigatórias", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1": "protegida por senha", "PK\x03\x04": "não pôde ser lido"} {
		ana.subir(u+"/importar", "r.csv", corpo)
		ana.ver(u).tem(t, quer)
	}
	// clicar e reportar tem pontos próprios
	ana.seguir(u, "pessoa", "5", "resultado", "clicou_reportou", "justificativa", "x").tem(t, "Clicou e reportou")
	a.espera(5, "5/1", "clicou e reportou")
	ana.ver("/gestao/phishing").tem(t, `<td class="num">4</td><td class="num">3</td><td class="num">1</td><td class="num">0</td>`)
	ana.seguir("/gestao/phishing", "nome", "Futura", "data", "2027-01-10").tem(t, "a partir da data da campanha")
	f := fmt.Sprintf("/gestao/phishing/%d", a.conta(`SELECT max(id) FROM campanhas`))
	ana.seguir(f, "pessoa", "3", "resultado", "reportou", "justificativa", "x").tem(t, "a partir da data da campanha")
	// mudar a regra não mexe no passado
	pts := []string{"treino", "10", "questionario", "10", "reportou", "99", "ignorou", "5", "clicou", "-5", "clicou_reportou", "7", "informou", "-10", "informou_reportou", "-2"}
	ana.seguir("/gestao/acoes/pontos", pts...).tem(t, "Alterações salvas", `value="99"`)
	a.espera(4, "15/1", "regra nova")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='regras.salvar'`); s != "reportou: 15 > 99; clicou: 0 > -5; clicou_reportou: 5 > 7; informou: 0 > -10; informou_reportou: 5 > -2" {
		t.Error("auditoria das regras:", s)
	}
}

// O modelo que o sistema entrega é lido pelo próprio sistema, nos dois idiomas e formatos.
func TestModeloDePhishing(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	for _, l := range []string{"pt-BR", "en-US"} {
		ana.seguir("/idioma", "idioma", l)
		for _, f := range []string{"", "?formato=csv"} {
			r := ana.ver("/gestao/phishing/modelo"+f).deu(t, 200)
			x, err := regras.ResultadosPhishing([]byte(r.corpo))
			if err != nil || len(x.Pessoas) != 1 || x.Pessoas[0].Situacao() != "clicou_reportou" || x.Pessoas[0].Gestor != "Gestor Exemplo" || x.Pessoas[0].Localizacao == "" || x.Pessoas[0].Nome == "" || x.Pessoas[0].Departamento == "" {
				t.Error(l, f, x, err)
			}
			if n := r.cab.Get("Content-Disposition"); !strings.Contains(n, "modelo-phishing.") {
				t.Error("nome do arquivo:", n)
			}
		}
	}
}

func TestContestacoes(t *testing.T) {
	a := escola(t)
	ana, caio, duda := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	ajuste := func(p int, v string) resposta {
		return ana.seguir(fmt.Sprintf("/gestao/pessoas/%d/pontos", p), "valor", v, "data", "2026-12-10", "motivo", "Apoio na campanha")
	}
	ajuste(3, "7").tem(t, "Ajuste registrado", "Apoio na campanha", "Registrado por Ana Adm")
	ajuste(3, "0").tem(t, "diferente de zero")
	ajuste(1, "50").tem(t, "ninguém decide sobre si mesmo")
	l := fmt.Sprint(a.conta(`SELECT id FROM lancamentos WHERE pessoa_id=3`))
	caio.ver("/contestacoes/nova?lancamento="+l).tem(t, "selected>Ajuste manual: Apoio na campanha (&#43;7)", "15 dias")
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

// Só quem tem a permissão recebe do servidor o que passa da 10ª posição. A opção antiga, mesmo ligada no banco, não libera nada.
func TestRankingPorPerfil(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	a.exec(`UPDATE configuracao SET ranking_completo=true`)
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2026','2026-01-01','2026-12-31')`)
	a.exec(`INSERT INTO pessoas (id, nome, email, area_id, admissao) SELECT 100+n, 'Pessoa '||n, 'p'||n||'@exemplo.test', 902, '2020-01-01' FROM generate_series(1,12) n`)
	a.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) SELECT 100+n, 100-least(n,10), '2026-12-10', '2026-12-10', 'ajuste', 'x', (SELECT id FROM contas WHERE pessoa_id=1), now() FROM generate_series(1,12) n`)
	a.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (3, 1, '2026-12-10', '2026-12-10', 'ajuste', 'x', (SELECT id FROM contas WHERE pessoa_id=1), now())`)
	ana.ver("/gestao/ciclos").naoTem(t, "ranking completo", `name="completo"`)
	ana.seguir("/gestao/ciclos/regras", "prazo", "15", "preliminar", "20", "completo", "sim").tem(t, "Alterações salvas")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='regras.salvar'`); s != "preliminar: 15 > 20" {
		t.Error("auditoria:", s)
	}
	for _, caminho := range []string{"/ranking", "/ranking?mes=202612", "/ranking?completo=sim"} {
		for pessoa, grupo := range map[int64]string{3: "colaboradores", 2: "conteudo"} {
			r := a.entrarComo(pessoa, grupo).ver(caminho).tem(t, "Pessoa 10<", "Pessoa 11<", "Pessoa 12<", "A sua posição", "18 participantes")
			r.naoTem(t, "Duda Colab", "Fábio Outro", "Ana Adm", "lista completa")
			if n := strings.Count(r.corpo, "<tr"); n != 1+12 {
				t.Error(grupo, caminho, "linhas:", n)
			}
		}
		for pessoa, grupo := range map[int64]string{5: "visualizador", 1: "administrador"} {
			r := a.entrarComo(pessoa, grupo).ver(caminho).tem(t, "Duda Colab", "Fábio Outro", "lista completa", `class="eu"`)
			r.naoTem(t, "A sua posição")
			if n := strings.Count(r.corpo, "<tr"); n != 1+18 {
				t.Error(grupo, caminho, "linhas:", n)
			}
		}
	}
	// quem está entre os dez aparece na própria lista, sem repetir; quem não participa não tem posição
	a.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (3, 200, '2026-12-10', '2026-12-10', 'ajuste', 'x', (SELECT id FROM contas WHERE pessoa_id=1), now())`)
	a.entrarComo(3, "colaboradores").ver("/ranking").tem(t, `class="eu"`, "Caio Colab").naoTem(t, "A sua posição", "Pessoa 12<")
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=3`)
	a.entrarComo(3, "colaboradores").ver("/ranking").tem(t, "Você não participa").naoTem(t, "A sua posição", "Caio Colab")
}

func TestRankingECiclos(t *testing.T) {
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
	ponto(3, 40, "2025-12-31") // antes do ciclo
	a.exec(`UPDATE pessoas SET admissao='2026-11-01' WHERE id=101`)
	caio, edu := a.entrarComo(3, "colaboradores"), a.entrarComo(5, "visualizador")

	// sem ciclo não há ranking, mas os pontos aparecem
	caio.ver("/ranking").tem(t, "Nenhum ciclo começou").naoTem(t, "Pessoa 1", "/gestao/ciclos")
	caio.ver("/pontos").tem(t, "<dd>41</dd>")
	ciclo := func(nome, ini, fim string, mais ...string) resposta {
		return ana.seguir("/gestao/ciclos", append([]string{"nome", nome, "inicio", ini, "fim", fim}, mais...)...)
	}
	ana.ver("/gestao/ciclos").tem(t, "Nenhum ciclo cadastrado")
	ana.ver("/gestao/ciclos/novo").tem(t, `value="2026-01-01"`, `value="2026-06-30"`)
	ciclo("2026 <anual>", "2026-01-01", "2026-12-31").tem(t, "2026 &lt;anual&gt;", "Em andamento", "De 01/01/2026 a 31/12/2026", "aguarda o fechamento depois de 15/01/2027")
	um := a.conta(`SELECT max(id) FROM ciclos`)
	ana.ver("/gestao/ciclos/novo").tem(t, `value="2027-01-01"`, `value="2027-06-30"`)
	for quer, r := range map[string]resposta{
		"Já existe um ciclo":   ciclo("2026 <ANUAL>", "2027-01-01", "2027-06-30"),
		"se sobrepõem":         ciclo("Outro", "2026-12-31", "2027-06-30"),
		"precisa ser igual ou": ciclo("Outro", "2027-06-30", "2027-01-01"),
		"até três anos":        ciclo("Outro", "2027-01-01", "2031-01-01"),
	} {
		r.tem(t, quer)
	}
	ciclo("1º trimestre de 2027", "2027-01-15", "2027-03-31").tem(t, "Futuro")
	dois := a.conta(`SELECT max(id) FROM ciclos`)

	r := caio.ver("/ranking").tem(t, "Pessoa 1 <", "novo", "A sua posição", "Só você vê esta posição", "<dd>13º</dd>", "18 participantes", "dez primeiras posições.", "2º").naoTem(t, "1º trimestre", "preliminar", "Todo o histórico")
	r.naoTem(t, "Pessoa 12", "Duda Colab", "/gestao/pessoas", `class="eu"`)
	if n := strings.Count(r.corpo, "<tr"); n != 1+11 { // título e 11 pessoas até a 10ª posição (empate); a própria fica fora da lista
		t.Error("linhas visíveis:", n)
	}
	edu.ver("/ranking").tem(t, "Pessoa 12", "Duda Colab").naoTem(t, "/gestao/pessoas")
	ana.ver("/ranking").tem(t, fmt.Sprintf("/gestao/pessoas/101/pontos?ciclo=%d", um))
	caio.ver(fmt.Sprintf("/ranking?ciclo=%d&mes=202611", um)).tem(t, "1º", `<option value="202611" selected>Novembro 2026`)
	caio.ver("/ranking?ciclo=999&mes=999999").deu(t, 200).tem(t, "18 participantes")
	caio.ver(fmt.Sprintf("/ranking?ciclo=%d", dois)).tem(t, "18 participantes") // o que não começou não abre
	caio.ver("/pontos").tem(t, "<dd>1</dd>")
	caio.ver("/pontos?ciclo=tudo").tem(t, "<dd>41</dd>", "Dezembro 2025")
	// quem não participa
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=101`)
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=102`)
	edu.ver("/ranking").tem(t, "16 participantes").naoTem(t, "Pessoa 1<", "Pessoa 2<")
	a.exec(`UPDATE pessoas SET ranking='area' WHERE id=102`)
	ana.seguir("/gestao/ciclos/regras", "prazo", "15", "preliminar", "15").tem(t, "Alterações salvas")

	// acabou o último dia: o resultado é preliminar, e o que se decide do período ainda conta nele
	ctx := context.Background()
	caio.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "x")
	rep := a.entrarComo(4, "colaboradores").reportar("ocorrido", "2026-12-20")
	rep2 := a.entrarComo(4, "colaboradores").reportar("ocorrido", "2026-12-21")
	a.em("2027-01-15 23:50")
	a.s.rodada(ctx)
	ana, caio = a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	caio.ver("/ranking").tem(t, "1º trimestre de 2027", `value="`+fmt.Sprint(dois)+`" selected`)
	ver := fmt.Sprintf("/ranking?ciclo=%d", um)
	caio.ver(ver).tem(t, "Resultado preliminar: pode mudar até 15/01/2027")
	ana.ver("/gestao/ciclos").tem(t, "Resultado preliminar", "Decida os reportes e as contestações até 15/01/2027", "Contestações abertas</dt><dd>1</dd>", "Reportes sem decisão</dt><dd>2</dd>")
	ana.decidir(rep, "validado", "4", "")
	ponto(3, 7, "2026-12-30")
	caio.ver(ver+"&mes=202612").tem(t, "<dd>7</dd>").naoTem(t, `<td class="num">20</td>`)
	ana.ver(ver+"&mes=202612").tem(t, `<td class="num">7</td>`, `<td class="num">20</td>`)
	a.andar(20 * time.Minute) // virou o dia 16: o prazo acabou, mas nada se fecha sozinho
	a.s.rodada(ctx)
	ana = a.entrarComo(1, "administrador")
	ana.ver("/gestao/ciclos").tem(t, "Aguardando fechamento", "O prazo preliminar terminou em 15/01/2027")
	a.entrarComo(3, "colaboradores").ver(ver).tem(t, "Resultado preliminar: aguarda o fechamento do ciclo")
	if n := a.conta(`SELECT count(*) FROM ciclo_fechamentos`); n != 0 {
		t.Error("fechou sozinho")
	}
	_ = rep2

	// o ciclo aberto muda de datas e pode ser excluído; os pontos ficam
	x := fmt.Sprint(dois)
	ana.ver("/gestao/ciclos/"+x).tem(t, "1º trimestre de 2027")
	ciclo("Trimestre", "2027-01-17", "2027-04-10", "id", x).tem(t, "Trimestre", "De 17/01/2027 a 10/04/2027")
	ciclo("Trimestre", "2026-12-31", "2027-04-10", "id", x).tem(t, "se sobrepõem")
	ana.ver("/gestao/ciclos/"+x+"/excluir").tem(t, "Trimestre", "continuam no histórico")
	ana.seguir("/gestao/ciclos/"+x+"/excluir", "confirmacao", "sim").tem(t, "Digite")
	ana.seguir("/gestao/ciclos/"+x+"/excluir", "confirmacao", "Confirmar").naoTem(t, "Trimestre")
	a.espera(112, "88/1", "ciclo excluído")
	// ciclo já terminado pode ser cadastrado e corrigido: ele só aguarda o fechamento
	ciclo("2025", "2025-01-01", "2025-12-31").tem(t, "Aguardando fechamento")
	ciclo("Ano de 2025", "2025-01-01", "2025-12-31", "id", fmt.Sprint(a.conta(`SELECT max(id) FROM ciclos`))).tem(t, "Ano de 2025")
}

// O caminho inteiro do fechamento: fora de hora, com pendência, sem observação, sem confirmação, certo, o que chega depois, reabertura e segunda versão.
func TestFechamentoDoCiclo(t *testing.T) {
	a := escola(t)
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('=2026','2026-01-01','2026-12-31'),('2027','2027-01-01','2027-12-31')`)
	id := a.conta(`SELECT min(id) FROM ciclos`)
	base := fmt.Sprintf("/gestao/ciclos/%d", id)
	ana, caio, duda := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	ponto := func(pessoa, valor int, dia string) resposta {
		t.Helper()
		return ana.seguir(fmt.Sprintf("/gestao/pessoas/%d/pontos", pessoa), "valor", fmt.Sprint(valor), "data", dia, "motivo", "x").tem(t, "Ajuste registrado")
	}
	fechar := func(n *navegador, obs, conf string) resposta {
		return n.seguir(base+"/fechar", "observacao", obs, "confirmacao", conf)
	}
	nada := func(quando string) {
		t.Helper()
		if n := a.conta(`SELECT count(*) FROM ciclo_fechamentos`); n != 0 {
			t.Fatal("fechou:", quando)
		}
	}
	ponto(3, 10, "2026-11-10").naoTem(t, "já está fechado")
	ponto(4, 7, "2026-12-10")
	ponto(6, 7, "2026-12-11")
	// fora de hora, sem nenhuma pendência: futuro, em andamento e no último dia do prazo preliminar
	for _, c := range []int{id, id + 1} {
		ana.seguir(fmt.Sprintf("/gestao/ciclos/%d/fechar", c), "observacao", "x", "confirmacao", "confirmar").tem(t, "só pode ser fechado depois do prazo preliminar")
	}
	a.em("2027-01-15 23:50")
	a.entrarComo(1, "administrador").seguir(base+"/fechar", "observacao", "x", "confirmacao", "confirmar").tem(t, "que termina em 15/01/2027")
	nada("fora de hora")
	a.em("2026-12-26 15:00")
	rep := duda.reportar("ocorrido", "2026-12-20")
	caio.seguir("/contestacoes", "fato", "2026-12-21", "motivo", "Faltou")
	con := a.conta(`SELECT max(id) FROM contestacoes`)
	foto := func(versao int) string {
		return a.txt(`SELECT md5(f::text || (SELECT string_agg(r::text, '' ORDER BY r::text) FROM ciclo_resultados r WHERE r.fechamento_id=f.id)) FROM ciclo_fechamentos f WHERE versao=$1`, versao)
	}

	a.em("2027-01-16 09:00")
	ana = a.entrarComo(1, "administrador")
	// só o Administrador
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		n := a.entrarComo(pessoa, grupo)
		for _, c := range []string{base + "/fechar", base + "/fechamentos", base + "/fechamentos/1/csv"} {
			n.ver(c).deu(t, 404)
		}
		n.enviar(base+"/fechar", "observacao", "x", "confirmacao", "confirmar").deu(t, 404)
		n.enviar(base+"/reabrir", "versao", "1", "justificativa", "x").deu(t, 404)
	}
	nada("sem permissão")
	// com pendências, a tela lista cada uma com o endereço e não oferece o formulário
	ana.ver(base+"/fechar").tem(t, "Pendências (2)", fmt.Sprintf(`href="/reportes/%d"`, rep), fmt.Sprintf(`href="/contestacoes?numero=%d"`, con), "Duda Colab", "Caio Colab").naoTem(t, `name="observacao"`)
	ana.ver(fmt.Sprintf("/contestacoes?numero=%d", con)).tem(t, "<details open>", "Faltou")
	fechar(ana, "ok", "confirmar").tem(t, "O ciclo tem 2 pendências")
	ana.decidir(rep, "validado", "4", "")
	fechar(ana, "ok", "confirmar").tem(t, "O ciclo tem 1 pendências")
	ana.seguir(fmt.Sprintf("/contestacoes/%d/decidir", con), "decisao", "recusada", "resposta", "Não procede")
	ana.ver(base+"/fechar").tem(t, "Este fechamento será a versão 1", "Participantes", "Primeiras posições", "Duda Colab", `name="observacao"`).naoTem(t, "Pendências")
	fechar(ana, " ", "confirmar").tem(t, "Preencha")
	fechar(ana, "ok", "sim").tem(t, "Digite &#34;confirmar&#34; para fechar o ciclo")
	ana.enviar("/gestao/ciclos/999/fechar", "observacao", "x", "confirmacao", "confirmar").deu(t, 404)
	nada("sem observação ou confirmação")

	fechar(ana, "Conferido com <b>RH</b>", "Confirmar").tem(t, "Ciclo fechado", "Versão 1", "Ana Adm", "&lt;b&gt;RH", "Valores e regras", "Phishing por e-mail")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='ciclo.fechar'`); s != "nome: =2026; versão: 1; participantes: 6" {
		t.Error("auditoria:", s)
	}
	if n := a.conta(`SELECT count(DISTINCT mes) FROM ciclo_resultados`); n != 13 {
		t.Error("ciclo inteiro e doze meses:", n)
	}
	if n := a.conta(`SELECT jsonb_array_length(regras->'acoes') FROM ciclo_fechamentos`); n != a.conta(`SELECT count(*) FROM tipos_reporte`) {
		t.Error("ações guardadas:", n)
	}
	fechar(ana, "de novo", "confirmar").tem(t, "já foi fechado")
	ana.ver("/gestao/ciclos").tem(t, "Resultado fechado em 16/01/2027, versão 1").naoTem(t, fmt.Sprintf(`href="%s"`, base), base+"/fechar")
	ana.ver(base).deu(t, 404)
	ana.enviar("/gestao/ciclos", "id", fmt.Sprint(id), "nome", "x", "inicio", "2026-01-01", "fim", "2026-12-30").deu(t, 404)
	ana.enviar(base+"/excluir", "confirmacao", "confirmar").deu(t, 404)

	// o que chega depois: só no histórico, com aviso, e em nenhum outro ciclo
	v1, ver := foto(1), fmt.Sprintf("/ranking?ciclo=%d", id)
	edu := a.entrarComo(5, "visualizador")
	antes := edu.ver(ver).tem(t, "Resultado fechado em 16/01/2027", `<td class="num">27</td>`).corpo
	ponto(6, 500, "2026-12-15").tem(t, "já está fechado: os pontos ficam só no histórico")
	ana.ver(fmt.Sprintf("/gestao/pessoas/6/pontos?ciclo=%d", id)).tem(t, "chegou depois do fechamento", "<dd>7</dd>", "&#43;500")
	duda = a.entrarComo(4, "colaboradores")
	rep2 := duda.reportar("ocorrido", "2026-12-28")
	ana.decidir(rep2, "validado", "4", "").tem(t, "já está fechado")
	ana.decidir(rep, "recusado", "4", "engano").tem(t, "já está fechado") // o estorno também não muda o resultado
	duda.seguir("/contestacoes", "fato", "2027-01-05", "motivo", "x")
	duda.ver(fmt.Sprintf("/pontos?ciclo=%d", id)).tem(t, "<dd>27</dd>", "Só no histórico")
	duda.ver("/pontos").tem(t, "<dd>0</dd>")
	if d := edu.ver(ver).corpo; d != antes {
		t.Error("o ranking fechado mudou")
	}
	edu.ver("/ranking").tem(t, "2027").naoTem(t, "500")
	if foto(1) != v1 {
		t.Error("a cópia mudou")
	}
	if s := a.txt(`SELECT string_agg(DISTINCT competencia::text, ' ') FROM lancamentos WHERE pessoa_id=6 AND valor=500`); s != "2026-12-15" {
		t.Error("o ponto fica no dia do fato:", s)
	}

	// CSV: protegido contra fórmula, com quem já saiu, que na tela não aparece
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=6`)
	edu.ver(ver).naoTem(t, "Fábio Outro")
	r := ana.ver(base+"/fechamentos/1/csv").deu(t, 200).tem(t, "Ciclo;Versão;", "'=2026;1;2026-01-01;2026-12-31;", ";Ana Adm;Ciclo inteiro;1;4;Duda Colab;Vendas;27", ";2026-12;", "Fábio Outro;Jurídico;7")
	if n := strings.Count(r.corpo, "\n"); n != 1+13*6 {
		t.Error("linhas do CSV:", n)
	}
	ana.ver(base+"/fechamentos/2/csv").deu(t, 404)
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='ciclo.exportar'`); n != 1 {
		t.Error("exportação na auditoria:", n)
	}

	// reabrir: justificativa, versão em vigor e nova contagem com o que chegou depois
	ana.seguir(base+"/reabrir", "versao", "1", "justificativa", " ").tem(t, "Preencha")
	ana.seguir(base+"/reabrir", "versao", "2", "justificativa", "x").tem(t, "não está mais em vigor")
	ana.seguir(base+"/reabrir", "versao", "1", "justificativa", "Ponto do Fábio").tem(t, "Ciclo reaberto", "Reaberto em 16/01/2027", "por Ana Adm", "Ponto do Fábio", "Aguardando fechamento", base+"/fechar")
	ana.seguir(base+"/reabrir", "versao", "1", "justificativa", "x").tem(t, "não está mais em vigor")
	ana.ver(base).deu(t, 404) // reaberto, continua sem mudar nome e datas
	ana.enviar(base+"/excluir", "confirmacao", "confirmar").deu(t, 404)
	duda.ver(fmt.Sprintf("/pontos?ciclo=%d", id)).naoTem(t, "Só no histórico")
	a.exec(`UPDATE pessoas SET situacao='ativo' WHERE id=6`)
	edu.ver(ver).tem(t, "aguarda o fechamento", `<td class="num">507</td>`)
	fechar(ana, "Corrigido", "confirmar").tem(t, "Versão 2", "Versão 1", "Corrigido")
	edu.ver(ver).tem(t, "Resultado fechado", `<td class="num">507</td>`)
	if foto(1) != v1 {
		t.Error("a versão 1 mudou com a reabertura")
	}
	ana.ver(base+"/fechamentos/1/csv").deu(t, 200).naoTem(t, ";507")
	ana.ver(base+"/fechamentos/2/csv").deu(t, 200).tem(t, ";507")

	// barreiras do banco, valendo até para o dono das tabelas
	dono := a.dono
	for sql, cod := range map[string]string{
		`UPDATE lancamentos SET valor=9`: "PCT02", `DELETE FROM lancamentos`: "PCT02", `TRUNCATE lancamentos CASCADE`: "PCT02",
		`UPDATE ciclo_fechamentos SET observacao='y'`: "PCT02", `DELETE FROM ciclo_fechamentos`: "PCT02", `TRUNCATE ciclo_fechamentos CASCADE`: "PCT02",
		`UPDATE ciclo_resultados SET pontos=1`: "PCT02", `DELETE FROM ciclo_resultados`: "PCT02", `TRUNCATE ciclo_resultados`: "PCT02",
		`UPDATE ciclo_reaberturas SET justificativa='y'`: "PCT02", `DELETE FROM ciclo_reaberturas`: "PCT02",
		`UPDATE ciclos SET fim='2026-12-30' WHERE nome='=2026'`: "PCT03", `DELETE FROM ciclos WHERE nome='=2026'`: "PCT03",
		`INSERT INTO ciclo_resultados (fechamento_id, mes, pessoa_id, nome, departamento, posicao, pontos) SELECT id, 0, 2, 'x', '', 1, 1 FROM ciclo_fechamentos WHERE versao=2`:                                 "PCT02",
		`INSERT INTO ciclo_fechamentos (ciclo_id, versao, nome, inicio, fim, fechado_em, observacao) SELECT ciclo_id, 3, nome, inicio, fim, now(), '' FROM ciclo_fechamentos WHERE versao=2`:                     "PCT03",
		`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (1,1,'2027-01-01','2027-01-01','ajuste','x',(SELECT id FROM contas WHERE pessoa_id=1),now())`: "PCT01",
	} {
		if _, err := dono.Exec(context.Background(), sql); codigoSQL(err) != cod {
			t.Errorf("%s: esperava %s, veio %v", sql, cod, err)
		}
	}
}

// Ciclo fechado sozinho por uma versão anterior: sem conta e sem regras. Aparece, exporta e pode ser reaberto.
func TestFechamentoAntigo(t *testing.T) {
	a := escola(t)
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2025','2025-01-01','2025-12-31')`)
	id := a.conta(`SELECT max(id) FROM ciclos`)
	a.exec(`WITH f AS (INSERT INTO ciclo_fechamentos (ciclo_id, versao, nome, inicio, fim, fechado_em, observacao) SELECT id, 1, nome, inicio, fim, '2026-01-16', '' FROM ciclos RETURNING id) SELECT * FROM f`)
	ana := a.entrarComo(1, "administrador")
	base := fmt.Sprintf("/gestao/ciclos/%d", id)
	ana.ver(base+"/fechamentos").tem(t, "Fechado automaticamente por uma versão anterior", "Sistema").naoTem(t, "Valores e regras")
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "5", "data", "2025-12-01", "motivo", "x").tem(t, "já está fechado")
	ana.ver(fmt.Sprintf("/gestao/pessoas/3/pontos?ciclo=%d", id)).tem(t, "Só no histórico", "<dd>0</dd>")
	ana.ver(base+"/fechamentos/1/csv").deu(t, 200).tem(t, "Ciclo;Versão")
	ana.seguir(base+"/reabrir", "versao", "1", "justificativa", "x").tem(t, "Ciclo reaberto")
	ana.seguir(base+"/fechar", "observacao", "ok", "confirmacao", "confirmar").tem(t, "Versão 2")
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

	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2026','2026-01-01','2026-12-31')`)
	ciclo := a.conta(`SELECT max(id) FROM ciclos`)
	a.em("2027-01-20 10:00")
	ana = a.entrarComo(1, "administrador")
	for i := range 13 {
		g.Go(func() {
			if i == 5 || i == 6 { // dois fechamentos ao mesmo tempo
				copia(ana).enviar(fmt.Sprintf("/gestao/ciclos/%d/fechar", ciclo), "observacao", "x", "confirmacao", "confirmar").deu(t, 303)
				return
			}
			if i == 7 { // e uma edição: ou vale antes do fechamento, ou é recusada
				copia(ana).enviar("/gestao/ciclos", "id", fmt.Sprint(ciclo), "nome", "2026", "inicio", "2026-01-01", "fim", "2026-12-30")
				return
			}
			copia(ana).enviar(fmt.Sprintf("/gestao/pessoas/%d/pontos", 3+i%2), "valor", "1", "data", "2026-12-30", "motivo", fmt.Sprint("x", i)).deu(t, 303)
		})
	}
	g.Wait()
	if n := a.conta(`SELECT count(*) FROM lancamentos WHERE origem='ajuste'`); n != 10 {
		t.Error("ajustes:", n)
	}
	for range 6 { // o mesmo ajuste, enviado várias vezes ao mesmo tempo
		g.Go(func() {
			copia(ana).enviar("/gestao/pessoas/3/pontos", "valor", "3", "data", "2027-01-10", "motivo", "repetido").deu(t, 303)
		})
	}
	g.Wait()
	if n := a.conta(`SELECT count(*) FROM lancamentos WHERE motivo='repetido'`); n != 1 {
		t.Error("ajuste repetido:", n)
	}
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='ciclo.fechar'`); n != 1 {
		t.Fatal("o ciclo deveria fechar uma vez:", n)
	}
	if n := a.conta(`SELECT count(*) FROM ciclos c JOIN ciclo_fechamentos f ON f.ciclo_id=c.id WHERE (c.nome,c.inicio,c.fim) IS DISTINCT FROM (f.nome,f.inicio,f.fim)`); n != 0 {
		t.Error("o ciclo mudou depois de fechado")
	}
	// a cópia bate com o que tinha entrado até ali, e o resto aparece como atrasado
	if n := a.conta(`SELECT count(*) FROM ciclo_resultados r JOIN ciclo_fechamentos f ON f.id=r.fechamento_id WHERE mes=0 AND pontos <> (SELECT coalesce(sum(valor),0) FROM lancamentos l WHERE l.pessoa_id=r.pessoa_id AND competencia BETWEEN f.inicio AND f.fim AND l.id <= (f.regras->>'ultimo_lancamento')::bigint)`); n != 0 {
		t.Error("o resultado guardado não bate com os lançamentos:", n)
	}
}

func TestAcoes(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	ana.ver("/gestao/acoes").tem(t, "Phishing por e-mail", "Limite mensal: 25", "Outros", "Phishing: clicou e reportou", "Nenhuma ação cadastrada")
	caio.ver("/reportes/novo").tem(t, "Compartilhamento de senha").naoTem(t, "Em nome de")
	ana.seguir("/gestao/acoes", "id", "12", "nome", "Compartilhamento de senha", "pontos", "10").tem(t, "Inativa")
	caio.ver("/reportes/novo").naoTem(t, "Compartilhamento de senha")
	caio.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "12", "ocorrido", "2026-12-24", "descricao", "x")
	caio.ver("/reportes/novo").tem(t, "opção válida")
	ana.seguir("/gestao/acoes", "uso", "reporte", "nome", "OUTROS", "pontos", "1").tem(t, "Já existe uma ação")
	ana.seguir("/gestao/acoes", "uso", "reporte", "nome", "Crachá perdido", "nome_en", "Lost badge", "pontos", "3", "teto", "6", "ativo", "sim").tem(t, "Crachá perdido", "Limite mensal: 6")
	ana.seguir("/gestao/acoes", "uso", "reporte", "nome", "X", "pontos", "-1").tem(t, "entre 0 e 1000")
	ana.seguir("/gestao/acoes", "uso", "outro", "nome", "X", "pontos", "1").tem(t, "opção válida")
	ana.enviar("/gestao/acoes", "id", "999", "nome", "X", "pontos", "1").deu(t, 404)
	ana.ver("/gestao/acoes/12").tem(t, "Reportadas pelo colaborador").naoTem(t, `name="uso"`)

	// ação criada pela administração não aparece para reportar, e o contrário também não
	ana.ver("/gestao/acoes/lancar").tem(t, "Nenhuma ação cadastrada")
	ana.seguir("/gestao/acoes", "uso", "administracao", "nome", "Palestrou <em> evento", "pontos", "30", "teto", "50", "ativo", "sim").tem(t, "Palestrou &lt;em&gt; evento")
	id := fmt.Sprint(a.conta(`SELECT max(id) FROM tipos_reporte`))
	caio.ver("/reportes/novo").naoTem(t, "Palestrou")
	caio.subirCampo("anexo", "/reportes/novo", "", "", "categoria", id, "ocorrido", "2026-12-24", "descricao", "x")
	caio.ver("/reportes/novo").tem(t, "opção válida")
	rep := caio.reportar()
	ana.decidir(rep, "validado", id, "").tem(t, "opção válida")
	// o uso não muda depois de criada
	ana.seguir("/gestao/acoes", "id", id, "uso", "reporte", "nome", "Palestrou em evento", "pontos", "30", "teto", "50", "ativo", "sim")
	if a.conta(`SELECT count(*) FROM tipos_reporte WHERE id=$1 AND uso='administracao'`, id) != 1 {
		t.Error("o uso da ação mudou")
	}

	const tela = "/gestao/acoes/lancar"
	ana.ver(tela+"?pessoa=3").tem(t, `value="3" checked`, "Palestrou em evento").naoTem(t, `value="1"`)
	lancar := func(acao, dia, desc string, pessoas ...string) resposta {
		p := []string{"acao", acao, "data", dia, "descricao", desc}
		for _, x := range pessoas {
			p = append(p, "pessoa", x)
		}
		return ana.seguir(tela, p...)
	}
	lancar(id, "2026-12-20", "Evento <interno>", "3", "4", "3").tem(t, "Registros novos: 2")
	a.espera(3, "30/1", "ação lançada")
	lancar(id, "2026-12-20", "Evento <interno>", "3", "4", "6").tem(t, "Registros novos: 1. Já existentes: 2")
	a.espera(3, "30/1", "clique repetido")
	lancar(id, "2026-12-21", "Outro evento", "3")
	a.espera(3, "50/2", "limite mensal")
	caio.ver("/pontos").tem(t, "Ação reconhecida pela administração", "Palestrou em evento: Evento &lt;interno&gt;", "Contestar")
	for quer, r := range map[string]resposta{
		"ao menos um":              lancar(id, "2026-12-20", "x"),
		"não pode ser futura":      lancar(id, "2026-12-28", "x", "3"),
		"campos obrigatórios":      lancar(id, "2026-12-20", "", "3"),
		"ninguém decide sobre si":  lancar(id, "2026-12-20", "x", "3", "1"),
		"Selecione uma opção váli": lancar("1", "2026-12-20", "x", "3"), // tipo de reporte
	} {
		r.tem(t, quer)
	}
	lancar(id, "2026-12-20", "x", "3", "999").tem(t, "opção válida")
	a.espera(3, "50/2", "recusas")
	// data sem ciclo: registra e avisa que não entra no ranking
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2026','2026-01-01','2026-12-31')`)
	const avisa = "A data está fora dos ciclos"
	lancar(id, "2026-12-19", "no ciclo", "6").tem(t, "Registros novos: 1").naoTem(t, avisa)
	lancar(id, "2020-01-15", "antiga", "6").tem(t, "Registros novos: 1", avisa)
	lancar(id, "2020-01-15", "antiga", "6").tem(t, "Registros novos: 0").naoTem(t, avisa)
	ajuste := []string{"valor", "3", "data", "2019-01-01", "motivo", "x"}
	ana.seguir("/gestao/pessoas/6/pontos", ajuste...).tem(t, "Ajuste registrado. "+avisa)
	ana.seguir("/gestao/pessoas/6/pontos", ajuste...).tem(t, "Já existe um ajuste com os mesmos pontos")
	ana.seguir("/gestao/pessoas/6/pontos", "valor", "3", "data", "2026-12-01", "motivo", "x").tem(t, "Ajuste registrado.").naoTem(t, avisa)
	// ação que tira pontos
	ana.seguir("/gestao/acoes", "uso", "administracao", "nome", "Compartilhou a senha", "pontos", "-20", "teto", "5", "ativo", "sim")
	lancar(fmt.Sprint(a.conta(`SELECT max(id) FROM tipos_reporte`)), "2026-12-20", "x", "3")
	a.espera(3, "30/3", "ação negativa")
	caio.enviar(tela, "acao", id, "data", "2026-12-20", "descricao", "x", "pessoa", "4").deu(t, 404)
	if _, err := a.b.Exec(context.Background(), `UPDATE tipos_reporte SET pontos=-1 WHERE uso='reporte' AND id=1`); codigoSQL(err) != "23514" {
		t.Error("o banco deveria recusar reporte que tira pontos:", err)
	}
}
