package web

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"pct/internal/banco"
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

// Ciclo reaberto: só as datas mudam, com justificativa e auditoria. As versões fechadas ficam como estavam.
func TestDatasDoCicloReaberto(t *testing.T) {
	a := escola(t)
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2026','2026-01-01','2026-12-31'),('2027','2027-03-01','2027-12-31')`)
	id := a.conta(`SELECT min(id) FROM ciclos`)
	base, ver := fmt.Sprintf("/gestao/ciclos/%d", id), fmt.Sprintf("/ranking?ciclo=%d", id)
	a.em("2027-01-20 09:00")
	ana := a.entrarComo(1, "administrador")
	for dia, v := range map[string]string{"2026-02-10": "10", "2026-11-10": "20", "2027-01-15": "40"} {
		ana.seguir("/gestao/pessoas/3/pontos", "valor", v, "data", dia, "motivo", "x").tem(t, "Ajuste registrado")
	}
	mudar := func(ini, fim, motivo, vistas string) resposta {
		return ana.seguir(base+"/datas", "inicio", ini, "fim", fim, "justificativa", motivo, "mudancas", vistas)
	}
	datas := func() string { return a.txt(`SELECT inicio||' '||fim FROM ciclos WHERE id=$1`, id) }
	const originais = "2026-01-01 2026-12-31"

	// nunca fechado: as datas mudam na edição comum, não aqui
	mudar("2026-02-01", "2026-12-31", "x", "0").tem(t, "com o ciclo reaberto")
	ana.enviar("/gestao/ciclos/999/datas", "inicio", "2026-02-01", "fim", "2026-12-31", "justificativa", "x", "mudancas", "0").deu(t, 404)
	ana.seguir(base+"/fechar", "observacao", "Primeira", "confirmacao", "confirmar").tem(t, "Versão 1").naoTem(t, base+"/datas")
	mudar("2026-02-01", "2026-12-31", "x", "0").tem(t, "com o ciclo reaberto") // fechado
	foto := func(versao int) string {
		return a.txt(`SELECT md5(f::text || (SELECT string_agg(r::text, '' ORDER BY r::text) FROM ciclo_resultados r WHERE r.fechamento_id=f.id)) FROM ciclo_fechamentos f WHERE versao=$1`, versao)
	}
	v1, csv1 := foto(1), ana.ver(base+"/fechamentos/1/csv").deu(t, 200).corpo
	ana.seguir(base+"/reabrir", "versao", "1", "justificativa", "Período errado").tem(t, "Alterar datas", `value="2026-01-01"`, `value="2026-12-31"`)

	// sem permissão, sem justificativa, datas ruins, iguais e em cima de outro ciclo
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		a.entrarComo(pessoa, grupo).enviar(base+"/datas", "inicio", "2026-02-01", "fim", "2026-12-31", "justificativa", "x", "mudancas", "0").deu(t, 404)
	}
	for _, x := range [][4]string{{"2026-02-01", "2026-12-31", " ", "Preencha"}, {"", "2026-12-31", "x", "data válida"}, {"2026-02-01", "2026-02-30", "x", "data válida"}, {"2026-12-31", "2026-01-01", "x", "igual ou posterior"},
		{"2020-01-01", "2026-12-31", "x", "até três anos"}, {"2026-01-01", "2026-12-31", "x", "são as atuais"}, {"2026-01-01", "2027-03-01", "x", "sobrepõem"}} {
		mudar(x[0], x[1], x[2], "0").tem(t, x[3])
	}
	if d := datas(); d != originais || a.conta(`SELECT count(*) FROM ciclo_datas`) != 0 {
		t.Fatal("as recusas não podem mudar nada:", d)
	}

	// novas datas: o ranking conta só o que está dentro; o que ficou fora continua no histórico
	ana.ver(ver).tem(t, `<td class="num">30</td>`)
	mudar("2026-03-01", "2027-01-18", "Edital <b>corrigido</b>", "0").tem(t, "Datas alteradas", "Mudanças de datas", "De 01/03/2026 a 18/01/2027", "Antes: de 01/01/2026 a 31/12/2026", "Em 20/01/2027", "por Ana Adm", "Edital &lt;b&gt;corrigido", "Aguardando fechamento", "01/01/2026 – 31/12/2026")
	ana.ver(ver).tem(t, `<td class="num">60</td>`)
	a.espera(3, "70/3", "os pontos não mudam")
	if s := a.txt(`SELECT detalhe FROM auditoria WHERE acao='ciclo.datas'`); s != "nome: 2026; início: 2026-01-01 > 2026-03-01; fim: 2026-12-31 > 2027-01-18" {
		t.Error("auditoria:", s)
	}
	ana.ver("/auditoria").tem(t, "Datas do ciclo reaberto alteradas")
	mudar("2026-04-01", "2026-12-31", "tela antiga", "0").tem(t, "Outra pessoa alterou estes dados")
	// nome e exclusão continuam proibidos
	ana.enviar("/gestao/ciclos", "id", fmt.Sprint(id), "nome", "x", "inicio", "2026-01-01", "fim", "2026-12-30").deu(t, 404)
	ana.enviar(base+"/excluir", "confirmacao", "confirmar").deu(t, 404)

	// se o último dia ainda não passou, o ciclo volta a andar e não fecha antes da hora
	mudar("2026-03-01", "2027-01-25", "Prorrogado", "1").tem(t, "Em andamento", "Prorrogado").naoTem(t, `href="`+base+`/fechar"`)
	ana.ver("/gestao/ciclos").tem(t, "Ciclo reaberto. O resultado só volta a ser definitivo")
	ana.seguir(base+"/fechar", "observacao", "x", "confirmacao", "confirmar").tem(t, "só pode ser fechado depois do último dia, 25/01/2027")
	a.em("2027-01-26 00:10")
	ana = a.entrarComo(1, "administrador")
	ana.seguir(base+"/fechar", "observacao", "Segunda", "confirmacao", "confirmar").tem(t, "Versão 2", "01/03/2026 – 25/01/2027", "01/01/2026 – 31/12/2026", "Prorrogado")
	ana.ver(ver).tem(t, "Resultado fechado", `<td class="num">60</td>`)
	mudar("2026-03-02", "2027-01-25", "x", "2").tem(t, "com o ciclo reaberto")
	if foto(1) != v1 || ana.ver(base+"/fechamentos/1/csv").corpo != csv1 {
		t.Error("a versão 1 mudou")
	}
	ana.ver(base+"/fechamentos/2/csv").tem(t, "2026;2;2026-03-01;2027-01-25;")

	// no banco, mesmo para o dono das tabelas: a história não muda, e reaberto só aceita datas
	ana.seguir(base+"/reabrir", "versao", "2", "justificativa", "x")
	for sql, cod := range map[string]string{
		`UPDATE ciclo_datas SET justificativa='y'`: "PCT02", `DELETE FROM ciclo_datas`: "PCT02", `TRUNCATE ciclo_datas`: "PCT02",
		`UPDATE ciclos SET nome='y' WHERE nome='2026'`: "PCT03", `UPDATE ciclos SET fim='2026-12-30', nome='y' WHERE nome='2026'`: "PCT03", `DELETE FROM ciclos WHERE nome='2026'`: "PCT03",
	} {
		if _, err := a.dono.Exec(context.Background(), sql); codigoSQL(err) != cod {
			t.Errorf("%s: esperava %s, veio %v", sql, cod, err)
		}
	}
}

// A volta da 017 se recusa a perder a história das datas e, sem ela, devolve o banco à versão anterior.
func TestVoltaDaParticipacao(t *testing.T) {
	a := escola(t)
	a.entrarComo(1, "administrador")
	a.exec(`INSERT INTO ciclos (nome, inicio, fim) VALUES ('2026','2026-01-01','2026-12-31')`)
	a.exec(`INSERT INTO ciclo_datas (ciclo_id, inicio_antes, fim_antes, inicio, fim, alterado_em, alterado_por, justificativa) SELECT c.id, c.inicio, c.fim, c.inicio, c.fim, now(), k.id, 'x' FROM ciclos c, contas k LIMIT 1`)
	_, mig := urlsDeTeste()
	volta := func() error { return banco.Migrar(context.Background(), mig, 16, func(string) {}) }
	if err := volta(); err == nil || !strings.Contains(err.Error(), "datas alteradas") {
		t.Fatal("a volta deveria se recusar:", err)
	}
	a.exec(`ALTER TABLE ciclo_datas DISABLE TRIGGER USER`)
	a.exec(`DELETE FROM ciclo_datas`)
	if err := volta(); err != nil {
		t.Fatal(err)
	}
	if n := a.conta(`SELECT count(*) FROM pg_proc WHERE proname IN ('participa','exigir_participacao')`); n != 0 {
		t.Error("sobraram funções da 017:", n)
	}
}

// linhaDe devolve o texto da linha de uma pessoa na tela Participantes.
func (r resposta) linhaDe(t *testing.T, nome string) string {
	t.Helper()
	for _, l := range strings.Split(r.corpo, "<tr>") {
		if strings.Contains(l, nome) {
			return l
		}
	}
	t.Fatal("sem a linha de", nome)
	return ""
}

func TestParticipantes(t *testing.T) {
	a := escola(t)
	a.exec(`UPDATE areas SET fora_ranking=true WHERE id=902`)
	a.exec(`UPDATE pessoas SET ranking='fora' WHERE id=4`)
	a.exec(`UPDATE pessoas SET ranking='dentro', situacao='desligado' WHERE id=5`)
	a.exec(`UPDATE pessoas SET area_id=NULL WHERE id=2`)
	ana := a.entrarComo(1, "administrador")
	const tela = "/gestao/participantes"
	// só o Administrador
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		if pessoa == 5 {
			continue // desligada: nem entra
		}
		n := a.entrarComo(pessoa, grupo)
		n.ver(tela).deu(t, 404)
		n.enviar(tela, "nova", "fora", "pessoa", "4").deu(t, 404)
		n.ver("/gestao").naoTem(t, tela)
	}
	ana.ver("/gestao").tem(t, tela, "Quem participa do Security Champions")

	r := ana.ver(tela).tem(t, "Participam: 3 de 6 nesta lista", "Selecionar todos (5)")
	for nome, quer := range map[string][]string{
		"Caio Colab":   {"Vendas", "Conforme o departamento", ">Participa<", "Pela regra do departamento", `value="3"`},
		"Bia Conteúdo": {"–", ">Participa<", "Sem departamento"},
		"Duda Colab":   {"Nunca participa", "Não participa", "Pela regra da pessoa"},
		"Edu Visual":   {"Sempre participa", "Não participa", "Desligado"},
		"Fábio Outro":  {"Jurídico", "Conforme o departamento", "Não participa", "Pela regra do departamento"},
		"Ana Adm":      {"Outro administrador precisa alterar"},
	} {
		l := r.linhaDe(t, nome)
		for _, x := range quer {
			if !strings.Contains(l, x) {
				t.Errorf("%s: faltou %q em %s", nome, x, l)
			}
		}
		if tem := strings.Contains(l, `type="checkbox"`); tem != (nome != "Ana Adm") {
			t.Errorf("%s: caixa de seleção: %v", nome, tem)
		}
	}
	// filtros, sozinhos e juntos
	for f, quer := range map[string]string{"": "Ana Bia Caio Duda Edu Fábio", "busca=fabio": "Fábio", "busca=CAIO@exemplo": "Caio", "area=902": "Fábio", "regra=fora": "Duda", "regra=dentro": "Edu", "final=sim": "Ana Bia Caio", "final=nao": "Duda Edu Fábio", "final=nao&regra=area": "Fábio", "area=901&final=sim": "Ana Caio", "area=902&regra=fora": ""} {
		var veio []string
		x := ana.ver(tela+"?"+f).deu(t, 200)
		for _, n := range []string{"Ana Adm", "Bia Conteúdo", "Caio Colab", "Duda Colab", "Edu Visual", "Fábio Outro"} {
			if strings.Contains(x.corpo, n+"<small>") {
				veio = append(veio, strings.Fields(n)[0])
			}
		}
		if s := strings.Join(veio, " "); s != quer {
			t.Errorf("filtro %q: esperava %q, veio %q", f, quer, s)
		}
	}

	// recusas não mudam nada
	regras := func() string {
		return a.txt(`SELECT string_agg(id||':'||ranking||':'||versao, ' ' ORDER BY id) FROM pessoas`)
	}
	antes := regras()
	for quer, pares := range map[string][]string{
		"Selecione ao menos um":     {"nova", "fora"},
		"Selecione uma opção":       {"nova", "talvez", "pessoa", "3"},
		"ninguém decide sobre si":   {"nova", "fora", "pessoa", "3", "pessoa", "1"},
		"Selecione uma opção válid": {"nova", "fora", "pessoa", "3", "pessoa", "999"},
	} {
		ana.seguir(tela, pares...).tem(t, quer)
	}
	if d := regras(); d != antes {
		t.Fatal("as recusas mudaram algo:", d)
	}

	// lote: volta com os filtros, muda só quem precisa e registra um por um
	x := ana.enviar(tela, "nova", "fora", "pessoa", "4", "pessoa", "3", "pessoa", "3", "pessoa", "6", "volta", tela+"?area=901&final=sim").deu(t, 303)
	if l := x.cab.Get("Location"); l != tela+"?area=901&final=sim" {
		t.Error("volta:", l)
	}
	ana.ver(tela).tem(t, "Alterados: 2. Já estavam com esta regra: 1.", "Participam: 2 de 6")
	if s := regras(); s != "1:area:1 2:area:1 3:fora:2 4:fora:1 5:dentro:1 6:fora:2" {
		t.Error("regras:", s)
	}
	if s := a.txt(`SELECT string_agg(alvo||' '||detalhe, ' | ' ORDER BY id) FROM auditoria WHERE acao='pessoa.alterar'`); s != "pessoa:3 ranking: area > fora | pessoa:6 ranking: area > fora" {
		t.Error("auditoria:", s)
	}
	// vale na hora para pontos e ranking
	ana.seguir("/gestao/pessoas/3/pontos", "valor", "7", "data", "2026-12-10", "motivo", "x").tem(t, "não participa do Security Champions")
	ana.seguir(tela, "nova", "dentro", "pessoa", "3", "pessoa", "6").tem(t, "Alterados: 2")
	ana.seguir("/gestao/pessoas/6/pontos", "valor", "7", "data", "2026-12-10", "motivo", "x").tem(t, "Ajuste registrado")
	// a ficha aberta antes não desfaz a mudança
	ana.seguir("/pessoas/3", "admissao", "2020-01-01", "situacao", "ativo", "ranking", "fora", "versao", "2").tem(t, "Outra pessoa alterou estes dados")
	// a volta só aceita esta tela
	for _, v := range []string{"https://exemplo.test/", "//exemplo.test", "/pessoas", tela + "x", tela + "/../../sair", ""} {
		if l := ana.enviar(tela, "nova", "area", "pessoa", "3", "volta", v).deu(t, 303).cab.Get("Location"); l != tela {
			t.Errorf("volta %q foi para %q", v, l)
		}
	}
}
