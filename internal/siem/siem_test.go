package siem

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

var exemplo = Evento{ID: 7, Quando: time.Date(2026, 12, 27, 12, 30, 1, 45e6, time.UTC), Acao: "login.root", Descricao: "Entrada | teste", Alvo: "conta:1", Detalhe: "a=b\\c^d\nCEF:0|falso",
	Resultado: "ok", Usuario: "root", IP: "203.0.113.7", Navegador: "Mozilla/5.0", Rota: "POST /entrar", Pedido: "abc", Gravidade: 9}

func TestFormatos(t *testing.T) {
	for f, partes := range map[string][]string{
		"leef":   {"LEEF:2.0|PCT|PCT|1.0|login.root|^|devTime=2026-12-27T12:30:01.045+0000^devTimeFormat=yyyy-MM-dd'T'HH:mm:ss.SSSZ^cat=login^sev=9^usrName=root^src=203.0.113.7^outcome=ok", `detail=a=b\c d CEF:0|falso^route`},
		"cef":    {`CEF:0|PCT|PCT|1.0|login.root|Entrada \| teste|9|rt=1798374601045 externalId=7 suser=root src=203.0.113.7 act=login.root outcome=ok`, `msg=a\=b\\c^d CEF:0|falso`, "cs1Label=target cs1=conta:1"},
		"splunk": {`"time":1798374601.045`, `"sourcetype":"pct:audit"`, `"host":"pct.exemplo.test"`, `"event":{`, `\nCEF`},
		"json":   {`"time":"2026-12-27T12:30:01.045Z"`, `"src_ip":"203.0.113.7"`, `"severity":9`},
	} {
		x := exemplo.Texto(f, "pct.exemplo.test")
		if strings.ContainsAny(x, "\r\n") {
			t.Errorf("%s: um registro não pode virar dois: %q", f, x)
		}
		for _, p := range partes {
			if !strings.Contains(x, p) {
				t.Errorf("%s: faltou %q em %s", f, p, x)
			}
		}
		if f == "splunk" || f == "json" {
			if !json.Valid([]byte(x)) {
				t.Error("JSON inválido:", x)
			}
		}
	}
	// lugar e hash na trilha saem em todos os formatos, e só quando existem
	for f, partes := range map[string][]string{"leef": {"chainPosition=42", "chainHash=abc123"}, "cef": {"cn1Label=chainPosition cn1=42", "cs3Label=chainHash cs3=abc123"},
		"splunk": {`"chain_position":42`, `"chain_hash":"abc123"`}, "json": {`"chain_position":42`, `"chain_hash":"abc123"`}} {
		e := exemplo
		if x := e.Texto(f, ""); strings.Contains(x, "chain") {
			t.Error("campo vazio não sai:", x)
		}
		e.Posicao, e.Hash = 42, "abc123"
		for _, p := range partes {
			if x := e.Texto(f, ""); !strings.Contains(x, p) {
				t.Errorf("%s: faltou %q em %s", f, p, x)
			}
		}
	}
	e := exemplo
	e.IP = "2001:db8::1"
	if x := e.Texto("cef", ""); !strings.Contains(x, "c6a2=2001:db8::1") || strings.Contains(x, " src=") {
		t.Error("IPv6 em CEF vai em campo próprio:", x)
	}
	for g, pri := range map[int]string{9: "<106>1 ", 5: "<108>1 ", 3: "<110>1 "} {
		e.Gravidade = g
		if x := e.syslog("leef", "pct.exemplo.test"); !strings.HasPrefix(x, pri+"2026-12-27T12:30:01.045Z pct.exemplo.test pct - - - LEEF:2.0|") {
			t.Error(x)
		}
	}
}

func destinoTLS(h *httptest.Server) Destino {
	return Destino{CA: string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: h.Certificate().Raw})), Origem: "pct.exemplo.test", Local: true}
}

func TestEnvioHTTPS(t *testing.T) {
	var corpo, chave string
	codigo := 200
	h := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		corpo, chave = string(b), r.Header.Get("Authorization")+"|"+r.Header.Get("X-Webhook-Access-Key")
		if codigo == 302 {
			w.Header().Set("Location", "https://127.0.0.1:1/")
		}
		w.WriteHeader(codigo)
	}))
	defer h.Close()
	d := destinoTLS(h)
	d.Transporte, d.Formato, d.URL, d.Cabecalhos = "https", "splunk", h.URL+"/services/collector/event", []Cabecalho{{"Authorization", "Splunk abc"}, {"X-Webhook-Access-Key", "def"}}
	ctx := context.Background()
	if err := d.Enviar(ctx, []Evento{exemplo, exemplo}); err != nil {
		t.Fatal(err)
	}
	if strings.Count(corpo, "\n") != 2 || chave != "Splunk abc|def" {
		t.Errorf("%q %q", corpo, chave)
	}
	for _, c := range []int{302, 403, 500} {
		codigo = c
		var r ErrResposta
		if err := d.Enviar(ctx, []Evento{exemplo}); !errors.As(err, &r) || int(r) != c {
			t.Errorf("%d: %v", c, err)
		}
	}
	codigo = 200
	x := d
	x.CA = ""
	if err := x.Enviar(ctx, nil); !errors.Is(err, ErrCertificado) {
		t.Error("certificado desconhecido precisa ser recusado:", err)
	}
	x = d
	x.Local = false
	if err := x.Enviar(ctx, nil); !errors.Is(err, ErrEndereco) {
		t.Error("endereço local precisa ser recusado:", err)
	}
	x = d
	x.URL = strings.Replace(h.URL, "https", "http", 1)
	if err := x.Enviar(ctx, nil); !errors.Is(err, ErrEndereco) {
		t.Error("http sem TLS precisa ser recusado:", err)
	}
	h.Close()
	if err := d.Enviar(ctx, nil); !errors.Is(err, ErrConexao) || strings.Contains(err.Error(), "services") {
		t.Error(err)
	}
	x.CA = "lixo"
	if err := x.Enviar(ctx, nil); !errors.Is(err, ErrCertificado) {
		t.Error(err)
	}
}

func TestEnvioSyslog(t *testing.T) {
	h := httptest.NewUnstartedServer(nil)
	h.StartTLS()
	defer h.Close()
	cfg := h.TLS.Clone()
	cfg.NextProtos = nil
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	linhas := make(chan string, 9)
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			s := bufio.NewScanner(tls.Server(c, cfg))
			for s.Scan() {
				linhas <- s.Text()
			}
			c.Close()
		}
	}()
	d := destinoTLS(h)
	d.Transporte, d.Formato, d.Host, d.Porta = "syslog", "leef", "127.0.0.1", l.Addr().(*net.TCPAddr).Port
	if err := d.Enviar(context.Background(), []Evento{exemplo, exemplo}); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		select {
		case x := <-linhas:
			if !strings.HasPrefix(x, "<106>1 ") {
				t.Error(x)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("o registro não chegou")
		}
	}
	d.Local = false
	if err := d.Enviar(context.Background(), []Evento{exemplo}); !errors.Is(err, ErrEndereco) {
		t.Error(err)
	}
}

func TestEnderecosProibidos(t *testing.T) {
	for ip, ruim := range map[string]bool{"127.0.0.1": true, "::1": true, "169.254.169.254": true, "::ffff:169.254.169.254": true, "fe80::1": true, "0.0.0.0": true, "fd00:ec2::254": true, "10.1.2.3": false, "8.8.8.8": false} {
		if proibido(netip.MustParseAddr(ip)) != ruim {
			t.Error(ip)
		}
	}
}
