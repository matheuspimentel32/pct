package regras

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Motivos de recusa de um CSV, para a tela explicar.
var (
	ErrCSV     = errors.New("arquivo ilegível")
	ErrColunas = errors.New("colunas obrigatórias não encontradas")
	ErrVazio   = errors.New("nenhuma linha com e-mail")
)

const maxLinhas = 20000

// textoDe converte o arquivo para UTF-8. O relatório do Teams vem em UTF-16 e o Excel antigo salva em Latin-1.
func textoDe(b []byte) string {
	par := func(f func(a, b byte) uint16) string {
		u := make([]uint16, 0, len(b)/2)
		for i := 2; i+1 < len(b); i += 2 {
			u = append(u, f(b[i], b[i+1]))
		}
		return string(utf16.Decode(u))
	}
	switch {
	case bytes.HasPrefix(b, []byte{0xff, 0xfe}):
		return par(func(a, b byte) uint16 { return uint16(a) | uint16(b)<<8 })
	case bytes.HasPrefix(b, []byte{0xfe, 0xff}):
		return par(func(a, b byte) uint16 { return uint16(b) | uint16(a)<<8 })
	}
	b = bytes.TrimPrefix(b, []byte{0xef, 0xbb, 0xbf})
	if utf8.Valid(b) {
		return string(b)
	}
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

var semAcento = strings.NewReplacer("á", "a", "à", "a", "â", "a", "ã", "a", "é", "e", "ê", "e", "í", "i", "ó", "o", "ô", "o", "õ", "o", "ú", "u", "ç", "c", "-", "", "_", " ")

func titulo(s string) string { return strings.TrimSpace(semAcento.Replace(strings.ToLower(s))) }

// tabela acha a linha de títulos e devolve as linhas da primeira tabela que tem todas as colunas pedidas.
// Cada coluna aceita vários nomes. O relatório do Teams tem um resumo antes e outra tabela depois.
func tabela(b []byte, colunas [][]string) ([][]string, error) {
	t := strings.ReplaceAll(textoDe(b), "\r\n", "\n")
	if strings.ContainsRune(t, 0) {
		return nil, ErrCSV
	}
	linhas := strings.Split(t, "\n")
	for i, l := range linhas {
		sep := ','
		for _, s := range []rune{'\t', ';'} {
			if strings.ContainsRune(l, s) {
				sep = s
				break
			}
		}
		cab, err := ler(l, sep)
		if err != nil || len(cab) != 1 {
			continue
		}
		pos := make([]int, len(colunas))
		achou := true
		for c, nomes := range colunas {
			pos[c] = slices.IndexFunc(cab[0], func(v string) bool {
				v = titulo(v)
				return slices.ContainsFunc(nomes, func(n string) bool { return v == n || strings.HasPrefix(v, n+" (") })
			})
			achou = achou && pos[c] >= 0
		}
		if !achou {
			continue
		}
		var corpo []string
		for _, x := range linhas[i+1:] {
			if strings.TrimSpace(strings.Trim(x, string(sep))) == "" {
				if len(corpo) > 0 {
					break // linha vazia encerra a tabela
				}
				continue
			}
			corpo = append(corpo, x)
		}
		if len(corpo) > maxLinhas {
			return nil, ErrCSV
		}
		dados, err := ler(strings.Join(corpo, "\n"), sep)
		if err != nil {
			return nil, ErrCSV
		}
		saida := make([][]string, 0, len(dados))
		for _, d := range dados {
			linha := make([]string, len(pos))
			for c, p := range pos {
				if p < len(d) {
					linha[c] = strings.TrimSpace(d[p])
				}
			}
			saida = append(saida, linha)
		}
		return saida, nil
	}
	return nil, ErrColunas
}

func ler(s string, sep rune) ([][]string, error) {
	r := csv.NewReader(strings.NewReader(s))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = sep, -1, true
	l, err := r.ReadAll()
	if err == io.EOF {
		err = nil
	}
	return l, err
}

var (
	partesTempo = regexp.MustCompile(`(\d+)\s*(h|hr|hrs|hora|horas|hour|hours|m|min|mins|minuto|minutos|minute|minutes|s|seg|segundo|segundos|sec|secs|second|seconds)\b`)
	relogio     = regexp.MustCompile(`^(\d{1,3}):(\d{2})(?::(\d{2}))?$`)
)

// SegundosDe entende as durações do Teams: "1h 5m 3s", "45 min", "01:05:03".
func SegundosDe(s string) (int, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if m := relogio.FindStringSubmatch(s); m != nil {
		a, _ := strconv.Atoi(m[1])
		b, _ := strconv.Atoi(m[2])
		if m[3] == "" {
			return a*3600 + b*60, true // sem segundos, o Excel mostra horas e minutos
		}
		c, _ := strconv.Atoi(m[3])
		return a*3600 + b*60 + c, true
	}
	l := partesTempo.FindAllStringSubmatch(s, -1)
	if len(l) == 0 || strings.Trim(partesTempo.ReplaceAllString(s, ""), " ,.e") != "" {
		return 0, false
	}
	total := 0
	for _, m := range l {
		n, err := strconv.Atoi(m[1])
		if err != nil || n > 100000 {
			return 0, false
		}
		switch m[2][0] {
		case 'h':
			n *= 3600
		case 'm':
			n *= 60
		}
		total += n
	}
	return total, true
}

// Presenca é o total de uma pessoa no relatório do Teams.
type Presenca struct {
	Email    string `json:"e"`
	Segundos int    `json:"s"`
}

var emailOK = regexp.MustCompile(`^[^\s@<>"]+@[^\s@<>"]+$`)

// PresencasTeams soma as entradas de cada pessoa.
func PresencasTeams(b []byte) ([]Presenca, error) {
	l, err := tabela(b, [][]string{
		{"email", "endereco de email", "email address", "participant id", "id do participante"},
		{"duration", "duracao", "inmeeting duration", "duracao da reuniao", "duracao na reuniao", "duracao em reuniao"},
	})
	if err != nil {
		return nil, err
	}
	soma := map[string]int{}
	var ordem []string
	for _, x := range l {
		e := strings.ToLower(x[0])
		s, ok := SegundosDe(x[1])
		if !emailOK.MatchString(e) || !ok {
			continue
		}
		if _, tem := soma[e]; !tem {
			ordem = append(ordem, e)
		}
		soma[e] += s
	}
	if len(ordem) == 0 {
		return nil, ErrVazio
	}
	r := make([]Presenca, len(ordem))
	for i, e := range ordem {
		r[i] = Presenca{e, soma[e]}
	}
	return r, nil
}

// Nota é um resultado antigo do Forms ou SharePoint.
type Nota struct {
	Email   string `json:"e"`
	Acertos int    `json:"a"`
	Total   int    `json:"t"`
}

// Notas lê as colunas e-mail, acertos e total. Se a pessoa aparece mais de uma vez, vale o melhor resultado.
func Notas(b []byte) ([]Nota, error) {
	l, err := tabela(b, [][]string{
		{"email", "endereco de email", "email address"},
		{"acertos", "pontos", "correct", "correct answers", "score", "points"},
		{"total", "total de questoes", "maximo", "total points", "questions"},
	})
	if err != nil {
		return nil, err
	}
	pos := map[string]int{}
	var r []Nota
	for _, x := range l {
		e := strings.ToLower(x[0])
		a, err1 := strconv.Atoi(x[1])
		t, err2 := strconv.Atoi(x[2])
		if !emailOK.MatchString(e) || err1 != nil || err2 != nil || t < 1 || t > 1000 || a < 0 || a > t {
			continue
		}
		if i, tem := pos[e]; tem {
			if a*r[i].Total > r[i].Acertos*t {
				r[i] = Nota{e, a, t}
			}
			continue
		}
		pos[e] = len(r)
		r = append(r, Nota{e, a, t})
	}
	if len(r) == 0 {
		return nil, ErrVazio
	}
	return r, nil
}

// CelulaSegura impede que a planilha execute o texto como fórmula.
func CelulaSegura(s string) string {
	if t := strings.TrimLeft(s, " "); t != "" && strings.ContainsRune("=+-@\t\r", rune(t[0])) {
		return "'" + s
	}
	return s
}

// Phishing é o resultado de uma pessoa em uma campanha simulada.
type Phishing struct {
	Email     string `json:"e"`
	Resultado string `json:"r"`
}

// gravidade ordena os resultados: se a mesma pessoa aparece mais de uma vez, vale o mais grave.
var gravidade = map[string]int{"ignorou": 1, "reportou": 2, "clicou": 3, "informou": 4}

var nomesResultado = map[string]string{
	"reportou": "reportou", "reported": "reportou", "ignorou": "ignorou", "ignored": "ignorou", "clicou": "clicou", "clicked": "clicou",
	"informou": "informou", "informou dados": "informou", "submitted data": "informou",
}

// ResultadosPhishing lê as colunas e-mail e resultado. Devolve também quantas linhas não foram entendidas.
func ResultadosPhishing(b []byte) (r []Phishing, ruins int, err error) {
	l, err := tabela(b, [][]string{{"email", "endereco de email", "email address"}, {"resultado", "result"}})
	if err != nil {
		return nil, 0, err
	}
	pos := map[string]int{}
	for _, x := range l {
		e, v := strings.ToLower(x[0]), nomesResultado[titulo(x[1])]
		if !emailOK.MatchString(e) || v == "" {
			ruins++
			continue
		}
		if i, tem := pos[e]; tem {
			if gravidade[v] > gravidade[r[i].Resultado] {
				r[i].Resultado = v
			}
			continue
		}
		pos[e] = len(r)
		r = append(r, Phishing{e, v})
	}
	if len(r) == 0 {
		return nil, ruins, ErrVazio
	}
	return r, ruins, nil
}
