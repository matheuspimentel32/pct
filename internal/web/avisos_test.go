package web

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAvisosPorEmail(t *testing.T) {
	a, s := comSimulador(t)
	root := ativarSSOdeTeste(t, a, s)
	ctx := context.Background()
	a.s.rodada(ctx) // sábado, 15h: sincroniza, mas não envia
	if a.conta(`SELECT count(*) FROM pessoas WHERE situacao='ativo'`) != 4 {
		t.Fatal("a sincronização não rodou")
	}
	a.s.rodada(ctx)
	if n := a.conta(`SELECT count(*) FROM sincronizacoes`); n != 1 {
		t.Error("a sincronização deveria rodar uma vez por hora:", n)
	}
	a.exec(`UPDATE pessoas SET admissao='2020-01-01'`)
	area := a.conta(`SELECT min(id) FROM areas`)
	a.exec(`INSERT INTO temas (id, nome) VALUES (901,'Segurança')`)
	a.exec(`INSERT INTO treinos (id, titulo, tema_id, nivel, prazo, validade, data, duracao, area_id, publico) VALUES
		(901,'Vencido <b>',901,'recomendado',30,365,'2025-01-01',30,$1,'todos'), (902,'Prazo perto',901,'obrigatorio',30,365,'2026-12-01',30,$1,'todos'),
		(903,'Opcional',901,'opcional',30,365,'2025-01-01',30,$1,'todos'), (904,'Longe',901,'obrigatorio',30,365,'2026-12-20',30,$1,'todos')`, area)
	beto := a.conta(`SELECT id FROM pessoas WHERE email='beto@exemplo.test'`)
	caio := a.conta(`SELECT id FROM pessoas WHERE email='caio@exemplo.test'`)
	con := `INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida) VALUES ($1,$2,$3,'online',true)`
	a.exec(con, 901, beto, "2025-06-01")
	a.exec(con, 903, beto, "2025-06-01")
	a.exec(con, 901, caio, "2026-01-10") // vence em 10/01/2027: já na janela de 30 dias
	a.exec(con, 902, caio, "2026-12-10")

	u := "/gestao/avisos"
	campos := func(extra ...string) []string {
		return append([]string{"remetente", "PCT@Exemplo.test", "dias_validade", "30", "dias_prazo", "7", "idioma", "pt-BR"}, extra...)
	}
	root.ver(u).tem(t, "Envio desativado", "<dt>Colaboradores a avisar</dt><dd>4</dd>")
	root.seguir(u, "remetente", "", "dias_validade", "30", "dias_prazo", "7", "idioma", "pt-BR", "ativo", "sim").tem(t, "informe a conta")
	for _, x := range []string{"a@b/c", "Nome <a@b.test>", "x"} {
		root.seguir(u, "remetente", x, "dias_validade", "30", "dias_prazo", "7", "idioma", "pt-BR").tem(t, "endereço de e-mail válido")
	}
	root.seguir(u, campos("ativo", "sim")...).tem(t, "Envio ativado", "pct@exemplo.test")
	a.s.rodada(ctx)
	if len(s.Caixa) != 0 {
		t.Fatal("sábado não é dia de aviso")
	}
	// desligado, nada sai nem em horário comercial
	a.exec(`UPDATE configuracao SET avisos_ativos=false`)
	a.em("2026-12-28 08:30")
	a.s.rodada(ctx)
	if len(s.Caixa) != 0 || a.conta(`SELECT count(*) FROM avisos`) != 0 {
		t.Error("envio desativado, mas saiu aviso:", len(s.Caixa))
	}
	a.exec(`UPDATE configuracao SET avisos_ativos=true`)
	// segunda, com o Graph fora do ar: nada se perde
	a.em("2026-12-28 07:59")
	a.s.rodada(ctx)
	a.em("2026-12-28 09:00")
	s.Falhar["sendMail"] = 500
	a.s.rodada(ctx)
	if n := a.conta(`SELECT count(*) FROM avisos WHERE estado='pendente' AND tentativas=1`); n != 5 || len(s.Caixa) != 0 {
		t.Error("avisos pendentes depois da falha:", n, len(s.Caixa))
	}
	delete(s.Falhar, "sendMail")
	a.s.rodada(ctx)
	if len(s.Caixa) != 0 {
		t.Error("a nova tentativa deveria esperar uma hora")
	}
	// duas instâncias ao mesmo tempo: um e-mail por pessoa
	a.em("2026-12-28 10:01")
	var g sync.WaitGroup
	for range 4 {
		g.Go(func() {
			if _, err := a.s.avisar(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	g.Wait()
	if len(s.Caixa) != 4 {
		t.Fatal("e-mails:", len(s.Caixa))
	}
	por := map[string]string{}
	for _, m := range s.Caixa {
		por[m.Para] = m.Assunto + m.HTML
		if m.De != "pct@exemplo.test" {
			t.Error("remetente:", m.De)
		}
	}
	quer := map[string][]string{
		"beto@exemplo.test": {"2 treinamentos precisam", "Olá, Beto Teste.", "Vencido &lt;b&gt;", "terminou em 01/06/2026", "Prazo perto", "termina em 31/12/2026", "http://localhost/treinos/901"},
		"caio@exemplo.test": {"um treinamento precisa", "termina em 10/01/2027"},
		"ana@exemplo.test":  {"um treinamento precisa", "Prazo perto"},
	}
	for e, l := range quer {
		for _, x := range l {
			if !strings.Contains(por[e], x) {
				t.Errorf("%s: faltou %q em %s", e, x, por[e])
			}
		}
		if strings.Contains(por[e], "Opcional") || strings.Contains(por[e], "Longe") {
			t.Error("aviso indevido para", e)
		}
	}
	// uma vez por renovação
	for _, q := range []string{"2026-12-28 12:00", "2026-12-29 09:00", "2026-12-30 17:59"} {
		a.em(q)
		a.s.rodada(ctx)
	}
	if len(s.Caixa) != 4 {
		t.Error("aviso repetido:", len(s.Caixa))
	}
	a.exec(`UPDATE pessoas SET situacao='desligado' WHERE id=$1`, caio)
	a.em("2027-01-12 09:00") // a validade do Caio acabou, mas ele saiu; os demais entram no prazo de "Longe"
	a.s.rodada(ctx)
	if len(s.Caixa) != 7 {
		t.Error("e-mails depois do desligamento:", len(s.Caixa))
	}
	a.entrarComo(0, "emergencia").ver(u).tem(t, "Último envio: 12/01/2027", "<dt>Colaboradores a avisar</dt><dd>0</dd>")
	// cinco falhas encerram a fila
	a.exec(`DELETE FROM avisos`)
	s.Falhar["sendMail"] = 403
	for i := range 6 {
		a.em("2027-01-18 09:00")
		a.andar(time.Duration(i) * 7 * 24 * time.Hour)
		if _, err := a.s.avisar(ctx); err != nil {
			t.Error(err)
		}
	}
	if n := a.conta(`SELECT count(*) FROM avisos WHERE estado='falhou'`); n == 0 || a.conta(`SELECT max(tentativas) FROM avisos`) != 5 {
		t.Error("falhas:", n)
	}
	// nada de endereço nem nome no log
	if l := a.log.String(); strings.Contains(l, "@exemplo") || strings.Contains(l, "Beto") {
		t.Error("o log tem dado pessoal")
	}
}

func TestSincronizacaoDeHoraEmHora(t *testing.T) {
	a, s := comSimulador(t)
	ctx := context.Background()
	espera := func(resultado string, quer int, quando string) {
		t.Helper()
		if n := a.conta(`SELECT count(*) FROM sincronizacoes WHERE resultado=$1 AND conta_id IS NULL`, resultado); n != quer {
			t.Errorf("%s: esperava %d com resultado %s, veio %d", quando, quer, resultado, n)
		}
	}
	a.s.rodada(ctx)
	espera("ok", 0, "sem login corporativo")
	ativarSSOdeTeste(t, a, s)
	a.em("2026-12-29 02:00") // de madrugada também
	s.Falhar["transitiveMembers"] = 500
	a.s.rodada(ctx)
	a.andar(30 * time.Minute)
	a.s.rodada(ctx)
	espera("falha", 1, "primeira hora")
	delete(s.Falhar, "transitiveMembers")
	a.andar(30 * time.Minute)
	var g sync.WaitGroup
	for range 4 {
		g.Go(func() { a.s.rodada(ctx) })
	}
	g.Wait()
	espera("ok", 1, "quatro instâncias juntas")
	a.andar(58 * time.Minute)
	a.s.rodada(ctx)
	espera("ok", 1, "antes de completar a hora")
	for h := range 3 {
		a.andar(2 * time.Minute)
		a.s.rodada(ctx)
		espera("ok", 2+h, "hora seguinte")
		a.andar(58 * time.Minute)
	}
	// limpeza
	a.exec(`INSERT INTO sessoes (id, conta_id, csrf, criada_em, vista_em) VALUES (decode(repeat('01',32),'hex'),1,'x','2026-12-01','2026-12-01')`)
	a.s.rodada(ctx)
	if a.conta(`SELECT count(*) FROM sessoes WHERE id=decode(repeat('01',32),'hex')`) != 0 {
		t.Error("a sessão vencida deveria sumir")
	}
}

// Quem é desativado no Entra perde o acesso na sincronização seguinte e sai do ranking, mas os pontos ficam.
func TestDesligadoMantemPontos(t *testing.T) {
	a, s := comSimulador(t)
	ativarSSOdeTeste(t, a, s)
	ctx := context.Background()
	a.exec(`INSERT INTO ciclos (id, nome, inicio, fim) OVERRIDING SYSTEM VALUE VALUES (901,'2026','2026-01-01','2026-12-31')`)
	a.s.rodada(ctx)
	caio, _ := a.login(s, oid(3), nil)
	ana, _ := a.login(s, oid(1), nil)
	ana.csrf = a.txt(`SELECT s.csrf FROM sessoes s JOIN contas c ON c.id=s.conta_id JOIN pessoas p ON p.id=c.pessoa_id WHERE p.entra_id=$1`, oid(1))
	id := a.conta(`SELECT id FROM pessoas WHERE entra_id=$1`, oid(3))
	pontos := fmt.Sprintf("/gestao/pessoas/%d/pontos", id)
	ana.seguir(pontos, "valor", "15", "data", "2026-12-26", "motivo", "Apoio na campanha").tem(t, "Ajuste registrado")
	ana.ver("/ranking").tem(t, "Caio Teste")
	caio.ver("/").deu(t, 200)

	s.Pessoas[2].Desativada = true
	a.andar(30 * time.Minute)
	a.s.rodada(ctx)
	ana.ver("/ranking").tem(t, "Caio Teste") // ainda não deu uma hora
	a.andar(30 * time.Minute)
	a.s.rodada(ctx)
	caio.ver("/").deu(t, 303)
	if _, r := a.login(s, oid(3), nil); r.status == 303 {
		t.Error("quem foi desativado não deveria entrar de novo")
	}
	ana.ver("/ranking").naoTem(t, "Caio Teste")
	ana.ver(pontos).tem(t, "Apoio na campanha", "<dd>15</dd>")
	ana.ver(fmt.Sprintf("/pessoas/%d", id)).tem(t, "Não encontrado no diretório", "Não participa")
	a.espera(id, "15/1", "depois da saída")

	// se a conta voltar, volta tudo
	s.Pessoas[2].Desativada = false
	a.andar(time.Hour)
	a.s.rodada(ctx)
	ana, _ = a.login(s, oid(1), nil)
	ana.ver("/ranking").tem(t, "Caio Teste")
	a.espera(id, "15/1", "depois da volta")
}

func imagemTeste(l, h int, jpg bool) string {
	m := image.NewRGBA(image.Rect(0, 0, l, h))
	m.Set(0, 0, color.RGBA{200, 10, 10, 255})
	var b bytes.Buffer
	if jpg {
		_ = jpeg.Encode(&b, m, nil)
	} else {
		_ = png.Encode(&b, m)
	}
	return b.String()
}

func TestIdentidadeVisual(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	u := "/gestao/aparencia"
	a.anonimo().ver("/marca/logo").deu(t, 404)
	enviar := func(nome, c, modo string) resposta {
		t.Helper()
		ana.subirCampo("logo", u, nome, c, "nome", `Exemplo "S.A."`, "modo", modo).deu(t, 303)
		return ana.ver(u)
	}
	enviar("", "", "junto").tem(t, "Selecione um arquivo")
	enviar("x.svg", `<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`, "junto").tem(t, "não pôde ser lida")
	enviar("x.png", imagemTeste(2001, 1, false), "junto").tem(t, "grande demais")
	enviar("x.png", strings.Repeat("a", 1<<20+1), "junto").tem(t, "limite de 1 MB")
	// o que vem escondido no arquivo não é guardado
	enviar("x.jpg", imagemTeste(300, 80, true)+"<script>segredo</script>", "junto").tem(t, `class="empresa"`, "Exemplo &#34;S.A.&#34;", "<strong>PCT</strong>")
	r := a.anonimo().ver("/marca/logo").deu(t, 200)
	if r.cab.Get("Content-Type") != "image/png" || !strings.HasPrefix(r.corpo, "\x89PNG") || strings.Contains(r.corpo, "script") {
		t.Error("logo:", r.cab)
	}
	a.anonimo().ver("/entrar").tem(t, `class="empresa"`)
	enviar("", "", "sozinho").tem(t, "Alterações salvas").naoTem(t, "<strong>PCT</strong>")
	ana.seguir(u+"/remover").tem(t, "Logo removido", "<strong>PCT</strong>").naoTem(t, `class="empresa"`)
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao LIKE 'aparencia.%'`); n != 3 {
		t.Error("auditoria:", n)
	}
	// janela zero: sem renovação antecipada, e o vencimento continua valendo
	id := a.treino(ana, "", "", "validade", "10")
	a.perguntas(ana, id)
	caio := a.entrarComo(3, "colaboradores")
	caio.seguir(fmt.Sprintf("/treinos/%d/questionario", id), a.respostasDe(id, 2)...).tem(t, "Treinamento concluído")
	a.exec(`UPDATE configuracao SET janela_renovacao=0`)
	a.em("2027-01-05 10:00")
	a.entrarComo(3, "colaboradores").ver("/").naoTem(t, "Renovação disponível")
	a.em("2027-01-06 10:00")
	a.entrarComo(3, "colaboradores").ver("/").tem(t, "a refazer: <strong>1</strong>")
}
