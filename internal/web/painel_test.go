package web

import (
	"fmt"
	"html"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	numeroPainel = regexp.MustCompile(`<h3>([^<]+)</h3><p class="numero[^"]*"><a href="([^"]+)">([^<]+)</a></p>(?:<p class="nota">([^<]+)</p>)?`)
	totalLista   = regexp.MustCompile(`<strong>(\d+) registros?</strong>`)
	linhaTabela  = regexp.MustCompile(`(?s)<tbody>(.*?)</tbody>`)
)

type indicador struct{ valor, nota, lista string }

// indicadores lê os números do painel pela tela.
func (r resposta) indicadores() map[string]indicador {
	m := map[string]indicador{}
	for _, x := range numeroPainel.FindAllStringSubmatch(r.corpo, -1) {
		m[x[1]] = indicador{x[3], x[4], html.UnescapeString(x[2])}
	}
	return m
}

func (r resposta) registros() int {
	x := totalLista.FindStringSubmatch(r.corpo)
	if x == nil {
		return -1
	}
	n, _ := strconv.Atoi(x[1])
	return n
}

// programa monta: obrigatório A para todos (6 pessoas) e B só para o Jurídico (Fábio); um recomendado, que não entra na conta.
func programa(t *testing.T) (*ambiente, *navegador) {
	a := escola(t)
	bia, ana := a.entrarComo(2, "conteudo"), a.entrarComo(1, "administrador")
	ta := a.treino(bia, "a.pdf", pdfTeste, "titulo", "Obrigatório A", "data", "2026-01-10", "prazo", "30", "validade", "365")
	tb := a.treino(bia, "b.pdf", pdfTeste, "titulo", "Obrigatório B", "data", "2026-12-20", "prazo", "30", "publico", "areas", "para", "902")
	a.treino(bia, "c.pdf", pdfTeste, "titulo", "Recomendado C", "nivel", "recomendado")
	a.exec(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida) VALUES ($1,3,'2026-03-10','online',true),($1,4,'2026-11-05','online',true),($2,6,'2026-12-21','online',true)`, ta, tb)
	a.exec(`UPDATE pessoas SET area_id=NULL WHERE id=5`)
	return a, ana
}

func TestPainelConclusao(t *testing.T) {
	a, ana := programa(t)
	conferir := func(filtro, conclusao, de, atrasados string) {
		t.Helper()
		r := ana.ver("/?"+filtro).deu(t, 200)
		m := r.indicadores()
		c, x := m["Conclusão dos obrigatórios"], m["Obrigatórios atrasados"]
		if c.valor != conclusao || c.nota != de || x.valor != atrasados {
			t.Errorf("%s: conclusão %q (%s), atrasados %q; esperava %q (%s) e %q", filtro, c.valor, c.nota, x.valor, conclusao, de, atrasados)
			return
		}
		if conclusao == "" {
			return
		}
		var fez, total int
		_, _ = fmt.Sscanf(de, "%d de %d", &fez, &total)
		if n := ana.ver(c.lista).registros(); n != total {
			t.Errorf("%s: a lista tem %d, o painel %d", filtro, n, total)
		}
		if n := ana.ver(c.lista + map[bool]string{true: "&", false: "?"}[strings.Contains(c.lista, "?")] + "situacao=concluido").registros(); n != fez {
			t.Errorf("%s: concluídos na lista %d, no painel %d", filtro, n, fez)
		}
		if n, _ := strconv.Atoi(atrasados); ana.ver(x.lista).registros() != n {
			t.Errorf("%s: atrasados na lista %d, no painel %d", filtro, ana.ver(x.lista).registros(), n)
		}
	}
	// hoje, 26/12/2026: 7 pares, 3 em dia; no A, venceu para Ana, Bia, Edu e Fábio
	conferir("", "43%", "3 de 7", "4")
	conferir("area=901", "50%", "2 de 4", "2")
	conferir("area=902", "50%", "1 de 2", "1")
	conferir("area=-1", "0%", "0 de 1", "1")
	// no período conta quem concluiu nele; os atrasados continuam os de hoje
	conferir("de=2026-11-01&ate=2026-11-30", "14%", "1 de 7", "4")
	conferir("de=2026-03-10&ate=2026-03-10&area=901", "25%", "1 de 4", "2")
	conferir("de=2026-04-01", "29%", "2 de 7", "4")
	conferir("ate=2026-03-09", "0%", "0 de 7", "4")
	// antes de todos entrarem: não há quem devesse concluir
	r := ana.ver("/?de=2019-01-01&ate=2019-12-31").tem(t, "Sem dados no período")
	if v, ok := r.indicadores()["Conclusão dos obrigatórios"]; ok {
		t.Error("sem dados não é 0%:", v)
	}
	// departamentos somam o total e cada um abre a própria lista
	ana.ver("/").tem(t, "Vendas", "Jurídico", "Sem departamento", `/painel/obrigatorios?area=902`, `/painel/obrigatorios?area=-1`, "2 / 4", "1 / 2", "0 / 1")
	ana.ver("/painel/obrigatorios?area=902").tem(t, "Obrigatório A", "Obrigatório B", "Fábio Outro").naoTem(t, "Recomendado C", "Caio Colab")
	// período que não existe: avisa e não filtra
	for _, q := range []string{"de=2026-12-31&ate=2026-01-01", "de=31/12/2026", "de=2026-02-30", "ate=9999-01-01"} {
		for _, u := range []string{"/", "/painel/obrigatorios", "/reportes", "/contestacoes"} {
			ana.ver(u+"?"+q).deu(t, 200).tem(t, "O período não é válido")
		}
		conferir(q, "43%", "3 de 7", "4")
	}
	ana.ver("/?area=999999").tem(t, "3 de 7")
	// treinamento desativado e pessoa que saiu não contam hoje
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=6`)
	conferir("", "40%", "2 de 5", "3")
	a.exec(`UPDATE treinos SET ativo=false`)
	ana.ver("/").tem(t, "Sem treinamentos obrigatórios", "Sem dados no período").naoTem(t, "0%<")
}

func TestPainelPaginas(t *testing.T) {
	a, ana := programa(t)
	a.exec(`INSERT INTO pessoas (id, nome, email, area_id, admissao) SELECT 1000+n, 'Pessoa '||n, 'p'||n||'@exemplo.test', 901, '2020-01-01' FROM generate_series(1,200) n`)
	vistos, u := 0, "/painel/obrigatorios?area=901&situacao=falta"
	for i := 1; ; i++ {
		r := ana.ver(u).deu(t, 200).tem(t, "202 registros", fmt.Sprintf("Página %d de 3", i))
		vistos += strings.Count(linhaTabela.FindString(r.corpo), "<tr>")
		x := regexp.MustCompile(`href="([^"]+)">Próxima`).FindStringSubmatch(r.corpo)
		if x == nil {
			break
		}
		u = html.UnescapeString(x[1])
	}
	if vistos != 202 {
		t.Error("linhas nas páginas:", vistos)
	}
	ana.ver("/painel/obrigatorios?pagina=99999999999999").deu(t, 200)
	ana.ver("/painel/obrigatorios?pagina=-3").deu(t, 200)
}

func TestPainelPhishing(t *testing.T) {
	a, ana := programa(t)
	ana.ver("/").tem(t, "Phishing entre campanhas", "Sem dados no período").naoTem(t, "<svg role")
	a.exec(`INSERT INTO campanhas (nome, data, conta_id) SELECT n, d::date, (SELECT id FROM contas WHERE pessoa_id=1) FROM (VALUES ('Primeira','2026-02-01'),('Segunda','2026-08-01'),('Sem resultado','2026-09-01')) v(n,d)`)
	a.exec(`INSERT INTO resultados (campanha_id, pessoa_id, resultado, origem, conta_id, criado_em) SELECT c.id, v.p, v.r, 'csv', (SELECT id FROM contas WHERE pessoa_id=2), now() FROM (VALUES
		('Primeira',3,'clicou'),('Primeira',4,'informou'),('Primeira',6,'informou_reportou'),('Primeira',1,'ignorou'),('Segunda',3,'reportou'),('Segunda',4,'clicou_reportou'),('Segunda',6,'ignorou')) v(c,p,r) JOIN campanhas c ON c.nome=v.c`)
	linha := func(u, nome string) string {
		t.Helper()
		for _, x := range strings.Split(ana.ver(u).corpo, "<tr>") {
			if strings.Contains(x, ">"+nome+"</a>") {
				var l []string
				for _, y := range regexp.MustCompile(`class="num">([^<]+)<`).FindAllStringSubmatch(x, -1) {
					l = append(l, y[1])
				}
				return strings.Join(l, " ")
			}
		}
		return ""
	}
	// receberam, clicaram, informaram, reportaram: quem informou também clicou
	for _, x := range [][3]string{
		{"/", "Primeira", "4 75% 50% 25%"}, {"/", "Segunda", "3 33% 0% 67%"}, {"/", "Sem resultado", ""},
		{"/?area=902", "Primeira", "1 100% 100% 100%"}, {"/?area=902", "Segunda", "1 0% 0% 0%"},
		{"/?de=2026-08-01&ate=2026-08-01", "Primeira", ""}, {"/?de=2026-08-01&ate=2026-08-01", "Segunda", "3 33% 0% 67%"},
	} {
		if s := linha(x[0], x[1]); s != x[2] {
			t.Errorf("%s %s: %q, esperava %q", x[0], x[1], s, x[2])
		}
	}
	r := ana.ver("/?area=902").tem(t, "<svg role", "Primeira, 01/02/2026: Clicaram 100% (1/1)")
	if n := strings.Count(r.corpo, `class="ponto"`); n != 6 {
		t.Error("pontos no gráfico:", n)
	}
	// a política de segurança do navegador recusa estilo escrito na página
	if regexp.MustCompile(`\sstyle=`).MatchString(r.corpo) {
		t.Error("estilo dentro da página")
	}
	u := regexp.MustCompile(`href="(/gestao/phishing/\d+\?area=902)">Primeira`).FindStringSubmatch(r.corpo)
	if u == nil {
		t.Fatal("a campanha não leva o departamento")
	}
	ana.ver(u[1]).tem(t, "Fábio Outro", "Mostrar todos os departamentos").naoTem(t, "<td>Caio Colab")
	ana.ver(strings.TrimSuffix(u[1], "?area=902")).tem(t, "<td>Caio Colab", "<td>Fábio Outro")
}

func TestPainelPendencias(t *testing.T) {
	a, ana := programa(t)
	caio, fabio := a.entrarComo(3, "colaboradores"), a.entrarComo(6, "colaboradores")
	caio.reportar("ocorrido", "2026-12-24")
	caio.reportar("ocorrido", "2026-11-10")
	validado := fabio.reportar("ocorrido", "2026-12-20")
	fabio.reportar("ocorrido", "2026-12-21")
	ana.decidir(validado, "validado", "1", "")
	caio.seguir("/contestacoes", "fato", "2026-12-23", "motivo", "faltou")
	if n := a.conta(`SELECT count(*) FROM contestacoes WHERE estado='aberta'`); n != 1 {
		t.Fatal("contestação de teste:", n)
	}
	for _, x := range []struct{ filtro, reportes, contestacoes string }{
		{"", "3", "1"}, {"area=901", "2", "1"}, {"area=902", "1", "0"}, {"de=2026-12-01", "2", "1"}, {"de=2026-11-01&ate=2026-11-30", "1", "0"}, {"de=2026-12-24&area=901", "1", "0"},
	} {
		m := ana.ver("/?" + x.filtro).indicadores()
		r, c := m["Reportes sem decisão"], m["Contestações abertas"]
		if r.valor != x.reportes || c.valor != x.contestacoes {
			t.Errorf("%s: %s reportes e %s contestações; esperava %s e %s", x.filtro, r.valor, c.valor, x.reportes, x.contestacoes)
		}
		if n := strings.Count(linhaTabela.FindString(ana.ver(r.lista).corpo), "<tr>"); strconv.Itoa(n) != x.reportes {
			t.Errorf("%s: a lista de reportes tem %d", x.filtro, n)
		}
		if n := strings.Count(ana.ver(c.lista).corpo, `<span class="selo aberta">`); strconv.Itoa(n) != x.contestacoes {
			t.Errorf("%s: a lista de contestações tem %d", x.filtro, n)
		}
	}
	// ciclo: só o que começou e não foi fechado
	ana.ver("/").tem(t, "Nenhum ciclo em andamento")
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('Ciclo 2025','2025-01-01','2025-12-31'),('Ciclo 2026','2026-01-01','2026-12-31'),('Ciclo 2027','2027-01-01','2027-12-31')`)
	ana.ver("/?area=902&de=2020-01-01").tem(t, "Ciclo 2025", "Aguardando fechamento", "Ciclo 2026", "Em andamento").naoTem(t, "Ciclo 2027")
}

func TestPainelSoDaAdministracao(t *testing.T) {
	a, ana := programa(t)
	ana.ver("/").tem(t, "Painel do programa", "Seus treinamentos", "Como é calculado")
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		n := a.entrarComo(pessoa, grupo)
		n.ver("/?area=901&de=2026-01-01").deu(t, 200).naoTem(t, "Painel do programa", "painel", "Conclusão dos obrigatórios", "Contestações abertas")
		n.ver("/painel/obrigatorios").deu(t, 404)
		// os filtros do painel não aparecem nem mudam a lista de quem não administra
		n.ver("/reportes?area=902&de=2030-01-01").deu(t, 200).naoTem(t, `name="area"`, "não é válido")
		n.ver("/contestacoes?de=x").deu(t, 200).naoTem(t, `name="area"`, "não é válido")
	}
	caio := a.entrarComo(3, "colaboradores")
	id := caio.reportar("ocorrido", "2026-12-24")
	caio.ver("/reportes?area=902&de=2030-01-01").tem(t, fmt.Sprintf("#%d ", id))
}

func TestPorCento(t *testing.T) {
	for _, x := range [][3]int{{0, 0, 0}, {0, 9, 0}, {1, 1000, 1}, {1, 3, 33}, {2, 3, 67}, {1, 2, 50}, {999, 1000, 99}, {7, 7, 100}, {1, 200, 1}, {5, 1000, 1}} {
		if v := porCento(x[0], x[1]); v != x[2] {
			t.Errorf("%d de %d: %d, esperava %d", x[0], x[1], v, x[2])
		}
	}
}
