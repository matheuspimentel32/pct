package regras

import (
	"errors"
	"strconv"
	"strings"
)

// QR code (ISO/IEC 18004), só com o que o PCT usa: texto em bytes, correção de erros nível M e versões de 1 a 20.

var (
	qrCorrecao = [...]int{0, 10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26} // bytes de correção por bloco
	qrBlocos   = [...]int{0, 1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16}
)

const qrVersaoMaxima = 20

// QR é o desenho: true é um quadrado escuro. Fixo marca o que não leva dados.
type QR struct {
	Lado         int
	escuro, fixo [][]bool
}

// NovoQR desenha o texto na menor versão em que ele cabe.
func NovoQR(texto string) (*QR, error) {
	for v := 1; v <= qrVersaoMaxima; v++ {
		dados := qrModulos(v)/8 - qrCorrecao[v]*qrBlocos[v]
		contagem := 8
		if v > 9 {
			contagem = 16
		}
		if 4+contagem+8*len(texto) > dados*8 {
			continue
		}
		q := &QR{Lado: 17 + 4*v}
		for range q.Lado {
			q.escuro, q.fixo = append(q.escuro, make([]bool, q.Lado)), append(q.fixo, make([]bool, q.Lado))
		}
		q.fixos(v)
		q.dados(qrIntercalar(qrBytes(texto, contagem, dados), v))
		q.melhorMascara()
		return q, nil
	}
	return nil, errors.New("texto longo demais para o QR code")
}

// qrModulos conta os quadrados que sobram para dados e correção.
func qrModulos(v int) int {
	n := (16*v+128)*v + 64
	if v >= 2 {
		a := v/7 + 2
		n -= (25*a-10)*a - 55
		if v >= 7 {
			n -= 36
		}
	}
	return n
}

// qrBytes monta modo, tamanho, texto e enchimento.
func qrBytes(texto string, contagem, total int) []byte {
	var bits []bool
	por := func(v, n int) {
		for i := n - 1; i >= 0; i-- {
			bits = append(bits, v>>i&1 == 1)
		}
	}
	por(4, 4)
	por(len(texto), contagem)
	for i := range len(texto) {
		por(int(texto[i]), 8)
	}
	por(0, min(4, total*8-len(bits)))
	por(0, (8-len(bits)%8)%8)
	b := make([]byte, len(bits)/8, total)
	for i, x := range bits {
		if x {
			b[i/8] |= 128 >> (i % 8)
		}
	}
	for x := byte(0xec); len(b) < total; x ^= 0xec ^ 0x11 {
		b = append(b, x)
	}
	return b
}

// qrVezes multiplica no corpo GF(2^8) do QR code.
func qrVezes(a, b byte) byte {
	z := 0
	for i := 7; i >= 0; i-- {
		z = z<<1 ^ z>>7*0x11d
		z ^= int(b>>i&1) * int(a)
	}
	return byte(z)
}

func qrReedSolomon(dados []byte, n int) []byte {
	divisor, raiz := make([]byte, n), byte(1)
	divisor[n-1] = 1
	for range n {
		for j := range divisor {
			divisor[j] = qrVezes(divisor[j], raiz)
			if j+1 < n {
				divisor[j] ^= divisor[j+1]
			}
		}
		raiz = qrVezes(raiz, 2)
	}
	resto := make([]byte, n)
	for _, d := range dados {
		f := d ^ resto[0]
		copy(resto, resto[1:])
		resto[n-1] = 0
		for i := range resto {
			resto[i] ^= qrVezes(divisor[i], f)
		}
	}
	return resto
}

// qrIntercalar divide em blocos, calcula a correção de cada um e mistura tudo. Os últimos blocos podem ter um byte a mais.
func qrIntercalar(dados []byte, v int) []byte {
	total, n := qrModulos(v)/8, qrBlocos[v]
	curto, curtos := len(dados)/n, n-total%n
	var blocos, correcao [][]byte
	for i := range n {
		t := curto
		if i >= curtos {
			t++
		}
		blocos, correcao = append(blocos, dados[:t]), append(correcao, qrReedSolomon(dados[:t], qrCorrecao[v]))
		dados = dados[t:]
	}
	var r []byte
	for _, parte := range [][][]byte{blocos, correcao} {
		for i := range parte[n-1] {
			for _, b := range parte {
				if i < len(b) {
					r = append(r, b[i])
				}
			}
		}
	}
	return r
}

func (q *QR) por(x, y int, escuro bool) { q.escuro[y][x], q.fixo[y][x] = escuro, true }

// fixos desenha cantos, linhas de ritmo, alinhamento e versão, e reserva o lugar do formato.
func (q *QR) fixos(v int) {
	for i := range q.Lado {
		q.por(6, i, i%2 == 0)
		q.por(i, 6, i%2 == 0)
	}
	quadrado := func(cx, cy, raio int, claro ...int) {
		for y := cy - raio; y <= cy+raio; y++ {
			for x := cx - raio; x <= cx+raio; x++ {
				if x < 0 || y < 0 || x >= q.Lado || y >= q.Lado {
					continue
				}
				d := max(x-cx, cx-x, y-cy, cy-y)
				q.por(x, y, d != claro[0] && (len(claro) < 2 || d != claro[1]))
			}
		}
	}
	quadrado(3, 3, 4, 2, 4)
	quadrado(q.Lado-4, 3, 4, 2, 4)
	quadrado(3, q.Lado-4, 4, 2, 4)
	if v >= 2 {
		n := v/7 + 2
		passo := (v*8 + n*3 + 5) / (n*4 - 4) * 2
		pos := make([]int, n)
		pos[0] = 6
		for i := 1; i < n; i++ {
			pos[i] = q.Lado - 7 - (n-1-i)*passo
		}
		for i, x := range pos {
			for j, y := range pos {
				if (i == 0 && j == 0) || (i == 0 && j == n-1) || (i == n-1 && j == 0) {
					continue // em cima dos cantos
				}
				quadrado(x, y, 2, 1)
			}
		}
	}
	if v >= 7 {
		r := v
		for range 12 {
			r = r<<1 ^ r>>11*0x1f25
		}
		bits := v<<12 | r
		for i := range 18 {
			a, b := q.Lado-11+i%3, i/3
			q.por(a, b, bits>>i&1 == 1)
			q.por(b, a, bits>>i&1 == 1)
		}
	}
	q.formato(0)
}

// formato grava o nível de correção (M é zero) e a máscara, nas duas cópias.
func (q *QR) formato(mascara int) {
	r := mascara
	for range 10 {
		r = r<<1 ^ r>>9*0x537
	}
	bits := (mascara<<10 | r) ^ 0x5412
	bit := func(i int) bool { return bits>>i&1 == 1 }
	for i := range 6 {
		q.por(8, i, bit(i))
		q.por(5-i, 8, bit(9+i))
	}
	q.por(8, 7, bit(6))
	q.por(8, 8, bit(7))
	q.por(7, 8, bit(8))
	for i := range 8 {
		q.por(q.Lado-1-i, 8, bit(i))
	}
	for i := 8; i < 15; i++ {
		q.por(8, q.Lado-15+i, bit(i))
	}
	q.por(8, q.Lado-8, true)
}

// dados preenche em zigue-zague, de duas em duas colunas, da direita para a esquerda.
func (q *QR) dados(b []byte) {
	i := 0
	for dir := q.Lado - 1; dir >= 1; dir -= 2 {
		if dir == 6 {
			dir = 5
		}
		for k := range q.Lado {
			y := k
			if (dir+1)&2 == 0 {
				y = q.Lado - 1 - k
			}
			for _, x := range []int{dir, dir - 1} {
				if !q.fixo[y][x] && i < len(b)*8 {
					q.escuro[y][x] = b[i/8]>>(7-i%8)&1 == 1
					i++
				}
			}
		}
	}
}

func (q *QR) mascarar(m int) {
	for y := range q.Lado {
		for x := range q.Lado {
			if !q.fixo[y][x] && [8]int{(x + y) % 2, y % 2, x % 3, (x + y) % 3, (x/3 + y/2) % 2, x*y%2 + x*y%3, (x*y%2 + x*y%3) % 2, ((x+y)%2 + x*y%3) % 2}[m] == 0 {
				q.escuro[y][x] = !q.escuro[y][x]
			}
		}
	}
}

// melhorMascara escolhe, das oito, a que deixa menos manchas e faixas para o leitor.
func (q *QR) melhorMascara() {
	melhor, menor := 0, -1
	for m := range 8 {
		q.formato(m)
		q.mascarar(m)
		if p := q.penalidade(); menor < 0 || p < menor {
			melhor, menor = m, p
		}
		q.mascarar(m) // aplicar de novo desfaz
	}
	q.formato(melhor)
	q.mascarar(melhor)
}

func (q *QR) penalidade() int {
	total, escuros := 0, 0
	for i := range q.Lado {
		var linha, coluna strings.Builder
		for j := range q.Lado {
			for _, x := range []struct {
				b *strings.Builder
				v bool
			}{{&linha, q.escuro[i][j]}, {&coluna, q.escuro[j][i]}} {
				if x.v {
					x.b.WriteByte('1')
				} else {
					x.b.WriteByte('0')
				}
			}
			if q.escuro[i][j] {
				escuros++
			}
			if i > 0 && j > 0 && q.escuro[i][j] == q.escuro[i-1][j] && q.escuro[i][j] == q.escuro[i][j-1] && q.escuro[i][j] == q.escuro[i-1][j-1] {
				total += 3 // bloco de dois por dois
			}
		}
		for _, s := range []string{linha.String(), coluna.String()} {
			for ini := 0; ini < len(s); { // cinco ou mais iguais em seguida
				fim := ini
				for fim < len(s) && s[fim] == s[ini] {
					fim++
				}
				if fim-ini >= 5 {
					total += fim - ini - 2
				}
				ini = fim
			}
			total += 40 * (strings.Count(s, "10111010000") + strings.Count(s, "00001011101")) // parecido com um canto
		}
	}
	n := q.Lado * q.Lado
	return total + 10*(max(escuros*20-n*10, n*10-escuros*20)/n)
}

// Tracado devolve o desenho para o atributo d de um path SVG, com margem de quatro quadrados.
func (q *QR) Tracado() string {
	var b strings.Builder
	for y := range q.Lado {
		for x := 0; x < q.Lado; x++ {
			ini := x
			for x < q.Lado && q.escuro[y][x] {
				x++
			}
			if x > ini {
				b.WriteString("M" + strconv.Itoa(ini+4) + " " + strconv.Itoa(y+4) + "h" + strconv.Itoa(x-ini) + "v1h-" + strconv.Itoa(x-ini) + "z")
			}
		}
	}
	return b.String()
}

// Tela é o lado do desenho com a margem.
func (q *QR) Tela() int { return q.Lado + 8 }

// Escuro diz a cor de um quadrado.
func (q *QR) Escuro(x, y int) bool { return q.escuro[y][x] }
