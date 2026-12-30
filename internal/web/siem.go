package web

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/siem"
)

type configSIEM struct {
	Ativo       bool
	Transporte  string
	Formato     string
	Host        string
	Porta       int
	URL         string
	Cabecalho1  string
	Cabecalho2  string
	Segredo     []byte
	Certificado string
	EnviadoEm   *time.Time
	FalhouEm    *time.Time
	Falha       string
	Versao      int
}

const sqlSIEM = `SELECT ativo, transporte, formato, host, porta, url, cabecalho1, cabecalho2, segredo, certificado, enviado_em, falhou_em, falha, versao FROM siem`

// valores abre os dois cabeçalhos cifrados.
func (s *Servidor) valoresSIEM(c configSIEM) (v [2]string, err error) {
	if len(c.Segredo) == 0 {
		return v, nil
	}
	t, err := s.Cofre.Abrir(c.Segredo, "siem")
	if err != nil {
		return v, err
	}
	return v, json.Unmarshal([]byte(t), &v)
}

func (s *Servidor) destinoSIEM(c configSIEM) (siem.Destino, error) {
	v, err := s.valoresSIEM(c)
	d := siem.Destino{Transporte: c.Transporte, Formato: c.Formato, Host: c.Host, Porta: c.Porta, URL: c.URL, CA: c.Certificado, Origem: s.origem.Hostname(), Local: s.Simulado}
	for i, n := range []string{c.Cabecalho1, c.Cabecalho2} {
		if n != "" {
			d.Cabecalhos = append(d.Cabecalhos, siem.Cabecalho{Nome: n, Valor: v[i]})
		}
	}
	return d, err
}

func (p *Pedido) telaSIEM() error {
	c, err := um[configSIEM](p.ctx, p.s.Banco, sqlSIEM)
	if err != nil {
		return err
	}
	v, err := p.s.valoresSIEM(c)
	if err != nil {
		return err
	}
	fila, err := valor[int](p.ctx, p.s.Banco, `SELECT count(*) FROM siem_fila`)
	if err != nil {
		return err
	}
	motivo := ""
	if c.Falha != "" {
		motivo = p.falhaSIEM(c.Falha)
	}
	return p.mostrar("siem", p.T("siem.titulo"), map[string]any{"C": c, "Fila": fila, "Motivo": motivo, "Pronto": c.Host+c.URL != "", "Guardados": [2]bool{v[0] != "", v[1] != ""},
		"Origem": p.s.origem.Hostname()})
}

// falhaSIEM traduz o motivo guardado. O detalhe técnico fica só no log.
func (p *Pedido) falhaSIEM(f string) string {
	if c, ok := strings.CutPrefix(f, "resposta:"); ok {
		return p.T("siem.falha_resposta", c)
	}
	return p.T("siem.falha_" + f)
}

func motivoSIEM(err error) string {
	var r siem.ErrResposta
	switch {
	case errors.As(err, &r):
		return r.Error()
	case errors.Is(err, siem.ErrCertificado):
		return "certificado"
	case errors.Is(err, siem.ErrEndereco):
		return "endereco"
	}
	return "conexao"
}

var nomeHost = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
var nomeCabecalho = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9-]{0,63}$`)

// cabeçalhos que mudariam o próprio pedido
var cabecalhoReservado = regexp.MustCompile(`(?i)^(host|content-.*|transfer-encoding|connection|te|trailer|upgrade|user-agent)$`)

func (p *Pedido) lerFormSIEM() (c configSIEM, valores [2]string, err error) {
	c.Ativo = p.marcado("ativo")
	if c.Transporte, err = p.escolha("transporte", "syslog", "https"); err != nil {
		return
	}
	if c.Formato, err = p.escolha("formato", "leef", "cef", "splunk", "json"); err != nil {
		return
	}
	if c.Certificado, err = p.texto("certificado", 20000, false); err != nil {
		return
	}
	if _, e := siem.Autoridades(c.Certificado); e != nil {
		return c, valores, recusar("siem.certificado_invalido")
	}
	if c.Porta, err = p.numero("porta", 1, 65535); err != nil {
		return
	}
	if c.Host, err = p.texto("host", 253, false); err != nil {
		return
	}
	if c.URL, err = p.texto("url", 1000, false); err != nil {
		return
	}
	if _, e := netip.ParseAddr(c.Host); c.Host != "" && e != nil && !nomeHost.MatchString(c.Host) {
		return c, valores, recusar("siem.host_invalido")
	}
	if u, e := url.Parse(c.URL); c.URL != "" && (e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil) {
		return c, valores, recusar("siem.url_invalida")
	}
	if (c.Transporte == "syslog" && c.Host == "") || (c.Transporte == "https" && c.URL == "") {
		return c, valores, recusar("siem.sem_destino")
	}
	for i, n := range []*string{&c.Cabecalho1, &c.Cabecalho2} {
		k := strconv.Itoa(i + 1)
		if *n, err = p.texto("cabecalho"+k, 64, false); err != nil {
			return
		}
		if valores[i], err = p.texto("valor"+k, 2000, false); err != nil {
			return
		}
		if (*n != "" && (!nomeCabecalho.MatchString(*n) || cabecalhoReservado.MatchString(*n))) || (*n == "" && valores[i] != "") || strings.ContainsAny(valores[i], "\n\t") {
			return c, valores, recusar("siem.cabecalho_invalido")
		}
	}
	return
}

// salvarSIEM guarda o destino. O valor de um cabeçalho em branco mantém o atual, mas só para o mesmo endereço:
// assim ninguém descobre a chave apontando o envio para outro servidor.
func (p *Pedido) salvarSIEM() error {
	c, valores, err := p.lerFormSIEM()
	if err != nil {
		return err
	}
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return err
	}
	var antes configSIEM
	var m mudancas
	err = p.tx(func(tx pgx.Tx) error {
		var err error
		if antes, err = um[configSIEM](p.ctx, tx, sqlSIEM+` FOR UPDATE`); err != nil {
			return err
		}
		if antes.Versao != versao {
			return recusar("erro.versao")
		}
		guardados, err := p.s.valoresSIEM(antes)
		if err != nil {
			return err
		}
		nomesAntes := [2]string{antes.Cabecalho1, antes.Cabecalho2}
		for i, n := range []string{c.Cabecalho1, c.Cabecalho2} {
			if n == "" || valores[i] != "" {
				m.longo("chave "+strconv.Itoa(i+1), valores[i] != guardados[i])
				continue
			}
			if guardados[i] == "" || nomesAntes[i] != n || antes.URL != c.URL {
				return recusar("siem.falta_chave")
			}
			valores[i] = guardados[i]
		}
		b, err := json.Marshal(valores)
		if err != nil {
			return err
		}
		m.campo("ativo", antes.Ativo, c.Ativo)
		m.campo("envio", antes.Transporte, c.Transporte)
		m.campo("formato", antes.Formato, c.Formato)
		m.campo("servidor", antes.Host, c.Host)
		m.campo("porta", antes.Porta, c.Porta)
		m.longo("endereço", antes.URL != c.URL) // o endereço pode levar uma chave
		m.longo("certificado", antes.Certificado != c.Certificado)
		// o registro entra antes da mudança: quem desliga o envio ainda deixa este aviso na fila
		if antes.Ativo && !c.Ativo {
			if err := p.auditar(tx, "siem.salvar", "", "ok", m.texto()); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(p.ctx, `UPDATE siem SET ativo=$1, transporte=$2, formato=$3, host=$4, porta=$5, url=$6, cabecalho1=$7, cabecalho2=$8, segredo=$9, certificado=$10, falhou_em=NULL, falha='', versao=versao+1`,
			c.Ativo, c.Transporte, c.Formato, c.Host, c.Porta, c.URL, c.Cabecalho1, c.Cabecalho2, p.s.Cofre.Fechar(string(b), "siem"), c.Certificado); err != nil {
			return err
		}
		if antes.Ativo && !c.Ativo {
			return nil
		}
		return p.auditar(tx, "siem.salvar", "", "ok", m.texto())
	})
	if err != nil {
		return err
	}
	// o destino antigo também fica sabendo que o envio mudou de lugar
	if antes.Ativo && (antes.Transporte != c.Transporte || antes.Host != c.Host || antes.Porta != c.Porta || antes.URL != c.URL) {
		if d, err := p.s.destinoSIEM(antes); err == nil {
			if err := d.Enviar(p.ctx, []siem.Evento{p.eventoAvulso("siem.salvar", m.texto())}); err != nil {
				p.s.Log.Warn("aviso ao SIEM anterior", "erro", err)
			}
		}
	}
	return p.ir("/gestao/siem", "geral.salvo")
}

func (p *Pedido) eventoAvulso(acao, detalhe string) siem.Evento {
	return siem.Evento{Quando: p.Agora, Acao: acao, Descricao: Idioma(ptBR).Acao(acao), Detalhe: detalhe, Resultado: "ok", Usuario: p.conta.Rotulo, IP: p.s.ipOrigem(p.r),
		Rota: p.r.Pattern, Pedido: p.numeroPedido, Gravidade: gravidade(acao, "ok")}
}

// testarSIEM manda um registro de teste na hora, com a configuração salva.
func (p *Pedido) testarSIEM() error {
	c, err := um[configSIEM](p.ctx, p.s.Banco, sqlSIEM)
	if err != nil {
		return err
	}
	if c.Host+c.URL == "" {
		return voltaPara(recusar("siem.sem_destino"), "/gestao/siem")
	}
	d, err := p.s.destinoSIEM(c)
	if err != nil {
		return err
	}
	if err := d.Enviar(p.ctx, []siem.Evento{p.eventoAvulso("siem.testar", "")}); err != nil {
		p.s.Log.Warn("teste do SIEM", "erro", err)
		m := motivoSIEM(err)
		if err := p.auditar(p.s.Banco, "siem.testar", "", "falha", m); err != nil {
			return err
		}
		if cod, ok := strings.CutPrefix(m, "resposta:"); ok {
			return voltaPara(recusar("siem.falha_resposta", cod), "/gestao/siem")
		}
		return voltaPara(recusar("siem.falha_"+m), "/gestao/siem")
	}
	if err := p.auditar(p.s.Banco, "siem.testar", "", "ok"); err != nil {
		return err
	}
	return p.ir("/gestao/siem", "siem.testado")
}

const (
	loteSIEM   = 200
	esperaSIEM = time.Minute // depois de uma falha
)

// enviarSIEM entrega a fila em ordem. Um registro só sai dela depois de aceito; se o sistema cair no meio, ele é enviado de novo.
func (s *Servidor) enviarSIEM(ctx context.Context) error {
	for {
		n := 0
		var falhou error
		err := pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
			sou, err := valor[bool](ctx, tx, `SELECT pg_try_advisory_xact_lock(727006)`)
			if err != nil || !sou {
				return err
			}
			c, err := um[configSIEM](ctx, tx, sqlSIEM)
			if err != nil || c.Host+c.URL == "" || (c.FalhouEm != nil && s.Agora().Sub(*c.FalhouEm) < esperaSIEM) {
				return err
			}
			l, err := lista[registroLido](ctx, tx, sqlAuditoria+` JOIN siem_fila f ON f.auditoria_id=a.id ORDER BY a.id LIMIT $1`, loteSIEM)
			if err != nil || len(l) == 0 {
				return err
			}
			alvos, err := nomesDosAlvos(ctx, tx, Idioma(ptBR), l)
			if err != nil {
				return err
			}
			d, err := s.destinoSIEM(c)
			if err != nil {
				return err
			}
			es, ids := make([]siem.Evento, len(l)), make([]int64, len(l))
			for i, r := range l {
				ids[i] = r.ID
				es[i] = siem.Evento{ID: r.ID, Quando: r.Quando, Acao: r.Acao, Descricao: Idioma(ptBR).Acao(r.Acao), Alvo: alvos[r.ID], Detalhe: r.Detalhe, Resultado: r.Resultado,
					IP: r.IP, Navegador: r.Navegador, Rota: r.Rota, Pedido: r.Pedido, Gravidade: r.Gravidade(), Posicao: r.Posicao, Hash: hex.EncodeToString(r.Hash)}
				if r.Usuario != nil {
					es[i].Usuario = *r.Usuario
				}
			}
			if falhou = d.Enviar(ctx, es); falhou != nil {
				_, err := tx.Exec(ctx, `UPDATE siem SET falhou_em=$1, falha=$2`, s.Agora(), motivoSIEM(falhou))
				return err
			}
			n = len(l)
			if _, err := tx.Exec(ctx, `DELETE FROM siem_fila WHERE auditoria_id = ANY($1)`, ids); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE siem SET enviado_em=$1, falhou_em=NULL, falha=''`, s.Agora())
			return err
		})
		if err = errors.Join(err, falhou); err != nil || n < loteSIEM {
			return err
		}
	}
}
