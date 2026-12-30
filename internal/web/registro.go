package web

import (
	"context"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"time"
)

// registro é uma linha da auditoria: quem, de onde, o que, em quê, e com que resultado.
// Senha, token, chave e identificador de sessão nunca entram aqui. O alvo leva só tipo e número.
type registro struct {
	conta                                                       *int64
	acao, alvo, detalhe, resultado, ip, navegador, rota, pedido string
}

func registrar(ctx context.Context, c Consultor, r registro) error {
	_, err := c.Exec(ctx, `INSERT INTO auditoria (conta_id, acao, alvo, detalhe, resultado, ip, navegador, rota, pedido) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9)`,
		r.conta, r.acao, r.alvo, r.detalhe, r.resultado, r.ip, r.navegador, r.rota, r.pedido)
	return err
}

// auditar registra uma ação de quem está usando o sistema.
func (p *Pedido) auditar(c Consultor, acao, alvo, resultado string, detalhe ...string) error {
	var conta *int64
	if p.conta != nil {
		conta = &p.conta.ID
	}
	return p.auditarComo(c, conta, acao, alvo, resultado, detalhe...)
}

// auditarComo serve ao login, quando a conta ainda não está na sessão.
func (p *Pedido) auditarComo(c Consultor, conta *int64, acao, alvo, resultado string, detalhe ...string) error {
	r := registro{conta: conta, acao: acao, alvo: alvo, detalhe: cortar(strings.Join(detalhe, "; "), 2000), resultado: resultado, pedido: p.numeroPedido}
	if p.r != nil {
		r.ip, r.rota = p.s.ipOrigem(p.r), cortar(p.r.Pattern, 200)
		n, _ := limparTexto(strings.ToValidUTF8(p.r.UserAgent(), ""), 10000, false)
		r.navegador = cortar(n, 300)
	}
	return registrar(p.ctx, c, r)
}

// auditar registra uma ação do próprio sistema, como o envio de um aviso.
func auditar(ctx context.Context, c Consultor, conta *int64, acao, alvo, resultado string, detalhe ...string) error {
	return registrar(ctx, c, registro{conta: conta, acao: acao, alvo: alvo, resultado: resultado, detalhe: strings.Join(detalhe, "; ")})
}

func alvo(tipo string, id int64) string { return tipo + ":" + strconv.FormatInt(id, 10) }

// mudancas junta o que mudou em uma alteração, no formato "campo: antes > depois".
type mudancas []string

func (m *mudancas) campo(nome string, antes, depois any) {
	a, d := emTexto(antes), emTexto(depois)
	if a != d {
		*m = append(*m, fmt.Sprintf("%s: %s > %s", nome, a, d))
	}
}

// longo registra só que o campo mudou, para textos grandes.
func (m *mudancas) longo(nome string, mudou bool) {
	if mudou {
		*m = append(*m, nome+" alterado")
	}
}

func (m mudancas) texto() string { return strings.Join(m, "; ") }

func emTexto(v any) string {
	if x := reflect.ValueOf(v); x.Kind() == reflect.Pointer {
		if x.IsNil() {
			return "vazio"
		}
		v = x.Elem().Interface()
	}
	switch x := v.(type) {
	case bool:
		if x {
			return "sim"
		}
		return "não"
	case time.Time:
		return x.Format("2006-01-02")
	case string:
		if x == "" {
			return "vazio"
		}
		return cortar(x, 120)
	}
	return fmt.Sprint(v)
}

// gravidade classifica o registro de 1 a 10, para o SIEM decidir quando alertar.
func gravidade(acao, resultado string) int {
	switch {
	case acao == "auditoria.verificar" && resultado != "ok":
		return 10
	case acao == "arquivo.bloquear", acao == "arquivo.retirar":
		return 9
	case acao == "antivirus.conferir" && resultado != "ok":
		return 8
	case strings.HasPrefix(acao, "root."), acao == "login.root" && resultado == "ok":
		return 9
	case acao == "sso.ativar", acao == "siem.salvar", strings.HasPrefix(acao, "senha."), strings.HasPrefix(acao, "usuario."), acao == "sessao.salvar":
		return 8
	case strings.HasPrefix(acao, "fator.") && acao != "fator.conferir":
		return 8
	case acao == "acesso.csrf":
		return 7
	case resultado == "negado":
		return 6
	case (strings.HasPrefix(acao, "login.") || acao == "fator.conferir") && resultado != "ok":
		return 6
	case resultado == "falha", strings.HasPrefix(acao, "sso."), acao == "pessoa.alterar", acao == "relatorio.exportar", acao == "evidencias.gerar", strings.HasPrefix(acao, "ciclo.") && acao != "ciclo.salvar", acao == "sistema.parar":
		return 5
	}
	return 3
}
