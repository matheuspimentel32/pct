package web

import (
	"crypto/rand"
	"errors"
	"net/http"
	"net/url"
	"strings"

	"pct/internal/seguranca"
)

// Permissões especiais das rotas. As demais são códigos da tabela permissoes.
const (
	publica = "publica" // sem login
	logada  = "logada"  // qualquer conta com sessão
)

// Rota liga um endereço à permissão exigida. O teste de acesso percorre esta lista.
type Rota struct {
	Metodo  string
	Caminho string
	Perm    string
	fn      func(*Pedido) error
	pessoal bool // só faz sentido para um colaborador: a root não tem treinamentos nem pontos próprios
	envio   bool // recebe arquivo: o corpo é lido pela própria rota, e o CSRF também é conferido por ela
}

const limiteCorpo = 1 << 20

func (s *Servidor) montarRotas() http.Handler {
	m := http.NewServeMux()
	m.HandleFunc("GET /saude", s.saude)
	m.HandleFunc("GET /estatico/{nome}", s.servirEstatico)
	m.HandleFunc("GET /favicon.ico", s.servirEstatico)
	for _, r := range Rotas() {
		m.HandleFunc(r.Metodo+" "+r.Caminho, s.atender(r))
	}
	m.HandleFunc("/", s.atender(Rota{Perm: publica, fn: func(*Pedido) error { return errNaoExiste }}))
	return s.proteger(m)
}

// atender aplica sessão, permissão e CSRF antes de chamar a rota.
func (s *Servidor) atender(rota Rota) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		agora := s.Agora()
		p := &Pedido{Idioma: idiomaDoPedido(r), s: s, w: w, r: r, ctx: r.Context(), Agora: agora, Hoje: diaDe(agora), numeroPedido: strings.ToLower(rand.Text()[:16])}
		conta, err := p.lerSessao()
		if err != nil {
			p.erro(err)
			return
		}
		p.conta = conta
		if rota.Perm != publica {
			if conta == nil {
				if r.Method == http.MethodGet {
					para := "/entrar"
					if r.URL.Path != "/" {
						para += "?volta=" + url.QueryEscape(caminhoLocal(r.URL.RequestURI()))
					}
					http.Redirect(w, r, para, http.StatusSeeOther)
				} else {
					p.erroSimples(http.StatusUnauthorized, "erro.sessao")
				}
				return
			}
			// falta o código, a senha é provisória ou falta cadastrar o segundo fator: só dá para resolver isso ou sair
			if f := conta.falta(); f != "" && r.URL.Path != f && r.URL.Path != "/sair" {
				http.Redirect(w, r, f, http.StatusSeeOther)
				return
			}
			if rota.Perm != logada && !p.Pode(rota.Perm) {
				_ = p.auditar(s.Banco, "acesso.negado", rota.Metodo+" "+rota.Caminho, "negado")
				p.erro(errNaoExiste)
				return
			}
		}
		if r.Method == http.MethodPost && !rota.envio {
			r.Body = http.MaxBytesReader(w, r.Body, limiteCorpo)
			if err := r.ParseForm(); err != nil {
				p.erroSimples(http.StatusBadRequest, "erro.formulario")
				return
			}
			p.form = r.PostForm
			if rota.Perm != publica && !seguranca.Igual(conta.csrf, p.form.Get("csrf")) {
				_ = p.auditar(s.Banco, "acesso.csrf", rota.Metodo+" "+rota.Caminho, "negado")
				p.erroSimples(http.StatusForbidden, "erro.formulario")
				return
			}
		}
		if rota.pessoal && conta.PessoaID == 0 {
			p.erro(voltaPara(recusar("erro.sem_pessoa"), "/gestao"))
			return
		}
		if err := rota.fn(p); err != nil {
			p.erro(err)
		}
	}
}

// erro responde sem detalhe interno. O detalhe vai só para o log.
func (p *Pedido) erro(err error) {
	var f *falha
	switch {
	case errors.Is(err, errNaoExiste):
		p.erroSimples(http.StatusNotFound, "erro.nao_existe")
	case errors.Is(err, errCSRF):
		_ = p.auditar(p.s.Banco, "acesso.csrf", p.r.Pattern, "negado")
		p.erroSimples(http.StatusForbidden, "erro.formulario")
	case errors.As(err, &f):
		if p.conta == nil || p.r.Method != http.MethodPost {
			p.erroSimples(http.StatusUnprocessableEntity, f.chave, f.args...)
			return
		}
		p.avisar(true, f.chave, f.args...)
		volta := f.volta
		if volta == "" {
			volta = p.r.URL.Path
		}
		http.Redirect(p.w, p.r, volta, http.StatusSeeOther)
	default:
		p.s.Log.Error("falha", "rota", p.r.Pattern, "erro", strings.ReplaceAll(err.Error(), "\n", " "))
		p.erroSimples(http.StatusInternalServerError, "erro.interno")
	}
}

func (p *Pedido) erroSimples(status int, chave string, args ...any) {
	if err := p.mostrarCom(status, "erro", p.T("erro.titulo"), p.T(chave, args...)); err != nil {
		p.s.Log.Error("tela de erro", "erro", err)
		http.Error(p.w, p.T("erro.interno"), status) // banco fora do ar, por exemplo
	}
}

// voltaPara indica a tela para onde uma falha de envio deve voltar.
func voltaPara(err error, endereco string) error {
	var f *falha
	if errors.As(err, &f) && f.volta == "" {
		f.volta = endereco
	}
	return err
}
