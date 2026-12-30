package web

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

// Marca é a identidade visual da empresa, quando configurada.
type Marca struct {
	Nome    string
	TemLogo bool
	Sozinha bool
	Versao  int64
}

// ItemMenu é uma linha do menu ou da tela de configurações.
type ItemMenu struct {
	Endereco, Chave, Perm string
}

// GrupoMenu junta itens com um título.
type GrupoMenu struct {
	Chave string
	Itens []ItemMenu
}

// Menu é a navegação já filtrada pelas permissões.
type Menu struct {
	Gestao        bool // mostra o menu de configurações
	Grupos        []GrupoMenu
	Obrigatorios  int
	Atrasados     int
	Recomendados  int
	Champions     []ItemMenu
	ChampionsOpen bool
}

var gruposGestao = []GrupoMenu{
	{"treinos", []ItemMenu{
		{"/gestao/treinos", "catalogo", "conteudo.gerir"},
		{"/gestao/temas", "temas", "conteudo.gerir"},
		{"/gestao/declaracao", "declaracao", "conteudo.gerir"},
	}},
	{"pessoas", []ItemMenu{
		{"/pessoas", "pessoas", "pessoas.gerir"},
		{"/areas", "areas", "pessoas.gerir"},
	}},
	{"champions", []ItemMenu{
		{"/gestao/participantes", "participantes", "champions.gerir"},
		{"/gestao/acoes", "acoes", "champions.gerir"},
		{"/gestao/phishing", "campanhas", "champions.gerir"},
		{"/gestao/ciclos", "ciclos", "champions.gerir"},
	}},
	{"acesso", []ItemMenu{
		{"/gestao/sso", "sso", "acesso.gerir"},
		{"/gestao/perfis", "perfis", "acesso.gerir"},
		{"/gestao/sessao", "sessao", "acesso.gerir"},
	}},
	{"sistema", []ItemMenu{
		{"/gestao/avisos", "avisos", "sistema.gerir"},
		{"/gestao/aparencia", "aparencia", "sistema.gerir"},
		{"/auditoria", "auditoria", "auditoria.ver"},
		{"/gestao/siem", "siem", "sistema.gerir"},
		{"/gestao/antivirus", "antivirus", "sistema.gerir"},
	}},
}

var menuChampions = []ItemMenu{{"/reportes", "reportes", "participar"}, {"/ranking", "ranking", "participar"}, {"/pontos", "pontos", "participar"}, {"/contestacoes", "contestacoes", "participar"}}

// TemInicio diz se a tela inicial mostra algo: o que é da pessoa ou o painel.
func (p *Pedido) TemInicio() bool {
	return (p.Pode("participar") && p.conta.PessoaID != 0) || p.podeVerPainel()
}

func (p *Pedido) gruposDaGestao() []GrupoMenu {
	var l []GrupoMenu
	for _, g := range gruposGestao {
		x := GrupoMenu{Chave: g.Chave}
		for _, i := range g.Itens {
			if p.Pode(i.Perm) {
				x.Itens = append(x.Itens, i)
			}
		}
		if len(x.Itens) > 0 {
			l = append(l, x)
		}
	}
	return l
}

// Ativo marca o item do menu correspondente à tela atual.
func (t *Tela) Ativo(endereco string) bool {
	c := t.Caminho
	if strings.HasPrefix(c, "/gestao/pessoas/") { // a pontuação de um colaborador fica em Colaboradores
		c = "/pessoas"
	}
	if strings.HasPrefix(c, "/painel/") { // as listas do painel abrem da tela inicial
		c = "/"
	}
	if endereco == "/" || endereco == "/gestao" {
		return c == endereco
	}
	return c == endereco || strings.HasPrefix(c, endereco+"/")
}

// Volta é o endereço usado pelo botão de idioma.
func (t *Tela) Volta() string {
	if t.r.Method != "GET" {
		return "/"
	}
	return t.r.URL.RequestURI()
}

func (p *Pedido) prepararTela(t *Tela) error {
	var err error
	if t.Marca, err = p.s.marca(p.ctx); err != nil {
		return err
	}
	if p.conta == nil {
		return nil
	}
	var b []byte
	err = p.s.Banco.QueryRow(p.ctx, `WITH a AS (SELECT id, aviso FROM sessoes WHERE id=$1 AND aviso IS NOT NULL)
		UPDATE sessoes s SET aviso=NULL FROM a WHERE s.id=a.id RETURNING a.aviso`, p.conta.sessao).Scan(&b)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if len(b) > 0 {
		var a avisoGuardado
		if json.Unmarshal(b, &a) == nil {
			if a.Falha {
				t.Falha = p.T(a.Chave, a.Args...)
			} else {
				t.Aviso = p.T(a.Chave, a.Args...)
				if a.Tardio {
					t.Aviso += " " + p.T("pontos.tardio_aviso")
				}
			}
			if a.Sem && a.Falha {
				t.Falha += " " + p.T("pontos.sem_pontos")
			} else if a.Sem {
				t.Aviso += " " + p.T("pontos.sem_pontos")
			}
		}
	}
	c := t.Caminho
	t.Menu.Grupos = p.gruposDaGestao()
	t.Menu.Gestao = len(t.Menu.Grupos) > 0 && (strings.HasPrefix(c, "/gestao") || strings.HasPrefix(c, "/pessoas") || strings.HasPrefix(c, "/areas") || c == "/auditoria" || c == "/senha" || c == caminhoSegundoFator)
	if p.Pode("participar") && !t.Menu.Gestao {
		t.Menu.Champions = slices.Clone(menuChampions)
		if p.conta.PessoaID == 0 {
			t.Menu.Champions = slices.DeleteFunc(t.Menu.Champions, func(i ItemMenu) bool { return i.Endereco == "/pontos" })
		}
		t.Menu.ChampionsOpen = slices.ContainsFunc(menuChampions, func(i ItemMenu) bool { return t.Ativo(i.Endereco) })
		cs, err := p.meusCasos(p.s.Banco, 0)
		if err != nil {
			return err
		}
		for _, x := range cs {
			switch {
			case !x.Falta():
			case x.Vence != nil:
				t.Menu.Obrigatorios++
				if x.Estado == "atrasado" {
					t.Menu.Atrasados++
				}
			default:
				t.Menu.Recomendados++
			}
		}
	}
	return nil
}

func (p *Pedido) telaGestao() error {
	g := p.gruposDaGestao()
	if len(g) == 0 {
		return errNaoExiste
	}
	return p.mostrar("gestao", p.T("gestao.titulo"), g)
}
