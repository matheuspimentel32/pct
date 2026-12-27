package siem

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Cabecalho é um par enviado em cada pedido HTTPS, como a chave de API.
type Cabecalho struct{ Nome, Valor string }

// Destino é o SIEM configurado.
type Destino struct {
	Transporte string // syslog ou https
	Formato    string
	Host       string
	Porta      int
	URL        string
	Cabecalhos []Cabecalho
	CA         string // certificado da autoridade interna, em PEM; vazio usa as públicas
	Origem     string // endereço deste sistema, que identifica a fonte no SIEM
	Local      bool   // aceita destino neste computador: só nos testes
}

// Motivos de falha que a administração pode entender.
var (
	ErrEndereco    = errors.New("endereco")
	ErrCertificado = errors.New("certificado")
	ErrConexao     = errors.New("conexao")
)

// ErrResposta é a recusa do SIEM, com o código HTTP.
type ErrResposta int

func (e ErrResposta) Error() string { return "resposta:" + strconv.Itoa(int(e)) }

const prazoEnvio = 15 * time.Second

// Autoridades lê certificados em PEM.
func Autoridades(pem string) (*x509.CertPool, error) {
	if strings.TrimSpace(pem) == "" {
		return nil, nil // usa as do sistema
	}
	p := x509.NewCertPool()
	if !p.AppendCertsFromPEM([]byte(pem)) {
		return nil, ErrCertificado
	}
	return p, nil
}

// proibido barra o próprio servidor e os endereços de metadados da nuvem, que entregariam credenciais.
func proibido(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsMulticast() || ip == netip.MustParseAddr("fd00:ec2::254")
}

func (d Destino) discar(ctx context.Context, rede, endereco string) (net.Conn, error) {
	x := net.Dialer{Timeout: 5 * time.Second, Control: func(_, end string, _ syscall.RawConn) error { // confere o IP já resolvido
		a, err := netip.ParseAddrPort(end)
		if err != nil || (!d.Local && proibido(a.Addr())) {
			return ErrEndereco
		}
		return nil
	}}
	return x.DialContext(ctx, rede, endereco)
}

func motivo(err error) error {
	var c *tls.CertificateVerificationError
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrEndereco):
		return ErrEndereco
	case errors.As(err, &c):
		return fmt.Errorf("%w: %v", ErrCertificado, c.Err)
	}
	var u *url.Error // o endereço completo pode levar uma chave: fica fora do log
	if errors.As(err, &u) {
		err = u.Err
	}
	return fmt.Errorf("%w: %v", ErrConexao, err)
}

// Enviar entrega os eventos de uma vez. Sem erro, todos foram aceitos.
func (d Destino) Enviar(ctx context.Context, eventos []Evento) error {
	ca, err := Autoridades(d.CA)
	if err != nil {
		return err
	}
	ctx, fim := context.WithTimeout(ctx, prazoEnvio)
	defer fim()
	cfg := &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: ca}
	if d.Transporte == "https" {
		return d.https(ctx, cfg, eventos)
	}
	return d.syslog(ctx, cfg, eventos)
}

// syslog separa os registros por quebra de linha, a forma que o QRadar e o rsyslog aceitam.
func (d Destino) syslog(ctx context.Context, cfg *tls.Config, eventos []Evento) error {
	con, err := d.discar(ctx, "tcp", net.JoinHostPort(d.Host, strconv.Itoa(d.Porta)))
	if err != nil {
		return motivo(err)
	}
	defer con.Close()
	if t, ok := ctx.Deadline(); ok {
		_ = con.SetDeadline(t)
	}
	cfg.ServerName = d.Host
	s := tls.Client(con, cfg)
	if err := s.HandshakeContext(ctx); err != nil {
		return motivo(err)
	}
	var b bytes.Buffer
	for _, e := range eventos {
		b.WriteString(e.syslog(d.Formato, d.Origem))
	}
	if _, err := b.WriteTo(s); err != nil {
		return motivo(err)
	}
	return motivo(s.CloseWrite())
}

func (d Destino) https(ctx context.Context, cfg *tls.Config, eventos []Evento) error {
	var b bytes.Buffer
	for _, e := range eventos {
		b.WriteString(e.Texto(d.Formato, d.Origem) + "\n")
	}
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, d.URL, &b)
	if err != nil || r.URL.Scheme != "https" {
		return ErrEndereco
	}
	r.Header.Set("Content-Type", "application/json")
	if d.Formato == "leef" || d.Formato == "cef" {
		r.Header.Set("Content-Type", "text/plain; charset=utf-8")
	}
	r.Header.Set("User-Agent", "pct")
	for _, c := range d.Cabecalhos {
		r.Header.Set(c.Nome, c.Valor)
	}
	t := &http.Transport{DialContext: d.discar, TLSClientConfig: cfg, ForceAttemptHTTP2: true, DisableKeepAlives: true}
	c := http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }} // a chave não segue para outro site
	x, err := c.Do(r)
	if err != nil {
		return motivo(err)
	}
	defer x.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(x.Body, 64<<10))
	if x.StatusCode < 200 || x.StatusCode > 299 {
		return ErrResposta(x.StatusCode)
	}
	return nil
}
