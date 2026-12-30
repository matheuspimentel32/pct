package regras

import (
	"strings"
	"unicode"
)

// Phishing é o que uma pessoa fez em uma campanha simulada, com os dados que vieram no arquivo.
type Phishing struct {
	Email, Nome, Departamento, Localizacao, Gestor string
	Clicou, Informou, Reportou                     bool
}

// Situacoes são todas as combinações possíveis, cada uma com pontos próprios. Quem informou dados também clicou.
var Situacoes = []string{"reportou", "ignorou", "clicou", "clicou_reportou", "informou", "informou_reportou"}

// Situacao junta os sinais numa das combinações.
func (x Phishing) Situacao() string {
	s := ""
	switch {
	case x.Informou:
		s = "informou"
	case x.Clicou:
		s = "clicou"
	case x.Reportou:
		return "reportou"
	default:
		return "ignorou"
	}
	if x.Reportou {
		s += "_reportou"
	}
	return s
}

// ArquivoPhishing é o resultado da leitura.
type ArquivoPhishing struct {
	Pessoas    []Phishing
	Ignoradas  []Ignorada // linhas não entendidas
	SemReceber int        // linhas de quem não recebeu a mensagem
}

var colunasPhishing = leitura{
	colunas: [][]string{
		{"email", "email do colaborador", "endereco de email", "email address", "employee email"},
		{"clicou", "clicou no phishing", "clicou no link", "clicked", "clicked the phishing", "clicked the link"},
		{"submeteu dados", "submeteu", "informou dados", "informou", "submitted data", "submitted"},
		{"reportou", "reportou o phishing", "reported", "reported the phishing"},
	},
	opcionais: [][]string{
		{"recebeu", "recebeu o phishing", "recebeu phishing", "received", "received the phishing"},
		{"nome", "nome do colaborador", "colaborador", "name", "employee name", "employee"},
		{"departamento", "department"},
		{"localizacao", "local", "location"},
		{"gestor", "nome do gestor", "manager", "manager name"},
	},
}

// simNao entende a resposta em português ou inglês. Vazio é não.
func simNao(s string) (sim, ok bool) {
	switch titulo(s) {
	case "sim", "s", "x", "1", "true", "verdadeiro", "yes", "y":
		return true, true
	case "", "nao", "n", "0", "false", "falso", "no":
		return false, true
	}
	return false, false
}

// curto tira caracteres de controle e corta o texto no tamanho que o banco aceita.
func curto(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return ' '
		}
		return r
	}, s)
	if r := []rune(s); len(r) > 200 {
		s = string(r[:200])
	}
	return strings.TrimSpace(s)
}

// ResultadosPhishing lê a planilha da campanha. Linhas repetidas da mesma pessoa somam o que ela fez.
func ResultadosPhishing(b []byte) (ArquivoPhishing, error) {
	var r ArquivoPhishing
	l, err := colunasPhishing.tabela(b)
	if err != nil {
		return r, err
	}
	pos := map[string]int{}
	for _, reg := range l {
		x := reg.C
		n := Phishing{Email: strings.ToLower(x[0]), Nome: curto(x[5]), Departamento: curto(x[6]), Localizacao: curto(x[7]), Gestor: curto(x[8])}
		var ok [4]bool
		n.Clicou, ok[0] = simNao(x[1])
		n.Informou, ok[1] = simNao(x[2])
		n.Reportou, ok[2] = simNao(x[3])
		recebeu, certo := simNao(x[4])
		if x[4] == "" {
			recebeu = true // sem a informação, quem está no arquivo recebeu
		}
		// quem não recebeu não pode ter feito nada com a mensagem
		ok[3] = certo && (recebeu || !n.Clicou && !n.Informou && !n.Reportou)
		if !EmailValido(n.Email) {
			r.Ignoradas = append(r.Ignoradas, ignorar(reg, SemEmail))
			continue
		}
		if ok != [4]bool{true, true, true, true} {
			r.Ignoradas = append(r.Ignoradas, ignorar(reg, SemResposta))
			continue
		}
		if !recebeu {
			r.SemReceber++
			continue
		}
		if i, tem := pos[n.Email]; tem {
			a := &r.Pessoas[i]
			a.Clicou, a.Informou, a.Reportou = a.Clicou || n.Clicou, a.Informou || n.Informou, a.Reportou || n.Reportou
			continue
		}
		pos[n.Email] = len(r.Pessoas)
		r.Pessoas = append(r.Pessoas, n)
	}
	if len(r.Pessoas) == 0 {
		return r, ErrVazio
	}
	return r, nil
}
