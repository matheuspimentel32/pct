package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"pct/internal/banco"
)

// mudarValidade altera só a validade, pela tela de cadastro.
func (a *ambiente) mudarValidade(n *navegador, treino, dias int, extra ...string) {
	a.t.Helper()
	v := fmt.Sprint(a.conta(`SELECT versao FROM treinos WHERE id=$1`, treino))
	n.seguir(fmt.Sprintf("/gestao/treinos/%d", treino), treinoBase(append([]string{"validade", fmt.Sprint(dias), "versao", v}, extra...)...)...).tem(a.t, "Alterações salvas")
}

// Mudar a validade no cadastro vale só para as próximas conclusões, em toda tela que mostra ou usa a validade.
func TestValidadeFicaNaConclusao(t *testing.T) {
	a := escola(t) // hoje é 26/12/2026
	bia, ana := a.entrarComo(2, "conteudo"), a.entrarComo(1, "administrador")
	turma := []string{"data", "2026-01-05"}
	id := a.treino(bia, "x.pdf", pdfTeste, turma...)
	g, rel := fmt.Sprintf("/gestao/treinos/%d", id), fmt.Sprintf("/relatorios/%d", id)
	bia.seguir(g+"/presenca", "pessoa", "3", "quando", "2026-02-10", "justificativa", "x").tem(t, "Registros novos: 1")

	// Caio concluiu com 365 dias: em dia até 10/02/2027, sem aviso
	conferir := func(quando string) {
		t.Helper()
		l, err := a.s.casos(context.Background(), a.b, int64(id), 3, time.Date(2026, 12, 26, 0, 0, 0, 0, time.UTC), false)
		if err != nil || len(l) != 1 {
			t.Fatal(quando, len(l), err)
		}
		if x := l[0]; x.Estado != "concluido" || x.Renovar || len(x.Avisos) != 0 || x.ValidoAte.Format("2006-01-02") != "2027-02-10" {
			t.Errorf("%s: %s, renovar %v, avisos %v, até %v", quando, x.Estado, x.Renovar, x.Avisos, x.ValidoAte)
		}
		for _, u := range []string{rel + "/csv", rel + "/csv?ano=2026"} {
			ana.ver(u).tem(t, "Caio Colab;Vendas;Concluído;10/02/2026;10/02/2027")
		}
		m := abrirPacote(t, ana.enviar("/pessoas/3/evidencias", "de", "2026-01-01", "ate", "2026-12-26"))
		if s := m["02-treinamentos-concluidos.csv"]; !strings.Contains(s, ";10/02/2026;10/02/2027;") {
			t.Errorf("%s: evidências: %s", quando, s)
		}
		if c := ana.ver("/").indicadores()["Conclusão dos obrigatórios"]; !strings.HasPrefix(c.nota, "1 de ") {
			t.Errorf("%s: painel: %s", quando, c.nota)
		}
	}
	conferir("antes")
	a.mudarValidade(bia, id, 90, turma...)
	conferir("validade reduzida")
	a.mudarValidade(bia, id, 3650, turma...)
	conferir("validade aumentada")

	// a conclusão nova usa o valor novo, e a pessoa que renova passa a ter a dela
	a.mudarValidade(bia, id, 100, turma...)
	bia.seguir(g+"/presenca", "pessoa", "4", "quando", "2026-12-20", "justificativa", "x")
	ana.ver(rel+"/csv").tem(t, "Duda Colab;Vendas;Concluído;20/12/2026;30/03/2027", "Caio Colab;Vendas;Concluído;10/02/2026;10/02/2027")
	bia.seguir(g+"/presenca", "pessoa", "3", "quando", "2026-12-20", "justificativa", "x")
	ana.ver(rel+"/csv").tem(t, "Caio Colab;Vendas;Concluído;20/12/2026;30/03/2027")

	bia.ver(g).tem(t, "vale só para as próximas conclusões")
	bia.ver("/gestao/treinos/novo").naoTem(t, "vale só para as próximas conclusões")
}

// Toda origem grava a validade do cadastro, e ninguém a altera depois.
func TestValidadeGravadaPeloBanco(t *testing.T) {
	a := escola(t)
	bia, caio := a.entrarComo(2, "conteudo"), a.entrarComo(3, "colaboradores")
	id := a.treino(bia, "", "", "validade", "200")
	a.perguntas(bia, id)
	g := fmt.Sprintf("/gestao/treinos/%d", id)
	caio.seguir(fmt.Sprintf("/treinos/%d/questionario", id), a.respostasDe(id, 2)...).tem(t, "Treinamento concluído")
	bia.seguir(g+"/presenca", "pessoa", "4", "quando", "2026-12-20", "justificativa", "x")
	imp := bia.subir(g+"/importar", "t.csv", "Nome;E-mail;Duração\nEdu;edu@exemplo.test;40m").cab.Get("Location")
	bia.seguir(imp, "quando", "2026-12-20").tem(t, "Registros novos: 1")
	imp = bia.subir(g+"/notas", "n.csv", "email,acertos,total\nfabio@exemplo.test,4,4").cab.Get("Location")
	bia.seguir(imp, "quando", "2026-12-20").tem(t, "Registros novos: 1")
	if s := a.txt(`SELECT string_agg(origem||':'||validade, ' ' ORDER BY pessoa_id) FROM conclusoes`); s != "online:200 manual:200 teams:200 notas:200" {
		t.Error("validade por origem:", s)
	}
	ctx := context.Background()
	if _, err := a.b.Exec(ctx, `INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, validade) VALUES ($1,1,'2026-12-20','online',true,3000)`, id); err != nil {
		t.Fatal(err)
	}
	if n := a.conta(`SELECT validade FROM conclusoes WHERE pessoa_id=1`); n != 200 {
		t.Error("quem grava não escolhe a validade:", n)
	}
	if _, err := a.dono.Exec(ctx, `UPDATE conclusoes SET validade=10`); codigoSQL(err) != "PCT02" {
		t.Error("a validade guardada não pode mudar:", err)
	}
}

// Os pontos saem uma vez por validade: conta a que está guardada na conclusão mais antiga.
func TestPontosSeguemAValidadeGuardada(t *testing.T) {
	a := escola(t)
	bia, ana := a.entrarComo(2, "conteudo"), a.entrarComo(1, "administrador")
	turma := []string{"data", "2026-01-05", "champions", "sim"}
	id := a.treino(ana, "", "", turma...)
	por := func(pessoa, dia string) {
		t.Helper()
		bia.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", id), "pessoa", pessoa, "quando", dia, "justificativa", "x").tem(t, "Registros novos: 1")
	}
	por("3", "2026-01-10")
	a.espera(3, "10/1", "primeira conclusão, com 365 dias")
	a.mudarValidade(ana, id, 60, turma...)
	por("3", "2026-11-20")
	a.espera(3, "10/1", "a de janeiro ainda vale, mesmo com o cadastro em 60 dias")

	por("4", "2026-01-10")
	a.mudarValidade(ana, id, 3650, turma...)
	por("4", "2026-11-20")
	a.espera(4, "20/2", "a de janeiro valia 60 dias, mesmo com o cadastro em 3650")
	por("5", "2026-11-20")
	a.mudarValidade(ana, id, 60, turma...)
	por("5", "2026-01-10") // lançada depois, com data anterior: a mais antiga é a nova, de 60 dias
	a.espera(5, "20/2", "conclusão com data anterior")
}

// A volta da 018 se recusa a perder uma validade diferente da do cadastro e, sem ela, devolve o banco à versão anterior. A ida preenche o que já existe.
func TestMigracaoDaValidade(t *testing.T) {
	a := escola(t)
	bia := a.entrarComo(2, "conteudo")
	id := a.treino(bia, "", "", "validade", "200")
	bia.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", id), "pessoa", "3", "quando", "2026-12-20", "justificativa", "x")
	_, mig := urlsDeTeste()
	migrar := func(v int) error { return banco.Migrar(context.Background(), mig, v, func(string) {}) }
	a.exec(`UPDATE treinos SET validade=100`)
	if err := migrar(17); err == nil || !strings.Contains(err.Error(), "validade diferente") {
		t.Fatal("a volta deveria se recusar:", err)
	}
	a.exec(`UPDATE treinos SET validade=200`)
	if err := migrar(17); err != nil {
		t.Fatal(err)
	}
	if n := a.conta(`SELECT count(*) FROM pg_proc WHERE proname='guardar_validade'`); n != 0 {
		t.Error("sobrou função da 018:", n)
	}
	if n := a.conta(`SELECT count(*) FROM conclusoes WHERE pessoa_id=3 AND valida`); n != 1 {
		t.Error("a volta perdeu a conclusão:", n)
	}
	a.exec(`UPDATE treinos SET validade=300`)
	if err := migrar(-1); err != nil {
		t.Fatal(err)
	}
	if n := a.conta(`SELECT validade FROM conclusoes WHERE pessoa_id=3`); n != 300 {
		t.Error("a ida usa a validade do cadastro no dia da migração:", n)
	}
}
