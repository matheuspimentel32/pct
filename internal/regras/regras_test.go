package regras

import (
	"bytes"
	"encoding/binary"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}
func dp(s string) *time.Time { t := d(s); return &t }

func TestVencimento(t *testing.T) {
	ferias := []Periodo{{d("2026-12-24"), d("2026-12-26")}, {d("2027-01-01"), d("2027-01-01")}}
	for _, c := range []struct {
		base  string
		prazo int
		a     []Periodo
		certo string
	}{
		{"2026-12-06", 30, nil, "2027-01-05"},
		{"2026-12-23", 30, ferias[:1], "2027-01-25"},
		{"2026-12-23", 1, ferias, "2026-12-27"},
		{"2026-12-30", 2, ferias, "2027-01-02"},
		{"2026-12-23", 1, []Periodo{{d("2026-12-20"), d("2026-12-25")}, {d("2026-12-24"), d("2026-12-28")}}, "2026-12-29"}, // períodos sobrepostos não contam em dobro
		{"2028-02-28", 1, nil, "2028-02-29"},
	} {
		if v := Vencimento(d(c.base), c.prazo, c.a); !v.Equal(d(c.certo)) {
			t.Errorf("%s + %d: %s, esperava %s", c.base, c.prazo, v.Format("2006-01-02"), c.certo)
		}
	}
}

func TestSituar(t *testing.T) {
	ob := Caso{Nivel: "obrigatorio", Prazo: 30, Validade: 365, Turma: d("2026-01-10"), Janela: 30}
	com := func(f func(*Caso)) Caso { c := ob; f(&c); return c }
	for _, c := range []struct {
		nome                         string
		caso                         Caso
		hoje, estado, vence, validoA string
		renovar, refazer             bool
	}{
		{"no último dia", ob, "2026-02-09", Pendente, "2026-02-09", "", false, false},
		{"dia seguinte", ob, "2026-02-10", Atrasado, "2026-02-09", "", false, false},
		{"admitido depois", com(func(c *Caso) { c.Admissao = d("2026-06-01") }), "2026-06-20", Pendente, "2026-07-01", "", false, false},
		{"admitido antes", com(func(c *Caso) { c.Admissao = d("2020-06-01") }), "2026-02-01", Pendente, "2026-02-09", "", false, false},
		{"concluído", com(func(c *Caso) { c.Ultima = dp("2026-01-15") }), "2026-12-15", Concluido, "", "2027-01-15", false, false},
		{"abre a renovação", com(func(c *Caso) { c.Ultima = dp("2026-01-15") }), "2026-12-16", Concluido, "", "2027-01-15", true, false},
		{"último dia válido", com(func(c *Caso) { c.Ultima = dp("2026-01-15") }), "2027-01-15", Concluido, "", "2027-01-15", true, false},
		{"venceu a validade", com(func(c *Caso) { c.Ultima = dp("2026-01-15") }), "2027-01-16", Pendente, "2027-02-14", "2027-01-15", false, true},
		{"renovação atrasada", com(func(c *Caso) { c.Ultima = dp("2026-01-15") }), "2027-02-15", Atrasado, "2027-02-14", "2027-01-15", false, true},
		{"validade curta antes da metade", com(func(c *Caso) { c.Ultima = dp("2026-06-01"); c.Validade = 10 }), "2026-06-05", Concluido, "", "2026-06-11", false, false},
		{"validade curta na metade", com(func(c *Caso) { c.Ultima = dp("2026-06-01"); c.Validade = 10 }), "2026-06-06", Concluido, "", "2026-06-11", true, false},
		{"recomendado não atrasa", com(func(c *Caso) { c.Nivel = "recomendado" }), "2030-01-01", Pendente, "", "", false, false},
		{"opcional nunca pende", com(func(c *Caso) { c.Nivel = "opcional" }), "2030-01-01", Opcional, "", "", false, false},
		{"opcional vencido", com(func(c *Caso) { c.Nivel = "opcional"; c.Ultima = dp("2020-01-01") }), "2030-01-01", Opcional, "", "2020-12-31", false, true},
	} {
		s := Situar(c.caso, d(c.hoje))
		f := func(p *time.Time) string {
			if p == nil {
				return ""
			}
			return p.Format("2006-01-02")
		}
		if s.Estado != c.estado || f(s.Vence) != c.vence || f(s.ValidoAte) != c.validoA || s.Renovar != c.renovar || s.Refazer != c.refazer {
			t.Errorf("%s: %s vence=%s válido=%s renovar=%v refazer=%v", c.nome, s.Estado, f(s.Vence), f(s.ValidoAte), s.Renovar, s.Refazer)
		}
	}
}

func bloco(tipo string, corpo []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(8+len(corpo)))
	return append(append(b, tipo...), corpo...)
}

func TestDuracaoMP4(t *testing.T) {
	m := make([]byte, 100)
	binary.BigEndian.PutUint32(m[12:], 1000)
	binary.BigEndian.PutUint32(m[16:], 90500)
	ftyp, moov := bloco("ftyp", []byte("isom0000")), bloco("moov", append(bloco("udta", nil), bloco("mvhd", m)...))
	bom := append(append(append([]byte{}, ftyp...), bloco("mdat", make([]byte, 50))...), moov...)
	if s, err := DuracaoMP4(bytes.NewReader(bom), int64(len(bom))); s != 90 || err != nil {
		t.Error(s, err)
	}
	v1 := make([]byte, 112)
	v1[0] = 1
	binary.BigEndian.PutUint32(v1[20:], 10)
	binary.BigEndian.PutUint64(v1[24:], 600)
	b1 := append(append([]byte{}, ftyp...), bloco("moov", bloco("mvhd", v1))...)
	if s, err := DuracaoMP4(bytes.NewReader(b1), int64(len(b1))); s != 60 || err != nil {
		t.Error("versão 1:", s, err)
	}
	enorme := append(append([]byte{}, ftyp...), 0, 0, 0, 1, 'm', 'o', 'o', 'v', 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	for n, r := range map[string][]byte{"vazio": nil, "texto": []byte("<html>oi</html>......."), "só ftyp": ftyp, "cortado": bom[:len(bom)-60], "tamanho falso": enorme,
		"escala zero": append(append([]byte{}, ftyp...), bloco("moov", bloco("mvhd", make([]byte, 100)))...), "tamanho mínimo": append(append([]byte{}, ftyp...), 0, 0, 0, 2, 'm', 'o', 'o', 'v')} {
		if _, err := DuracaoMP4(bytes.NewReader(r), int64(len(r))); err == nil {
			t.Error(n, "deveria ser recusado")
		}
	}
}

func FuzzDuracaoMP4(f *testing.F) {
	f.Add(append(bloco("ftyp", nil), bloco("moov", bloco("mvhd", make([]byte, 40)))...))
	f.Fuzz(func(t *testing.T, b []byte) { _, _ = DuracaoMP4(bytes.NewReader(b), int64(len(b))) })
}

func FuzzCSV(f *testing.F) {
	f.Add([]byte("email,duration\na@b,1h"))
	f.Add([]byte{0xff, 0xfe, 'a'})
	f.Fuzz(func(t *testing.T, b []byte) {
		_, _ = PresencasTeams(b)
		_, _ = Notas(b)
		_, _, _ = ResultadosPhishing(b)
	})
}

func TestTeams(t *testing.T) {
	novo := "1. Summary\nMeeting title\tTreino\nAttended participants\t2\n\n2. Participants\nName\tFirst Join\tLast Leave\tIn-Meeting Duration\tEmail\tParticipant ID (UPN)\tRole\n" +
		"Ana\t12/6/26, 9:00:00 AM\t12/6/26, 9:40:00 AM\t40m 10s\tANA@exemplo.test\tana@exemplo.test\tPresenter\n" +
		"Beto\tx\tx\t1h 2m\tbeto@exemplo.test\tbeto@exemplo.test\tAttendee\nExterno\tx\tx\t5m\t\t\tAttendee\n\n" +
		"3. In-Meeting Activities\nName\tJoin Time\tLeave Time\tDuration\tEmail\tRole\nAna\tx\tx\t40m 10s\tana@exemplo.test\tPresenter\n"
	u := []byte{0xff, 0xfe}
	for _, c := range utf16.Encode([]rune(novo)) {
		u = append(u, byte(c), byte(c>>8))
	}
	for n, b := range map[string][]byte{"utf-16": u, "utf-8": []byte(novo), "windows": []byte("\xef\xbb\xbf" + string(bytes.ReplaceAll([]byte(novo), []byte("\n"), []byte("\r\n"))))} {
		l, err := PresencasTeams(b)
		if err != nil || len(l) != 2 || l[0] != (Presenca{"ana@exemplo.test", 2410}) || l[1].Segundos != 3720 {
			t.Error(n, l, err)
		}
	}
	antigo := "Nome Completo;Hora de Ingresso;Hora de Saída;Duração;E-mail;Função\nAna;x;x;10 min;ana@exemplo.test;Participante\nAna;x;x;00:15:30;Ana@exemplo.test;Participante\n"
	if l, err := PresencasTeams([]byte(antigo)); err != nil || len(l) != 1 || l[0].Segundos != 1530 {
		t.Error("entradas somadas:", l, err)
	}
	for s, certo := range map[string]int{"1h 5m 3s": 3903, "45 min": 2700, "3s": 3, "1:30": 5400, "1 hora e 2 minutos": 3720} {
		if n, ok := SegundosDe(s); !ok || n != certo {
			t.Error(s, n, ok)
		}
	}
	for _, s := range []string{"", "x", "5 dias", "-5m", "1h xyz"} {
		if _, ok := SegundosDe(s); ok {
			t.Errorf("%q deveria ser recusado", s)
		}
	}
	if _, err := PresencasTeams([]byte("a,b\n1,2")); err != ErrColunas {
		t.Error(err)
	}
	if _, err := PresencasTeams([]byte("email,duracao\n=cmd,2m")); err != ErrVazio {
		t.Error(err)
	}
	if _, err := PresencasTeams([]byte("PK\x03\x04\x00\x00")); err == nil {
		t.Error("planilha xlsx deveria ser recusada")
	}
}

func TestNotas(t *testing.T) {
	l, err := Notas([]byte("E-mail,Acertos,Total\nana@exemplo.test,3,4\nANA@exemplo.test,4,4\nana@exemplo.test,1,4\nbeto@exemplo.test,5,4\ncaio@exemplo.test,0,4\n"))
	if err != nil || len(l) != 2 || l[0] != (Nota{"ana@exemplo.test", 4, 4}) {
		t.Error(l, err)
	}
}

func TestCelulaSegura(t *testing.T) {
	for v, certo := range map[string]string{"=1+1": "'=1+1", " =1": "' =1", "@x": "'@x", "-2": "'-2", "+5": "'+5", "Ana": "Ana", "": "", "\t=1": "'\t=1"} {
		if g := CelulaSegura(v); g != certo {
			t.Errorf("%q → %q", v, g)
		}
	}
}

func TestResultadosPhishing(t *testing.T) {
	l, ruins, err := ResultadosPhishing([]byte("Email,Result\na@x.test,Reported\nA@x.test,clicked\nb@x.test,submitted data\nc@x.test,talvez\nsem-email,clicked\n"))
	if err != nil || ruins != 2 || len(l) != 2 || l[0] != (Phishing{"a@x.test", "clicou"}) || l[1].Resultado != "informou" {
		t.Error(l, ruins, err)
	}
	if _, _, err := ResultadosPhishing([]byte("Email,Result\na@x.test,talvez\n")); err != ErrVazio {
		t.Error(err)
	}
}

func TestAvisos(t *testing.T) {
	d := func(s string) time.Time { x, _ := time.Parse("2006-01-02", s); return x }
	ult := d("2026-01-10")
	c := Caso{Nivel: "obrigatorio", Prazo: 30, Validade: 365, Turma: d("2025-01-01"), Ultima: &ult, Janela: 30}
	for dia, quer := range map[string]string{"2026-12-10": "", "2026-12-11": "validade", "2027-01-10": "validade", "2027-01-11": "venceu", "2027-02-01": "venceu", "2027-02-02": "venceu prazo", "2027-02-09": "venceu prazo", "2027-02-10": "venceu"} {
		if r := strings.Join(Situar(c, d(dia)).Avisos(c.Nivel, c.Prazo, 7, d(dia)), " "); r != quer {
			t.Errorf("%s: esperava %q, veio %q", dia, quer, r)
		}
	}
	if Situar(c, d("2027-02-05")).Avisos("opcional", 30, 7, d("2027-02-05")) != nil {
		t.Error("opcional não avisa")
	}
	for h, quer := range map[string]bool{"2026-12-28 07:59": false, "2026-12-28 08:00": true, "2026-12-25 17:59": true, "2026-12-25 18:00": false, "2026-12-26 10:00": false, "2026-12-27 10:00": false} {
		x, _ := time.Parse("2006-01-02 15:04", h)
		if HoraDeAvisar(x) != quer {
			t.Error(h)
		}
	}
}
