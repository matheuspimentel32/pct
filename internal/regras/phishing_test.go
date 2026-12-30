package regras

import (
	"archive/zip"
	"bytes"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

var cabPhishing = []string{"Nome do colaborador", "E-mail do colaborador", "Departamento", "Localização", "Nome do gestor", "Recebeu o phishing", "Clicou no phishing", "Submeteu dados", "Reportou"}

func zipar(t testing.TB, partes ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := zip.NewWriter(&b)
	for i := 0; i+1 < len(partes); i += 2 {
		w, err := z.Create(partes[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(partes[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// O mesmo conteúdo em Excel e em CSV dá o mesmo resultado, com todas as situações.
func TestResultadosPhishing(t *testing.T) {
	linhas := [][]string{cabPhishing,
		{"Ana", "ANA@x.test", "Finanças", "São Paulo", "Rui", "Sim", "Não", "Não", "Sim"},
		{"Bia", "bia@x.test", "", "", "", "sim", "não", "não", "não"},
		{"Caio", "caio@x.test", "", "", "", "yes", "x", "", ""},
		{"Duda", "duda@x.test", "", "", "", "1", "1", "0", "1"},
		{"", "", "", "", "", "", "", "", ""}, // a linha vazia no meio não encerra
		{"Edu", "edu@x.test", "", "", "", "TRUE", "TRUE", "TRUE", "FALSE"},
		{"Gil", "gil@x.test", "", "", "", "", "n", "s", "s"},
		{"Hugo", "hugo@x.test", "", "", "", "não", "", "", ""},        // não recebeu
		{"Ivo", "ivo@x.test", "", "", "", "não", "sim", "", ""},       // não recebeu, mas clicou: incoerente
		{"Lia", "lia@x.test", "", "", "", "sim", "talvez", "", ""},    // valor desconhecido
		{"Sem e-mail", "", "", "", "", "sim", "sim", "", ""},          // sem identificação
		{"Ana", "ana@x.test", "", "", "", "sim", "sim", "não", "não"}, // repetida: soma o que fez
	}
	x, err := Planilha("Campanha <1>", linhas)
	if err != nil {
		t.Fatal(err)
	}
	var csv []string
	for _, l := range linhas {
		csv = append(csv, strings.Join(l, ";"))
	}
	for n, b := range map[string][]byte{"excel": x, "csv": []byte("\xef\xbb\xbf" + strings.Join(csv, "\r\n"))} {
		r, err := ResultadosPhishing(b)
		if err != nil {
			t.Fatal(n, err)
		}
		var s []string
		for _, p := range r.Pessoas {
			s = append(s, p.Email[:strings.Index(p.Email, "@")]+":"+p.Situacao())
		}
		if v := strings.Join(s, " "); v != "ana:clicou_reportou bia:ignorou caio:clicou duda:clicou_reportou edu:informou gil:informou_reportou" || fmt.Sprint(r.Ignoradas) != "[{10 ivo@x.test resposta} {11 lia@x.test resposta} {12  email}]" || r.SemReceber != 1 {
			t.Error(n, v, r.Ignoradas, r.SemReceber)
		}
		if p := r.Pessoas[0]; p.Nome != "Ana" || p.Departamento != "Finanças" || p.Localizacao != "São Paulo" || p.Gestor != "Rui" {
			t.Errorf("%s: %+v", n, p)
		}
	}
	// só as obrigatórias, em inglês e em outra ordem
	r, err := ResultadosPhishing([]byte("Reported,Clicked,Submitted data,Email\nyes,no,no,a@x.test\n"))
	if err != nil || len(r.Pessoas) != 1 || r.Pessoas[0].Situacao() != "reportou" {
		t.Error(r, err)
	}
	for b, quer := range map[string]error{
		"Email,Resultado\na@x.test,clicou\n":                        ErrColunas,
		"Email,Clicou,Submeteu dados,Reportou\na@x.test,talvez,,\n": ErrVazio,
		"\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1resto":                     ErrAntigo,
	} {
		if _, err := ResultadosPhishing([]byte(b)); err != quer {
			t.Errorf("%q: %v", b, err)
		}
	}
	for _, x := range []Phishing{{}, {Reportou: true}, {Clicou: true}, {Clicou: true, Reportou: true}, {Informou: true}, {Informou: true, Clicou: true, Reportou: true}} {
		if !slices.Contains(Situacoes, x.Situacao()) {
			t.Error("situação sem pontos:", x.Situacao())
		}
	}
}

// Formatos que o Excel grava: textos compartilhados, trechos com formatação, lógico, linha pulada e tabela em outra aba.
func TestExcelDeVerdade(t *testing.T) {
	aba := `<worksheet><sheetData><row r="1"><c r="B1" t="s"><v>0</v></c><c r="D1" t="s"><v>1</v></c><c r="E1" t="inlineStr"><is><t>Submeteu dados</t></is></c><c r="F1" t="s"><v>2</v></c></row>
		<row r="3"><c r="B3" t="s"><v>3</v></c><c r="D3" t="b"><v>1</v></c><c r="E3" t="b"><v>0</v></c><c r="F3"><v>1</v></c><c r="XFD3"><v>9</v></c></row><row r="1048576"><c r="A1048576" s="1"/></row></sheetData></worksheet>`
	textos := `<sst><si><t>E-mail</t></si><si><r><t>Cli</t></r><r><t>cou</t></r><rPh><t>x</t></rPh></si><si><t>Reportou?</t></si><si><t>a@x.test</t></si></sst>`
	r, err := ResultadosPhishing(zipar(t, "xl/worksheets/sheet10.xml", aba, "xl/worksheets/sheet2.xml", `<worksheet><sheetData><row><c t="str"><v>Resumo</v></c></row></sheetData></worksheet>`, "xl/sharedStrings.xml", textos))
	if err != nil || len(r.Pessoas) != 1 || r.Pessoas[0].Situacao() != "clicou_reportou" {
		t.Error(r, err)
	}
	// o relatório do Teams salvo como Excel também para na linha pulada, antes da segunda tabela
	teams := func(l ...string) string {
		s := `<worksheet><sheetData>`
		for i, x := range l {
			if x == "" {
				continue
			}
			s += fmt.Sprintf(`<row r="%d">`, i+1)
			for _, v := range strings.Split(x, ",") {
				s += `<c t="inlineStr"><is><t>` + v + `</t></is></c>`
			}
			s += `</row>`
		}
		return s + `</sheetData></worksheet>`
	}
	p, _, err := PresencasTeams(zipar(t, "xl/worksheets/sheet1.xml", teams("Resumo", "", "Nome,Duração,E-mail", "Ana,40m,ana@x.test", "", "Nome,Duração,E-mail", "Ana,40m,ana@x.test")))
	if err != nil || len(p) != 1 || p[0].Segundos != 2400 {
		t.Error(p, err)
	}
}

func TestExcelMalicioso(t *testing.T) {
	aba := func(s string) []byte {
		return zipar(t, "xl/worksheets/sheet1.xml", `<worksheet><sheetData>`+s+`</sheetData></worksheet>`)
	}
	muitas := make([]string, 0, 2*(maxPartes+1))
	for i := range maxPartes + 1 {
		muitas = append(muitas, fmt.Sprint(i), "")
	}
	for n, b := range map[string][]byte{
		"bomba":            aba(`<row><c><v>` + strings.Repeat("0", maxAberto) + `</v></c></row>`),
		"muitos textos":    zipar(t, "xl/sharedStrings.xml", `<sst>`+strings.Repeat("<si/>", maxTextos+1)+`</sst>`, "xl/worksheets/sheet1.xml", "<a/>"),
		"muitas linhas":    aba(strings.Repeat(`<row><c><v>1</v></c></row>`, maxLinhas+1001)),
		"muitas partes":    zipar(t, muitas...),
		"texto ausente":    aba(`<row><c t="s"><v>7</v></c></row>`),
		"texto negativo":   aba(`<row><c t="s"><v>-1</v></c></row>`),
		"xml quebrado":     aba(`<row><c>`),
		"entidade":         zipar(t, "xl/worksheets/sheet1.xml", `<!DOCTYPE a [<!ENTITY e SYSTEM "file:///etc/passwd">]><worksheet><row><c><v>&e;</v></c></row></worksheet>`),
		"zip sem abas":     zipar(t, "outro.txt", "x"),
		"zip interrompido": aba("")[:40],
	} {
		if _, err := ResultadosPhishing(b); err != ErrCSV {
			t.Error(n, err)
		}
	}
	// linhas e colunas vazias não ocupam memória nem contam como dados
	if _, err := ResultadosPhishing(aba(strings.Repeat("<row/>", 100000))); err != ErrColunas {
		t.Error(err)
	}
	for ref, quer := range map[string]int{"A1": 0, "Z9": 25, "AB12": 27, "XFD1": 16383, "": -1, "1": -1} {
		if n := colunaDe(ref); n != quer {
			t.Error(ref, n)
		}
	}
	if colunaDe(strings.Repeat("Z", 1000)) < maxColunas {
		t.Error("coluna absurda")
	}
}

// Arquivos adulterados não derrubam nem travam a leitura. O fuzz do Go não rende com zip; estas mutações são sempre as mesmas.
func TestExcelAdulterado(t *testing.T) {
	x, err := Planilha("a", [][]string{cabPhishing, {"Ana", "a@x.test"}})
	if err != nil {
		t.Fatal(err)
	}
	g := rand.New(rand.NewPCG(1, 2))
	for range 5000 {
		y := bytes.Clone(x)
		for range 1 + g.IntN(6) {
			y[g.IntN(len(y))] = byte(g.Int())
		}
		_, _ = ResultadosPhishing(y[:g.IntN(len(y)+1)])
		_, _, _ = PresencasTeams(y)
	}
}
