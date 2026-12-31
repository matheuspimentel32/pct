package web

import (
	"context"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"pct/internal/regras"
)

var semAcento = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c")

func simples(s string) string { return semAcento.Replace(strings.ToLower(s)) }

// ordenar ordena por texto, sem diferenciar acento nem maiúscula.
func ordenarPor[T any](l []T, chave func(T) string) {
	sort.SliceStable(l, func(i, j int) bool { return simples(chave(l[i])) < simples(chave(l[j])) })
}

func (p *Pedido) ordenar(l []Tema, chave func(Tema) string) { ordenarPor(l, chave) }

// Treino é o cadastro de um treinamento, com o nome da categoria.
type Treino struct {
	ID          int64
	Titulo      string
	Descricao   string
	TemaID      int64
	Tema        string
	TemaEn      string
	PaiID       *int64
	Pai         *string
	PaiEn       *string
	Nivel       string
	Prazo       int
	Validade    int
	Data        time.Time
	Duracao     int
	AreaID      int64
	Area        string
	Publico     string
	Areas       []string // nomes dos departamentos do público
	Pessoas     int      // quantidade, quando o público é de pessoas
	Champions   bool
	SoPresenca  bool
	Ativo       bool
	VideoID     *int64
	Video       *string
	Segundos    *int
	VideoOk     bool // verificado pelo antivírus
	PdfID       *int64
	Pdf         *string
	PdfOk       bool
	Material    int
	QAtivo      bool
	QMinimo     int
	QTentativas int
	Questoes    int
	Versao      int
}

// Assunto é o nome mais específico da categoria.
func (t Treino) Assunto(l Idioma) string { return l.Nome(t.Tema, t.TemaEn) }

// Categoria é o caminho completo.
func (t Treino) Categoria(l Idioma) string {
	if t.Pai == nil {
		return t.Assunto(l)
	}
	return l.Nome(*t.Pai, *t.PaiEn) + " › " + t.Assunto(l)
}

// Principal é a categoria de primeiro nível.
func (t Treino) Principal() int64 {
	if t.PaiID != nil {
		return *t.PaiID
	}
	return t.TemaID
}

// Quem descreve o público-alvo.
func (t Treino) Quem(l Idioma) string {
	switch t.Publico {
	case "areas":
		return strings.Join(t.Areas, ", ")
	case "pessoas":
		return l.T("treino.pessoas_n", t.Pessoas)
	}
	return l.T("treino.publico_todos")
}

// Online diz se dá para concluir pelo sistema.
func (t Treino) Online() bool {
	return !t.SoPresenca && (t.VideoID != nil || t.PdfID != nil || t.TemQuestoes())
}

// TemQuestoes diz se o questionário é exigido.
func (t Treino) TemQuestoes() bool { return t.QAtivo && t.Questoes > 0 }

const sqlTreinos = `SELECT t.id, t.titulo, t.descricao, t.tema_id, m.nome AS tema, m.nome_en AS tema_en, m.pai_id, pai.nome AS pai, pai.nome_en AS pai_en, t.nivel, t.prazo, t.validade,
	t.data, t.duracao, t.area_id, a.nome AS area, t.publico, t.champions, t.so_presenca, t.ativo, t.video_id, v.nome AS video, v.segundos, coalesce(v.verificado_em IS NOT NULL AND v.ameaca='', false) AS video_ok, t.pdf_id, d.nome AS pdf, coalesce(d.verificado_em IS NOT NULL AND d.ameaca='', false) AS pdf_ok, t.material,
	t.q_ativo, t.q_minimo, t.q_tentativas, t.versao, (SELECT count(*) FROM questoes q WHERE q.treino_id=t.id AND q.ativa) AS questoes,
	array(SELECT x.nome FROM treino_areas ta JOIN areas x ON x.id=ta.area_id WHERE ta.treino_id=t.id ORDER BY simples(x.nome)) AS areas,
	(SELECT count(*) FROM treino_pessoas tp WHERE tp.treino_id=t.id) AS pessoas
	FROM treinos t JOIN temas m ON m.id=t.tema_id LEFT JOIN temas pai ON pai.id=m.pai_id JOIN areas a ON a.id=t.area_id
	LEFT JOIN arquivos v ON v.id=t.video_id LEFT JOIN arquivos d ON d.id=t.pdf_id`

func lerTreino(ctx context.Context, c Consultor, id int64) (Treino, error) {
	return um[Treino](ctx, c, sqlTreinos+` WHERE t.id=$1`, id)
}

// filtroTreinos são os filtros comuns das listas de treinamento.
type filtroTreinos struct {
	Busca, Nivel, Situacao string
	Tema, Detalhe          int64
	Temas                  []Tema // categorias principais
	Detalhes               []Tema // assuntos da categoria escolhida
	Sugestoes              []sugestao
}

// sugestao é um treinamento oferecido enquanto a pessoa digita na busca.
type sugestao struct{ Endereco, Titulo, Assunto string }

// sugerir lista os treinamentos que a própria tela mostra. O navegador filtra, sem novo pedido ao servidor.
func (p *Pedido) sugerir(todos []Treino) []sugestao {
	r := make([]sugestao, len(todos))
	for i, t := range todos {
		r[i] = sugestao{p.r.URL.Path + "/" + strconv.FormatInt(t.ID, 10), t.Titulo, t.Categoria(p.Idioma)}
	}
	ordenarPor(r, func(x sugestao) string { return x.Titulo })
	return r
}

// lerFiltro monta as opções só com as categorias que têm algum dos treinamentos da lista.
func (p *Pedido) lerFiltro(todos []Treino) (filtroTreinos, error) {
	f := filtroTreinos{Busca: p.q("busca"), Nivel: p.q("nivel"), Situacao: p.q("situacao"), Tema: p.qid("tema"), Detalhe: p.qid("detalhe"), Sugestoes: p.sugerir(todos)}
	usados := map[int64]bool{}
	for _, t := range todos {
		usados[t.TemaID], usados[t.Principal()] = true, true
	}
	l, err := p.temas()
	if err != nil {
		return f, err
	}
	for _, t := range l {
		if !usados[t.ID] {
			continue
		}
		if t.PaiID == nil {
			f.Temas = append(f.Temas, t)
		} else if *t.PaiID == f.Tema {
			f.Detalhes = append(f.Detalhes, t)
		}
	}
	if !slices.ContainsFunc(f.Detalhes, func(t Tema) bool { return t.ID == f.Detalhe }) {
		f.Detalhe = 0
	}
	return f, nil
}

func (f filtroTreinos) cabe(l Idioma, t Treino) bool {
	return (f.Tema == 0 || t.Principal() == f.Tema) && (f.Detalhe == 0 || t.TemaID == f.Detalhe) && (f.Nivel == "" || t.Nivel == f.Nivel) &&
		(f.Busca == "" || strings.Contains(simples(t.Titulo+" "+t.Categoria(l)), simples(f.Busca)))
}

// Caso é a situação de uma pessoa em um treinamento.
type Caso struct {
	regras.Situacao
	TreinoID int64
	PessoaID int64
	Nome     string
	AreaID   *int64
	Area     *string
	Ultima   *time.Time // última conclusão válida
	UltimaID int64
	Origem   string
	Admissao time.Time
	Avisos   []string // e-mails que cabem hoje
}

// casos calcula a situação de quem está no público. Zero em treino ou pessoa significa todos.
func (s *Servidor) casos(ctx context.Context, c Consultor, treino, pessoa int64, hoje time.Time, inativos bool) ([]Caso, error) {
	type linha struct {
		TreinoID, PessoaID int64
		Nome               string
		AreaID             *int64
		Area               *string
		Nivel              string
		Prazo, Validade    int
		Data, Admissao     time.Time
		Dia                *time.Time
		UltimaID           *int64
		Origem             *string
	}
	l, err := lista[linha](ctx, c, `SELECT b.treino_id, b.pessoa_id, p.nome, p.area_id, a.nome AS area, t.nivel, t.prazo, coalesce(u.validade, t.validade) AS validade, t.data,
		coalesce(p.admissao, (p.criada_em AT TIME ZONE 'America/Sao_Paulo')::date) AS admissao, u.dia, u.id AS ultima_id, u.origem
		FROM publico b JOIN treinos t ON t.id=b.treino_id JOIN pessoas p ON p.id=b.pessoa_id LEFT JOIN areas a ON a.id=p.area_id
		LEFT JOIN LATERAL (SELECT id, dia, origem, validade FROM conclusoes c WHERE c.treino_id=t.id AND c.pessoa_id=p.id AND c.valida AND c.excluida_em IS NULL ORDER BY dia DESC, id DESC LIMIT 1) u ON true
		WHERE ($1::bigint=0 OR t.id=$1) AND ($2::bigint=0 OR p.id=$2) AND (t.ativo OR $3) ORDER BY simples(p.nome), p.id`, treino, pessoa, inativos)
	if err != nil {
		return nil, err
	}
	cfg, err := um[struct{ JanelaRenovacao, AvisosPrazo int }](ctx, c, `SELECT janela_renovacao, avisos_prazo FROM configuracao`)
	if err != nil {
		return nil, err
	}
	r := make([]Caso, len(l))
	for i, x := range l {
		r[i] = Caso{TreinoID: x.TreinoID, PessoaID: x.PessoaID, Nome: x.Nome, AreaID: x.AreaID, Area: x.Area, Admissao: x.Admissao, Ultima: x.Dia, UltimaID: deref(x.UltimaID),
			Situacao: regras.Situar(regras.Caso{Nivel: x.Nivel, Prazo: x.Prazo, Validade: x.Validade, Turma: x.Data, Admissao: x.Admissao, Ultima: x.Dia, Janela: cfg.JanelaRenovacao}, hoje)}
		r[i].Avisos = r[i].Situacao.Avisos(x.Nivel, x.Prazo, cfg.AvisosPrazo, hoje)
		if x.Origem != nil {
			r[i].Origem = *x.Origem
		}
	}
	return r, nil
}

// Meu junta o treinamento com a situação da própria pessoa.
type Meu struct {
	Treino
	Caso
}

// meusCasos devolve só a situação de quem está logado. A root não é colaboradora e não tem nenhuma.
func (p *Pedido) meusCasos(c Consultor, treino int64) ([]Caso, error) {
	if p.conta.PessoaID == 0 {
		return nil, nil // zero, em casos, quer dizer todas as pessoas
	}
	return p.s.casos(p.ctx, c, treino, p.conta.PessoaID, p.Hoje, false)
}

// meusTreinos lista o que a pessoa vê, com o mais urgente primeiro.
func (p *Pedido) meusTreinos() ([]Meu, error) {
	cs, err := p.meusCasos(p.s.Banco, 0)
	if err != nil {
		return nil, err
	}
	ids, por := make([]int64, len(cs)), map[int64]Caso{}
	for i, c := range cs {
		ids[i], por[c.TreinoID] = c.TreinoID, c
	}
	ts, err := lista[Treino](p.ctx, p.s.Banco, sqlTreinos+` WHERE t.id = ANY($1) ORDER BY simples(t.titulo)`, ids)
	if err != nil {
		return nil, err
	}
	r := make([]Meu, len(ts))
	for i, t := range ts {
		r[i] = Meu{t, por[t.ID]}
	}
	peso := map[string]int{"obrigatorio": 0, "recomendado": 1, "opcional": 2}
	sort.SliceStable(r, func(i, j int) bool {
		a, b := r[i], r[j]
		if a.Falta() != b.Falta() {
			return a.Falta()
		}
		if a.Vence != nil && b.Vence != nil {
			return a.Vence.Before(*b.Vence)
		}
		return peso[a.Nivel] < peso[b.Nivel]
	})
	return r, nil
}
