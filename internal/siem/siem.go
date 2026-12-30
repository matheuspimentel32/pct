// Package siem monta e entrega registros de auditoria a um SIEM. Só biblioteca padrão.
//
// Formatos: LEEF 2.0 (IBM QRadar), CEF (Microsoft Sentinel e outros), JSON do Splunk e JSON por linha (Google SecOps e outros).
// Transportes: syslog sobre TLS e HTTPS.
package siem

import (
	"encoding/json"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

const produto, versaoProduto = "PCT", "1.0"

// Evento é um registro de auditoria.
type Evento struct {
	ID                                                                int64
	Quando                                                            time.Time
	Acao, Descricao, Alvo, Detalhe, Resultado, Usuario, IP, Navegador string
	Rota, Pedido                                                      string
	Gravidade                                                         int // de 1 a 10

	// lugar e hash do registro na trilha: a cópia no SIEM permite achar o que alguém mudou no banco
	Posicao int64
	Hash    string
}

// umaLinha troca quebra de linha e outros controles por espaço: um registro nunca vira dois.
func umaLinha(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || r == 0x85 || r == 0x2028 || r == 0x2029 {
			return ' '
		}
		return r
	}, s)
}

type par struct{ chave, valor string }

// numero deixa vazio o que não existe, para o campo não sair.
func numero(n int64) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprint(n)
}

func juntar(l []par, separador string, limpar func(string) string) string {
	var b strings.Builder
	for _, x := range l {
		if x.valor == "" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString(separador)
		}
		b.WriteString(x.chave + "=" + limpar(umaLinha(x.valor)))
	}
	return b.String()
}

// leef usa ^ entre os atributos, declarado no cabeçalho como a versão 2.0 permite.
func (e Evento) leef() string {
	cab := func(s string) string { return strings.ReplaceAll(umaLinha(s), "|", "/") }
	return fmt.Sprintf("LEEF:2.0|%s|%s|%s|%s|^|", produto, produto, versaoProduto, cab(e.Acao)) + juntar([]par{
		{"devTime", e.Quando.UTC().Format("2006-01-02T15:04:05.000-0700")}, {"devTimeFormat", "yyyy-MM-dd'T'HH:mm:ss.SSSZ"},
		{"cat", strings.SplitN(e.Acao, ".", 2)[0]}, {"sev", fmt.Sprint(e.Gravidade)}, {"usrName", e.Usuario}, {"src", e.IP},
		{"outcome", e.Resultado}, {"description", e.Descricao}, {"target", e.Alvo}, {"detail", e.Detalhe}, {"route", e.Rota},
		{"userAgent", e.Navegador}, {"requestId", e.Pedido}, {"eventNumber", fmt.Sprint(e.ID)},
		{"chainPosition", numero(e.Posicao)}, {"chainHash", e.Hash},
	}, "^", func(s string) string { return strings.ReplaceAll(s, "^", " ") })
}

func (e Evento) cef() string {
	cab := strings.NewReplacer(`\`, `\\`, `|`, `\|`)
	origem := []par{{"src", e.IP}}
	if ip, err := netip.ParseAddr(e.IP); err == nil && ip.Is6() && !ip.Is4In6() {
		origem = []par{{"c6a2", e.IP}, {"c6a2Label", "Source IPv6 Address"}}
	}
	l := append([]par{{"rt", fmt.Sprint(e.Quando.UnixMilli())}, {"externalId", fmt.Sprint(e.ID)}, {"suser", e.Usuario}}, origem...)
	l = append(l, par{"act", e.Acao}, par{"outcome", e.Resultado}, par{"request", e.Rota}, par{"requestClientApplication", e.Navegador}, par{"msg", e.Detalhe})
	for i, x := range []par{{"target", e.Alvo}, {"requestId", e.Pedido}, {"chainHash", e.Hash}} {
		if x.valor != "" {
			l = append(l, par{fmt.Sprintf("cs%dLabel", i+1), x.chave}, par{fmt.Sprintf("cs%d", i+1), x.valor})
		}
	}
	if e.Posicao > 0 {
		l = append(l, par{"cn1Label", "chainPosition"}, par{"cn1", numero(e.Posicao)})
	}
	return fmt.Sprintf("CEF:0|%s|%s|%s|%s|%s|%d|", produto, produto, versaoProduto, cab.Replace(umaLinha(e.Acao)), cab.Replace(umaLinha(e.Descricao)), e.Gravidade) +
		juntar(l, " ", strings.NewReplacer(`\`, `\\`, `=`, `\=`).Replace)
}

func (e Evento) campos() map[string]any {
	m := map[string]any{"time": e.Quando.UTC().Format("2006-01-02T15:04:05.000Z"), "product": produto, "id": e.ID, "action": e.Acao, "severity": e.Gravidade, "outcome": e.Resultado}
	for _, x := range []par{{"description", e.Descricao}, {"user", e.Usuario}, {"src_ip", e.IP}, {"user_agent", e.Navegador}, {"target", e.Alvo}, {"detail", e.Detalhe}, {"route", e.Rota}, {"request_id", e.Pedido}, {"chain_hash", e.Hash}} {
		if x.valor != "" {
			m[x.chave] = x.valor
		}
	}
	if e.Posicao > 0 {
		m["chain_position"] = e.Posicao
	}
	return m
}

func emJSON(v any) string {
	var b strings.Builder
	e := json.NewEncoder(&b) // escapa quebra de linha
	e.SetEscapeHTML(false)
	if e.Encode(v) != nil {
		return "{}" // só há texto e número: não acontece
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Texto monta o registro no formato pedido, sempre em uma linha.
func (e Evento) Texto(formato, origem string) string {
	switch formato {
	case "leef":
		return e.leef()
	case "cef":
		return e.cef()
	case "splunk":
		return emJSON(map[string]any{"time": json.Number(fmt.Sprintf("%d.%03d", e.Quando.Unix(), e.Quando.Nanosecond()/1e6)), "host": origem, "source": "pct", "sourcetype": "pct:audit", "event": e.campos()})
	}
	return emJSON(e.campos())
}

// syslog acrescenta o cabeçalho da RFC 5424. A prioridade usa a categoria 13, de auditoria.
func (e Evento) syslog(formato, origem string) string {
	nivel := 6 // informativo
	if e.Gravidade >= 8 {
		nivel = 2 // crítico
	} else if e.Gravidade >= 5 {
		nivel = 4 // atenção
	}
	return fmt.Sprintf("<%d>1 %s %s pct - - - %s\n", 13*8+nivel, e.Quando.UTC().Format("2006-01-02T15:04:05.000Z"), origem, e.Texto(formato, origem))
}
