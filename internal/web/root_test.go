package web

import (
	"fmt"
	"strings"
	"testing"
)

// A root tem todas as permissões do sistema, inclusive as que forem criadas depois.
func TestRootTemTodasAsPermissoes(t *testing.T) {
	a := novoAmbiente(t)
	if n := a.conta(`SELECT count(*) FROM permissoes p WHERE NOT EXISTS (SELECT 1 FROM papel_permissoes x WHERE x.papel='emergencia' AND x.permissao=p.codigo)`); n != 0 {
		t.Error("permissões que a root não tem:", n)
	}
}

// A root faz tudo o que o administrador faz e decide sobre qualquer pessoa, sem ser confundida com uma.
func TestRootFazTudo(t *testing.T) {
	a := escola(t)
	a.exec(`INSERT INTO ciclos (id, nome, inicio, fim) OVERRIDING SYSTEM VALUE VALUES (901,'2026','2026-01-01','2026-12-31')`)
	root := a.entrarComo(0, "emergencia")
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	id := a.treino(root, "", "", "champions", "sim")
	a.perguntas(root, id)

	// decide o reporte e a contestação de uma administradora, que não pode fazer isso por si
	rep := ana.reportar("categoria", "4")
	ana.decidir(rep, "validado", "4", "").tem(t, "ninguém decide sobre si mesmo")
	root.ver("/reportes").tem(t, "Ana Adm")
	root.decidir(rep, "validado", "4", "").tem(t, "Alterações salvas")
	a.espera(1, "20/1", "reporte decidido pela root")
	ana.seguir("/contestacoes", "fato", "2026-12-20", "motivo", "Faltou um ponto")
	root.ver("/contestacoes").tem(t, "Ana Adm", "Faltou um ponto").naoTem(t, "/contestacoes/nova")
	root.seguir(fmt.Sprintf("/contestacoes/%d/decidir", a.conta(`SELECT max(id) FROM contestacoes`)), "decisao", "aceita", "valor", "3", "resposta", "Certo").tem(t, "Aceita")
	root.seguir("/gestao/pessoas/1/pontos", "valor", "2", "data", "2026-12-20", "motivo", "x").tem(t, "Ajuste registrado")
	a.espera(1, "25/3", "decisões da root")
	root.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", id), "pessoa", "6", "quando", "2026-12-20", "justificativa", "x")
	a.espera(6, "10/1", "presença registrada pela root")
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE conta_id=$1 AND acao IN ('reporte.decidir','contestacao.decidir')`, root.conta); n != 2 {
		t.Error("as decisões da root precisam ficar na auditoria:", n)
	}

	// registra reporte só em nome de alguém
	total := a.conta(`SELECT count(*) FROM reportes`)
	root.ver("/reportes/novo").tem(t, `<option value="">Selecione`, "Caio Colab")
	root.subirCampo("anexo", "/reportes/novo", "", "", "categoria", "1", "ocorrido", "2026-12-24", "descricao", "x")
	root.ver("/reportes/novo").tem(t, "em nome de quem")
	if a.conta(`SELECT count(*) FROM reportes`) != total {
		t.Error("reporte sem pessoa foi gravado")
	}
	x := root.reportar("pessoa", "3")
	if a.conta(`SELECT count(*) FROM reportes WHERE id=$1 AND pessoa_id=3 AND registrado_por=$2`, x, root.conta) != 1 {
		t.Error("o reporte da root deveria ficar no nome do Caio")
	}

	// não é colaboradora: nada próprio, nada somado de todos
	if caio.ver("/").deu(t, 200); !strings.Contains(caio.ver("/ranking").corpo, `class="conta`) {
		t.Fatal("o Caio deveria ter treinamento pendente no menu")
	}
	root.ver("/ranking").tem(t, "Ana Adm", "6 participantes").naoTem(t, `class="conta`, `class="eu"`, "Você não participa", `href="/treinos"`, `href="/pontos"`)
	if r := root.ver("/").deu(t, 303); r.cab.Get("Location") != "/gestao" {
		t.Error("início da root:", r.cab.Get("Location"))
	}
	root.ver("/gestao").tem(t, `class="voltar" href="/relatorios"`)
	u := fmt.Sprintf("/treinos/%d", id)
	for _, c := range []string{"/treinos", "/pontos", "/contestacoes/nova", u + "/questionario"} {
		root.ver(c).deu(t, 422).tem(t, "não pertence a um colaborador")
	}
	// com uma pessoa só no público, a root não pode ser tomada por ela
	so := a.treino(root, "", "", "titulo", "Só do Caio", "publico", "pessoas", "pessoa", "3")
	a.perguntas(root, so)
	for _, t2 := range []int{id, so} {
		u := fmt.Sprintf("/treinos/%d", t2)
		root.ver(u).deu(t, 200).naoTem(t, `href="`+u+"/questionario")
		for _, c := range []string{u + "/questionario", u + "/declarar", u + "/progresso", "/contestacoes"} {
			root.seguir(c, "motivo", "x", "fato", "2026-12-20", "aceito", "sim").tem(t, "não pertence a um colaborador")
		}
	}
	if n := a.conta(`SELECT count(*) FROM andamentos`); n != 0 {
		t.Error("a root não deveria ter andamento:", n)
	}
	if l := a.log.String(); strings.Contains(l, `"falha"`) {
		t.Error("houve erro interno:", l)
	}
}
