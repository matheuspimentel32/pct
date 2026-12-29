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

// Motivos de recusa de um arquivo, para a tela explicar.
var (
	ErrCSV     = errors.New("arquivo ilegível")
	ErrColunas = errors.New("colunas obrigatórias não encontradas")
	ErrVazio   = errors.New("nenhuma linha com e-mail")
)

const maxLinhas = 20000

// linha guarda o número que ela tem no arquivo, para a tela dizer qual foi ignorada.
type linha struct {
	N int
	C []string
}

// Ignorada é uma linha do arquivo que não pôde ser aproveitada.
type Ignorada struct {
	Linha  int    `json:"l"`
	Email  string `json:"e,omitempty"`
	Motivo string `json:"m"`
}

// Motivos de uma linha ignorada.
const (
	SemEmail    = "email"
	SemDuracao  = "duracao"
	SemNota     = "nota"
	SemResposta = "resposta"
)

func ignorar(l linha, motivo string) Ignorada { return Ignorada{l.N, curto(l.C[0]), motivo} }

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

func titulo(s string) string {
	return strings.TrimRight(strings.TrimSpace(semAcento.Replace(strings.ToLower(s))), "?: ")
}

// leitura diz o que procurar no arquivo. Cada coluna aceita vários nomes; a opcional que falta vem vazia.
type leitura struct {
	colunas, opcionais [][]string
	ateVazia           bool // a linha vazia encerra a tabela: o relatório do Teams tem outra depois
}

// posicoes procura as colunas numa linha. Devolve -1 na opcional que falta e nil se faltar uma obrigatória.
func (m leitura) posicoes(cab []string) []int {
	pos := make([]int, 0, len(m.colunas)+len(m.opcionais))
	for i, nomes := range slices.Concat(m.colunas, m.opcionais) {
		c := slices.IndexFunc(cab, func(v string) bool {
			v = titulo(v)
			return slices.ContainsFunc(nomes, func(n string) bool { return v == n || strings.HasPrefix(v, n+" (") })
		})
		if c < 0 && i < len(m.colunas) {
			return nil
		}
		pos = append(pos, c)
	}
	return pos
}

// recortar deixa só as colunas pedidas, na ordem pedida.
func recortar(dados []linha, pos []int) []linha {
	saida := make([]linha, 0, len(dados))
	for _, d := range dados {
		l := linha{d.N, make([]string, len(pos))}
		for c, p := range pos {
			if p >= 0 && p < len(d.C) {
				l.C[c] = strings.TrimSpace(d.C[p])
			}
		}
		saida = append(saida, l)
	}
	return saida
}

// corpo devolve as linhas da tabela, sem as vazias.
func corpo[T any](m leitura, l []T, vazia func(T) bool) ([]T, error) {
	var r []T
	for _, x := range l {
		if vazia(x) {
			if m.ateVazia && len(r) > 0 {
				break
			}
			continue
		}
		r = append(r, x)
	}
	if len(r) > maxLinhas {
		return nil, ErrCSV
	}
	return r, nil
}

// tabela acha a linha de títulos, em Excel ou CSV, e devolve as linhas da primeira tabela que tem todas as colunas pedidas.
func (m leitura) tabela(b []byte) ([]linha, error) {
	switch {
	case ehAntigo(b):
		return nil, ErrAntigo
	case ehPlanilha(b):
		return m.doExcel(b)
	}
	return m.doCSV(b)
}

func (m leitura) doExcel(b []byte) ([]linha, error) {
	l, err := abas(b)
	if err != nil {
		return nil, err
	}
	for _, aba := range l {
		for i, cab := range aba {
			if pos := m.posicoes(cab.C); pos != nil {
				dados, err := corpo(m, aba[i+1:], func(x linha) bool { return len(x.C) == 0 })
				return recortar(dados, pos), err
			}
		}
	}
	return nil, ErrColunas
}

func (m leitura) doCSV(b []byte) ([]linha, error) {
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
		cab, err := ler([]string{l}, sep)
		if err != nil || len(cab) != 1 {
			continue
		}
		pos := m.posicoes(cab[0].C)
		if pos == nil {
			continue
		}
		type numerada struct {
			n int
			s string
		}
		resto := make([]numerada, 0, len(linhas)-i-1)
		for k, s := range linhas[i+1:] {
			resto = append(resto, numerada{i + 2 + k, s})
		}
		cheias, err := corpo(m, resto, func(x numerada) bool { return strings.TrimSpace(strings.Trim(x.s, string(sep))) == "" })
		if err != nil {
			return nil, err
		}
		textos := make([]string, len(cheias))
		for k, x := range cheias {
			textos[k] = x.s
		}
		dados, err := ler(textos, sep)
		if err != nil {
			return nil, ErrCSV
		}
		for k := range dados {
			dados[k].N = cheias[dados[k].N-1].n // de volta ao número no arquivo, contando as vazias
		}
		return recortar(dados, pos), nil
	}
	return nil, ErrColunas
}

// ler separa as colunas. Um texto entre aspas pode ocupar várias linhas: vale o número da primeira.
func ler(textos []string, sep rune) ([]linha, error) {
	r := csv.NewReader(strings.NewReader(strings.Join(textos, "\n")))
	r.Comma, r.FieldsPerRecord, r.LazyQuotes = sep, -1, true
	var l []linha
	for {
		c, err := r.Read()
		if err == io.EOF {
			return l, nil
		}
		if err != nil {
			return nil, err
		}
		n, _ := r.FieldPos(0)
		l = append(l, linha{n, c})
	}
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

var emailOK = regexp.MustCompile(`^[^\s@<>",;]+@[^\s@<>",;]+$`)

// EmailValido confere só o formato e o tamanho.
func EmailValido(e string) bool { return len(e) <= 254 && emailOK.MatchString(e) }

// PresencasTeams soma as entradas de cada pessoa e diz quais linhas ficaram de fora.
func PresencasTeams(b []byte) ([]Presenca, []Ignorada, error) {
	l, err := leitura{ateVazia: true, colunas: [][]string{
		{"email", "endereco de email", "email address", "participant id", "id do participante"},
		{"duration", "duracao", "inmeeting duration", "duracao da reuniao", "duracao na reuniao", "duracao em reuniao"},
	}}.tabela(b)
	if err != nil {
		return nil, nil, err
	}
	soma := map[string]int{}
	var ordem []string
	var fora []Ignorada
	for _, x := range l {
		e := strings.ToLower(x.C[0])
		s, ok := SegundosDe(x.C[1])
		if !EmailValido(e) {
			fora = append(fora, ignorar(x, SemEmail))
			continue
		}
		if !ok {
			fora = append(fora, ignorar(x, SemDuracao))
			continue
		}
		if _, tem := soma[e]; !tem {
			ordem = append(ordem, e)
		}
		soma[e] += s
	}
	if len(ordem) == 0 {
		return nil, fora, ErrVazio
	}
	r := make([]Presenca, len(ordem))
	for i, e := range ordem {
		r[i] = Presenca{e, soma[e]}
	}
	return r, fora, nil
}

// Nota é um resultado antigo do Forms ou SharePoint.
type Nota struct {
	Email   string `json:"e"`
	Acertos int    `json:"a"`
	Total   int    `json:"t"`
}

// Notas lê as colunas e-mail, acertos e total. Se a pessoa aparece mais de uma vez, vale o melhor resultado.
func Notas(b []byte) ([]Nota, []Ignorada, error) {
	l, err := leitura{colunas: [][]string{
		{"email", "endereco de email", "email address"},
		{"acertos", "pontos", "correct", "correct answers", "score", "points"},
		{"total", "total de questoes", "maximo", "total points", "questions"},
	}}.tabela(b)
	if err != nil {
		return nil, nil, err
	}
	pos := map[string]int{}
	var r []Nota
	var fora []Ignorada
	for _, x := range l {
		e := strings.ToLower(x.C[0])
		a, err1 := strconv.Atoi(x.C[1])
		t, err2 := strconv.Atoi(x.C[2])
		if !EmailValido(e) {
			fora = append(fora, ignorar(x, SemEmail))
			continue
		}
		if err1 != nil || err2 != nil || t < 1 || t > 1000 || a < 0 || a > t {
			fora = append(fora, ignorar(x, SemNota))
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
		return nil, fora, ErrVazio
	}
	return r, fora, nil
}

// CelulaSegura impede que a planilha execute o texto como fórmula.
func CelulaSegura(s string) string {
	if t := strings.TrimLeft(s, " "); t != "" && strings.ContainsRune("=+-@\t\r", rune(t[0])) {
		return "'" + s
	}
	return s
}
