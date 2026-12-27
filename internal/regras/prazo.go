// Package regras tem os cálculos do PCT, sem banco nem rede.
package regras

import "time"

// Periodo é um intervalo de dias, com as duas pontas incluídas.
type Periodo struct{ Inicio, Fim time.Time }

const dia = 24 * time.Hour

// Vencimento soma o prazo à data base, sem contar os dias de ausência.
func Vencimento(base time.Time, prazo int, ausencias []Periodo) time.Time {
	d := base
	for prazo > 0 {
		d = d.Add(dia)
		fora := false
		for _, a := range ausencias {
			if !d.Before(a.Inicio) && !d.After(a.Fim) {
				fora = true
				break
			}
		}
		if !fora {
			prazo--
		}
	}
	return d
}

// Estados de um treinamento para uma pessoa.
const (
	Concluido = "concluido"
	Pendente  = "pendente"
	Atrasado  = "atrasado"
	Opcional  = "opcional" // opcional ainda não feito: nunca fica pendente
)

// Caso reúne o que define a situação de uma pessoa em um treinamento.
type Caso struct {
	Nivel           string
	Prazo, Validade int
	Turma, Admissao time.Time  // admissão pode ser zero
	Ultima          *time.Time // dia da última conclusão válida
	Ausencias       []Periodo
	Janela          int // dias de antecedência da renovação
}

// Situacao é o resultado para um dia.
type Situacao struct {
	Estado    string
	Vence     *time.Time // prazo de quem precisa fazer um obrigatório
	ValidoAte *time.Time // fim da validade da última conclusão, mesmo já passada
	Renovar   bool       // concluído, mas já pode refazer
	Refazer   bool       // já concluiu e a validade acabou
}

// Falta diz se está pendente ou atrasado.
func (s Situacao) Falta() bool { return s.Estado == Pendente || s.Estado == Atrasado }

// PodeFazer diz se há algo a concluir hoje.
func (s Situacao) PodeFazer() bool { return s.Estado != Concluido || s.Renovar }

// InicioRenovacao é o primeiro dia em que a renovação fica disponível. Em validade curta, a metade do período.
// Com janela zero não há renovação antecipada: só depois que a validade acaba.
func InicioRenovacao(validoAte time.Time, validade, janela int) time.Time {
	if janela == 0 {
		return validoAte.Add(dia)
	}
	return validoAte.Add(-time.Duration(min(janela, validade/2)) * dia)
}

// Tipos de aviso por e-mail.
const (
	AvisoVenceu   = "venceu"   // a validade acabou
	AvisoValidade = "validade" // a validade está acabando
	AvisoPrazo    = "prazo"    // o prazo de um obrigatório está acabando
)

// Avisos diz quais e-mails cabem hoje. Opcional nunca gera aviso. Em prazo curto, o lembrete sai na metade.
func (s Situacao) Avisos(nivel string, prazo, diasPrazo int, hoje time.Time) (l []string) {
	if nivel == "opcional" {
		return nil
	}
	if s.Refazer {
		l = append(l, AvisoVenceu)
	}
	if s.Renovar {
		l = append(l, AvisoValidade)
	}
	if s.Vence != nil && s.Estado == Pendente && diasPrazo > 0 && !hoje.Before(s.Vence.Add(-time.Duration(min(diasPrazo, prazo/2))*dia)) {
		l = append(l, AvisoPrazo)
	}
	return l
}

// HoraDeAvisar diz se o instante, já no fuso local, está entre segunda e sexta, das 8h às 18h.
func HoraDeAvisar(t time.Time) bool {
	return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday && t.Hour() >= 8 && t.Hour() < 18
}

// Situar calcula a situação em um dia.
func Situar(c Caso, hoje time.Time) Situacao {
	var s Situacao
	base := c.Turma
	if c.Admissao.After(base) {
		base = c.Admissao
	}
	if c.Ultima != nil {
		ate := c.Ultima.Add(time.Duration(c.Validade) * dia)
		s.ValidoAte = &ate
		if !hoje.After(ate) {
			s.Estado = Concluido
			s.Renovar = !hoje.Before(InicioRenovacao(ate, c.Validade, c.Janela))
			return s
		}
		s.Refazer = true
		if ate.After(base) {
			base = ate
		}
	}
	switch c.Nivel {
	case "opcional":
		s.Estado = Opcional
	case "recomendado":
		s.Estado = Pendente
	default:
		v := Vencimento(base, c.Prazo, c.Ausencias)
		s.Vence, s.Estado = &v, Pendente
		if hoje.After(v) {
			s.Estado = Atrasado
		}
	}
	return s
}
