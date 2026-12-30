// Package antivirus conversa com o serviço clamd, do ClamAV. Só biblioteca padrão.
//
// O protocolo não tem senha nem criptografia. Por isso só aceita socket local ou endereço da rede interna.
package antivirus

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/netip"
	"strings"
	"syscall"
	"time"
)

// Prazo é o tempo máximo de uma verificação. Fica acima do MaxScanTime de implantacao/clamd.conf, para o ClamAV responder antes.
const Prazo = 5 * time.Minute

// Motivos de um arquivo não ter sido verificado. Nenhum deles permite aceitar o arquivo.
var (
	ErrEndereco = errors.New("antivírus sem endereço")
	ErrConexao  = errors.New("sem conexão com o antivírus")
	ErrResposta = errors.New("resposta inesperada do antivírus")
	ErrLimite   = errors.New("o arquivo passa do limite do antivírus")
	ErrSenha    = errors.New("o arquivo tem senha")
	ErrTeste    = errors.New("o antivírus não reconheceu o arquivo de teste")
)

// Cliente abre uma conexão por verificação. O valor nil serve: responde sempre ErrEndereco.
type Cliente struct{ rede, endereco string }

// Novo lê "unix:/caminho/do/socket" ou "tcp:endereço:porta". Vazio devolve nil: sem antivírus, nenhum arquivo é aceito.
func Novo(s string) (*Cliente, error) {
	if s == "" {
		return nil, nil
	}
	rede, end, _ := strings.Cut(s, ":")
	switch rede {
	case "unix":
		if strings.HasPrefix(end, "/") {
			return &Cliente{rede, end}, nil
		}
	case "tcp":
		if h, porta, err := net.SplitHostPort(end); err == nil && h != "" && porta != "" {
			return &Cliente{rede, end}, nil
		}
	}
	return nil, errors.New("endereço do antivírus: use unix:/caminho ou tcp:endereço:porta")
}

// soInterno recusa endereço público: o arquivo viajaria aberto pela internet.
func soInterno(rede, endereco string, _ syscall.RawConn) error {
	if strings.HasPrefix(rede, "unix") {
		return nil
	}
	a, err := netip.ParseAddrPort(endereco)
	if err != nil {
		return err
	}
	if ip := a.Addr().Unmap(); !ip.IsPrivate() && !ip.IsLoopback() {
		return fmt.Errorf("%s não é da rede interna", ip)
	}
	return nil
}

func (c *Cliente) pedir(ctx context.Context, comando string, corpo io.Reader) (string, error) {
	if c == nil {
		return "", ErrEndereco
	}
	d := net.Dialer{Timeout: 5 * time.Second, Control: soInterno}
	con, err := d.DialContext(ctx, c.rede, c.endereco)
	if err != nil {
		return "", errors.Join(ErrConexao, err)
	}
	defer func() { _ = con.Close() }()
	defer context.AfterFunc(ctx, func() { _ = con.Close() })()
	_ = con.SetDeadline(time.Now().Add(Prazo))
	_, errEnvio := io.WriteString(con, "z"+comando+"\x00")
	if corpo != nil && errEnvio == nil {
		var lendo error
		if errEnvio, lendo = enviar(con, corpo); lendo != nil {
			return "", lendo
		}
	}
	// ao passar do limite, o clamd responde e fecha antes do fim do envio: a resposta vale mais que o erro de escrita
	b, err := io.ReadAll(io.LimitReader(con, 4096))
	if r := strings.Trim(string(b), "\x00\n "); r != "" {
		return r, nil
	}
	return "", errors.Join(ErrConexao, errEnvio, err, ctx.Err())
}

// enviar manda o conteúdo em partes, cada uma com o tamanho na frente. Uma parte vazia termina.
func enviar(w io.Writer, r io.Reader) (escrita, leitura error) {
	b := make([]byte, 4+256<<10)
	for {
		n, err := io.ReadFull(r, b[4:])
		if n > 0 {
			binary.BigEndian.PutUint32(b, uint32(n))
			if _, err := w.Write(b[:4+n]); err != nil {
				return err, nil
			}
		}
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			_, err := w.Write(make([]byte, 4))
			return err, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

// Verificar devolve o nome da ameaça, ou vazio quando o arquivo está limpo. Com erro, o arquivo não foi verificado.
func (c *Cliente) Verificar(ctx context.Context, r io.Reader) (ameaca string, err error) {
	s, err := c.pedir(ctx, "INSTREAM", r)
	if err != nil {
		return "", err
	}
	if s == "stream: OK" {
		return "", nil
	}
	if n, ok := strings.CutSuffix(s, " FOUND"); ok {
		n = strings.TrimPrefix(n, "stream: ")
		switch {
		case strings.HasPrefix(n, "Heuristics.Limits.Exceeded"):
			return "", ErrLimite
		case strings.HasPrefix(n, "Heuristics.Encrypted"):
			return "", ErrSenha
		}
		return limpar(n), nil
	}
	if strings.Contains(s, "size limit exceeded") {
		return "", ErrLimite
	}
	return "", fmt.Errorf("%w: %s", ErrResposta, limpar(s))
}

// limpar deixa só letra sem acento, número e pontuação: a resposta vem de fora e vai para a auditoria.
func limpar(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e {
			return '?'
		}
		return r
	}, s)
	return s[:min(len(s), 200)]
}

// Situacao devolve a versão do programa e a data das assinaturas, vazia quando o clamd não usa a base oficial.
// Também envia o EICAR: um serviço que responde mas não detecta nada não serve.
func (c *Cliente) Situacao(ctx context.Context) (versao string, assinaturas *time.Time, err error) {
	s, err := c.pedir(ctx, "VERSION", nil)
	if err != nil {
		return "", nil, err
	}
	l := strings.SplitN(s, "/", 3)
	if !strings.HasPrefix(l[0], "ClamAV ") {
		return "", nil, fmt.Errorf("%w: %s", ErrResposta, limpar(s))
	}
	versao = limpar(l[0])
	if len(l) == 3 {
		if t, err := time.ParseInLocation(time.ANSIC, l[2], time.Local); err == nil {
			assinaturas = &t
		}
	}
	ameaca, err := c.Verificar(ctx, strings.NewReader(EICAR()))
	if err == nil && ameaca == "" {
		err = ErrTeste
	}
	return versao, assinaturas, err
}

// EICAR é o arquivo de teste padrão dos antivírus, que não faz mal. Fica em partes para nenhum antivírus apagar este programa.
func EICAR() string {
	return `X5O!P%@AP[4\PZX54(P^)7CC)7}$` + "EICAR-STANDARD-" + "ANTIVIRUS-TEST-FILE!" + "$H+H*"
}
