package web

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// O mesmo treinamento, visto por ano: vale a data da conclusão.
func TestRelatorioPorAno(t *testing.T) {
	a := escola(t) // hoje é 26/12/2026
	bia, edu, vera := a.entrarComo(2, "conteudo"), a.entrarComo(5, "visualizador"), a.entrarComo(4, "colaboradores")
	id := a.treino(bia, "x.pdf", pdfTeste, "publico", "areas", "para", "901")
	por := func(pessoa int, dia string) {
		a.exec(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, conta_id) VALUES ($1,$2,$3,'manual',true,$4)`, id, pessoa, dia, bia.conta)
	}
	por(3, "2025-12-31")
	por(3, "2026-01-01") // o mesmo colaborador conta nos dois anos
	por(4, "2025-06-10")
	por(6, "2025-06-10")                                                                                                                              // fora do público atual, mas concluiu em 2025
	a.exec(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, conta_id) VALUES ($1,1,'2025-06-10','teams',false,$2)`, id, bia.conta) // presença insuficiente
	a.exec(`UPDATE pessoas SET admissao='2026-03-01' WHERE id=5`)                                                                                     // não existia em 2025
	rel := fmt.Sprintf("/relatorios/%d", id)
	edu.ver(rel).tem(t, "Situação atual", `<option value="2026">`, `<option value="2025">`, "1 / 5").naoTem(t, "2024", "Fábio Outro")
	edu.ver(rel+"?ano=2025").tem(t, `value="2025" selected`, "3 / 5", "Caio Colab", "31/12/2025", "10/06/2025", "Fábio Outro", "Não concluiu", "Ana Adm").naoTem(t, "Edu Visual</td>", "01/01/2026", "Edu Visual<small>")
	edu.ver(rel+"?ano=2026").tem(t, "1 / 5", "01/01/2026", "Edu Visual").naoTem(t, "31/12/2025", "Fábio Outro")
	edu.ver(rel+"?ano=2025&falta=sim").tem(t, "Ana Adm").naoTem(t, "Caio Colab")
	edu.ver(rel+"?ano=1999").tem(t, "1 / 5").naoTem(t, `value="1999"`, " selected>20")
	edu.ver("/relatorios?ano=2025").tem(t, "3 / 5", rel+"?ano=2025")
	r := edu.ver(rel+"/csv?ano=2025").deu(t, 200).tem(t, "Phishing;2025;Caio Colab;Vendas;Concluído;31/12/2025", "Não concluiu")
	if !strings.Contains(r.cab.Get("Content-Disposition"), fmt.Sprintf("relatorio-%d-2025.csv", id)) {
		t.Error("nome do arquivo:", r.cab.Get("Content-Disposition"))
	}
	edu.ver(rel+"/csv").tem(t, "Phishing;Situação atual;")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='relatorio.exportar' ORDER BY id LIMIT 1`); s != "ano: 2025; colaboradores: 5" {
		t.Error("auditoria:", s)
	}
	// os departamentos só aparecem ao abrir
	edu.ver(rel).tem(t, "<details><summary>Resultado por departamento</summary>")
	vera.ver(rel+"?ano=2025").deu(t, 404)
}

// A tela do questionário não entrega a certa: nem pelo conteúdo, nem pela posição, nem pelo número da alternativa.
func TestQuestionarioNaoEntregaAResposta(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "x.pdf", pdfTeste)
	a.perguntas(bia, id)
	u := fmt.Sprintf("/treinos/%d", id)
	caio.ver(u + "/pdf")
	caio.seguir(u+"/declarar", declaracaoDe(a)...)
	item := regexp.MustCompile(`<label class="caixa"><input type="radio" name="q(\d+)" value="([^"]+)" required>([^<]+)</label>`)
	ordens, codigos := map[string]bool{}, map[string]bool{}
	for range 40 {
		r := caio.ver(u+"/questionario").deu(t, 200)
		l := item.FindAllStringSubmatch(r.corpo, -1)
		if len(l) != 4 || strings.Count(r.corpo, `type="radio"`) != 4 {
			t.Fatal("alternativas com algo além do nome, do código e do texto:", resumo(r.corpo))
		}
		r.naoTem(t, "correta", "checked", "certa=", "data-certa")
		ordem := ""
		for _, m := range l {
			ordem += m[3] + " "
			if codigos[m[2]] || len(m[2]) != len(l[0][2]) || regexp.MustCompile(`^\d+$`).MatchString(m[2]) {
				t.Fatal("o código da alternativa se repete ou dá pista:", m[2])
			}
			codigos[m[2]] = true
		}
		ordens[ordem] = true
	}
	if len(ordens) < 3 {
		t.Error("as alternativas deveriam mudar de ordem:", ordens)
	}
	// nem o material nem o relatório de quem não gerencia mostram as questões
	caio.ver(fmt.Sprintf("/gestao/treinos/%d/questionario", id)).deu(t, 404)
	// código de outra questão, número puro ou texto qualquer não valem e não gastam tentativa
	certas := a.respostasDe(id, 2)
	trocadas := slices.Clone(certas)
	trocadas[1], trocadas[3] = trocadas[3], trocadas[1]
	puros := []string{certas[0], a.txt(`SELECT max(id)::text FROM alternativas WHERE certa`), certas[2], "x"}
	for _, r := range [][]string{trocadas, puros, certas[:2]} {
		caio.seguir(u+"/questionario", r...).tem(t, "Responda a todas as questões")
	}
	if a.conta(`SELECT count(*) FROM tentativas`) != 0 {
		t.Error("envio inválido não pode gastar tentativa")
	}
	caio.seguir(u+"/questionario", certas...).tem(t, "Treinamento concluído")
}

func TestSugestoesDaBusca(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "", "")
	fora := a.treino(bia, "", "", "titulo", "Só do Jurídico", "publico", "areas", "para", "902")
	for _, c := range []string{"/treinos", "/treinos?busca=x"} {
		caio.ver(c).tem(t, "data-sugerir", fmt.Sprintf(`<a href="/treinos/%d">Phishing<small>Segurança</small>`, id)).naoTem(t, "Só do Jurídico")
	}
	bia.ver("/gestao/treinos").tem(t, fmt.Sprintf(`<a href="/gestao/treinos/%d">Só do Jurídico<small>`, fora))
	bia.ver("/relatorios").tem(t, fmt.Sprintf(`<a href="/relatorios/%d">Phishing<small>`, id))
}
