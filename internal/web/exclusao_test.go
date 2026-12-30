package web

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// previaTeams deixa uma prévia de presença esperando confirmação e devolve o endereço dela.
func (n *navegador) previaTeams(treino int) string {
	n.a.t.Helper()
	return n.subir(fmt.Sprintf("/gestao/treinos/%d/importar", treino), "teams.csv", "Nome;E-mail;Duração\nDuda;duda@exemplo.test;40m").cab.Get("Location")
}

func TestExcluirTreinamento(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	outro := a.treino(bia, "b.pdf", pdfTeste, "titulo", "Outro")
	a.perguntas(bia, outro)
	id := a.treino(bia, "a.pdf", pdfTeste, "titulo", "Criado por engano", "publico", "pessoas", "pessoa", "3")
	g := fmt.Sprintf("/gestao/treinos/%d", id)
	bia.subirEVer(g+"/video", "v.mp4", mp4Teste(30))
	a.perguntas(bia, id)
	a.perguntas(bia, id, "e0", "Mudou?") // a questão antiga fica guardada, desativada
	bia.ver(bia.previaTeams(id)).deu(t, 200)
	chaves := strings.Fields(a.txt(`SELECT string_agg(chave, ' ') FROM arquivos f JOIN treinos t ON f.id IN (t.video_id, t.pdf_id) WHERE t.id=$1`, id))
	if len(chaves) != 2 {
		t.Fatal("esperava vídeo e PDF:", chaves)
	}

	bia.ver(g).tem(t, `href="`+g+`/excluir"`)
	bia.ver("/gestao/treinos/novo").naoTem(t, "/excluir")
	bia.ver(g+"/excluir").deu(t, 200).tem(t, "Criado por engano", "Digite &#34;confirmar&#34; para excluir", "A exclusão não pode ser desfeita")
	bia.seguir(g+"/excluir", "confirmacao", "sim").tem(t, "Digite &#34;confirmar&#34; para excluir.")
	caio.enviar(g+"/excluir", "confirmacao", "confirmar").deu(t, 404)
	if n := a.conta(`SELECT count(*) FROM treinos`); n != 2 {
		t.Fatal("nada deveria ter sido excluído:", n)
	}
	bia.seguir(g+"/excluir", "confirmacao", "confirmar").tem(t, "Registro excluído").naoTem(t, "Criado por engano")

	for _, x := range []string{"treinos WHERE id=$1", "questoes WHERE treino_id=$1", "treino_pessoas WHERE treino_id=$1", "importacoes WHERE treino_id=$1"} {
		if n := a.conta(`SELECT count(*) FROM `+x, id); n != 0 {
			t.Error("sobrou em", x, n)
		}
	}
	if q, al := a.conta(`SELECT count(*) FROM questoes`), a.conta(`SELECT count(*) FROM alternativas`); q != 2 || al != 4 {
		t.Error("as questões do outro treinamento deveriam continuar:", q, al)
	}
	for _, c := range chaves {
		if _, err := a.s.raiz.Stat(c); err == nil {
			t.Error("o arquivo continua no disco")
		}
	}
	if n := a.conta(`SELECT count(*) FROM arquivos WHERE removido_em IS NOT NULL`); n != 2 {
		t.Error("arquivos marcados como removidos:", n)
	}
	if d := a.txt(`SELECT alvo||' '||detalhe FROM auditoria WHERE acao='treino.excluir'`); d != fmt.Sprintf("treino:%d título: Criado por engano", id) {
		t.Error("auditoria:", d)
	}
	bia.ver(g).deu(t, 404)
	bia.ver(g+"/excluir").deu(t, 404)
	bia.enviar(g+"/excluir", "confirmacao", "confirmar").deu(t, 404)
	caio.ver(fmt.Sprintf("/treinos/%d/pdf", outro)).deu(t, 200)
	a.treino(bia, "", "", "titulo", "Criado por engano") // o nome fica livre
}

func TestTreinamentoComRegistroNaoSai(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	casos := map[string]func(id int){
		"presença excluída": func(id int) {
			g := fmt.Sprintf("/gestao/treinos/%d/presenca", id)
			ana.seguir(g, "pessoa", "3", "quando", "2026-12-20", "justificativa", "x")
			ana.seguir(fmt.Sprintf("%s/%d/excluir", g, a.conta(`SELECT max(id) FROM conclusoes`))).tem(t, "Registro excluído")
		},
		"já começou": func(id int) { caio.ver(fmt.Sprintf("/treinos/%d/pdf", id)).deu(t, 200) },
		"aviso criado": func(id int) {
			a.exec(`INSERT INTO avisos (pessoa_id, treino_id, tipo, proxima_em, criado_em) VALUES (3,$1,'prazo',now(),now())`, id)
		},
	}
	for nome, registrar := range casos {
		id := a.treino(ana, "a.pdf", pdfTeste, "titulo", nome)
		a.perguntas(ana, id)
		g := fmt.Sprintf("/gestao/treinos/%d", id)
		previa := ana.previaTeams(id)
		ana.ver(g).tem(t, g+"/excluir")
		registrar(id)
		ana.ver(g).deu(t, 200).naoTem(t, g+"/excluir")
		ana.ver(g+"/excluir").deu(t, 200).tem(t, "tem registros de colaboradores").naoTem(t, `name="confirmacao"`)
		r := ana.enviar(g+"/excluir", "confirmacao", "confirmar")
		if r.cab.Get("Location") != g {
			t.Errorf("%s: a recusa volta para %q", nome, r.cab.Get("Location"))
		}
		ana.ver(g).deu(t, 200).tem(t, nome, "tem registros de colaboradores")
		// a recusa desfaz tudo: questões, prévia e arquivo continuam
		ana.ver(previa).deu(t, 200)
		ana.ver(fmt.Sprintf("/treinos/%d/pdf", id)).deu(t, 200)
		if n := a.conta(`SELECT count(*) FROM questoes WHERE treino_id=$1`, id); n != 2 {
			t.Errorf("%s: questões %d", nome, n)
		}
	}
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='treino.excluir'`); n != 0 {
		t.Error("recusa registrada como exclusão:", n)
	}
}

func TestExcluirCampanha(t *testing.T) {
	a := escola(t)
	ana, bia := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo")
	nova := func(nome string) (int, string) {
		ana.seguir("/gestao/phishing", "nome", nome, "data", "2026-12-18")
		id := a.conta(`SELECT max(id) FROM campanhas`)
		return id, fmt.Sprintf("/gestao/phishing/%d", id)
	}
	id, g := nova("Engano")
	ana.subirEVer(g+"/importar", "p.csv", "email,clicou,submeteu dados,reportou\ncaio@exemplo.test,Sim,Não,Não").tem(t, "Caio Colab")
	ana.ver(g).tem(t, `href="`+g+`/excluir"`)
	ana.ver(g+"/excluir").deu(t, 200).tem(t, "Engano", "A exclusão não pode ser desfeita")
	ana.seguir(g+"/excluir", "confirmacao", "").tem(t, "Digite &#34;confirmar&#34; para excluir.")
	bia.enviar(g+"/excluir", "confirmacao", "confirmar").deu(t, 404)
	ana.seguir(g+"/excluir", "confirmacao", " Confirmar ").tem(t, "Registro excluído").naoTem(t, "Engano")
	ana.ver(g).deu(t, 404)
	ana.enviar(g+"/excluir", "confirmacao", "confirmar").deu(t, 404)
	if n := a.conta(`SELECT (SELECT count(*) FROM campanhas) + (SELECT count(*) FROM importacoes)`); n != 0 {
		t.Error("sobrou campanha ou prévia:", n)
	}
	if d := a.txt(`SELECT alvo||' '||detalhe FROM auditoria WHERE acao='campanha.excluir'`); d != fmt.Sprintf("campanha:%d nome: Engano", id) {
		t.Error("auditoria:", d)
	}

	id, g = nova("Com resultado")
	ana.seguir(g, "pessoa", "3", "resultado", "clicou", "justificativa", "x")
	a.exec(`UPDATE resultados SET substituido_em=now()`) // mesmo substituído, o resultado é registro
	ana.ver(g).deu(t, 200).naoTem(t, g+"/excluir")
	ana.ver(g+"/excluir").deu(t, 200).tem(t, "tem resultados registrados").naoTem(t, `name="confirmacao"`)
	ana.seguir(g+"/excluir", "confirmacao", "confirmar").tem(t, "Com resultado", "tem resultados registrados")
	if n := a.conta(`SELECT count(*) FROM campanhas WHERE id=$1`, id); n != 1 {
		t.Error("a campanha com resultado foi excluída")
	}
}

// Excluir enquanto alguém começa, importa ou edita: ou tudo sai, ou o registro vence e nada sai. Nunca erro interno.
func TestExcluirAoMesmoTempo(t *testing.T) {
	a := escola(t)
	ana, bia, caio := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	copia := func(n *navegador) *navegador {
		return &navegador{a: a, cookies: map[string]string{"pct": n.cookies["pct"]}, csrf: n.csrf}
	}
	sairam, ficaram := 0, 0
	for i := range 25 {
		id := a.treino(ana, "a.pdf", pdfTeste, "titulo", fmt.Sprint("T", i))
		a.perguntas(ana, id)
		previa := ana.previaTeams(id)
		ana.seguir("/gestao/phishing", "nome", fmt.Sprint("C", i), "data", "2026-12-18")
		camp := a.conta(`SELECT max(id) FROM campanhas`)
		gt, gc := fmt.Sprintf("/gestao/treinos/%d", id), fmt.Sprintf("/gestao/phishing/%d", camp)
		var g sync.WaitGroup
		juntos := []func() resposta{
			func() resposta { return copia(bia).enviar(gt+"/excluir", "confirmacao", "confirmar") },
			func() resposta { return copia(ana).enviar(gt+"/excluir", "confirmacao", "confirmar") },
			func() resposta { return copia(ana).enviar(gc+"/excluir", "confirmacao", "confirmar") },
			func() resposta {
				return copia(ana).enviar(gc, "pessoa", "3", "resultado", "clicou", "justificativa", "x")
			},
		}
		switch i % 3 {
		case 0:
			juntos = append(juntos, func() resposta { return copia(caio).ver(fmt.Sprintf("/treinos/%d/pdf", id)) })
		case 1:
			juntos = append(juntos, func() resposta { return copia(ana).enviar(previa, "quando", "2026-12-21") })
		case 2:
			juntos = append(juntos, func() resposta { return copia(bia).subir(gt+"/video", "v.mp4", mp4Teste(30)) })
		}
		for _, f := range juntos {
			g.Go(func() {
				if r := f(); r.status >= 500 {
					t.Error("erro interno:", resumo(r.corpo))
				}
			})
		}
		g.Wait()
		if a.conta(`SELECT count(*) FROM treinos WHERE id=$1`, id) == 0 {
			sairam++
		} else {
			ficaram++
			if a.conta(`SELECT (SELECT count(*) FROM conclusoes WHERE treino_id=$1) + (SELECT count(*) FROM andamentos WHERE treino_id=$1)`, id) == 0 {
				t.Error("ficou sem ter registro")
			}
		}
		if c, r := a.conta(`SELECT count(*) FROM campanhas WHERE id=$1`, camp), a.conta(`SELECT count(*) FROM resultados WHERE campanha_id=$1`, camp); c != r {
			t.Error("campanha e resultado:", c, r)
		}
	}
	t.Logf("treinamentos excluídos: %d; mantidos pelo registro: %d", sairam, ficaram)
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='treino.excluir'`); n != sairam {
		t.Error("cada exclusão vai uma vez para a auditoria:", n, sairam)
	}
	if strings.Contains(a.log.String(), "msg=falha") {
		t.Error("falha no log")
	}
	// nenhum arquivo solto: no disco só fica o que o banco ainda usa
	d, err := a.s.raiz.Open(".")
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	nomes, err := d.Readdirnames(-1)
	if err != nil {
		t.Fatal(err)
	}
	if n := a.conta(`SELECT count(*) FROM arquivos WHERE removido_em IS NULL`); n != len(nomes) {
		t.Error("arquivos no banco e no disco:", n, len(nomes))
	}
}

// O vídeo é trocado enquanto a exclusão espera: quem sai é o vídeo novo, e não o que ela teria lido antes.
func TestExcluirEsperaATrocaDoVideo(t *testing.T) {
	a := escola(t)
	bia, ctx := a.entrarComo(2, "conteudo"), context.Background()
	id := a.treino(bia, "a.mp4", mp4Teste(30))
	tx, err := a.b.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `WITH n AS (INSERT INTO arquivos (chave, nome, tipo, tamanho, sha256) VALUES ('novo','n.mp4','video/mp4',1,'x') RETURNING id) UPDATE treinos SET video_id=n.id FROM n WHERE treinos.id=$1`, id); err != nil {
		t.Fatal(err)
	}
	fim := make(chan resposta)
	go func() { fim <- bia.enviar(fmt.Sprintf("/gestao/treinos/%d/excluir", id), "confirmacao", "confirmar") }()
	for i := 0; a.conta(`SELECT count(*) FROM pg_locks WHERE NOT granted`) == 0; i++ {
		if i > 500 {
			t.Fatal("a exclusão deveria esperar a troca")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if r := <-fim; r.cab.Get("Location") != "/gestao/treinos" {
		t.Error("a exclusão não terminou:", r.status, r.cab.Get("Location"))
	}
	if n := a.conta(`SELECT count(*) FROM arquivos WHERE chave='novo' AND removido_em IS NOT NULL`); n != 1 {
		t.Error("o vídeo novo ficou sem dono")
	}
}
