package regras

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// Os resumos vêm de desenhos lidos por um leitor de QR code independente (docs/governance/plans/segundo-fator.md).
// Se um deles mudar, o desenho novo precisa ser lido de novo antes de atualizar o teste.
func TestQRNaoMudou(t *testing.T) {
	for texto, quer := range map[string]string{
		"a": "2fe9c845f0ee6832", "otpauth://totp/PCT:ana@exemplo.test?secret=GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ&issuer=PCT": "f4a8384d3ac9bd91", strings.Repeat("x", 300): "2b91bcf8b7258d7a", strings.Repeat("ç", 333): "5186503b151a3deb",
	} {
		q, err := NovoQR(texto)
		if err != nil {
			t.Fatal(err)
		}
		h := sha256.Sum256([]byte(q.Tracado()))
		if s := hex.EncodeToString(h[:8]); s != quer {
			t.Errorf("%.20q (%d bytes, lado %d): %s", texto, len(texto), q.Lado, s)
		}
	}
	if _, err := NovoQR(strings.Repeat("x", 667)); err == nil {
		t.Error("texto que não cabe deveria ser recusado")
	}
}
