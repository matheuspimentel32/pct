package web

import (
	"fmt"
	"sync"
	"testing"
)

// As quatro regras que o dono definiu depois do primeiro teste (plans/correcoes-teste-1.md).

func TestForaDoPublicoNaoPontua(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	id := a.treino(ana, "", "", "champions", "sim", "publico", "areas", "para", "901")
	g := fmt.Sprintf("/gestao/treinos/%d", id)
	ana.ver(g+"/presenca").tem(t, "Fora do público-alvo: não pontua")
	ana.seguir(g+"/presenca", "pessoa", "3", "pessoa", "6", "quando", "2026-12-20", "justificativa", "x").tem(t, "Registros novos: 2")
	a.espera(3, "10/1", "no público")
	a.espera(6, "0/0", "fora do público")
	imp := ana.subir(g+"/importar", "teams.csv", "Nome;E-mail;Duração\nDuda;duda@exemplo.test;40m\nF;fabio@exemplo.test;40m").cab.Get("Location")
	ana.ver(imp).tem(t, "Fora do público-alvo: não pontua")
	ana.seguir(imp, "quando", "2026-12-21")
	a.espera(4, "10/1", "no público, pelo Teams")
	a.espera(6, "0/0", "fora do público, pelo Teams")
	if n := a.conta(`SELECT count(*) FROM conclusoes WHERE pessoa_id=6 AND valida`); n != 2 {
		t.Error("a participação de quem está fora continua registrada:", n)
	}
	// ao entrar no público, a próxima participação pontua; a antiga, não
	a.exec(`UPDATE pessoas SET area_id=901 WHERE id=6`)
	a.espera(6, "0/0", "mudou de departamento")
	ana.seguir(g+"/presenca", "pessoa", "6", "quando", "2026-12-22", "justificativa", "x")
	a.espera(6, "10/1", "participação já no público")
}

func TestPrazoSemRegistro(t *testing.T) {
	a := escola(t)
	caio := a.entrarComo(3, "colaboradores")
	pedir := func(fato string) resposta {
		return caio.seguir("/contestacoes", "fato", fato, "motivo", "Faltou")
	}
	caio.ver("/contestacoes/nova").tem(t, `min="2026-12-11" max="2026-12-26"`, "da data da ocorrência")
	pedir("2026-12-10").tem(t, "precisa ser dos últimos 15 dias")
	pedir("2026-12-11").tem(t, "Contestação enviada")
	a.exec(`UPDATE configuracao SET prazo_contestar=3`)
	pedir("2026-12-22").tem(t, "precisa ser dos últimos 3 dias")
	pedir("2026-12-23").tem(t, "Contestação enviada")
	if n := a.conta(`SELECT count(*) FROM contestacoes`); n != 2 {
		t.Error("contestações:", n)
	}
}

func TestNomeRepetido(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	const repetido = "Já existe um cadastro com este nome"
	id := a.treino(ana, "", "", "titulo", "Proteção de dados")
	outro := a.treino(ana, "", "", "titulo", "Senhas")
	ana.subirEVer("/gestao/treinos/novo", "", "", treinoBase("titulo", "PROTECAO  de dados")...).tem(t, repetido)
	editar := func(id int, titulo string) resposta {
		v := fmt.Sprint(a.conta(`SELECT versao FROM treinos WHERE id=$1`, id))
		return ana.seguir(fmt.Sprintf("/gestao/treinos/%d", id), treinoBase("titulo", titulo, "versao", v)...)
	}
	editar(outro, "proteção de dados").tem(t, repetido)
	editar(id, "Protecao de Dados").naoTem(t, repetido)
	if x := a.txt(`SELECT string_agg(titulo, '|' ORDER BY id) FROM treinos`); x != "Protecao de Dados|Senhas" {
		t.Error("títulos:", x)
	}
	// nomes repetidos de antes da regra continuam editáveis
	a.exec(`UPDATE treinos SET titulo='Senhas'`)
	editar(id, "Senhas").naoTem(t, repetido)

	ana.seguir("/gestao/phishing", "nome", "Março", "data", "2026-12-18").naoTem(t, repetido)
	ana.seguir("/gestao/phishing", "nome", "marco", "data", "2026-12-19").tem(t, repetido)
	var g sync.WaitGroup
	for i := range 12 { // envios simultâneos: um de cada passa
		n := &navegador{a: a, cookies: map[string]string{"pct": ana.cookies["pct"]}, csrf: ana.csrf}
		g.Go(func() {
			if i%2 == 0 {
				n.enviar("/gestao/phishing", "nome", "Junho", "data", "2026-12-18").deu(t, 303)
			} else {
				n.subir("/gestao/treinos/novo", "", "", treinoBase("titulo", "Junho")...).deu(t, 303)
			}
		})
	}
	g.Wait()
	if c, x := a.conta(`SELECT count(*) FROM campanhas`), a.conta(`SELECT count(*) FROM treinos`); c != 2 || x != 3 {
		t.Error("esperava 2 campanhas e 3 treinamentos, veio", c, x)
	}
}

func TestDesativadoContinuaConcluido(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	feito := a.treino(ana, "", "", "titulo", "Feito")
	a.treino(ana, "", "", "titulo", "Falta")
	ana.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", feito), "pessoa", "3", "quando", "2026-12-20", "justificativa", "x")
	caio, duda := a.entrarComo(3, "colaboradores"), a.entrarComo(4, "colaboradores")
	placar := func(n *navegador, concluidos, pendentes int) resposta {
		t.Helper()
		return n.ver("/").tem(t, fmt.Sprintf("<dt>Treinamentos concluídos</dt><dd>%d</dd>", concluidos), fmt.Sprintf("<dt>Pendentes</dt><dd>%d</dd>", pendentes))
	}
	const nota = "inclui 1 treinamento que não está mais disponível"
	placar(caio, 1, 1).naoTem(t, nota)
	a.exec(`UPDATE treinos SET ativo=false`)
	placar(caio, 1, 0).tem(t, nota)
	placar(duda, 0, 0).naoTem(t, nota)
	caio.ver("/treinos?situacao=concluido").naoTem(t, "Feito")
	// presença excluída deixa de contar
	a.exec(`UPDATE conclusoes SET excluida_em=now(), excluida_por=(SELECT min(id) FROM contas)`)
	placar(caio, 0, 0).naoTem(t, nota)
}
