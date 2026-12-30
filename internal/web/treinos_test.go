package web

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const pdfTeste = "%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n"

func mp4Teste(segundos uint32) string {
	bl := func(t string, c []byte) []byte {
		return append(append(binary.BigEndian.AppendUint32(nil, uint32(8+len(c))), t...), c...)
	}
	m := make([]byte, 100)
	binary.BigEndian.PutUint32(m[12:], 1)
	binary.BigEndian.PutUint32(m[16:], segundos)
	return string(bl("ftyp", []byte("isom0000"))) + string(bl("moov", bl("mvhd", m))) + string(bl("mdat", make([]byte, 2000)))
}

// subir manda um formulário com arquivo. O campo "arquivo" vai por último, como na tela.
func (n *navegador) subir(caminho, nome, conteudo string, pares ...string) resposta {
	n.a.t.Helper()
	return n.subirCampo("arquivo", caminho, nome, conteudo, pares...)
}

func (n *navegador) subirCampo(campo, caminho, nome, conteudo string, pares ...string) resposta {
	n.a.t.Helper()
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	if n.csrf != "" {
		_ = w.WriteField("csrf", n.csrf)
	}
	for i := 0; i+1 < len(pares); i += 2 {
		_ = w.WriteField(pares[i], pares[i+1])
	}
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", `form-data; name="`+campo+`"; filename="`+nome+`"`)
	h.Set("Content-Type", "video/mp4") // o servidor não confia nisto
	p, _ := w.CreatePart(h)
	_, _ = p.Write([]byte(conteudo))
	_ = w.Close()
	return n.pedir("POST", caminho, w.FormDataContentType(), &b)
}

func (n *navegador) subirEVer(caminho, nome, conteudo string, pares ...string) resposta {
	n.a.t.Helper()
	r := n.subir(caminho, nome, conteudo, pares...)
	if r.status != 303 {
		n.a.t.Fatalf("esperava 303, veio %d: %s", r.status, resumo(r.corpo))
	}
	return n.ver(r.cab.Get("Location"))
}

// escola cria departamentos, pessoas e categorias: 1 administrador, 2 conteúdo, 3 e 4 colaboradores, 5 visualizador, 6 de outro departamento.
func escola(t *testing.T) *ambiente {
	a := novoAmbiente(t)
	a.exec(`INSERT INTO areas (id, nome) VALUES (901,'Vendas'),(902,'Jurídico')`)
	a.exec(`INSERT INTO pessoas (id, nome, email, area_id, admissao) VALUES (1,'Ana Adm','ana@exemplo.test',901,'2020-01-01'),(2,'Bia Conteúdo','bia@exemplo.test',901,'2020-01-01'),
		(3,'Caio Colab','caio@exemplo.test',901,'2020-01-01'),(4,'Duda Colab','duda@exemplo.test',901,'2020-01-01'),(5,'Edu Visual','edu@exemplo.test',901,'2020-01-01'),(6,'Fábio Outro','fabio@exemplo.test',902,'2020-01-01')`)
	a.exec(`INSERT INTO temas (id, nome, nome_en) VALUES (901,'Segurança','Security')`)
	return a
}

func treinoBase(extra ...string) []string {
	p := map[string]string{"titulo": "Phishing", "tema": "901", "nivel": "obrigatorio", "prazo": "30", "validade": "365", "data": "2026-12-20", "duracao": "40", "area": "901", "publico": "todos", "ativo": "sim"}
	for i := 0; i+1 < len(extra); i += 2 {
		if extra[i+1] == "-" {
			delete(p, extra[i])
		} else {
			p[extra[i]] = extra[i+1]
		}
	}
	var l []string
	for k, v := range p {
		l = append(l, k, v)
	}
	return l
}

func (a *ambiente) treino(n *navegador, arquivo, conteudo string, extra ...string) int {
	a.t.Helper()
	r := n.subir("/gestao/treinos/novo", arquivo, conteudo, treinoBase(extra...)...)
	if r.status != 303 || !strings.HasPrefix(r.cab.Get("Location"), "/gestao/treinos/") || strings.HasSuffix(r.cab.Get("Location"), "novo") {
		a.t.Fatalf("cadastro: %d %s %s", r.status, r.cab.Get("Location"), resumo(n.ver("/gestao/treinos/novo").corpo))
	}
	return a.conta(`SELECT max(id) FROM treinos`)
}

func (a *ambiente) perguntas(n *navegador, treino int, extra ...string) {
	a.t.Helper()
	v := fmt.Sprint(a.conta(`SELECT versao FROM treinos WHERE id=$1`, treino))
	n.seguir(fmt.Sprintf("/gestao/treinos/%d/questionario", treino), append([]string{"versao", v, "minimo", "75", "tentativas", "2", "ativo", "sim",
		"e0", "Qual a certa?", "a0_0", "errada", "a0_1", "certa", "c0", "1", "e1", "E agora?", "a1_0", "certa", "a1_2", "errada", "c1", "0"}, extra...)...).tem(a.t, "Alterações salvas")
}

// respostasDe monta as respostas com a quantidade de acertos pedida.
func (a *ambiente) respostasDe(treino, acertos int) []string {
	r, err := a.dono.Query(context.Background(), `SELECT q.id, a.id, a.certa FROM questoes q JOIN alternativas a ON a.questao_id=q.id WHERE q.treino_id=$1 AND q.ativa ORDER BY q.ordem, a.ordem`, treino)
	if err != nil {
		a.t.Fatal(err)
	}
	defer r.Close()
	escolha, ordem := map[int64]int64{}, []int64{}
	certas := map[int64]int64{}
	for r.Next() {
		var q, x int64
		var c bool
		_ = r.Scan(&q, &x, &c)
		if c {
			certas[q] = x
			ordem = append(ordem, q)
		} else {
			escolha[q] = x
		}
	}
	var l []string
	for i, q := range ordem {
		if i < acertos {
			escolha[q] = certas[q]
		}
		l = append(l, fmt.Sprintf("q%d", q), a.s.codigoAlternativa(q, escolha[q]))
	}
	return l
}

func declaracaoDe(a *ambiente) []string {
	return []string{"aceite", "sim", "texto", a.txt(`SELECT declaracao FROM configuracao`)}
}

func TestCaminhoComPDF(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "../../Guia <x>.pdf", pdfTeste)
	a.perguntas(bia, id)
	u := fmt.Sprintf("/treinos/%d", id)
	caio.ver("/").tem(t, "Obrigatórios pendentes (1)", "Vence em 19/01/2027")
	caio.ver("/treinos").tem(t, "Segurança", "1 pendente")
	caio.ver("/treinos?busca=PHISH").tem(t, u)
	caio.ver("/treinos?situacao=concluido").tem(t, "Nenhum registro")
	caio.ver(u).tem(t, "Guia &lt;x&gt;.pdf", "Ler o PDF", "Declaração de conclusão")
	// não dá para pular etapa
	caio.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "abra o PDF antes")
	caio.seguir(u+"/questionario", a.respostasDe(id, 2)...).tem(t, "abra o PDF antes")
	caio.ver(u+"/questionario").deu(t, 303)
	r := caio.ver(u+"/pdf").deu(t, 200)
	if r.corpo != pdfTeste || r.cab.Get("Content-Type") != "application/pdf" || !strings.HasPrefix(r.cab.Get("Content-Disposition"), "inline") {
		t.Error("PDF:", r.cab)
	}
	caio.seguir(u+"/declarar", "texto", "x").tem(t, "Marque a declaração")
	caio.seguir(u+"/declarar", "aceite", "sim", "texto", "outro").tem(t, "texto da declaração mudou")
	caio.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "Tentativas restantes: 2").naoTem(t, "certa=", "Somente a primeira")
	caio.seguir(u+"/questionario", "q1", "1").tem(t, "Responda a todas")
	caio.seguir(u+"/questionario", a.respostasDe(id, 1)...).tem(t, "Você acertou 1 de 2", "Tentativas restantes: 1")
	// acabaram as tentativas: volta ao material e à declaração
	caio.seguir(u+"/questionario", a.respostasDe(id, 0)...).tem(t, "Suas tentativas acabaram", "Ler o PDF")
	caio.seguir(u+"/questionario", a.respostasDe(id, 2)...).tem(t, "abra o PDF antes")
	caio.ver(u + "/pdf")
	caio.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "Tentativas restantes: 2")
	caio.seguir(u+"/questionario", a.respostasDe(id, 2)...).tem(t, "Treinamento concluído. Você acertou 2 de 2", "Concluído em 26/12/2026 (Online)", "Válido até 26/12/2027")
	caio.seguir(u+"/questionario", a.respostasDe(id, 2)...).tem(t, "Não há nada a concluir")
	if n := a.conta(`SELECT count(*) FROM conclusoes`); n != 1 {
		t.Error("conclusões:", n)
	}
	if s := a.txt(`SELECT string_agg(numero||':'||acertos, ' ' ORDER BY numero) FROM tentativas`); s != "1:1 2:0 3:2" {
		t.Error("tentativas:", s)
	}
	// renovação: abre 30 dias antes e vira pendência depois da validade
	a.em("2027-11-25 10:00")
	caio = a.entrarComo(3, "colaboradores")
	caio.ver(u).naoTem(t, "Renovação disponível")
	a.em("2027-11-26 10:00")
	caio = a.entrarComo(3, "colaboradores")
	caio.ver("/").tem(t, "Renovação disponível (1)")
	caio.ver(u).tem(t, "já pode ser refeito", "Ler o PDF")
	a.em("2027-12-27 10:00")
	caio = a.entrarComo(3, "colaboradores")
	caio.ver("/").tem(t, "a refazer: <strong>1</strong>", "Vence em 25/01/2028")
	a.em("2028-01-26 00:01")
	caio = a.entrarComo(3, "colaboradores")
	caio.ver("/").tem(t, "Venceu em 25/01/2028")
}

func TestCaminhoComVideo(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "aula.mp4", mp4Teste(100))
	u := fmt.Sprintf("/treinos/%d", id)
	r := caio.pedir("GET", u+"/video", "", nil, "Range", "bytes=0-9").deu(t, 206)
	if len(r.corpo) != 10 || r.cab.Get("Content-Type") != "video/mp4" {
		t.Error("trecho do vídeo:", len(r.corpo), r.cab)
	}
	// o botão leva a outro endereço: com o mesmo, o navegador só rola a tela e a declaração não aparece
	caio.ver(u).tem(t, `href="`+u+`?etapa=`, `#declaracao"`).naoTem(t, `href="`+u+`#`, `id="declaracao"`)
	prog := func(pos string) resposta { return caio.enviar(u+"/progresso", "pos", pos) }
	prog("100").deu(t, 200).tem(t, `"visto":0,"ok":false`)
	prog("100").deu(t, 200).tem(t, `"visto":0,"ok":false`) // nenhum tempo passou
	a.andar(10 * time.Minute)
	prog("100").tem(t, `"visto":33,"ok":false`) // tempo parado não vale: conta no máximo 20 s
	caio.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "Assista ao vídeo")
	for _, ruim := range []string{"NaN", "Inf", "x", ""} {
		if r := prog(ruim); r.status == 200 && !strings.Contains(r.corpo, `"visto":33`) {
			t.Error("posição", ruim, r.corpo)
		}
	}
	for i := 38; i <= 88; i += 5 {
		a.andar(5 * time.Second)
		prog(fmt.Sprint(i)).deu(t, 200).tem(t, `"ok":false`)
	}
	a.andar(5 * time.Second)
	prog("93").tem(t, `"ok":true`)
	caio.ver(u).tem(t, `id="declaracao"`)
	caio.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "Treinamento concluído", "Concluído em 26/12/2026 (Online)")
	if a.txt(`SELECT declaracao FROM andamentos`) != a.txt(`SELECT declaracao FROM configuracao`) {
		t.Error("o texto aceito não ficou guardado")
	}

	// trocar o material faz recomeçar quem não terminou, e só essa pessoa
	duda := a.entrarComo(4, "colaboradores")
	duda.enviar(u+"/progresso", "pos", "0")
	a.andar(20 * time.Second)
	duda.enviar(u+"/progresso", "pos", "30").tem(t, `"visto":30`)
	velho := a.txt(`SELECT chave FROM arquivos`)
	bia.subirEVer(fmt.Sprintf("/gestao/treinos/%d/video", id), "nova.mp4", mp4Teste(50)).tem(t, "Material enviado", "nova.mp4")
	if _, err := os.Stat(filepath.Join(a.s.Arquivos, velho)); !os.IsNotExist(err) {
		t.Error("o arquivo antigo continua em disco")
	}
	duda.ver(u).tem(t, `data-visto="0"`)
	caio.ver(u).tem(t, "Concluído em")
}

func TestArquivosFalsos(t *testing.T) {
	a := escola(t)
	bia := a.entrarComo(2, "conteudo")
	id := a.treino(bia, "", "")
	u := fmt.Sprintf("/gestao/treinos/%d/video", id)
	for nome, c := range map[string]string{"html": "<html><script>alert(1)</script>", "exe": "MZ\x90\x00aaaaaaaaaaaaaaaa", "mp4 falso": "\x00\x00\x00\x10ftypisomisom", "svg": "<svg onload=alert(1)>", "zip": "PK\x03\x04aaaaaaaaaaaaaa"} {
		bia.subirEVer(u, "x.pdf", c).tem(t, "role=\"alert\"")
		if n := a.conta(`SELECT count(*) FROM arquivos`); n != 0 {
			t.Error(nome, "foi aceito")
		}
	}
	bia.subirEVer(u, "x.pdf", "").tem(t, "vazio")
	certo := bia.csrf
	bia.csrf = "x"
	bia.subir(u, "x.pdf", pdfTeste).deu(t, 403)
	bia.csrf = ""
	bia.subir(u, "x.pdf", pdfTeste).deu(t, 403)
	bia.csrf = certo
	bia.pedir("POST", u, "text/plain", strings.NewReader("csrf="+certo)).deu(t, 403)
	if l, _ := os.ReadDir(a.s.Arquivos); len(l) != 0 {
		t.Error("sobrou arquivo em disco:", len(l))
	}
	limitesMaterial[tipoPDF] = 1000
	defer func() { limitesMaterial[tipoPDF] = 50 * mega }()
	bia.subirEVer(u, "x.pdf", pdfTeste+strings.Repeat("a", 2000)).tem(t, "passa do limite")
	bia.subirEVer(u, "x.pdf", pdfTeste).tem(t, "Material enviado")
	bia.seguir(strings.Replace(u, "/video", "/pdf/remover", 1)).tem(t, "ainda não possui")
	bia.enviar(strings.Replace(u, "/video", "/pdf/remover", 1)).deu(t, 404)
	if l, _ := os.ReadDir(a.s.Arquivos); len(l) != 0 {
		t.Error("o removido continua em disco")
	}
	if n := nomeLimpo("..\\..\\a\u202egnp.exe\x00"); n != "agnp.exe" {
		t.Errorf("%q", n)
	}
}

func TestPublicoEAcesso(t *testing.T) {
	a := escola(t)
	adm, bia, caio, fabio, edu := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores"), a.entrarComo(6, "colaboradores"), a.entrarComo(5, "visualizador")
	id := a.treino(bia, "x.pdf", pdfTeste, "publico", "areas", "para", "902", "champions", "sim")
	u := fmt.Sprintf("/treinos/%d", id)
	if a.conta(`SELECT count(*) FROM treinos WHERE champions`) != 0 {
		t.Error("só o administrador marca o Security Champions")
	}
	fabio.ver(u).deu(t, 200)
	for _, c := range []string{u, u + "/pdf", u + "/questionario"} {
		caio.ver(c).deu(t, 404)
		edu.ver(c).deu(t, 404)
	}
	caio.enviar(u+"/declarar", declaracaoDe(a)...).deu(t, 404)
	// quem gerencia vê, mas não conclui por estar fora do público
	bia.ver(u).deu(t, 200).tem(t, "Fora do público-alvo")
	bia.ver(u+"/pdf").deu(t, 200)
	bia.seguir(u+"/declarar", declaracaoDe(a)...).tem(t, "Não há nada a concluir")
	g := fmt.Sprintf("/gestao/treinos/%d", id)
	versao := func() string { return fmt.Sprint(a.conta(`SELECT versao FROM treinos WHERE id=$1`, id)) }
	adm.seguir(g, treinoBase("champions", "sim", "versao", versao())...).tem(t, "Alterações salvas")
	bia.seguir(g, treinoBase("titulo", "Outro", "versao", versao())...).tem(t, "Alterações salvas")
	if a.conta(`SELECT count(*) FROM treinos WHERE champions AND titulo='Outro'`) != 1 {
		t.Error("o administrador de conteúdo não deveria mudar a marca do Security Champions")
	}
	bia.seguir(g, treinoBase("versao", "1")...).tem(t, "Outra pessoa alterou")
	bia.seguir(g, treinoBase("publico", "pessoas", "pessoa", "-", "versao", versao())...).tem(t, "pelo menos um departamento")
	bia.seguir(g, treinoBase("tema", "999", "versao", versao())...).tem(t, "opção válida")
	bia.seguir(g, treinoBase("prazo", "31", "versao", versao())...).tem(t, "entre 1 e 30")
	bia.seguir(g, treinoBase("ativo", "-", "versao", versao())...).tem(t, "Alterações salvas")
	fabio.ver(u).deu(t, 404)
	edu.ver(fmt.Sprintf("/relatorios/%d", id)).deu(t, 404)
	edu.ver(fmt.Sprintf("/relatorios/%d/csv", id)).deu(t, 404)
}

func TestPresencaERelatorio(t *testing.T) {
	a := escola(t)
	bia, caio, edu := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores"), a.entrarComo(5, "visualizador")
	id := a.treino(bia, "x.pdf", pdfTeste, "so_presenca", "sim", "publico", "areas", "para", "901")
	u := fmt.Sprintf("/gestao/treinos/%d/presenca", id)
	caio.ver(fmt.Sprintf("/treinos/%d", id)).tem(t, "concluído pela participação em uma turma").naoTem(t, "consulta")
	caio.seguir(fmt.Sprintf("/treinos/%d/declarar", id), declaracaoDe(a)...).tem(t, "Não há nada a concluir")
	bia.ver(u).naoTem(t, `name="pessoa" value="2"`)
	bia.seguir(u, "pessoa", "2", "quando", "2026-12-20", "justificativa", "x").tem(t, "ninguém decide sobre si mesmo")
	if _, err := a.b.Exec(context.Background(), `INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, conta_id) VALUES ($1,2,'2026-12-20','manual',true,$2)`, id, bia.conta); codigoSQL(err) != "PCT01" {
		t.Error("o banco deveria recusar a própria presença:", err)
	}
	bia.seguir(u, "pessoa", "3", "quando", "2026-12-27", "justificativa", "x").tem(t, "não pode ser futura")
	bia.seguir(u, "pessoa", "3", "quando", "2026-12-20").tem(t, "campos obrigatórios")
	turma := a.txt(`SELECT data::text FROM treinos WHERE id=$1`, id)
	a.exec(`UPDATE treinos SET data='2026-12-19' WHERE id=$1`, id)
	bia.seguir(u, "pessoa", "3", "quando", "2026-12-18", "justificativa", "x").tem(t, "anterior à data da turma (19/12/2026)")
	if a.conta(`SELECT count(*) FROM conclusoes`) != 0 {
		t.Error("a presença de antes da turma foi registrada")
	}
	a.exec(`UPDATE treinos SET data=$2::text::date WHERE id=$1`, id, turma)
	bia.seguir(u, "pessoa", "3", "pessoa", "6", "pessoa", "3", "quando", "2026-12-20", "justificativa", "Lista <b>").tem(t, "Registros novos: 2. Já existentes: 1", "Lista &lt;b&gt;", "Fora do público-alvo")
	caio.ver("/treinos").naoTem(t, "pendente</small>")
	rel := fmt.Sprintf("/relatorios/%d", id)
	edu.ver(rel).tem(t, "Caio Colab", "20/12/2026", "1 / 5").naoTem(t, "Fábio Outro")
	edu.ver(rel+"?falta=sim").naoTem(t, "Caio Colab")
	edu.ver("/relatorios").tem(t, "1 / 5")
	a.exec(`UPDATE pessoas SET nome='=HYPERLINK("x")' WHERE id=4`)
	r := edu.ver(rel+"/csv?falta=sim").deu(t, 200).tem(t, `'=HYPERLINK`, "Pendente", ";")
	r.naoTem(t, "Caio Colab")
	if a.conta(`SELECT count(*) FROM auditoria WHERE acao='relatorio.exportar'`) != 1 {
		t.Error("a exportação precisa ficar na auditoria")
	}
	// excluir não apaga a linha
	con := a.conta(`SELECT id FROM conclusoes WHERE pessoa_id=3`)
	bia.seguir(fmt.Sprintf("%s/%d/excluir", u, con)).tem(t, "Registro excluído")
	bia.enviar(fmt.Sprintf("%s/%d/excluir", u, con)).deu(t, 404)
	if a.conta(`SELECT count(*) FROM conclusoes WHERE id=$1 AND excluida_por=$2`, con, bia.conta) != 1 {
		t.Error("a exclusão deveria ficar marcada")
	}
	caio.ver("/").tem(t, "Obrigatórios pendentes (1)")
	// a própria presença, registrada por outra pessoa, também não pode ser apagada por quem recebeu
	a.entrarComo(1, "administrador").seguir(u, "pessoa", "2", "quando", "2026-12-20", "justificativa", "ok")
	con = a.conta(`SELECT id FROM conclusoes WHERE pessoa_id=2`)
	bia.seguir(fmt.Sprintf("%s/%d/excluir", u, con)).tem(t, "ninguém decide sobre si mesmo")
}

func TestImportacoes(t *testing.T) {
	a := escola(t)
	bia, ana := a.entrarComo(2, "conteudo"), a.entrarComo(1, "administrador")
	id := a.treino(bia, "", "", "duracao", "40")
	g := fmt.Sprintf("/gestao/treinos/%d", id)
	csv := "Nome;E-mail;Duração\nCaio;CAIO@exemplo.test;19m 59s\nDuda;duda@exemplo.test;10m\nDuda;duda@exemplo.test;10m\nBia;bia@exemplo.test;40m\nX;externo@fora.test;40m\nF;fabio@exemplo.test;40m"
	r := bia.subir(g+"/importar", "teams.csv", csv).deu(t, 303)
	imp := r.cab.Get("Location")
	bia.ver(imp).tem(t, "2 de 5 pessoas", "Menos de 50% do tempo", "Sem cadastro", "Outro administrador registra")
	if a.conta(`SELECT count(*) FROM conclusoes`) != 0 {
		t.Error("a prévia não pode registrar nada")
	}
	ana.ver(imp).deu(t, 404)
	ana.enviar(imp, "quando", "2026-12-20").deu(t, 404)
	bia.seguir(imp, "quando", "2026-12-20").tem(t, "Registros novos: 3")
	bia.enviar(imp, "quando", "2026-12-20").deu(t, 404) // uma vez só
	if s := a.txt(`SELECT string_agg(pessoa_id||':'||valida, ' ' ORDER BY pessoa_id) FROM conclusoes`); s != "3:false 4:true 6:true" {
		t.Error("50% do tempo:", s)
	}
	if a.conta(`SELECT count(*) FROM importacoes WHERE linhas IS NOT NULL`) != 0 {
		t.Error("os e-mails da prévia deveriam ser apagados")
	}
	// uma presença insuficiente não impede uma conclusão no mesmo dia
	bia.seguir(g+"/presenca", "pessoa", "3", "quando", "2026-12-20", "justificativa", "ok").tem(t, "Registros novos: 1")
	bia.subirEVer(g+"/importar", "x.csv", "a,b\n1,2").tem(t, "colunas obrigatórias")
	bia.subirEVer(g+"/importar", "x.xlsx", "PK\x03\x04\x00\x00").tem(t, "role=\"alert\"")
	imp = bia.subir(g+"/importar", "teams.csv", csv).cab.Get("Location")
	a.andar(61 * time.Minute)
	a.entrarComo(2, "conteudo").ver(imp).deu(t, 404)

	bia = a.entrarComo(2, "conteudo")
	outro := a.treino(bia, "", "", "titulo", "Notas")
	a.perguntas(bia, outro)
	g = fmt.Sprintf("/gestao/treinos/%d", outro)
	imp = bia.subir(g+"/notas", "n.csv", "email,acertos,total\ncaio@exemplo.test,3,4\nduda@exemplo.test,2,4").cab.Get("Location")
	bia.ver(imp).tem(t, "1 de 2 pessoas", "Abaixo do mínimo")
	bia.seguir(imp, "quando", "2026-12-20").tem(t, "Registros novos: 1", "3 de 4 acertos")

	// o que não foi entendido aparece na prévia, com a linha e o motivo, e não vira registro
	antes := a.conta(`SELECT count(*) FROM conclusoes`)
	imp = bia.subir(g+"/importar", "t.csv", "email,duracao\ncaio@exemplo.test,60m\nduda@exemplo.test,abc\nfabio@exemplo.test,-50\n<b>,60m").cab.Get("Location")
	bia.ver(imp).tem(t, "1 de 1 pessoas", "3 linhas do arquivo não foram entendidas", "<td>3<small>duda@exemplo.test</small></td><td>Duração ausente", "<td>4<small>fabio@exemplo.test", "<td>5<small>&lt;b&gt;</small></td><td>E-mail ausente")
	a.exec(`UPDATE treinos SET data='2026-12-19' WHERE id=$1`, outro)
	bia.seguir(imp, "quando", "2026-12-18").tem(t, "anterior à data da turma (19/12/2026)", "3 linhas do arquivo")
	bia.seguir(imp, "quando", "2026-12-21").tem(t, "Registros novos: 1")
	if n := a.conta(`SELECT count(*) FROM conclusoes`) - antes; n != 1 {
		t.Error("registros:", n)
	}
	imp = bia.subir(g+"/notas", "n.csv", "email,acertos,total\ncaio@exemplo.test,3,4\nduda@exemplo.test,9,5").cab.Get("Location")
	bia.ver(imp).tem(t, "1 linha do arquivo não foi entendida", "<td>3<small>duda@exemplo.test</small></td><td>Acertos ou total inválidos")
	bia.seguir(imp, "quando", "2026-12-18").tem(t, "Registros novos: 1") // nota antiga pode ser de antes da turma
	bia.subir(g+"/notas", "n.csv", "email,acertos,total\ncaio@exemplo.test,3,4")
	bia.ver(fmt.Sprintf("%s/importacoes/%d", g, a.conta(`SELECT max(id) FROM importacoes`))).naoTem(t, "Linhas ignoradas")
}

func TestQuestoesETemas(t *testing.T) {
	a := escola(t)
	bia := a.entrarComo(2, "conteudo")
	id := a.treino(bia, "", "")
	u := fmt.Sprintf("/gestao/treinos/%d/questionario", id)
	base := []string{"versao", "1", "minimo", "75", "tentativas", "3", "ativo", "sim"}
	bia.seguir(u, base...).tem(t, "pelo menos uma questão")
	bia.seguir(u, append(base, "e0", "P?", "a0_0", "só uma", "c0", "0")...).tem(t, "A questão 1 precisa")
	bia.seguir(u, append(base, "e0", "P?", "a0_0", "a", "a0_1", "b")...).tem(t, "A questão 1 precisa")
	bia.seguir(u, append(base, "e0", "P?", "a0_0", "a", "a0_1", "b", "c0", "3")...).tem(t, "A questão 1 precisa")
	a.perguntas(bia, id)
	antes := a.txt(`SELECT string_agg(id::text, ',' ORDER BY id) FROM questoes WHERE ativa`)
	a.perguntas(bia, id)
	if a.txt(`SELECT string_agg(id::text, ',' ORDER BY id) FROM questoes WHERE ativa`) != antes {
		t.Error("salvar sem mudar não deveria criar questões novas")
	}
	a.perguntas(bia, id, "e2", "Nova?", "a2_0", "a", "a2_1", "b", "c2", "0")
	if a.conta(`SELECT count(*) FROM questoes WHERE ativa`) != 3 {
		t.Error("deveria ter três questões")
	}
	a.perguntas(bia, id)
	if a.conta(`SELECT count(*) FROM questoes`) != 3 || a.conta(`SELECT count(*) FROM questoes WHERE ativa`) != 2 {
		t.Error("a questão excluída fica no histórico, desativada")
	}

	bia.seguir("/gestao/temas", "nome", "Golpes", "nome_en", "Scams", "pai", "901", "ativo", "sim").tem(t, "Golpes")
	filho := a.conta(`SELECT id FROM temas WHERE nome='Golpes'`)
	bia.seguir("/gestao/temas", "nome", "Neto", "pai", fmt.Sprint(filho)).tem(t, "categoria principal")
	bia.seguir("/gestao/temas", "id", "901", "nome", "Segurança", "pai", fmt.Sprint(filho)).tem(t, "categoria principal")
	bia.seguir("/gestao/temas", "nome", "GOLPES", "pai", "901").tem(t, "Já existe")
	bia.seguir("/gestao/temas/901/excluir", "confirmacao", "confirmar", "destino", fmt.Sprint(filho)).tem(t, "assuntos desta categoria")
	a.exec(`UPDATE treinos SET tema_id=$1`, filho)
	x := fmt.Sprintf("/gestao/temas/%d", filho)
	bia.ver(x+"/excluir").tem(t, "Transferir os treinamentos para (1)")
	bia.ver(x).tem(t, x+"/excluir")
	bia.ver(x+"/excluir").tem(t, `name="confirmacao"`, `name="destino"`)
	for _, c := range []string{"", "sim", "confirma"} { // sem a palavra certa, nada acontece
		bia.seguir(x+"/excluir", "destino", "901", "confirmacao", c).tem(t, "Digite &#34;confirmar&#34;")
	}
	bia.seguir(x+"/excluir", "confirmacao", "confirmar").tem(t, "Escolha para onde")
	bia.seguir(x+"/excluir", "confirmacao", "confirmar", "destino", "999").tem(t, "opção válida")
	bia.seguir(x+"/excluir", "confirmacao", " Confirmar ", "destino", "901").tem(t, "Registro excluído", "1 treinamento")
	bia.seguir("/gestao/declaracao", "texto", "Novo <i>texto</i>", "texto_en", "").tem(t, "Alterações salvas")
}

// Várias abas ao mesmo tempo: uma conclusão só e nenhuma tentativa além do limite.
func TestDuasAbas(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "", "")
	a.perguntas(bia, id)
	u := fmt.Sprintf("/treinos/%d/questionario", id)
	junto := func(corpo []string) {
		var g sync.WaitGroup
		for range 8 {
			g.Go(func() {
				c := &navegador{a: a, cookies: map[string]string{"pct": caio.cookies["pct"]}, csrf: caio.csrf}
				if r := c.enviar(u, corpo...); r.status != http.StatusSeeOther {
					t.Error(r.status)
				}
			})
		}
		g.Wait()
	}
	junto(a.respostasDe(id, 0))
	if n := a.conta(`SELECT count(*) FROM tentativas`); n != 2 {
		t.Error("tentativas além do limite:", n)
	}
	duda := a.entrarComo(4, "colaboradores")
	caio = duda
	junto(a.respostasDe(id, 2))
	if n := a.conta(`SELECT count(*) FROM conclusoes WHERE pessoa_id=4`); n != 1 {
		t.Error("deveria haver uma conclusão:", n)
	}
}
