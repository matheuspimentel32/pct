package banco

import (
	"crypto/tls"
	"errors"
)

// exigirTLS recusa conexão sem TLS, sem verificação do certificado ou com alternativa sem TLS.
func exigirTLS(c **tls.Config, temAlternativa bool, alternativas int) error {
	if *c == nil || (*c).InsecureSkipVerify || (temAlternativa && alternativas > 0) {
		return errors.New("a conexão com o banco exige sslmode=verify-full")
	}
	if (*c).MinVersion < tls.VersionTLS12 {
		(*c).MinVersion = tls.VersionTLS12
	}
	return nil
}
