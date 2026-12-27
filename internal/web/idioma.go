package web

import (
	"embed"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // o fuso funciona mesmo em servidor sem a base de fusos
)

//go:embed textos/*.json
var arqTextos embed.FS

const (
	ptBR = "pt-BR"
	enUS = "en-US"
)

var (
	textos = map[string]map[string]string{ptBR: carregarTextos(ptBR), enUS: carregarTextos(enUS)}
	fuso   = func() *time.Location {
		l, err := time.LoadLocation("America/Sao_Paulo")
		if err != nil {
			panic(err)
		}
		return l
	}()
)

func carregarTextos(l string) map[string]string {
	b, err := arqTextos.ReadFile("textos/" + l + ".json")
	if err != nil {
		panic(err)
	}
	m := map[string]string{}
	if err := json.Unmarshal(b, &m); err != nil {
		panic(err)
	}
	return m
}

// Idioma traduz textos e formata datas.
type Idioma string

// T devolve o texto da chave, trocando {0}, {1}... pelos argumentos. O resultado é texto, nunca HTML.
func (l Idioma) T(chave string, args ...any) string {
	s, ok := textos[string(l)][chave]
	if !ok {
		return "[" + chave + "]"
	}
	for i, a := range args {
		s = strings.ReplaceAll(s, "{"+strconv.Itoa(i)+"}", fmt.Sprint(semPonteiro(a)))
	}
	return s
}

// semPonteiro evita que uma coluna opcional apareça na tela como endereço de memória.
func semPonteiro(a any) any {
	if v := reflect.ValueOf(a); v.Kind() == reflect.Pointer && !v.IsNil() {
		return v.Elem().Interface()
	}
	return a
}

// N escolhe entre singular (chave.um) e plural (chave.n).
func (l Idioma) N(chave string, n int, args ...any) string {
	args = append([]any{n}, args...)
	if n == 1 {
		return l.T(chave+".um", args...)
	}
	return l.T(chave+".n", args...)
}

// Data formata um dia, sem hora.
func (l Idioma) Data(t any) string {
	d, ok := comoData(t)
	if !ok {
		return "–"
	}
	if l == enUS {
		return d.Format("01/02/2006")
	}
	return d.Format("02/01/2006")
}

// Hora formata um instante no fuso do sistema.
func (l Idioma) Hora(t any) string {
	d, ok := comoData(t)
	if !ok {
		return l.T("nenhum")
	}
	if l == enUS {
		return d.In(fuso).Format("01/02/2006 3:04 PM")
	}
	return d.In(fuso).Format("02/01/2006 15:04")
}

// Segundo formata um instante com os segundos, como a auditoria pede.
func (l Idioma) Segundo(t time.Time) string {
	if l == enUS {
		return t.In(fuso).Format("01/02/2006 3:04:05 PM")
	}
	return t.In(fuso).Format("02/01/2006 15:04:05")
}

// Mes devolve o nome do mês (1 a 12).
func (l Idioma) Mes(m int) string { return l.T("mes." + strconv.Itoa(m)) }

// MesAno devolve, por exemplo, "Dezembro 2026".
func (l Idioma) MesAno(t time.Time) string {
	return l.Mes(int(t.Month())) + " " + strconv.Itoa(t.Year())
}

// Ordinal devolve a posição no ranking.
func (l Idioma) Ordinal(n int) string { return l.T("ordinal", n) }

// Nome escolhe o nome em inglês quando existe.
func (l Idioma) Nome(pt, en string) string {
	if l == enUS && en != "" {
		return en
	}
	return pt
}

// Pontos mostra o valor com sinal.
func (l Idioma) Pontos(n int) string { return fmt.Sprintf("%+d", n) }

// ISO é o formato dos campos de data do HTML.
func (l Idioma) ISO(t any) string {
	d, ok := comoData(t)
	if !ok {
		return ""
	}
	return d.Format("2006-01-02")
}

func comoData(t any) (time.Time, bool) {
	switch v := t.(type) {
	case time.Time:
		return v, !v.IsZero()
	case *time.Time:
		if v != nil {
			return *v, !v.IsZero()
		}
	}
	return time.Time{}, false
}

// idiomaDoPedido usa a escolha guardada no cookie e, sem ela, a preferência do navegador.
func idiomaDoPedido(r *http.Request) Idioma {
	if c, err := r.Cookie("idioma"); err == nil {
		if _, ok := textos[c.Value]; ok {
			return Idioma(c.Value)
		}
	}
	for _, p := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if strings.HasPrefix(p, "pt") {
			return ptBR
		}
		if strings.HasPrefix(p, "en") {
			return enUS
		}
	}
	return ptBR
}
