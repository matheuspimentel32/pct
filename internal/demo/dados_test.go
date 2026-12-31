// Package demo tem pessoas, treinamentos e registros fictícios, só para os testes automatizados.
// Só existe em arquivos _test.go: nenhum programa compilado consegue incluir estas pessoas.
package demo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/regras"
	"pct/internal/seguranca"
	"pct/internal/simulador"
)

//go:embed phishing.mp4
var video []byte

// Identificadores do locatário fictício.
const (
	Locatario = "20000000-0000-4000-8000-000000000001"
	Cliente   = "20000000-0000-4000-8000-000000000002"
)

var grupos = []struct{ grupo, id, nome string }{
	{"colaboradores", "30000000-0000-4000-8000-000000000001", "PCT Colaboradores"},
	{"visualizador", "30000000-0000-4000-8000-000000000002", "PCT Visualizadores"},
	{"conteudo", "30000000-0000-4000-8000-000000000003", "PCT Conteúdo"},
	{"administrador", "30000000-0000-4000-8000-000000000004", "PCT Administradores"},
}

const (
	seg, dir, fin, rh, ti, com, jur, ope, ate = 1, 2, 3, 4, 5, 6, 7, 8, 9
)

var areas = []string{"Segurança da Informação", "Diretoria", "Financeiro", "Recursos Humanos", "Tecnologia", "Comercial", "Jurídico", "Operações", "Atendimento"}

// pessoas estão na ordem do ID. Casa é há quantos dias a pessoa foi admitida.
var pessoas = []struct {
	nome, email string
	area, casa  int
	perfil      string
}{
	{"Ana Exemplo", "ana.exemplo", seg, 2100, "administrador"},
	{"Bruno Teste", "bruno.teste", seg, 1500, "administrador"},
	{"Carla Modelo", "carla.modelo", dir, 3000, "visualizador"},
	{"Diego Amostra", "diego.amostra", fin, 900, ""},
	{"Elisa Fictícia", "elisa.ficticia", fin, 1200, ""},
	{"Fábio Simulado", "fabio.simulado", rh, 1800, "conteudo"},
	{"Gabriela Ensaio", "gabriela.ensaio", rh, 700, ""},
	{"Heitor Protótipo", "heitor.prototipo", ti, 1300, ""},
	{"Iara Demonstração", "iara.demonstracao", ti, 1000, ""},
	{"João Hipotético", "joao.hipotetico", ti, 800, ""},
	{"Karen Piloto", "karen.piloto", com, 1100, ""},
	{"Lucas Rascunho", "lucas.rascunho", com, 600, ""},
	{"Marina Imaginária de Albuquerque Vasconcelos", "marina.imaginaria", jur, 2500, ""},
	{"Nelson Provisório", "nelson.provisorio", jur, 950, ""},
	{"Olívia Sintética", "olivia.sintetica", ope, 1700, ""},
	{"Paulo Genérico", "paulo.generico", ope, 1250, ""},
	{"Quitéria Padrão", "quiteria.padrao", ope, 40, ""},
	{"Rafael Esboço", "rafael.esboco", ate, 500, ""},
	{"Sofia Maquete", "sofia.maquete", ate, 20, ""},
}

func oid(i int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", i+1) }

// Diretorio devolve o Entra ID fictício com as mesmas pessoas do banco.
func Diretorio(hoje time.Time, segredo string) *simulador.Simulador {
	s := simulador.Novo()
	s.Locatario, s.Cliente, s.Segredo = Locatario, Cliente, segredo
	for _, g := range grupos {
		s.Grupos[g.id] = g.nome
	}
	for i, p := range pessoas {
		x := simulador.Pessoa{ID: oid(i), Nome: p.nome, Email: p.email + "@exemplo.test", Departamento: areas[p.area-1], Admissao: hoje.AddDate(0, 0, -p.casa).Format("2006-01-02"), Grupos: []string{grupos[0].id}}
		for _, g := range grupos[1:] {
			if g.grupo == p.perfil {
				x.Grupos = append(x.Grupos, g.id)
			}
		}
		s.Pessoas = append(s.Pessoas, x)
	}
	// alguém fora do programa, para ver a recusa
	s.Pessoas = append(s.Pessoas, simulador.Pessoa{ID: oid(len(pessoas)), Nome: "Tadeu Sem Acesso", Email: "tadeu.semacesso@exemplo.test", Departamento: "Atendimento"})
	return s
}

var temas = []struct {
	pai      int
	nome, en string
}{
	{0, "Segurança da Informação", "Information Security"}, {0, "Compliance e ética", "Compliance and ethics"}, {0, "Privacidade e dados pessoais", "Privacy and personal data"},
	{0, "Integração de novos colaboradores", "New employee onboarding"}, {0, "Saúde e segurança do trabalho", "Health and safety at work"}, {0, "Ferramentas e sistemas", "Tools and systems"}, {0, "Geral", "General"},
	{1, "Phishing e golpes", "Phishing and scams"}, {1, "Senhas e acessos", "Passwords and access"}, {1, "Dispositivos e trabalho remoto", "Devices and remote work"},
	{2, "Código de conduta", "Code of conduct"}, {2, "Prevenção à lavagem de dinheiro", "Anti-money laundering"}, {3, "LGPD", "LGPD"}, {3, "Classificação da informação", "Information classification"},
}

const (
	obr, rec, opc = "obrigatorio", "recomendado", "opcional"
	padrao        = "Treinamento sintético de demonstração."
)

// treinos estão na ordem do ID. Dias é há quanto tempo foi a turma; feitos são as pessoas que concluíram por presença.
var treinos = []struct {
	titulo, descricao string
	tema              int
	nivel             string
	dias, duracao     int
	area              int
	champions, so     bool
	paraAreas         []int64
	paraPessoas       []int64
	feitos            []int64
}{
	{"Phishing: como reconhecer e reportar", "Sinais de golpe em e-mail, telefone e mensagem, com exemplos do dia a dia.", 8, obr, 20, 45, seg, true, false, nil, nil, []int64{8, 9, 10, 11, 14, 15}},
	{"Senhas fortes e gerenciador de senhas", "Por que repetir senha é um risco e como usar o gerenciador.", 9, obr, 10, 30, seg, true, false, nil, nil, []int64{8, 9, 12, 16}},
	{"Código de conduta", "Treinamento de Compliance. A conclusão é registrada, sem gerar pontos.", 11, obr, 5, 60, seg, false, false, nil, nil, []int64{3, 13}},
	{"Boas-vindas à segurança", "Orientações iniciais sobre e-mail, senhas e crachá.", 4, rec, 380, 40, seg, true, false, nil, nil, []int64{4, 5, 7, 8, 9, 10, 11, 13, 14, 15, 16, 18}},
	{"Mesa limpa e bloqueio de tela", "Cuidados com documentos e com o computador ao sair da mesa.", 9, rec, 345, 20, seg, false, false, nil, nil, []int64{4, 5, 6, 7, 11, 13}},
	{"Resposta a incidentes: exercício de simulação", "Turma presencial do grupo de resposta a incidentes. O roteiro fica no PDF.", 8, obr, 3, 90, seg, false, true, nil, []int64{4, 5, 6, 7}, []int64{4}},
	{"Prevenção à lavagem de dinheiro", padrao, 12, obr, 25, 50, rh, false, false, []int64{fin, jur}, nil, []int64{4, 13}},
	{"Conflito de interesses na prática", padrao, 2, rec, 26, 25, rh, false, false, nil, nil, []int64{6}},
	{"Canal de denúncias: como usar", padrao, 2, rec, 27, 15, rh, false, false, nil, nil, nil},
	{"Brindes, presentes e hospitalidade", padrao, 2, opc, 28, 20, rh, false, false, nil, nil, nil},
	{"Golpes por telefone e mensagem", padrao, 8, rec, 29, 20, rh, false, false, nil, nil, []int64{9, 18}},
	{"Boleto falso e troca de conta bancária", padrao, 8, obr, 30, 30, rh, false, false, []int64{fin}, nil, []int64{5}},
	{"Deepfake: quando a voz não é de quem parece", padrao, 8, opc, 31, 25, rh, false, false, nil, nil, nil},
	{"Autenticação em dois fatores", padrao, 9, rec, 32, 15, rh, false, false, nil, nil, []int64{8, 9, 10}},
	{"Revisão de acessos para gestores", padrao, 9, opc, 33, 35, rh, false, false, nil, nil, nil},
	{"Segurança no trabalho remoto", padrao, 10, rec, 34, 30, rh, false, false, nil, nil, nil},
	{"Celular perdido ou roubado: o que fazer", padrao, 10, opc, 35, 15, rh, false, false, nil, nil, nil},
	{"Viagem a trabalho com notebook", padrao, 10, opc, 36, 20, rh, false, false, nil, nil, nil},
	{"LGPD para todos", padrao, 13, obr, 37, 45, rh, false, false, nil, nil, []int64{3, 6, 7, 13, 14}},
	{"Dados pessoais no atendimento", padrao, 3, obr, 38, 40, rh, false, false, []int64{ate}, nil, nil},
	{"Classificação da informação", padrao, 14, opc, 39, 25, rh, false, false, nil, nil, nil},
	{"Conheça os benefícios", padrao, 4, opc, 40, 20, rh, false, false, nil, nil, nil},
	{"Como funciona a avaliação de desempenho", padrao, 4, opc, 41, 30, rh, false, false, nil, nil, nil},
	{"Ergonomia no escritório e em casa", padrao, 5, opc, 42, 20, rh, false, false, nil, nil, nil},
	{"Prevenção de incêndio e abandono do prédio", padrao, 5, obr, 43, 40, rh, false, false, nil, nil, []int64{3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}},
	{"Saúde mental: sinais e apoio", padrao, 5, opc, 44, 35, rh, false, false, nil, nil, nil},
	{"Primeiros passos no Teams", padrao, 6, opc, 45, 20, rh, false, false, nil, nil, nil},
	{"Planilhas: fórmulas do dia a dia", padrao, 6, opc, 46, 60, rh, false, false, nil, nil, nil},
	{"Desenvolvimento seguro", padrao, 6, obr, 47, 90, rh, false, false, []int64{ti}, nil, []int64{8, 9}},
	{"Comunicação clara por escrito", padrao, 7, opc, 48, 45, rh, false, false, nil, nil, nil},
}

var questoes = []struct {
	enunciado string
	respostas []string // a primeira é a correta; na tela a ordem muda
}{
	{"Você recebe um e-mail urgente solicitando a sua senha. Como proceder?", []string{"Não responder e reportar à Segurança", "Responder com a senha", "Encaminhar aos colegas", "Clicar no link para conferir"}},
	{"Qual é a forma adequada de armazenar senhas?", []string{"No gerenciador de senhas da empresa", "Em um papel na mesa", "Em uma planilha compartilhada", "A mesma senha em tudo, para não esquecer"}},
	{"Qual sinal indica uma possível mensagem de phishing?", []string{"Remetente desconhecido com pedido urgente", "Mensagem de um colega sobre uma reunião marcada", "Convite do calendário da equipe", "Aviso publicado na intranet"}},
	{"Você clicou em um link suspeito. Qual é o primeiro passo?", []string{"Avisar a Segurança imediatamente", "Esperar para ver se algo acontece", "Apagar o histórico do navegador", "Desligar o monitor"}},
}

// Config é o que a semeadura precisa saber do ambiente.
type Config struct {
	Cofre       *seguranca.Cofre
	Arquivos    string // mesma pasta usada pelo pct
	Segredo     string // segredo do aplicativo no simulador
	Agora       time.Time
	Localizacao *time.Location
	SemSSO      bool // empresa sem login corporativo: todos são usuários locais, e a configuração fica pronta para testar e ativar
}

var errComDados = errors.New("o banco já tem pessoas; a demonstração só entra em banco vazio")

type semente struct {
	context.Context
	pgx.Tx
	Config
	hoje time.Time
}

// Semear grava a demonstração em um banco vazio, de uma vez só: ou entra tudo, ou nada.
func Semear(ctx context.Context, b *pgxpool.Pool, c Config) error {
	l := c.Agora.In(c.Localizacao)
	s := &semente{Context: ctx, Config: c, hoje: time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)}
	return pgx.BeginFunc(ctx, b, func(tx pgx.Tx) error {
		s.Tx = tx
		var tem bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pessoas) OR EXISTS (SELECT 1 FROM contas)`).Scan(&tem); err != nil {
			return err
		}
		if tem {
			return errComDados
		}
		for _, f := range []func() error{s.acesso, s.catalogo, s.conclusoes, s.champions} {
			if err := f(); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *semente) exec(sql string, args ...any) error {
	_, err := s.Exec(s, sql, args...)
	return err
}

func (s *semente) id(sql string, args ...any) (id int64, err error) {
	err = s.QueryRow(s, sql, args...).Scan(&id)
	return id, err
}

func (s *semente) dia(n int) time.Time { return s.hoje.AddDate(0, 0, -n) }

var errIDs = errors.New("o banco já foi usado: recrie o banco antes de semear")

// novo insere e confere o ID, porque os registros da demonstração se referem uns aos outros pela ordem.
func (s *semente) novo(quer int, sql string, args ...any) error {
	id, err := s.id(sql+` RETURNING id`, args...)
	if err == nil && id != int64(quer) {
		return errIDs
	}
	return err
}

func (s *semente) acesso() error {
	for i, a := range areas {
		// quem cuida do programa e a Diretoria não disputam o ranking
		if err := s.novo(i+1, `INSERT INTO areas (nome, fora_ranking) VALUES ($1,$2)`, a, i+1 == seg || i+1 == dir); err != nil {
			return err
		}
	}
	for i, p := range pessoas {
		entra := new(oid(i))
		if s.SemSSO {
			entra = nil
		}
		if err := s.novo(i+1, `INSERT INTO pessoas (nome, email, entra_id, area_id, admissao) VALUES ($1,$2,$3,$4,$5)`, p.nome, p.email+"@exemplo.test", entra, p.area, s.dia(p.casa)); err != nil {
			return err
		}
		perfis := []string{"colaboradores"}
		if p.perfil != "" {
			perfis = append(perfis, p.perfil)
		} else if !s.SemSSO {
			continue // o perfil de colaboração vem do diretório, no primeiro login ou na sincronização
		}
		c, err := s.id(`INSERT INTO contas (pessoa_id) VALUES ($1) RETURNING id`, i+1)
		if err != nil {
			return err
		}
		if i == 0 && c != 1 { // a conta 1, da Ana, assina os registros da demonstração
			return errIDs
		}
		if err := s.exec(`INSERT INTO conta_grupos SELECT $1, unnest($2::text[])`, c, perfis); err != nil {
			return err
		}
	}
	// root/root, com troca obrigatória. "provisoria" e não "inicial", para o login simulado já funcionar
	senha, err := seguranca.CifrarSenha("root")
	if err != nil {
		return err
	}
	root, err := s.id(`INSERT INTO contas (login, senha, senha_estado) VALUES ('root',$1,'provisoria') RETURNING id`, senha)
	if err != nil {
		return err
	}
	if err := s.exec(`INSERT INTO conta_grupos VALUES ($1,'emergencia')`, root); err != nil {
		return err
	}
	estado, quando := "ativa", &s.Agora
	if s.SemSSO {
		estado, quando = "rascunho", nil
	}
	cfg, err := s.id(`INSERT INTO sso_config (estado, locatario, cliente, segredo, vence, testada_em, ativada_em, conta_id) VALUES ($7,$1,$2,$3,$4,$5,$5,$6) RETURNING id`,
		Locatario, Cliente, s.Cofre.Fechar(s.Segredo, "sso:"+Cliente), s.dia(-180), quando, root, estado)
	if err != nil {
		return err
	}
	for _, g := range grupos {
		if err := s.exec(`INSERT INTO sso_grupos VALUES ($1,$2,$3)`, cfg, g.grupo, g.id); err != nil {
			return err
		}
	}
	return nil
}

func (s *semente) arquivo(nome, tipo string, b []byte) (int64, error) {
	chave := strings.ToLower(rand.Text())
	if err := os.WriteFile(filepath.Join(s.Arquivos, chave), b, 0o600); err != nil {
		return 0, err
	}
	var seg *int
	if tipo == "video/mp4" {
		n, err := regras.DuracaoMP4(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return 0, err
		}
		seg = &n
	}
	h := sha256.Sum256(b)
	return s.id(`INSERT INTO arquivos (chave, nome, tipo, tamanho, sha256, segundos, conta_id) VALUES ($1,$2,$3,$4,$5,$6,1) RETURNING id`, chave, nome, tipo, len(b), h[:], seg)
}

// comVideo são os treinamentos com vídeo. Os demais têm só PDF, e o de phishing tem os dois.
var comVideo = map[int]bool{1: true, 3: true, 11: true, 16: true, 25: true}

func (s *semente) material(id int, titulo, descricao string) error {
	if id == 1 || !comVideo[id] {
		a, err := s.arquivo("material-"+strconv.Itoa(id)+".pdf", "application/pdf", pdf(titulo, descricao))
		if err != nil {
			return err
		}
		if err := s.exec(`UPDATE treinos SET pdf_id=$2 WHERE id=$1`, id, a); err != nil {
			return err
		}
	}
	if !comVideo[id] {
		return nil
	}
	v, err := s.arquivo("video-"+strconv.Itoa(id)+".mp4", "video/mp4", video)
	if err != nil {
		return err
	}
	return s.exec(`UPDATE treinos SET video_id=$2 WHERE id=$1`, id, v)
}

func (s *semente) catalogo() error {
	for i, t := range temas {
		if err := s.novo(i+1, `INSERT INTO temas (pai_id, nome, nome_en) VALUES (nullif($1::bigint,0),$2,$3)`, t.pai, t.nome, t.en); err != nil {
			return err
		}
	}
	for i, t := range treinos {
		publico := "todos"
		if t.paraAreas != nil {
			publico = "areas"
		} else if t.paraPessoas != nil {
			publico = "pessoas"
		}
		if err := s.novo(i+1, `INSERT INTO treinos (titulo, descricao, tema_id, nivel, prazo, validade, data, duracao, area_id, publico, champions, so_presenca) VALUES ($1,$2,$3,$4,30,365,$5,$6,$7,$8,$9,$10)`,
			t.titulo, t.descricao, t.tema, t.nivel, s.dia(t.dias), t.duracao, t.area, publico, t.champions, t.so); err != nil {
			return err
		}
		if err := s.exec(`INSERT INTO treino_areas SELECT $1, unnest($2::bigint[])`, i+1, t.paraAreas); err != nil {
			return err
		}
		if err := s.exec(`INSERT INTO treino_pessoas SELECT $1, unnest($2::bigint[])`, i+1, t.paraPessoas); err != nil {
			return err
		}
		if err := s.material(i+1, t.titulo, t.descricao); err != nil {
			return err
		}
	}
	for _, t := range []int{1, 2, 19} {
		if err := s.exec(`UPDATE treinos SET q_ativo=true WHERE id=$1`, t); err != nil {
			return err
		}
		for i, q := range questoes {
			id, err := s.id(`INSERT INTO questoes (treino_id, ordem, enunciado) VALUES ($1,$2,$3) RETURNING id`, t, i+1, q.enunciado)
			if err != nil {
				return err
			}
			for j := range q.respostas {
				n := (j + i) % len(q.respostas) // a certa muda de lugar a cada questão
				if err := s.exec(`INSERT INTO alternativas (questao_id, ordem, texto, certa) VALUES ($1,$2,$3,$4)`, id, j+1, q.respostas[n], n == 0); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// pontos grava um lançamento da demonstração. A conta 1 é da Ana, administradora.
func (s *semente) pontos(pessoa int64, valor int, fato time.Time, origem, coluna string, id int64, conta any, tipo any) error {
	return s.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, `+coluna+`, conta_id, tipo_id, criado_em) VALUES ($1,$2,$3,competencia($3,$4),$5,$6,$7,$8,$9)`,
		pessoa, valor, fato, s.hoje, origem, id, conta, tipo, s.Agora)
}

func (s *semente) conclusoes() error {
	for i, t := range treinos {
		for _, p := range t.feitos {
			dia := s.dia(t.dias)
			c, err := s.id(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, conta_id) VALUES ($1,$2,$3,'manual',true,1) RETURNING id`, i+1, p, dia)
			if err != nil {
				return err
			}
			if t.champions {
				if err := s.pontos(p, 10, dia, "treino", "conclusao_id", c, 1, nil); err != nil {
					return err
				}
			}
		}
	}
	// o código de conduta também foi ministrado antes, para o relatório por ano
	for p := int64(3); p <= 16; p++ {
		if err := s.exec(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, conta_id) VALUES (3,$1,$2,'manual',true,1)`, p, s.dia(400)); err != nil {
			return err
		}
	}
	// duas pessoas fizeram o treinamento de senhas online, com questionário
	for _, x := range []struct {
		pessoa  int64
		acertos int
	}{{5, 4}, {10, 3}} {
		if err := s.online(2, x.pessoa, x.acertos); err != nil {
			return err
		}
	}
	return nil
}

func (s *semente) online(treino, pessoa int64, acertos int) error {
	dia := s.dia(4)
	a, err := s.id(`INSERT INTO andamentos (treino_id, pessoa_id, material, pdf_em, declarada_em, declaracao, concluida_em) SELECT $1,$2,1,$3,$3,declaracao,$3 FROM configuracao RETURNING id`, treino, pessoa, s.Agora.AddDate(0, 0, -4))
	if err != nil {
		return err
	}
	t, err := s.id(`INSERT INTO tentativas (andamento_id, rodada, numero, acertos, total, aprovada, criada_em) VALUES ($1,1,1,$2,4,true,$3) RETURNING id`, a, acertos, s.Agora.AddDate(0, 0, -4))
	if err != nil {
		return err
	}
	// as primeiras questões certas e, se sobrar, a última errada
	if err := s.exec(`INSERT INTO respostas SELECT $1, q.id, (SELECT id FROM alternativas x WHERE x.questao_id=q.id AND x.certa=(q.ordem <= $3) ORDER BY ordem LIMIT 1) FROM questoes q WHERE q.treino_id=$2`, t, treino, acertos); err != nil {
		return err
	}
	c, err := s.id(`INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, detalhe) VALUES ($1,$2,$3,'online',true,$4) RETURNING id`, treino, pessoa, dia, fmt.Sprintf("%d/4", acertos))
	if err != nil {
		return err
	}
	if err := s.pontos(pessoa, 10, dia, "treino", "conclusao_id", c, nil, nil); err != nil {
		return err
	}
	if acertos < 4 { // só acertar tudo na primeira tentativa dá os pontos do questionário
		return nil
	}
	return s.pontos(pessoa, 10, dia, "questionario", "tentativa_id", t, nil, nil)
}

func (s *semente) champions() error {
	valor := map[string]int{"reportou": 15, "ignorou": 5, "clicou": 0, "clicou_reportou": 5, "informou": 0, "informou_reportou": 5}
	var daElisa int64
	// a mais nova vem primeiro; as anteriores mostram a evolução no painel
	for n, c := range []struct {
		nome, resultados string
		dias             int
	}{
		{"Falso aviso de entrega", "reportou ignorou clicou reportou ignorou ignorou informou reportou ignorou clicou_reportou reportou ignorou ignorou informou_reportou reportou ignorou", 8},
		{"Falsa troca de senha", "ignorou informou clicou reportou ignorou clicou informou ignorou reportou clicou ignorou ignorou reportou informou ignorou ignorou", 130},
		{"Falso prêmio de aniversário", "clicou informou informou ignorou clicou ignorou informou ignorou ignorou informou reportou clicou ignorou informou ignorou clicou", 240},
	} {
		camp, err := s.id(`INSERT INTO campanhas (nome, data, conta_id) VALUES ($1,$2,1) RETURNING id`, c.nome, s.dia(c.dias))
		if err != nil {
			return err
		}
		for i, r := range strings.Fields(c.resultados) {
			p := int64(i + 4) // do quarto em diante
			id, err := s.id(`INSERT INTO resultados (campanha_id, pessoa_id, resultado, origem, justificativa, conta_id, criado_em) VALUES ($1,$2,$3,'manual','Resultado sintético',1,$4) RETURNING id`, camp, p, r, s.Agora)
			if err != nil {
				return err
			}
			if err := s.pontos(p, valor[r], s.dia(c.dias), "phishing", "resultado_id", id, 1, nil); err != nil {
				return err
			}
			if n == 0 && p == 5 {
				if err := s.QueryRow(s, `SELECT id FROM lancamentos WHERE resultado_id=$1`, id).Scan(&daElisa); err != nil {
					return err
				}
			}
		}
	}
	for _, r := range []struct {
		pessoa                        int64
		tipo, texto, estado, resposta string
		dias, pontos                  int
		porAdmin                      bool
	}{
		{5, "Phishing por e-mail", "Recebi um boleto falso em nome de um fornecedor que não conheço.", "validado", "Agradecemos o reporte. O remetente foi bloqueado.", 1, 5, false},
		{5, "Documento sensível exposto (mesa, impressora, tela)", "Encontrei um contrato esquecido na impressora do segundo andar.", "validado", "", 2, 10, false},
		{5, "Permissão excessiva", "Consigo abrir uma pasta de outra área no servidor de arquivos.", "em_analise", "Estamos avaliando com o responsável pela pasta.", 3, 0, false},
		{4, "Dispositivo desconhecido (USB, rede)", "Encontrei um pen drive na sala de reunião.", "em_analise", "", 4, 0, true},
	} {
		var decide, em, registrou any
		if r.resposta != "" || r.pontos > 0 {
			decide, em = 1, s.Agora
		}
		if r.porAdmin {
			registrou = 1
		}
		var id, tipo int64
		if err := s.QueryRow(s, `INSERT INTO reportes (pessoa_id, registrado_por, tipo_id, ocorrido, descricao, estado, resposta, decidido_por, decidido_em, criado_em)
			SELECT $1,$2,id,$4,$5,$6,$7,$8,$9,$10 FROM tipos_reporte WHERE nome=$3 RETURNING id, tipo_id`, r.pessoa, registrou, r.tipo, s.dia(r.dias), r.texto, r.estado, r.resposta, decide, em, s.Agora).Scan(&id, &tipo); err != nil {
			return err
		}
		if r.pontos > 0 {
			if err := s.pontos(r.pessoa, r.pontos, s.dia(r.dias), "reporte", "reporte_id", id, 1, tipo); err != nil {
				return err
			}
		}
	}
	// o ano passado espera o fechamento; o corrente é um ciclo só; no ano que vem, dois semestres
	ano := s.hoje.Year()
	for _, c := range []struct {
		nome     string
		ini, fim time.Time
	}{
		{fmt.Sprintf("Ciclo anual de %d", ano-1), time.Date(ano-1, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(ano-1, 12, 31, 0, 0, 0, 0, time.UTC)},
		{fmt.Sprintf("Ciclo anual de %d", ano), time.Date(ano, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(ano, 12, 31, 0, 0, 0, 0, time.UTC)},
		{fmt.Sprintf("1º semestre de %d", ano+1), time.Date(ano+1, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(ano+1, 6, 30, 0, 0, 0, 0, time.UTC)},
		{fmt.Sprintf("2º semestre de %d", ano+1), time.Date(ano+1, 7, 1, 0, 0, 0, 0, time.UTC), time.Date(ano+1, 12, 31, 0, 0, 0, 0, time.UTC)},
	} {
		if err := s.exec(`INSERT INTO ciclos (nome, inicio, fim, conta_id) VALUES ($1,$2,$3,1)`, c.nome, c.ini, c.fim); err != nil {
			return err
		}
	}
	// ações que a administração lança
	for _, x := range []struct {
		nome, en, motivo string
		pontos           int
		pessoas          []int64
	}{
		{"Palestrou em evento de segurança", "Spoke at a security event", "Semana interna de segurança", 30, []int64{8, 12}},
		{"Participou de campanha de conscientização", "Took part in an awareness campaign", "Distribuição dos cartazes", 15, []int64{5, 9, 14}},
	} {
		acao, err := s.id(`INSERT INTO tipos_reporte (nome, nome_en, pontos, uso) VALUES ($1,$2,$3,'administracao') RETURNING id`, x.nome, x.en, x.pontos)
		if err != nil {
			return err
		}
		for _, q := range x.pessoas {
			if err := s.exec(`INSERT INTO lancamentos (pessoa_id, valor, fato, competencia, origem, tipo_id, motivo, conta_id, criado_em) VALUES ($1,$2,$3,competencia($3,$4),'acao',$5,$6,1,$7)`,
				q, x.pontos, s.dia(6), s.dia(0), acao, x.motivo, s.Agora); err != nil {
				return err
			}
		}
	}
	// Sofia saiu do programa por escolha: não recebe pontos novos, e os antigos ficam no histórico
	if err := s.exec(`UPDATE pessoas SET ranking='fora' WHERE id=19`); err != nil {
		return err
	}
	return s.exec(`INSERT INTO contestacoes (pessoa_id, lancamento_id, fato, motivo, criada_em) VALUES (5,$1,$2,'Eu reportei esta mensagem pelo botão do e-mail no mesmo dia.',$3)`, daElisa, s.dia(8), s.Agora)
}
