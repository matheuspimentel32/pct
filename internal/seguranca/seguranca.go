// Package seguranca reúne senha, cifra e valores aleatórios. Só biblioteca padrão.
package seguranca

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	iteracoes   = 600_000 // recomendação da OWASP para PBKDF2-HMAC-SHA256
	SenhaMinima = 14
	senhaMaxima = 128
)

// Token devolve 32 bytes aleatórios em texto.
func Token() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // desde o Go 1.24 nunca devolve erro
	return base64.RawURLEncoding.EncodeToString(b)
}

// SenhaAleatoria devolve uma senha provisória fácil de copiar, com cerca de 100 bits.
func SenhaAleatoria() string {
	t := strings.ToLower(rand.Text()[:20]) // só letras e números
	return t[:5] + "-" + t[5:10] + "-" + t[10:15] + "-" + t[15:]
}

// CifrarSenha gera o resumo guardado no banco.
func CifrarSenha(senha string) (string, error) {
	sal := make([]byte, 16)
	_, _ = rand.Read(sal)
	h, err := pbkdf2.Key(sha256.New, senha, sal, iteracoes, 32)
	if err != nil {
		return "", err
	}
	e := base64.RawStdEncoding
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iteracoes, e.EncodeToString(sal), e.EncodeToString(h)), nil
}

// falsa mantém o tempo de resposta parecido quando a conta não existe.
var falsa, _ = CifrarSenha("conta inexistente")

// ConferirSenha compara em tempo constante. Resumo vazio sempre falha, mas gasta o mesmo tempo.
func ConferirSenha(resumo, senha string) bool {
	existe := resumo != ""
	if !existe {
		resumo = falsa
	}
	p := strings.Split(resumo, "$")
	if len(p) != 4 || p[0] != "pbkdf2-sha256" || len(senha) > senhaMaxima*4 {
		return false
	}
	n, err1 := strconv.Atoi(p[1])
	sal, err2 := base64.RawStdEncoding.DecodeString(p[2])
	certo, err3 := base64.RawStdEncoding.DecodeString(p[3])
	if errors.Join(err1, err2, err3) != nil {
		return false
	}
	h, err := pbkdf2.Key(sha256.New, senha, sal, n, len(certo))
	return err == nil && subtle.ConstantTimeCompare(h, certo) == 1 && existe
}

// SenhaFraca diz se a senha nova não atende à regra: tamanho, maiúscula, minúscula, número e caractere especial.
func SenhaFraca(senha string) bool {
	n := utf8.RuneCountInString(senha)
	distintos := map[rune]bool{}
	var maiuscula, minuscula, numero, especial bool
	for _, r := range senha {
		distintos[r] = true
		switch {
		case unicode.IsUpper(r):
			maiuscula = true
		case unicode.IsLower(r):
			minuscula = true
		case unicode.IsDigit(r):
			numero = true
		case unicode.IsPunct(r) || unicode.IsSymbol(r):
			especial = true
		}
	}
	return n < SenhaMinima || n > senhaMaxima || len(distintos) < 6 || !maiuscula || !minuscula || !numero || !especial
}

// Resumo devolve o SHA-256, usado para guardar o token de sessão.
func Resumo(s string) []byte { h := sha256.Sum256([]byte(s)); return h[:] }

// Igual compara textos em tempo constante.
func Igual(a, b string) bool { return a != "" && subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }

// Cofre cifra segredos guardados no banco (AES-256-GCM).
type Cofre struct {
	gcm   cipher.AEAD
	marca []byte
}

// NovoCofre recebe a chave de 32 bytes em base64.
func NovoCofre(chave string) (*Cofre, error) {
	b, err := base64.StdEncoding.DecodeString(strings.TrimSpace(chave))
	if err != nil || len(b) != 32 {
		return nil, errors.New("PCT_CHAVE precisa ter 32 bytes em base64")
	}
	bloco, err := aes.NewCipher(b)
	if err != nil {
		return nil, err
	}
	g, err := cipher.NewGCMWithRandomNonce(bloco)
	if err != nil {
		return nil, err
	}
	return &Cofre{g, resumoComChave(b, "marca")}, nil
}

func resumoComChave(chave []byte, texto string) []byte {
	h := hmac.New(sha256.New, chave)
	h.Write([]byte(texto))
	return h.Sum(nil)
}

// Marca resume um texto com chave. Quem lê o banco não consegue testar palpites, ao contrário de um SHA-256 comum.
func (c *Cofre) Marca(texto string) []byte { return resumoComChave(c.marca, texto) }

// Fechar cifra o texto. O contexto amarra o valor ao lugar onde é usado.
func (c *Cofre) Fechar(texto, contexto string) []byte {
	return c.gcm.Seal(nil, nil, []byte(texto), []byte(contexto))
}

// Abrir decifra o que Fechar produziu.
func (c *Cofre) Abrir(cifrado []byte, contexto string) (string, error) {
	b, err := c.gcm.Open(nil, nil, cifrado, []byte(contexto))
	if err != nil {
		return "", errors.New("segredo ilegível: a chave PCT_CHAVE mudou?")
	}
	return string(b), nil
}
