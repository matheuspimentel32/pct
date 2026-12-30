package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pct/internal/antivirus"
)

const avisoAmeaca = "Arquivo bloqueado: possível ameaça detectada. Fale com a equipe de Segurança."

// noDisco lista os arquivos guardados e os que esperam verificação.
func (a *ambiente) noDisco() (guardados, espera []string) {
	a.t.Helper()
	_ = filepath.WalkDir(a.s.Arquivos, func(c string, d os.DirEntry, err error) error {
		if err != nil {
			a.t.Fatal(err)
		}
		if d.IsDir() {
			return nil
		}
		if filepath.Base(filepath.Dir(c)) == pastaQuarentena {
			espera = append(espera, c)
		} else {
			guardados = append(guardados, d.Name())
		}
		return nil
	})
	return
}

func pngTeste() string {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.String()
}

// envio é cada porta de entrada de arquivo do sistema, com um arquivo aceito por ela.
type envio struct{ quem, campo, caminho, nome, conteudo string }

func (a *ambiente) envios() (l []envio, por map[string]*navegador, campos map[string][]string) {
	por = map[string]*navegador{"ana": a.entrarComo(1, "administrador"), "bia": a.entrarComo(2, "conteudo"), "caio": a.entrarComo(3, "colaboradores")}
	a.exec(`INSERT INTO campanhas (nome, data, conta_id) SELECT 'Campanha de teste','2026-12-01', id FROM contas WHERE pessoa_id=1`)
	campanha, id := a.conta(`SELECT max(id) FROM campanhas`), a.treino(por["bia"], "", "")
	campos = map[string][]string{"/reportes/novo": {"categoria", "1", "ocorrido", "2026-12-24", "descricao", "x"}, "/gestao/aparencia": {"nome", "Empresa", "modo", "junto"}, "/gestao/treinos/novo": treinoBase("titulo", "Com arquivo")}
	return []envio{
		{"bia", "arquivo", "/gestao/treinos/novo", "a.pdf", "%PDF-1.4 "},
		{"caio", "anexo", "/reportes/novo", "a.txt", "texto "},
		{"bia", "arquivo", fmt.Sprintf("/gestao/treinos/%d/video", id), "a.pdf", "%PDF-1.4 "},
		{"bia", "arquivo", fmt.Sprintf("/gestao/treinos/%d/video", id), "a.mp4", mp4Teste(60)},
		{"bia", "arquivo", fmt.Sprintf("/gestao/treinos/%d/importar", id), "a.csv", "nome;email\n"},
		{"bia", "arquivo", fmt.Sprintf("/gestao/treinos/%d/notas", id), "a.csv", "email;nota\n"},
		{"ana", "arquivo", fmt.Sprintf("/gestao/phishing/%d/importar", campanha), "a.csv", "email;resultado\n"},
		{"ana", "logo", "/gestao/aparencia", "logo.png", pngTeste()},
	}, por, campos
}

func caminhosDeEnvio() string {
	s := ""
	for _, r := range Rotas() {
		if r.envio {
			s += r.Metodo + " " + r.Caminho + "\n"
		}
	}
	return s
}

func TestAntivirusEmTodoEnvio(t *testing.T) {
	a := escola(t)
	envios, por, campos := a.envios()
	if n := strings.Count(caminhosDeEnvio(), "\n"); n != len(envios)-1 { // o material aceita vídeo e PDF pela mesma rota
		t.Fatalf("há %d rotas que recebem arquivo e %d neste teste:\n%s", n, len(envios)-1, caminhosDeEnvio())
	}
	registros := func(tabela string) int { return a.conta(`SELECT count(*) FROM ` + tabela) }
	medir := func() string {
		g, e := a.noDisco()
		return fmt.Sprint(len(g), len(e), registros("arquivos"), registros("importacoes"), registros("marca"), registros("reportes"), registros("treinos"))
	}
	antes := medir()
	recusado := func(caso, aviso, acao, resultado string, mal bool) {
		t.Helper()
		for _, x := range envios {
			c := x.conteudo
			if mal {
				c += antivirus.EICAR()
			}
			n := por[x.quem]
			r := n.subirCampo(x.campo, x.caminho, x.nome, c, campos[x.caminho]...).deu(t, 303)
			n.ver(r.cab.Get("Location")).tem(t, aviso)
			if m := medir(); m != antes {
				t.Errorf("%s, %s %s: sobrou algo: %s, antes %s", caso, x.caminho, x.nome, m, antes)
			}
			s := a.txt(`SELECT format('%s|%s|%s|%s', conta_id=(SELECT id FROM contas WHERE pessoa_id=$1), acao, resultado, detalhe) FROM auditoria WHERE acao LIKE 'arquivo.%' ORDER BY id DESC LIMIT 1`,
				map[string]int{"ana": 1, "bia": 2, "caio": 3}[x.quem])
			quer := fmt.Sprintf("t|%s|%s|arquivo: %s; SHA-256: %x; ", acao, resultado, x.nome, sha256.Sum256([]byte(c)))
			if !strings.HasPrefix(s, quer) {
				t.Errorf("%s, %s: auditoria %q, esperava %q", caso, x.caminho, s, quer)
			}
		}
	}
	recusado("ameaça", avisoAmeaca, "arquivo.bloquear", "negado", true)
	if s := a.txt(`SELECT DISTINCT split_part(detalhe,'; ',3) FROM auditoria WHERE acao='arquivo.bloquear'`); s != "ameaça: Eicar-Test-Signature" {
		t.Error("ameaça na auditoria:", s)
	}
	a.av.Responder("stream: Heuristics.Limits.Exceeded.MaxScanTime FOUND")
	recusado("limite", "passa do limite que o antivírus consegue verificar", "arquivo.recusar", "falha", false)
	if n := a.conta(`SELECT count(*) FROM antivirus WHERE falhou_em IS NOT NULL`); n != 0 {
		t.Error("um arquivo no limite não quer dizer que o serviço caiu")
	}
	a.av.Responder("stream: Heuristics.Encrypted.PDF FOUND")
	recusado("senha", "Envie uma cópia sem senha", "arquivo.recusar", "negado", false)
	a.av.Responder("stream: Can't allocate memory ERROR")
	recusado("erro", "o antivírus está indisponível", "arquivo.recusar", "falha", false)
	a.av.Responder("")
	a.av.Parar()
	recusado("fora do ar", "o antivírus está indisponível", "arquivo.recusar", "falha", false)
	a.s.antivirus = nil
	recusado("sem endereço", "o antivírus está indisponível", "arquivo.recusar", "falha", false)
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='arquivo.recusar' AND resultado='falha'`); n != 4*len(envios) {
		t.Error("recusas na auditoria:", n)
	}
	por["ana"].ver("/").tem(t, "Antivírus indisponível desde", fmt.Sprintf("%d arquivos foram recusados sem verificação", 4*len(envios)))
	for _, n := range []*navegador{por["bia"], por["caio"]} {
		n.ver("/").naoTem(t, "Antivírus", "recusados sem")
	}
}

func TestAntivirusAprovado(t *testing.T) {
	a := escola(t)
	envios, por, campos := a.envios()
	for _, x := range envios {
		antes := a.av.Recebidos()
		por[x.quem].subirCampo(x.campo, x.caminho, x.nome, x.conteudo, campos[x.caminho]...).deu(t, 303)
		if n := a.av.Recebidos() - antes; n != 1 {
			t.Errorf("%s %s: verificado %d vezes", x.caminho, x.nome, n)
		}
	}
	g, e := a.noDisco()
	if n := a.conta(`SELECT count(*) FROM arquivos WHERE verificado_em IS NOT NULL AND ameaca='' AND removido_em IS NULL`); n != len(g) || n < 3 || len(e) != 0 {
		t.Error("no banco:", n, "no disco:", len(g), "na espera:", len(e))
	}
	por["ana"].ver("/marca/logo").deu(t, 200)
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao LIKE 'arquivo.%'`); n != 0 {
		t.Error("arquivo limpo não gera alerta:", n)
	}
}

func TestAntivirusAcervo(t *testing.T) {
	a := escola(t)
	ctx := context.Background()
	ana, bia, caio := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	video := a.treino(bia, "a.mp4", mp4Teste(60), "titulo", "Com vídeo")
	pdf := a.treino(bia, "a.pdf", "%PDF-1.4 bom", "titulo", "Com PDF")
	mau := a.treino(bia, "mau.pdf", "%PDF-1.4 ruim", "titulo", "Com ameaça")
	reporte := caio.subirCampo("anexo", "/reportes/novo", "a.txt", "anexo", "categoria", "1", "ocorrido", "2026-12-24", "descricao", "x").deu(t, 303).cab.Get("Location")
	ana.subirCampo("logo", "/gestao/aparencia", "logo.png", pngTeste(), "nome", "Empresa", "modo", "sozinho").deu(t, 303)
	// como ficam depois da migração: guardados antes de existir antivírus
	a.exec(`UPDATE arquivos SET verificado_em=NULL; UPDATE marca SET verificada_em=NULL`)
	chave := a.txt(`SELECT f.chave FROM arquivos f JOIN treinos t ON t.pdf_id=f.id WHERE t.id=$1`, mau)
	if err := os.WriteFile(filepath.Join(a.s.Arquivos, chave), []byte("%PDF-1.4 "+antivirus.EICAR()), 0o600); err != nil {
		t.Fatal(err)
	}

	bloqueados := func() {
		t.Helper()
		caio.ver(fmt.Sprintf("/treinos/%d/video", video)).deu(t, 404)
		caio.ver(fmt.Sprintf("/treinos/%d/pdf", pdf)).deu(t, 404)
		caio.ver(reporte+"/anexo").deu(t, 404)
		caio.ver("/marca/logo").deu(t, 404)
		caio.ver(fmt.Sprintf("/treinos/%d", video)).tem(t, "Aguardando a verificação do antivírus").naoTem(t, "<video")
		caio.ver(fmt.Sprintf("/treinos/%d", pdf)).tem(t, "Aguardando a verificação do antivírus").naoTem(t, "Abrir o PDF")
		caio.ver(reporte).tem(t, "Aguardando a verificação do antivírus").naoTem(t, "/anexo")
		caio.ver("/").tem(t, "<strong>PCT</strong>")
	}
	bloqueados()
	if n := a.conta(`SELECT count(*) FROM andamentos WHERE pdf_em IS NOT NULL`); n != 0 {
		t.Error("um PDF bloqueado não pode liberar a declaração")
	}
	caio.enviar(fmt.Sprintf("/treinos/%d/progresso", video), "pos", "1").deu(t, 404)

	// serviço fora do ar: nada muda e tudo segue bloqueado
	a.av.Responder("stream: Can't allocate memory ERROR")
	if err := a.s.cuidarAntivirus(ctx); err != nil {
		t.Fatal(err)
	}
	bloqueados()
	a.av.Responder("")
	if err := a.s.cuidarAntivirus(ctx); err != nil { // ainda não deu o intervalo
		t.Fatal(err)
	}
	bloqueados()
	a.andar(5 * time.Minute)
	if err := a.s.cuidarAntivirus(ctx); err != nil {
		t.Fatal(err)
	}
	caio.ver(fmt.Sprintf("/treinos/%d/video", video)).deu(t, 200)
	caio.ver(fmt.Sprintf("/treinos/%d/pdf", pdf)).deu(t, 200)
	caio.ver(reporte+"/anexo").deu(t, 200)
	caio.ver("/marca/logo").deu(t, 200)
	caio.ver(fmt.Sprintf("/treinos/%d/pdf", mau)).deu(t, 404)
	if _, err := os.Stat(filepath.Join(a.s.Arquivos, chave)); !os.IsNotExist(err) {
		t.Error("a ameaça continua no disco:", err)
	}
	if s := a.txt(`SELECT format('%s|%s|%s', nome, length(sha256), ameaca) FROM arquivos WHERE chave=$1`, chave); s != "mau.pdf|32|Eicar-Test-Signature" {
		t.Error("nome, hash e ameaça ficam guardados:", s)
	}
	if n := a.conta(`SELECT count(*) FROM treinos WHERE id=$1 AND pdf_id IS NULL AND material=1+(SELECT min(material) FROM treinos WHERE id=$2)`, mau, pdf); n != 1 {
		t.Error("o treinamento ficou com o arquivo")
	}
	ana.ver("/").tem(t, "1 arquivo guardado foi apagado por ameaça")
	ana.ver("/auditoria?acao=arquivo.retirar").tem(t, "mau.pdf", "Eicar-Test-Signature")
	ana.ver("/gestao/antivirus").tem(t, "Funcionando", "ClamAV 1.5.5")

	// o que não dá para verificar fica guardado, bloqueado e fora da fila
	a.exec(`UPDATE arquivos SET verificado_em=NULL WHERE id=(SELECT pdf_id FROM treinos WHERE id=$1)`, pdf)
	a.av.Responder("stream: Heuristics.Encrypted.PDF FOUND")
	antes := a.av.Recebidos()
	for range 2 {
		if err := a.s.revisarAcervo(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if n := a.av.Recebidos() - antes; n != 1 {
		t.Error("tentou de novo o que não dá para verificar:", n)
	}
	caio.ver(fmt.Sprintf("/treinos/%d/pdf", pdf)).deu(t, 404)
	ana.ver("/").tem(t, "não pôde ser verificado")
}

func TestAntivirusTela(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	ana.ver("/gestao/antivirus").tem(t, "Ainda não conferido")
	ana.ver("/").naoTem(t, "Antivírus indisponível", "assinaturas")
	a.av.Assinaturas(a.relogio().Add(-24 * time.Hour))
	ana.seguir("/gestao/antivirus/conferir").tem(t, "Funcionando", "25/12/2026")
	a.av.Assinaturas(a.relogio().Add(-73 * time.Hour))
	ana.seguir("/gestao/antivirus/conferir").tem(t, "assinaturas do antivírus são de 23/12/2026")
	ana.ver("/").tem(t, "assinaturas do antivírus são de 23/12/2026")
	a.av.Assinaturas(time.Time{})
	ana.seguir("/gestao/antivirus/conferir")
	ana.ver("/").tem(t, "sem as assinaturas oficiais")
	a.av.Responder("stream: OK") // responde, mas não detecta nada
	ana.seguir("/gestao/antivirus/conferir").tem(t, "não reconheceu o arquivo de teste", "Indisponível")
	a.av.Parar()
	ana.seguir("/gestao/antivirus/conferir").tem(t, "não respondeu")
	ana.ver("/").tem(t, "Antivírus indisponível desde")
	if s := a.txt(`SELECT string_agg(resultado, ',' ORDER BY id) FROM auditoria WHERE acao='antivirus.conferir'`); s != "ok,ok,ok,falha,falha" {
		t.Error("auditoria:", s)
	}
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		n := a.entrarComo(pessoa, grupo)
		n.ver("/gestao/antivirus").deu(t, 404)
		n.enviar("/gestao/antivirus/conferir").deu(t, 404)
	}
}

func TestQuarentenaAntiga(t *testing.T) {
	a := novoAmbiente(t)
	velho, novo := filepath.Join(a.s.Arquivos, pastaQuarentena, "velho"), filepath.Join(a.s.Arquivos, pastaQuarentena, "novo")
	for _, c := range []string{velho, novo} {
		if err := os.WriteFile(c, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	antes := time.Now().Add(-3 * time.Hour)
	if err := os.Chtimes(velho, antes, antes); err != nil {
		t.Fatal(err)
	}
	if err := a.s.limpar(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, e := a.noDisco(); len(e) != 1 || e[0] != novo {
		t.Error("só a sobra antiga sai:", e)
	}
}

// Pelo clamd de verdade, da tela até o disco.
func TestAntivirusDeVerdade(t *testing.T) {
	end := os.Getenv("PCT_TESTE_ANTIVIRUS")
	if end == "" {
		t.Skip("sem clamd: rode scripts/verificar.sh")
	}
	a := escola(t)
	a.s.antivirus, _ = antivirus.Novo(end)
	caio := a.entrarComo(3, "colaboradores")
	campos := []string{"categoria", "1", "ocorrido", "2026-12-24", "descricao", "x"}
	r := caio.subirCampo("anexo", "/reportes/novo", "a.txt", "limpo", campos...).deu(t, 303)
	caio.ver(r.cab.Get("Location")+"/anexo").tem(t, "limpo")
	r = caio.subirCampo("anexo", "/reportes/novo", "a.txt", antivirus.EICAR(), campos...).deu(t, 303)
	caio.ver(r.cab.Get("Location")).tem(t, avisoAmeaca)
	if g, e := a.noDisco(); len(g) != 1 || len(e) != 0 {
		t.Error("no disco:", len(g), len(e))
	}
}
