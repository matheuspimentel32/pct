package demo

import (
	"bytes"
	"fmt"
	"strings"
)

// pdf monta um PDF de uma página com título e texto, sem biblioteca.
func pdf(titulo, texto string) []byte {
	latino := func(s string) string { // Latin-1, com os caracteres especiais do PDF escapados
		var b strings.Builder
		for _, r := range s {
			switch {
			case r == '(' || r == ')' || r == '\\':
				b.WriteString("\\" + string(r))
			case r < 256:
				b.WriteByte(byte(r))
			default:
				b.WriteByte('?')
			}
		}
		return b.String()
	}
	var c strings.Builder
	fmt.Fprintf(&c, "BT /F1 20 Tf 60 760 Td (%s) Tj /F1 12 Tf 0 -36 Td (%s) Tj", latino(titulo), latino(texto))
	for _, l := range []string{"Material sintético, criado só para a demonstração do PCT.", "Leia com atenção, volte ao treinamento e confirme a declaração."} {
		fmt.Fprintf(&c, " 0 -22 Td (%s) Tj", latino(l))
	}
	c.WriteString(" ET")
	objetos := []string{
		"<< /Type /Catalog /Pages 2 0 R >>",
		"<< /Type /Pages /Kids [3 0 R] /Count 1 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", c.Len(), c.String()),
		"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding >>",
	}
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	var pos []int
	for i, o := range objetos {
		pos = append(pos, b.Len())
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	ini := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objetos)+1)
	for _, p := range pos {
		fmt.Fprintf(&b, "%010d 00000 n \n", p)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objetos)+1, ini)
	return b.Bytes()
}
