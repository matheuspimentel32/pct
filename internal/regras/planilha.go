package regras

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
)

// ErrAntigo é a planilha .xls ou com senha, que não é um arquivo zip e não é lida.
var ErrAntigo = errors.New("planilha .xls ou protegida por senha")

// Limites contra arquivo feito para esgotar a memória: um zip pequeno pode crescer mil vezes ao abrir.
const (
	maxAberto  = 40 << 20 // bytes descompactados, somando todas as partes
	maxPartes  = 1000
	maxColunas = 100
	maxTextos  = 500000
)

var errGrande = errors.New("planilha grande demais")

func ehPlanilha(b []byte) bool { return bytes.HasPrefix(b, []byte("PK\x03\x04")) }
func ehAntigo(b []byte) bool   { return bytes.HasPrefix(b, []byte("\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1")) }

// contado desconta do limite tudo o que é descompactado.
type contado struct {
	r     io.Reader
	resta *int64
}

func (c contado) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if *c.resta -= int64(n); *c.resta < 0 {
		return 0, errGrande
	}
	return n, err
}

// percorrer entrega cada elemento com o nome pedido. O leitor de XML do Go não abre entidades nem endereços externos.
func percorrer(f *zip.File, resta *int64, nomes []string, cada func(*xml.Decoder, xml.StartElement) error) error {
	r, err := f.Open()
	if err != nil {
		return err
	}
	defer r.Close()
	d := xml.NewDecoder(contado{r, resta})
	for {
		t, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if e, ok := t.(xml.StartElement); ok && slices.Contains(nomes, e.Name.Local) {
			if err := cada(d, e); err != nil {
				return err
			}
		}
	}
}

// textoXML é um texto simples ou dividido em trechos com formatação.
type textoXML struct {
	T string `xml:"t"`
	R []struct {
		T string `xml:"t"`
	} `xml:"r"`
}

func (x textoXML) texto() string {
	s := x.T
	for _, r := range x.R {
		s += r.T
	}
	return s
}

func atributo(e xml.StartElement, nome string) string {
	for _, a := range e.Attr {
		if a.Name.Local == nome {
			return a.Value
		}
	}
	return ""
}

// colunaDe lê "AB12" e devolve 27. Sem letras, devolve -1.
func colunaDe(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' {
			break
		}
		if n = n*26 + int(r-'A') + 1; n > 20000 {
			break
		}
	}
	return n - 1
}

// lerAba devolve as linhas de uma aba. Linhas vazias seguidas viram uma só.
func lerAba(f *zip.File, textos []string, resta *int64) ([]linha, error) {
	var l []linha
	var atual []string
	ultima, cheias := 0, 0
	fechar := func() error {
		if slices.ContainsFunc(atual, func(s string) bool { return s != "" }) {
			if cheias++; cheias > maxLinhas+1000 {
				return errGrande
			}
			l = append(l, linha{ultima, atual})
		} else if len(l) > 0 && len(l[len(l)-1].C) > 0 {
			l = append(l, linha{})
		}
		atual = nil
		return nil
	}
	err := percorrer(f, resta, []string{"row", "c"}, func(d *xml.Decoder, e xml.StartElement) error {
		if e.Name.Local == "row" {
			if err := fechar(); err != nil {
				return err
			}
			n, _ := strconv.Atoi(atributo(e, "r"))
			if n > ultima+1 && len(l) > 0 && len(l[len(l)-1].C) > 0 {
				l = append(l, linha{}) // o Excel não grava as linhas vazias
			}
			ultima = max(n, ultima+1)
			return nil
		}
		var c struct {
			V  string   `xml:"v"`
			Is textoXML `xml:"is"`
		}
		if err := d.DecodeElement(&c, &e); err != nil {
			return err
		}
		pos := colunaDe(atributo(e, "r"))
		if pos < 0 {
			pos = len(atual)
		}
		if pos >= maxColunas {
			return nil
		}
		v := c.V
		switch atributo(e, "t") {
		case "s":
			i, err := strconv.Atoi(v)
			if err != nil || i < 0 || i >= len(textos) {
				return ErrCSV
			}
			v = textos[i]
		case "inlineStr":
			v = c.Is.texto()
		case "e": // erro de fórmula
			v = ""
		}
		for len(atual) <= pos {
			atual = append(atual, "")
		}
		atual[pos] = strings.TrimSpace(v)
		return nil
	})
	if err == nil {
		err = fechar()
	}
	return l, err
}

// abas abre um .xlsx e devolve as linhas de cada aba, na ordem dos arquivos.
func abas(b []byte) ([][]linha, error) {
	z, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil || len(z.File) > maxPartes {
		return nil, ErrCSV
	}
	resta := int64(maxAberto)
	var textos []string
	var fs []*zip.File
	for _, f := range z.File {
		switch {
		case f.Name == "xl/sharedStrings.xml":
			err := percorrer(f, &resta, []string{"si"}, func(d *xml.Decoder, e xml.StartElement) error {
				var x textoXML
				if err := d.DecodeElement(&x, &e); err != nil {
					return err
				}
				if len(textos) >= maxTextos {
					return errGrande
				}
				textos = append(textos, x.texto())
				return nil
			})
			if err != nil {
				return nil, ErrCSV
			}
		case strings.HasPrefix(f.Name, "xl/worksheets/") && strings.HasSuffix(f.Name, ".xml"):
			fs = append(fs, f)
		}
	}
	slices.SortStableFunc(fs, func(a, b *zip.File) int { // sheet2 antes de sheet10
		if len(a.Name) != len(b.Name) {
			return len(a.Name) - len(b.Name)
		}
		return strings.Compare(a.Name, b.Name)
	})
	var r [][]linha
	for _, f := range fs {
		l, err := lerAba(f, textos, &resta)
		if err != nil {
			return nil, ErrCSV
		}
		r = append(r, l)
	}
	if len(r) == 0 {
		return nil, ErrCSV
	}
	return r, nil
}

const cabXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"

// Planilha monta um .xlsx com uma aba e só texto. Texto não é executado como fórmula.
func Planilha(aba string, linhas [][]string) ([]byte, error) {
	escapar := func(s string) string {
		var b bytes.Buffer
		_ = xml.EscapeText(&b, []byte(s)) // bytes.Buffer não falha
		return b.String()
	}
	var s strings.Builder
	s.WriteString(cabXML + `<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><cols><col min="1" max="100" width="26" customWidth="1"/></cols><sheetData>`)
	for i, l := range linhas {
		fmt.Fprintf(&s, `<row r="%d">`, i+1)
		for _, v := range l {
			s.WriteString(`<c t="inlineStr"><is><t>` + escapar(v) + `</t></is></c>`)
		}
		s.WriteString(`</row>`)
	}
	s.WriteString(`</sheetData></worksheet>`)
	const rel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for _, p := range [][2]string{
		{"[Content_Types].xml", cabXML + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/></Types>`},
		{"_rels/.rels", cabXML + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + rel + `/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", cabXML + `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="` + rel + `"><sheets><sheet name="` + escapar(aba) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", cabXML + `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="` + rel + `/worksheet" Target="worksheets/sheet1.xml"/></Relationships>`},
		{"xl/worksheets/sheet1.xml", s.String()},
	} {
		w, err := z.Create(p[0])
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, p[1]); err != nil {
			return nil, err
		}
	}
	err := z.Close()
	return b.Bytes(), err
}
