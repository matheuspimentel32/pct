package web

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

const avisoSemPontos = "Sem pontos para quem não participa do Security Champions."

// Quem não participa não recebe ponto novo de nenhuma origem. O que tem registro próprio continua registrado; o que só dá pontos é recusado.
func TestNaoParticipaNaoPontua(t *testing.T) {
	a := escola(t)
	ana, bia := a.entrarComo(1, "administrador"), a.entrarComo(2, "conteudo")
	vale := a.treino(ana, "", "", "champions", "sim", "titulo", "Vale pontos")
	a.perguntas(bia, vale)
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=3`)
	a.exec(`UPDATE areas SET fora_ranking=true WHERE id=902`) // Fábio segue o departamento
	caio, fabio := a.entrarComo(3, "colaboradores"), a.entrarComo(6, "colaboradores")

	// treinamento e questionário: a conclusão fica, sem pontos
	u := fmt.Sprintf("/treinos/%d", vale)
	caio.seguir(u+"/questionario", a.respostasDe(vale, 2)...).tem(t, "Treinamento concluído. Você acertou 2 de 2", avisoSemPontos, "Concluído em 26/12/2026")
	bia.seguir(fmt.Sprintf("/gestao/treinos/%d/presenca", vale), "pessoa", "4", "pessoa", "6", "quando", "2026-12-20", "justificativa", "x").tem(t, "Registros novos: 2", avisoSemPontos)
	a.espera(4, "10/1", "quem participa continua pontuando")
	if n := a.conta(`SELECT count(*) FROM conclusoes WHERE pessoa_id IN (3,6) AND valida`); n != 2 {
		t.Error("as conclusões precisam ficar registradas:", n)
	}
	if n := a.conta(`SELECT count(*) FROM tentativas WHERE aprovada AND acertos=total`); n != 1 {
		t.Error("a tentativa precisa ficar registrada:", n)
	}
	a.entrarComo(4, "colaboradores").seguir(u+"/questionario", a.respostasDe(vale, 2)...).naoTem(t, avisoSemPontos)

	// phishing: o resultado fica, sem pontos
	ana.seguir("/gestao/phishing", "nome", "Falso aviso", "data", "2026-12-18")
	c := fmt.Sprintf("/gestao/phishing/%d", a.conta(`SELECT max(id) FROM campanhas`))
	ana.seguir(c, "pessoa", "3", "resultado", "reportou", "justificativa", "x").tem(t, avisoSemPontos)
	if s := a.txt(`SELECT string_agg(pessoa_id||':'||resultado, ' ') FROM resultados`); s != "3:reportou" {
		t.Error("o resultado do phishing precisa ficar registrado:", s)
	}

	// reporte: a decisão fica, sem pontos
	rep := caio.reportar()
	ana.decidir(rep, "validado", "1", "").tem(t, avisoSemPontos)
	if s := a.txt(`SELECT estado FROM reportes WHERE id=$1`, rep); s != "validado" {
		t.Error("a decisão do reporte precisa ficar registrada:", s)
	}

	// ajuste manual: recusado, para mais e para menos, e a tela nem oferece
	for pessoa, valor := range map[string]string{"3": "7", "6": "-7"} {
		ana.seguir("/gestao/pessoas/"+pessoa+"/pontos", "valor", valor, "data", "2026-12-10", "motivo", "Apoio").tem(t, "Esta pessoa não participa do Security Champions", "Nada foi registrado").naoTem(t, "Ajuste registrado")
		ana.ver("/gestao/pessoas/"+pessoa+"/pontos").tem(t, "não recebe pontos novos").naoTem(t, `name="valor"`)
	}
	ana.ver("/gestao/pessoas/4/pontos").tem(t, `name="valor"`).naoTem(t, "não recebe pontos novos")

	// ação: a lista só mostra quem participa, e um nome de fora recusa o envio inteiro
	ana.seguir("/gestao/acoes", "uso", "administracao", "nome", "Palestrou", "pontos", "30", "ativo", "sim")
	acao := fmt.Sprint(a.conta(`SELECT max(id) FROM tipos_reporte`))
	const lancar = "/gestao/acoes/lancar"
	ana.ver(lancar).tem(t, "Duda Colab", "mostra só quem participa").naoTem(t, "Caio Colab", "Fábio Outro")
	ana.seguir(lancar, "acao", acao, "data", "2026-12-20", "descricao", "Evento", "pessoa", "4", "pessoa", "3", "pessoa", "6").tem(t, "Nada foi registrado. Não participam do Security Champions: Caio Colab, Fábio Outro.")
	if n := a.conta(`SELECT count(*) FROM lancamentos WHERE origem='acao'`); n != 0 {
		t.Error("a ação recusada não pode deixar registro:", n)
	}

	for _, p := range []int{3, 6} {
		a.espera(p, "0/0", "nenhuma origem")
	}
	if n := a.conta(`SELECT count(*) FROM auditoria WHERE acao='pontos.lancar' AND alvo LIKE '%pessoa:3'`); n != 0 {
		t.Error("não houve lançamento a auditar:", n)
	}
	fabio.ver("/pontos").tem(t, "Nenhum ponto registrado")
}

// Contestar continua permitido: quem decide pode aceitar com zero ou recusar. Os pontos antigos ficam, e o estorno deles também vale.
func TestNaoParticipaMasTemHistorico(t *testing.T) {
	a := escola(t)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	rep := caio.reportar()
	ana.decidir(rep, "validado", "1", "")
	antes := a.saldo(3)
	if antes == "0/0" {
		t.Fatal("o reporte deveria dar pontos")
	}
	l := fmt.Sprint(a.conta(`SELECT id FROM lancamentos WHERE pessoa_id=3`))
	caio.seguir("/contestacoes", "lancamento", l, "motivo", "Faltou").tem(t, "Contestação enviada")
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=3`)
	a.espera(3, antes, "os pontos antigos continuam")
	c := fmt.Sprintf("/contestacoes/%d/decidir", a.conta(`SELECT max(id) FROM contestacoes`))
	ana.seguir(c, "decisao", "aceita", "valor", "3", "resposta", "ok").tem(t, "Quem abriu a contestação não participa", "Aberta")
	a.espera(3, antes, "contestação com pontos é recusada")
	ana.seguir(c, "decisao", "aceita", "valor", "0", "resposta", "Tem razão").tem(t, "Aceita", "Tem razão").naoTem(t, avisoSemPontos)
	a.espera(3, antes, "contestação aceita com zero")
	// a decisão que muda estorna, mesmo fora
	ana.decidir(rep, "recusado", "1", "Engano").naoTem(t, avisoSemPontos)
	if s := a.saldo(3); s != "0/2" {
		t.Error("o estorno continua permitido:", s)
	}
	// de volta ao programa, vale daqui para a frente; o que passou não vira ponto sozinho
	a.exec(`UPDATE pessoas SET ranking='dentro' WHERE id=3`)
	a.espera(3, "0/2", "voltou a participar")
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "4", "data", "2026-12-10", "motivo", "Apoio").tem(t, "Ajuste registrado")
	a.espera(3, "4/3", "ajuste de quem voltou")
}

// A regra vale também no banco, para quem escrever sem passar pela tela.
func TestBancoRecusaPontoDeQuemNaoParticipa(t *testing.T) {
	a := escola(t)
	a.entrarComo(1, "administrador")
	const novo = `INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, motivo, conta_id, criado_em) VALUES (3, 5, '2026-12-20', '2026-12-20', 'ajuste', 'x', (SELECT min(id) FROM contas), now())`
	for nome, x := range map[string][3]string{
		"regra da pessoa: nunca":           {"ativo", "fora", "false"},
		"segue o departamento, que é fora": {"ativo", "area", "true"},
		"desligada, ainda que sempre":      {"desligado", "dentro", "false"},
		"não encontrada no Entra":          {"nao_encontrado", "dentro", "false"},
	} {
		a.exec(`UPDATE pessoas SET situacao=$1, ranking=$2 WHERE id=3`, x[0], x[1])
		a.exec(`UPDATE areas SET fora_ranking=$1::text::boolean WHERE id=901`, x[2])
		if _, err := a.b.Exec(context.Background(), novo); codigoSQL(err) != "PCT04" {
			t.Errorf("%s: esperava PCT04, veio %v", nome, err)
		}
	}
	for nome, x := range map[string][2]string{"sempre, com departamento fora": {"dentro", "true"}, "segue o departamento, que é dentro": {"area", "false"}} {
		a.exec(`UPDATE pessoas SET situacao='ativo', ranking=$1 WHERE id=3`, x[0])
		a.exec(`UPDATE areas SET fora_ranking=$1::text::boolean WHERE id=901`, x[1])
		if _, err := a.b.Exec(context.Background(), novo); err != nil {
			t.Errorf("%s: deveria aceitar: %v", nome, err)
		}
	}
	if strings.HasPrefix(a.saldo(3), "0/") {
		t.Error("os dois pontos aceitos deveriam estar gravados")
	}
}

// Se a pessoa sai do programa entre a conferência e a gravação, quem recusa é o banco, com a mesma mensagem.
func TestSaiuDuranteOLancamento(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	a.exec(`CREATE FUNCTION teste_sair() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$ BEGIN UPDATE pessoas SET ranking='fora' WHERE id=NEW.pessoa_id; RETURN NEW; END $$`)
	a.exec(`CREATE TRIGGER a_teste_sair BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION teste_sair()`)
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "7", "data", "2026-12-10", "motivo", "x").tem(t, "Esta pessoa não participa do Security Champions", "Nada foi registrado")
	a.espera(3, "0/0", "saiu no meio")
	if s := a.txt(`SELECT ranking FROM pessoas WHERE id=3`); s != "area" {
		t.Error("a transação inteira precisa voltar atrás:", s)
	}
}
