package antivirus

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

// fixo atende uma conexão, lê o que vier e responde sempre o mesmo. Com pressa, fecha sem ler o resto.
func fixo(t *testing.T, resposta string, pressa bool) *Cliente {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer func() { _ = c.Close() }()
				b := make([]byte, 1<<16)
				for !pressa {
					_ = c.SetReadDeadline(time.Now().Add(200 * time.Millisecond))
					if _, err := c.Read(b); err != nil {
						break
					}
				}
				_, _ = io.WriteString(c, resposta)
			}()
		}
	}()
	c, err := Novo("tcp:" + l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRespostas(t *testing.T) {
	ctx := context.Background()
	for _, x := range []struct {
		resposta, ameaca string
		err              error
	}{
		{"stream: OK\x00", "", nil},
		{"stream: Win.Teste-1 FOUND\x00", "Win.Teste-1", nil},
		{"stream: Mau\nNome\x7f FOUND\x00", "Mau?Nome?", nil},
		{"stream: Heuristics.Limits.Exceeded.MaxScanTime FOUND\x00", "", ErrLimite},
		{"stream: Heuristics.Encrypted.PDF FOUND\x00", "", ErrSenha},
		{"INSTREAM size limit exceeded. ERROR\x00", "", ErrLimite},
		{"stream: Can't allocate memory ERROR\x00", "", ErrResposta},
		{"stream: OK mas não é bem assim\x00", "", ErrResposta},
		{"OK\x00", "", ErrResposta},
		{"", "", ErrConexao},
		{"\x00", "", ErrConexao},
	} {
		ameaca, err := fixo(t, x.resposta, false).Verificar(ctx, strings.NewReader("oi"))
		if ameaca != x.ameaca || !errors.Is(err, x.err) || (x.err == nil) != (err == nil) {
			t.Errorf("%q: %q, %v", x.resposta, ameaca, err)
		}
	}
	// nunca "limpo" sem resposta: sem endereço, fora do ar, leitura que falha e pedido cancelado
	if _, err := (*Cliente)(nil).Verificar(ctx, strings.NewReader("oi")); err != ErrEndereco {
		t.Error("sem endereço:", err)
	}
	fora, _ := Novo("unix:/nao/existe")
	if _, err := fora.Verificar(ctx, strings.NewReader("oi")); !errors.Is(err, ErrConexao) {
		t.Error("fora do ar:", err)
	}
	quebra := errors.New("disco")
	if _, err := fixo(t, "stream: OK\x00", false).Verificar(ctx, io.MultiReader(strings.NewReader("oi"), erroDeLeitura{quebra})); !errors.Is(err, quebra) {
		t.Error("leitura que falha:", err)
	}
	c, fim := context.WithCancel(ctx)
	fim()
	if _, err := fixo(t, "stream: OK\x00", false).Verificar(c, strings.NewReader("oi")); err == nil {
		t.Error("cancelado passou por limpo")
	}
}

type erroDeLeitura struct{ error }

func (e erroDeLeitura) Read([]byte) (int, error) { return 0, e.error }

func TestEndereco(t *testing.T) {
	if c, err := Novo(""); c != nil || err != nil {
		t.Error("vazio:", c, err)
	}
	for _, s := range []string{"localhost:3310", "unix:relativo", "tcp:semporta", "tcp::3310", "http://x", "tcp:"} {
		if _, err := Novo(s); err == nil {
			t.Error("aceitou", s)
		}
	}
	for s, quer := range map[string]bool{"127.0.0.1:1": true, "10.1.2.3:1": true, "172.20.0.9:1": true, "[::1]:1": true, "[fd00::1]:1": true, "[::ffff:10.0.0.1]:1": true,
		"8.8.8.8:1": false, "[2001:4860::1]:1": false, "[::ffff:8.8.8.8]:1": false, "0.0.0.0:1": false, "169.254.169.254:1": false} {
		if err := soInterno("tcp", s, nil); (err == nil) != quer {
			t.Error(s, err)
		}
	}
	c, _ := Novo("tcp:8.8.8.8:3310")
	if _, err := c.Verificar(context.Background(), strings.NewReader("oi")); !errors.Is(err, ErrConexao) || !strings.Contains(fmt.Sprint(err), "rede interna") {
		t.Error("endereço público:", err)
	}
}

func TestSituacaoFalsa(t *testing.T) {
	if _, _, err := fixo(t, "stream: OK\x00", false).Situacao(context.Background()); !errors.Is(err, ErrResposta) {
		t.Error("não é o ClamAV:", err)
	}
}

// Com o clamd de verdade e os limites de implantacao/clamd.conf. scripts/verificar.sh sobe um que só reconhece o EICAR.
func TestClamdDeVerdade(t *testing.T) {
	end := os.Getenv("PCT_TESTE_ANTIVIRUS")
	if end == "" {
		t.Skip("sem clamd: rode scripts/verificar.sh")
	}
	c, err := Novo(end)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	versao, _, err := c.Situacao(ctx)
	if err != nil || !strings.HasPrefix(versao, "ClamAV 1.") {
		t.Fatal(versao, err)
	}
	var z bytes.Buffer
	w := zip.NewWriter(&z)
	f, _ := w.Create("dentro/planilha.txt")
	_, _ = io.WriteString(f, EICAR())
	_ = w.Close()
	mb := int64(1) << 20
	for _, x := range []struct {
		nome   string
		r      io.Reader
		ameaca bool
		err    error
	}{
		{"texto comum", strings.NewReader("olá"), false, nil},
		{"EICAR", strings.NewReader(EICAR()), true, nil},
		{"EICAR dentro de ZIP", &z, true, nil},
		{"EICAR no fim de 20 MB", io.MultiReader(io.LimitReader(zeros{}, 20*mb), strings.NewReader(EICAR())), true, nil},
		{"PDF comum", strings.NewReader(pdf(false)), false, nil},
		{"PDF com senha", strings.NewReader(pdf(true)), false, ErrSenha},
		{"acima de 520 MB", io.LimitReader(zeros{}, 521*mb), false, ErrLimite},
	} {
		ameaca, err := c.Verificar(ctx, x.r)
		if (ameaca != "") != x.ameaca || !errors.Is(err, x.err) || (x.err == nil) != (err == nil) {
			t.Errorf("%s: %q, %v", x.nome, ameaca, err)
		}
	}
}

type zeros struct{}

func (zeros) Read(b []byte) (int, error) { clear(b); return len(b), nil }

func pdf(senha bool) string {
	objs := []string{"<</Type/Catalog/Pages 2 0 R>>", "<</Type/Pages/Kids[3 0 R]/Count 1>>", "<</Type/Page/Parent 2 0 R/MediaBox[0 0 200 200]>>"}
	extra := ""
	if senha {
		objs = append(objs, "<</Filter/Standard/V 1/R 2/Length 40/O<"+strings.Repeat("41", 32)+">/U<"+strings.Repeat("42", 32)+">/P -4>>")
		extra = "/Encrypt 4 0 R/ID[<" + strings.Repeat("43", 16) + "><" + strings.Repeat("43", 16) + ">]"
	}
	b, tab := "%PDF-1.4\n", "0000000000 65535 f \n"
	for i, o := range objs {
		tab += fmt.Sprintf("%010d 00000 n \n", len(b))
		b += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	return b + fmt.Sprintf("xref\n0 %d\n%strailer\n<</Size %d/Root 1 0 R%s>>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, tab, len(objs)+1, extra, len(b))
}
