package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

var errNaoExiste = errors.New("não existe")

// falha é um erro que a pessoa pode entender e corrigir. Volta para a tela com a mensagem.
type falha struct {
	chave string
	args  []any
	volta string // endereço da tela; vazio usa a própria rota
}

func (f *falha) Error() string { return f.chave }

func recusar(chave string, args ...any) error { return &falha{chave: chave, args: args} }

// Pedido junta o que uma rota precisa.
type Pedido struct {
	Idioma
	s            *Servidor
	w            http.ResponseWriter
	r            *http.Request
	ctx          context.Context
	conta        *Conta
	form         url.Values
	Agora        time.Time
	numeroPedido string    // liga os registros da auditoria feitos no mesmo pedido
	Hoje         time.Time // dia de hoje no fuso do sistema, à meia-noite UTC como as datas do banco
	tardio       bool      // algum ponto deste pedido caiu num ciclo já fechado
	semPontos    bool      // algo foi gravado sem pontos, porque a pessoa não participa
}

func diaDe(t time.Time) time.Time {
	a, m, d := t.In(fuso).Date()
	return time.Date(a, m, d, 0, 0, 0, 0, time.UTC)
}

// Tela é o que os modelos HTML recebem.
type Tela struct {
	*Pedido
	Titulo  string
	Caminho string
	Aviso   string
	Falha   string
	Marca   Marca
	Menu    Menu
	D       any
}

// Csrf é o campo escondido de todo formulário.
func (t *Tela) Csrf() string {
	if t.conta == nil {
		return ""
	}
	return t.conta.csrf
}

// Conta devolve quem está usando, ou nil. Quem ainda não provou o segundo fator aparece como quem está de fora.
func (t *Tela) Conta() *Conta {
	if t.conta == nil || t.conta.Pendente() {
		return nil
	}
	return t.conta
}

// Pendente diz se é preciso oferecer a saída na própria tela, por falta do menu.
func (t *Tela) Pendente() bool { return t.conta != nil && t.conta.Pendente() }

// Pode diz se a conta tem a permissão.
func (p *Pedido) Pode(perm string) bool {
	return p.conta != nil && !p.conta.Pendente() && p.conta.permissoes[perm]
}

// Lista monta argumentos para um modelo auxiliar.
func (p *Pedido) Lista(v ...any) []any { return v }

// Contem diz se o valor está na lista.
func (p *Pedido) Contem(l []string, v string) bool { return slices.Contains(l, v) }

// Soma serve para numerar itens a partir de um.
func (p *Pedido) Soma(a, b int) int { return a + b }

// mostrar monta a tela inteira na memória antes de responder, para um erro não sair pela metade.
func (p *Pedido) mostrar(tela, titulo string, d any) error { return p.mostrarCom(200, tela, titulo, d) }

func (p *Pedido) mostrarCom(status int, tela, titulo string, d any) error {
	t := &Tela{Pedido: p, Titulo: titulo, Caminho: p.r.URL.Path, D: d}
	if err := p.prepararTela(t); err != nil {
		return err
	}
	var b bytes.Buffer
	if err := p.s.telas[tela].ExecuteTemplate(&b, "base", t); err != nil {
		return err
	}
	p.w.Header().Set("Content-Type", "text/html; charset=utf-8")
	p.w.WriteHeader(status)
	_, _ = b.WriteTo(p.w)
	return nil
}

// ir redireciona depois de um envio, com aviso opcional na próxima tela.
func (p *Pedido) ir(para, chave string, args ...any) error {
	if chave != "" {
		p.avisar(false, chave, args...)
	}
	http.Redirect(p.w, p.r, para, http.StatusSeeOther)
	return nil
}

type avisoGuardado struct {
	Falha  bool   `json:"f"`
	Chave  string `json:"c"`
	Args   []any  `json:"a,omitempty"`
	Tardio bool   `json:"t,omitempty"` // algum ponto caiu num ciclo já fechado
	Sem    bool   `json:"s,omitempty"` // algo ficou sem pontos, porque a pessoa não participa
}

func (p *Pedido) avisar(f bool, chave string, args ...any) {
	if p.conta == nil {
		return
	}
	b, err := json.Marshal(avisoGuardado{f, chave, args, p.tardio && !f, p.semPontos})
	if err != nil {
		return
	}
	if _, err := p.s.Banco.Exec(p.ctx, `UPDATE sessoes SET aviso=$2 WHERE id=$1`, p.conta.sessao, b); err != nil {
		p.s.Log.Error("aviso", "erro", err)
	}
}

// tx roda em transação e traduz os bloqueios do banco: decisão sobre si mesmo, ciclo já fechado e ponto para quem não participa.
func (p *Pedido) tx(f func(tx pgx.Tx) error) error {
	err := pgx.BeginFunc(p.ctx, p.s.Banco, f)
	if codigoSQL(err) == "PCT01" {
		return recusar("erro.proprio")
	}
	if codigoSQL(err) == "PCT04" {
		return recusar("pontos.nao_participa")
	}
	if codigoSQL(err) == "PCT03" {
		return recusar("ciclos.ja_fechado")
	}
	if paiExcluido(err) {
		return errNaoExiste
	}
	return err
}

// paiExcluido reconhece a gravação que perdeu a vez: o treinamento ou a campanha foi excluído enquanto ela esperava.
func paiExcluido(err error) bool {
	var e *pgconn.PgError
	return errors.As(err, &e) && e.Code == "23503" && (strings.HasSuffix(e.ConstraintName, "_treino_id_fkey") || strings.HasSuffix(e.ConstraintName, "_campanha_id_fkey"))
}

// id lê um número do caminho. Número inválido é tratado como registro inexistente.
func (p *Pedido) id(nome string) (int64, error) {
	n, err := strconv.ParseInt(p.r.PathValue(nome), 10, 64)
	if err != nil || n <= 0 {
		return 0, errNaoExiste
	}
	return n, nil
}

// texto lê um campo, sem espaços nas pontas nem caracteres de controle, com tamanho máximo.
func (p *Pedido) texto(campo string, max int, obrigatorio bool) (string, error) {
	return limparTexto(p.form.Get(campo), max, obrigatorio)
}

func limparTexto(v string, max int, obrigatorio bool) (string, error) {
	if !utf8.ValidString(v) {
		return "", recusar("erro.texto")
	}
	v = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.ReplaceAll(v, "\r\n", "\n"))
	v = strings.TrimSpace(v)
	if obrigatorio && v == "" {
		return "", recusar("erro.obrigatorio")
	}
	if utf8.RuneCountInString(v) > max {
		return "", recusar("erro.longo", max)
	}
	return v, nil
}

// numero lê um campo com faixa. A versão é um campo oculto: quando falta, o problema é o formulário, não o que a pessoa digitou.
func (p *Pedido) numero(campo string, min, max int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(p.form.Get(campo)))
	if (err != nil || n < min || n > max) && campo == "versao" {
		return 0, recusar("erro.formulario")
	}
	if err != nil || n < min || n > max {
		return 0, recusar("erro.numero", min, max)
	}
	return n, nil
}

func (p *Pedido) numeroID(campo string) (int64, error) {
	n, err := strconv.ParseInt(p.form.Get(campo), 10, 64)
	if err != nil || n <= 0 {
		return 0, recusar("erro.selecao")
	}
	return n, nil
}

func (p *Pedido) ids(campo string) ([]int64, error) {
	var l []int64
	for _, v := range p.form[campo] {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			return nil, recusar("erro.selecao")
		}
		l = append(l, n)
	}
	return l, nil
}

func (p *Pedido) data(campo string) (time.Time, error) {
	d, err := time.Parse("2006-01-02", p.form.Get(campo))
	if err != nil || d.Year() < 1950 || d.Year() > 2200 {
		return d, recusar("erro.data")
	}
	return d, nil
}

// dataPassada recusa dia futuro.
// nomeLivre recusa um nome já usado na tabela, sem diferenciar acento, maiúscula nem espaço repetido. A trava segura envios simultâneos.
func (p *Pedido) nomeLivre(tx pgx.Tx, sqlNomes, nome string) error {
	if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727007)`); err != nil {
		return err
	}
	usado, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM (`+sqlNomes+`) x(nome) WHERE regexp_replace(simples(x.nome), '\s+', ' ', 'g') = regexp_replace(simples($1), '\s+', ' ', 'g'))`, nome)
	if err == nil && usado {
		err = recusar("erro.nome_repetido")
	}
	return err
}

func (p *Pedido) dataPassada(campo string) (time.Time, error) {
	d, err := p.data(campo)
	if err == nil && d.After(p.Hoje) {
		err = recusar("erro.futuro")
	}
	return d, err
}

func (p *Pedido) escolha(campo string, opcoes ...string) (string, error) {
	v := p.form.Get(campo)
	for _, o := range opcoes {
		if v == o {
			return v, nil
		}
	}
	return "", recusar("erro.selecao")
}

func (p *Pedido) marcado(campo string) bool { return p.form.Get(campo) == "sim" }

// q lê um filtro do endereço.
func (p *Pedido) q(campo string) string {
	v, err := limparTexto(p.r.URL.Query().Get(campo), 200, false)
	if err != nil {
		return ""
	}
	return v
}

func (p *Pedido) qid(campo string) int64 {
	n, err := strconv.ParseInt(p.q(campo), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// caminhoLocal só aceita endereço dentro do sistema. Barra dupla, barra invertida e controle levariam a outro site.
func caminhoLocal(v string) string {
	if !strings.HasPrefix(v, "/") || strings.HasPrefix(v, "//") || strings.ContainsAny(v, "\\\x00\r\n\t") || len(v) > 500 {
		return "/"
	}
	for _, r := range v {
		if unicode.IsControl(r) {
			return "/"
		}
	}
	u, err := url.Parse(v)
	if err != nil || u.Host != "" || u.Scheme != "" {
		return "/"
	}
	return u.RequestURI()
}
