// Package falso é um clamd de mentira para os testes de tela. Só conhece o EICAR.
package falso

import (
	"encoding/binary"
	"io"
	"net"
	"strings"
	"sync"
	"time"

	"pct/internal/antivirus"
)

// Clamd responde como o serviço de verdade. Os campos mudam o comportamento durante o teste.
type Clamd struct {
	mu          sync.Mutex
	l           net.Listener
	resposta    string // quando preenchida, vale para qualquer arquivo
	assinaturas time.Time
	recebidos   int
}

// Novo ouve em uma porta deste computador.
func Novo() (*Clamd, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	c := &Clamd{l: l, assinaturas: time.Now()}
	go func() {
		for {
			con, err := l.Accept()
			if err != nil {
				return
			}
			go c.atender(con)
		}
	}()
	return c, nil
}

// Endereco vai na opção Antivirus.
func (c *Clamd) Endereco() string { return "tcp:" + c.l.Addr().String() }

// Parar deixa o serviço fora do ar.
func (c *Clamd) Parar() { _ = c.l.Close() }

// Responder troca a resposta para qualquer arquivo. Vazia volta ao normal.
func (c *Clamd) Responder(s string) { c.mu.Lock(); defer c.mu.Unlock(); c.resposta = s }

// Assinaturas muda a data informada. A data zero é a de um serviço sem a base oficial.
func (c *Clamd) Assinaturas(t time.Time) { c.mu.Lock(); defer c.mu.Unlock(); c.assinaturas = t }

// Recebidos conta os arquivos verificados.
func (c *Clamd) Recebidos() int { c.mu.Lock(); defer c.mu.Unlock(); return c.recebidos }

func (c *Clamd) atender(con net.Conn) {
	defer func() { _ = con.Close() }()
	cmd := []byte{}
	for b := make([]byte, 1); ; {
		if _, err := io.ReadFull(con, b); err != nil {
			return
		}
		if b[0] == 0 {
			break
		}
		cmd = append(cmd, b[0])
	}
	var r string
	switch string(cmd) {
	case "zVERSION":
		c.mu.Lock()
		r = "ClamAV 1.5.5"
		if !c.assinaturas.IsZero() {
			r += "/28226/" + c.assinaturas.In(time.Local).Format(time.ANSIC)
		}
		c.mu.Unlock()
	case "zINSTREAM":
		var tudo strings.Builder
		for {
			var n uint32
			if binary.Read(con, binary.BigEndian, &n) != nil {
				return
			}
			if n == 0 {
				break
			}
			if _, err := io.CopyN(&tudo, con, int64(n)); err != nil {
				return
			}
		}
		c.mu.Lock()
		c.recebidos++
		r = c.resposta
		c.mu.Unlock()
		if r == "" {
			r = "stream: OK"
			if strings.Contains(tudo.String(), antivirus.EICAR()) {
				r = "stream: Eicar-Test-Signature FOUND"
			}
		}
	}
	_, _ = io.WriteString(con, r+"\x00")
}
