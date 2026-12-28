package seguranca

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // exigido pela RFC 6238 e pelos aplicativos; dentro do HMAC, as colisões do SHA-1 não ajudam a adivinhar o código
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"net/url"
	"strings"
	"time"
)

// O código do aplicativo autenticador (TOTP, RFC 6238) muda a cada 30 segundos.
const (
	segundosDoPasso = 30
	folgaDePassos   = 1 // aceita o código anterior e o seguinte, por diferença de relógio
)

// NovoSegredoTOTP devolve 160 bits aleatórios, o tamanho recomendado pela RFC 4226.
func NovoSegredoTOTP() string {
	b := make([]byte, 20)
	_, _ = rand.Read(b)
	return string(b)
}

// CodigoTOTP calcula os seis dígitos de um passo de 30 segundos.
func CodigoTOTP(segredo string, passo int64) string {
	h := hmac.New(sha1.New, []byte(segredo))
	_ = binary.Write(h, binary.BigEndian, passo)
	s := h.Sum(nil)
	n := binary.BigEndian.Uint32(s[s[len(s)-1]&15:]) & 0x7fffffff
	return fmt.Sprintf("%06d", n%1_000_000)
}

// PassoTOTP diz em qual passo está o relógio.
func PassoTOTP(t time.Time) int64 { return t.Unix() / segundosDoPasso }

// ConferirTOTP devolve o passo do código certo. Passo igual ou anterior ao último usado não vale: cada código serve uma vez.
func ConferirTOTP(segredo, codigo string, agora time.Time, ultimo int64) (int64, bool) {
	atual, achou := PassoTOTP(agora), int64(0)
	for p := atual - folgaDePassos; p <= atual+folgaDePassos; p++ {
		if subtle.ConstantTimeCompare([]byte(CodigoTOTP(segredo, p)), []byte(codigo)) == 1 && p > ultimo {
			achou = p
		}
	}
	return achou, achou != 0
}

// ChaveTOTP é o segredo em texto, para quem não consegue ler o QR code.
func ChaveTOTP(segredo string) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString([]byte(segredo))
}

// EnderecoTOTP é o que o QR code leva. Dígitos, período e algoritmo ficam no padrão de todos os aplicativos.
func EnderecoTOTP(emissor, conta, segredo string) string {
	return "otpauth://totp/" + url.PathEscape(emissor+":"+conta) + "?secret=" + ChaveTOTP(segredo) + "&issuer=" + url.QueryEscape(emissor)
}

// CodigosDeRecuperacao devolve n códigos de uso único, com 60 bits cada.
func CodigosDeRecuperacao(n int) []string {
	l := make([]string, n)
	for i := range l {
		t := rand.Text()[:12]
		l[i] = t[:4] + "-" + t[4:8] + "-" + t[8:]
	}
	return l
}

// LimparCodigo tira espaços e hífens, para a pessoa poder digitar o código como o vê.
func LimparCodigo(v string) string {
	return strings.ToUpper(strings.NewReplacer(" ", "", "-", "", "\t", "", "\n", "", "\r", "").Replace(v))
}
