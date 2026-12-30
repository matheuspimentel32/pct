package web

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
)

// abrirPacote lê o ZIP e confere cada arquivo com a lista de hashes.
func abrirPacote(t *testing.T, r resposta) map[string]string {
	t.Helper()
	r.deu(t, 200)
	if r.cab.Get("Content-Type") != "application/zip" || !strings.HasPrefix(r.cab.Get("Content-Disposition"), "attachment") || r.cab.Get("Cache-Control") != "no-store" {
		t.Fatal("cabeçalhos:", r.cab)
	}
	z, err := zip.NewReader(bytes.NewReader([]byte(r.corpo)), int64(len(r.corpo)))
	if err != nil {
		t.Fatal(err)
	}
	m := map[string]string{}
	for _, f := range z.File {
		a, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(a)
		if err != nil {
			t.Fatal(err)
		}
		m[f.Name] = string(b)
	}
	n := 0
	for _, l := range strings.Split(strings.TrimSpace(m["SHA256SUMS.txt"]), "\n") {
		h, nome, _ := strings.Cut(l, "  ")
		if fmt.Sprintf("%x", sha256.Sum256([]byte(m[nome]))) != h {
			t.Error("hash não confere:", nome)
		}
		n++
	}
	if n != len(m)-1 {
		t.Error("arquivos na lista:", n, "no pacote:", len(m)-1)
	}
	return m
}

func TestEvidencias(t *testing.T) {
	a := escola(t) // hoje é 26/12/2026
	ana, bia, caio := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	quer := func(m map[string]string, arq string, partes ...string) {
		t.Helper()
		if m[arq] == "" {
			t.Fatal("faltou o arquivo", arq)
		}
		for _, p := range partes {
			if !strings.Contains(m[arq], p) {
				t.Errorf("%s: faltou %q em %s", arq, p, m[arq])
			}
		}
	}
	nao := func(m map[string]string, arq string, partes ...string) {
		t.Helper()
		for _, p := range partes {
			if strings.Contains(m[arq], p) {
				t.Errorf("%s: sobrou %q", arq, p)
			}
		}
	}

	// uma vida inteira no sistema: concluiu online com nota, tem pendência, presença recusada, pontos, estorno, phishing, reporte com anexo e contestação
	id := a.treino(bia, "x.pdf", pdfTeste, "titulo", "Treino <online>", "champions", "sim")
	a.perguntas(bia, id)
	u := fmt.Sprintf("/treinos/%d", id)
	caio.ver(u + "/pdf")
	caio.enviar(u+"/declarar", declaracaoDe(a)...)
	caio.enviar(u+"/questionario", a.respostasDe(id, 1)...)
	caio.enviar(u+"/questionario", a.respostasDe(id, 2)...)
	pend := a.treino(bia, "", "", "titulo", "Falta fazer")
	bia.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", pend), "pessoa", "4", "quando", "2026-12-21", "justificativa", "lista de outra pessoa")
	a.exec(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, detalhe, conta_id) VALUES ($1,3,'2026-12-22','teams',false,'5 minutos',(SELECT id FROM contas WHERE pessoa_id=2))`, pend)
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "4", "data", "2026-12-10", "motivo", "=HYPERLINK(1)")
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "9", "data", "2025-12-10", "motivo", "ano passado")
	a.exec(`INSERT INTO campanhas (id, nome, data, conta_id) OVERRIDING SYSTEM VALUE VALUES (901,'Campanha A','2026-12-01',(SELECT id FROM contas WHERE pessoa_id=1))`)
	a.exec(`INSERT INTO resultados (campanha_id, pessoa_id, resultado, origem, conta_id, criado_em) VALUES (901,3,'clicou','csv',(SELECT id FROM contas WHERE pessoa_id=1),now())`)
	r := caio.subirCampo("anexo", "/reportes/novo", "segredo.txt", "conteúdo que não pode vazar", "categoria", "1", "ocorrido", "2026-12-24", "descricao", "+Mensagem\nestranha")
	r.deu(t, 303)
	rep := a.conta(`SELECT max(id) FROM reportes`)
	ana.decidir(rep, "validado", "1", "Obrigado")
	ana.decidir(rep, "recusado", "1", "Era um teste")
	caio.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "Faltou o meu ponto")
	a.entrarComo(4, "colaboradores").reportar("descricao", "texto da Duda")

	gerar := func(n *navegador, pessoa int, de, ate string) resposta {
		return n.enviar(fmt.Sprintf("/pessoas/%d/evidencias", pessoa), "de", de, "ate", ate)
	}
	ana.ver("/pessoas/3").tem(t, "Pacote de evidências", `value="2026-01-01"`, `value="2026-12-26"`)
	x := gerar(ana, 3, "2026-01-01", "2026-12-26")
	m := abrirPacote(t, x)
	if len(m) != 12 {
		t.Error("arquivos:", len(m))
	}
	decl := a.txt(`SELECT declaracao FROM andamentos WHERE declaracao IS NOT NULL LIMIT 1`)
	quer(m, "01-dados-cadastrais.csv", "Caio Colab", "caio@exemplo.test", "Vendas", "01/01/2020")
	quer(m, "02-treinamentos-concluidos.csv", "Treino <online>;Obrigatório;26/12/2026;26/12/2027;Online;1")
	nao(m, "02-treinamentos-concluidos.csv", "Falta fazer")
	quer(m, "03-treinamentos-pendentes.csv", "Falta fazer;Obrigatório;Pendente")
	quer(m, "04-presencas.csv", "Falta fazer;22/12/2026;Relatório do Teams;Não;5 minutos;Bia Conteúdo")
	nao(m, "04-presencas.csv", "outra pessoa")
	quer(m, "05-declaracoes.csv", "Treino <online>;26/12/2026 15:00:00;", decl[:40], ";1\n")
	quer(m, "06-notas-e-tentativas.csv", ";1;1;2;50%;Não;1", ";2;2;2;100%;Sim;1")
	quer(m, "07-pontos-e-estornos.csv", "Estorno: Reporte validado", "'=HYPERLINK(1)", "Ana Adm")
	nao(m, "07-pontos-e-estornos.csv", "ano passado")
	quer(m, "08-phishing.csv", "Campanha A;01/12/2026;Clicou;Importado de arquivo;;Ana Adm")
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte("conteúdo que não pode vazar")))
	quer(m, "09-reportes.csv", "\"'+Mensagem\nestranha\"", "Recusado;Era um teste;Ana Adm", "segredo.txt;"+hash)
	quer(m, "10-contestacoes.csv", "20/12/2026", "Faltou o meu ponto;Aberta")
	h := m["resumo.html"]
	quer(m, "resumo.html", "Caio Colab", "Período: 01/01/2026 a 26/12/2026", "Gerado em 26/12/2026 15:00 por Ana Adm", "Treino &lt;online&gt;", "@media print", hash, "Situação em 26/12/2026")
	nao(m, "resumo.html", "<script", "http://", "https://", "Treino <online>")
	for nome, c := range m {
		if strings.Contains(c, "que não pode vazar") || strings.Contains(c, "Duda") {
			t.Error(nome, "tem o que não devia")
		}
		if strings.HasSuffix(nome, ".csv") && !strings.Contains(h, nome) {
			t.Error("o resumo não lista", nome)
		}
	}
	s := a.txt(`SELECT alvo||' '||detalhe FROM auditoria WHERE acao='evidencias.gerar'`)
	if s != fmt.Sprintf("pessoa:3 período: 2026-01-01 a 2026-12-26; arquivos: 12; sha256 do ZIP: %x", sha256.Sum256([]byte(x.corpo))) {
		t.Error("auditoria:", s)
	}
	// nada fica no disco do servidor
	es, _ := os.ReadDir(a.s.Arquivos)
	for _, e := range es {
		if strings.Contains(e.Name(), "zip") || strings.Contains(e.Name(), "evidencias") {
			t.Error("sobrou no servidor:", e.Name())
		}
	}

	// o período corta: um dia sem nada, e o ano anterior
	m = abrirPacote(t, gerar(ana, 3, "2026-06-01", "2026-06-01"))
	quer(m, "resumo.html", "Nenhum registro no período")
	nao(m, "07-pontos-e-estornos.csv", "HYPERLINK")
	m = abrirPacote(t, gerar(ana, 3, "2025-01-01", "2025-12-31"))
	quer(m, "07-pontos-e-estornos.csv", "ano passado")
	// inglês
	ana.enviar("/idioma", "idioma", "en-US")
	m = abrirPacote(t, gerar(ana, 3, "2026-01-01", "2026-12-26"))
	quer(m, "summary.html", "Evidence package", `lang="en-US"`)
	quer(m, "02-completed-training.csv", "Treino <online>,")
	ana.enviar("/idioma", "idioma", "pt-BR")

	// erros
	antes := a.conta(`SELECT count(*) FROM auditoria WHERE acao='evidencias.gerar'`)
	for _, c := range []struct{ de, ate, quer string }{{"2026-12-26", "2026-12-25", "igual ou posterior"}, {"2026-01-01", "2026-12-27", "não pode ser futura"}, {"", "2026-12-26", "Informe uma data"}} {
		ana.seguir("/pessoas/3/evidencias", "de", c.de, "ate", c.ate).tem(t, c.quer)
	}
	gerar(ana, 999, "2026-01-01", "2026-12-26").deu(t, 404)
	// só o Administrador, inclusive sobre si mesmo
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		gerar(a.entrarComo(pessoa, grupo), int(pessoa), "2026-01-01", "2026-12-26").deu(t, 404)
	}
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='evidencias.gerar'`); n != antes {
		t.Error("recusas não geram pacote:", n-antes)
	}
}
