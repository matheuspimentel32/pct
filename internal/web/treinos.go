package web

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

func (p *Pedido) inicio() error {
	proprio := p.Pode("participar") && p.conta.PessoaID != 0
	if !proprio && !p.podeVerPainel() {
		return p.ir("/gestao", "")
	}
	al, err := p.alertas()
	if err != nil {
		return err
	}
	var x *painel
	if p.podeVerPainel() {
		y, err := p.montarPainel()
		if err != nil {
			return err
		}
		x = &y
	}
	if !proprio { // a root: só o painel
		return p.mostrar("inicio", p.T("inicio.titulo"), map[string]any{"Alertas": al, "Painel": x, "Proprio": false})
	}
	l, err := p.meusTreinos()
	if err != nil {
		return err
	}
	d := struct {
		Proprio                                               bool
		Painel                                                *painel
		Alertas                                               []alerta
		Concluidos, Pendentes, Atrasados, Refazer, Encerrados int
		Obrigatorios, Recomendados, Renovacoes                []Meu
	}{Proprio: true, Painel: x, Alertas: al}
	for _, m := range l {
		if m.Estado == "concluido" {
			d.Concluidos++
			if m.Renovar && m.Nivel != "opcional" {
				d.Renovacoes = append(d.Renovacoes, m)
			}
			continue
		}
		if !m.Falta() {
			continue
		}
		d.Pendentes++
		if m.Refazer {
			d.Refazer++
		}
		if m.Estado == "atrasado" {
			d.Atrasados++
		}
		if m.Nivel == "obrigatorio" {
			d.Obrigatorios = append(d.Obrigatorios, m)
		} else {
			d.Recomendados = append(d.Recomendados, m)
		}
	}
	// treinamento desativado some da lista, mas continua no total de quem concluiu
	if d.Encerrados, err = valor[int](p.ctx, p.s.Banco, `SELECT count(*) FROM treinos t JOIN publico b ON b.treino_id=t.id AND b.pessoa_id=$1
		WHERE NOT t.ativo AND EXISTS (SELECT 1 FROM conclusoes c WHERE c.treino_id=t.id AND c.pessoa_id=$1 AND c.valida AND c.excluida_em IS NULL)`, p.conta.PessoaID); err != nil {
		return err
	}
	d.Concluidos += d.Encerrados
	return p.mostrar("inicio", p.T("inicio.titulo"), d)
}

func (p *Pedido) telaTreinos() error {
	l, err := p.meusTreinos()
	if err != nil {
		return err
	}
	ts := make([]Treino, len(l))
	for i, m := range l {
		ts[i] = m.Treino
	}
	f, err := p.lerFiltro(ts)
	if err != nil {
		return err
	}
	if len(p.r.URL.Query()) == 0 {
		type cartao struct {
			Tema
			Total, Falta int
		}
		var cs []cartao
		for _, t := range f.Temas {
			c := cartao{Tema: t}
			for _, m := range l {
				if m.Principal() == t.ID {
					c.Total++
					if m.Falta() {
						c.Falta++
					}
				}
			}
			cs = append(cs, c)
		}
		return p.mostrar("treinos_temas", p.T("treinos.titulo"), map[string]any{"F": f, "Temas": cs, "Total": len(l)})
	}
	var r []Meu
	for _, m := range l {
		ok := f.cabe(p.Idioma, m.Treino)
		switch f.Situacao {
		case "pendente":
			ok = ok && m.Falta()
		case "atrasado", "concluido":
			ok = ok && m.Estado == f.Situacao
		}
		if ok {
			r = append(r, m)
		}
	}
	return p.mostrar("treinos", p.T("treinos.titulo"), map[string]any{"F": f, "Linhas": r})
}

// andamento é o progresso online de uma pessoa em um ciclo.
type andamento struct {
	ID          int64
	Base        int64
	Material    int
	Rodada      int
	PdfEm       *time.Time
	VideoVisto  float64
	VideoEm     *time.Time
	DeclaradaEm *time.Time
	ConcluidaEm *time.Time
}

const fracaoVideo = 0.9

// etapas do caminho online
const (
	etMaterial = "material"
	etDeclarar = "declarar"
	etQuestoes = "questoes"
)

func viuMaterial(t Treino, a andamento) bool {
	switch {
	case t.VideoID != nil:
		return t.Segundos != nil && a.VideoVisto >= fracaoVideo*float64(*t.Segundos)
	case t.PdfID != nil:
		return a.PdfEm != nil
	}
	return true
}

// etapa diz o que falta. Sem material, a declaração só é pedida depois que as tentativas acabam uma vez.
func etapa(t Treino, a andamento) string {
	declara := t.VideoID != nil || t.PdfID != nil || a.Rodada > 1
	switch {
	case !viuMaterial(t, a):
		return etMaterial
	case declara && a.DeclaradaEm == nil:
		return etDeclarar
	}
	return etQuestoes
}

// curso reúne o treinamento, a situação e o andamento de quem está vendo.
type curso struct {
	T      Treino
	C      Caso
	A      andamento
	Dentro bool // está no público de um treinamento disponível
}

// PodeOnline diz se há algo a concluir agora pelo sistema.
func (c curso) PodeOnline() bool { return c.Dentro && c.C.PodeFazer() && c.T.Online() }

const colunasAndamento = `id, base, material, rodada, pdf_em, video_visto, video_em, declarada_em, concluida_em`

func (p *Pedido) lerCurso(c Consultor, id int64) (x curso, err error) {
	if x.T, err = lerTreino(p.ctx, c, id); err != nil {
		return x, err
	}
	cs, err := p.meusCasos(c, id)
	if err != nil {
		return x, err
	}
	if len(cs) == 1 {
		x.C, x.Dentro = cs[0], true
	} else if !p.Pode("conteudo.gerir") {
		return x, errNaoExiste
	}
	a, err := um[andamento](p.ctx, c, `SELECT `+colunasAndamento+` FROM andamentos WHERE treino_id=$1 AND pessoa_id=$2 AND base=$3`, id, p.conta.PessoaID, x.C.UltimaID)
	if err != nil && err != errNaoExiste {
		return x, err
	}
	if err == errNaoExiste || a.Material != x.T.Material {
		a = andamento{ID: a.ID, Rodada: max(a.Rodada, 1), Material: x.T.Material}
	}
	x.A = a
	return x, nil
}

// abrirCurso trava o andamento para gravar. Se o material mudou, a pessoa recomeça.
func (p *Pedido) abrirCurso(tx pgx.Tx, id int64) (curso, error) {
	x, err := p.lerCurso(tx, id)
	if err != nil {
		return x, err
	}
	if !x.PodeOnline() {
		return x, recusar("treino.nao_pode")
	}
	if _, err := tx.Exec(p.ctx, `INSERT INTO andamentos (treino_id, pessoa_id, base, material) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, id, p.conta.PessoaID, x.C.UltimaID, x.T.Material); err != nil {
		return x, err
	}
	a, err := um[andamento](p.ctx, tx, `SELECT `+colunasAndamento+` FROM andamentos WHERE treino_id=$1 AND pessoa_id=$2 AND base=$3 FOR UPDATE`, id, p.conta.PessoaID, x.C.UltimaID)
	if err != nil {
		return x, err
	}
	if a.ConcluidaEm != nil {
		return x, recusar("treino.nao_pode")
	}
	if a.Material != x.T.Material {
		if a, err = um[andamento](p.ctx, tx, `UPDATE andamentos SET material=$2, pdf_em=NULL, video_visto=0, video_em=NULL, declarada_em=NULL, declaracao=NULL,
			rodada=rodada + (EXISTS (SELECT 1 FROM tentativas t WHERE t.andamento_id=andamentos.id AND t.rodada=andamentos.rodada))::int WHERE id=$1 RETURNING `+colunasAndamento, a.ID, x.T.Material); err != nil {
			return x, err
		}
	}
	x.A = a
	return x, nil
}

func (p *Pedido) telaTreino() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.lerCurso(p.s.Banco, id)
	if err != nil {
		return err
	}
	decl := ""
	et := ""
	if x.PodeOnline() {
		et = etapa(x.T, x.A)
		if decl, err = p.textoDeclaracao(p.s.Banco); err != nil {
			return err
		}
	}
	visto := 0
	if x.T.Segundos != nil {
		visto = min(100, int(x.A.VideoVisto*100/float64(*x.T.Segundos)))
	}
	return p.mostrar("treino", p.T("treino.titulo"), map[string]any{"X": x, "T": x.T, "C": x.C, "A": x.A, "Etapa": et, "Declaracao": decl, "Visto": visto,
		"Declara": x.T.VideoID != nil || x.T.PdfID != nil || x.A.Rodada > 1, "Gerir": p.Pode("conteudo.gerir"), "Aba": "ver"})
}

func (p *Pedido) textoDeclaracao(c Consultor) (string, error) {
	d, err := um[textoDuplo](p.ctx, c, `SELECT declaracao AS pt, declaracao_en AS en FROM configuracao`)
	return p.Nome(d.Pt, d.En), err
}

func (p *Pedido) voltaTreino() string { return "/treinos/" + p.r.PathValue("id") }

func (p *Pedido) verVideo() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.lerCurso(p.s.Banco, id)
	if err != nil {
		return err
	}
	if x.T.VideoID == nil || !x.T.VideoOk {
		return errNaoExiste
	}
	return p.enviarArquivo(*x.T.VideoID, false)
}

// verPDF entrega o arquivo e registra a abertura, que libera a declaração quando não há vídeo.
func (p *Pedido) verPDF() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.lerCurso(p.s.Banco, id)
	if err != nil {
		return err
	}
	if x.T.PdfID == nil || !x.T.PdfOk { // sem isso, um arquivo que não abre liberaria a declaração
		return errNaoExiste
	}
	if x.PodeOnline() && x.A.PdfEm == nil {
		err := p.tx(func(tx pgx.Tx) error {
			y, err := p.abrirCurso(tx, id)
			if err != nil {
				return err
			}
			_, err = tx.Exec(p.ctx, `UPDATE andamentos SET pdf_em=coalesce(pdf_em, $2) WHERE id=$1`, y.A.ID, p.Agora)
			return err
		})
		if _, ok := err.(*falha); err != nil && !ok {
			return err
		}
	}
	return p.enviarArquivo(*x.T.PdfID, false)
}

const (
	intervaloVideo = 20 * time.Second // maior intervalo aceito entre dois avisos do navegador
	velocidade     = 1.5              // maior velocidade de reprodução aceita
	folgaVideo     = 3.0
)

// avancoVideo limita o avanço ao tempo que passou no servidor. Pular o vídeo ou inventar a posição não adianta.
func avancoVideo(visto, pos float64, ultimo *time.Time, agora time.Time) float64 {
	if math.IsNaN(pos) || pos <= visto {
		return visto
	}
	if ultimo == nil {
		return visto
	}
	passou := min(max(agora.Sub(*ultimo), 0), intervaloVideo).Seconds()
	return min(pos, visto+passou*velocidade+min(folgaVideo, passou))
}

// progressoVideo recebe a posição a cada poucos segundos, enquanto o vídeo toca.
func (p *Pedido) progressoVideo() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	pos, err := strconv.ParseFloat(p.form.Get("pos"), 64)
	if err != nil || math.IsInf(pos, 0) {
		return recusar("erro.formulario")
	}
	saida := struct {
		Visto float64 `json:"visto"`
		Ok    bool    `json:"ok"`
	}{}
	err = p.tx(func(tx pgx.Tx) error {
		x, err := p.abrirCurso(tx, id)
		if err != nil {
			return err
		}
		if x.T.VideoID == nil || x.T.Segundos == nil || !x.T.VideoOk {
			return errNaoExiste
		}
		saida.Visto = min(avancoVideo(x.A.VideoVisto, pos, x.A.VideoEm, p.Agora), float64(*x.T.Segundos))
		x.A.VideoVisto = saida.Visto
		saida.Ok = viuMaterial(x.T, x.A)
		_, err = tx.Exec(p.ctx, `UPDATE andamentos SET video_visto=$2, video_em=$3 WHERE id=$1`, x.A.ID, saida.Visto, p.Agora)
		return err
	})
	if err != nil {
		return err
	}
	p.w.Header().Set("Content-Type", "application/json")
	return json.NewEncoder(p.w).Encode(saida)
}

// declarar grava o aceite com o texto exibido. Sem questionário, a declaração conclui.
func (p *Pedido) declarar() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	if !p.marcado("aceite") {
		return voltaPara(recusar("treino.falta_aceite"), p.voltaTreino())
	}
	concluiu := false
	err = p.tx(func(tx pgx.Tx) error {
		x, err := p.abrirCurso(tx, id)
		if err != nil {
			return err
		}
		switch etapa(x.T, x.A) {
		case etMaterial:
			return recusar("treino.falta_material")
		case etQuestoes:
			return recusar("treino.ja_declarou")
		}
		texto, err := p.textoDeclaracao(tx)
		if err != nil {
			return err
		}
		if exibido, _ := p.texto("texto", 2000, true); exibido != texto {
			return recusar("treino.texto_mudou")
		}
		if _, err := tx.Exec(p.ctx, `UPDATE andamentos SET declarada_em=$2, declaracao=$3 WHERE id=$1`, x.A.ID, p.Agora, texto); err != nil {
			return err
		}
		if err := p.auditar(tx, "treino.declarar", alvo("treino", id), "ok"); err != nil {
			return err
		}
		if x.T.TemQuestoes() {
			return nil
		}
		concluiu = true
		return p.concluirOnline(tx, x)
	})
	if err != nil {
		return voltaPara(err, p.voltaTreino())
	}
	if concluiu {
		return p.ir(p.voltaTreino(), "treino.concluido_ok")
	}
	return p.ir(p.voltaTreino()+"/questionario", "treino.declarado")
}

func (p *Pedido) concluirOnline(tx pgx.Tx, x curso) error {
	if _, err := tx.Exec(p.ctx, `UPDATE andamentos SET concluida_em=$2 WHERE id=$1`, x.A.ID, p.Agora); err != nil {
		return err
	}
	_, err := p.concluir(tx, conclusao{treino: x.T, pessoa: p.conta.PessoaID, dia: p.Hoje, origem: "online", valida: true})
	return err
}

type conclusao struct {
	treino  Treino
	pessoa  int64
	dia     time.Time
	origem  string
	valida  bool
	detalhe string
}

// concluir grava uma conclusão. Devolve falso se a pessoa já tinha uma igual no mesmo dia.
func (p *Pedido) concluir(tx pgx.Tx, c conclusao) (bool, error) {
	var conta *int64
	if c.origem != "online" {
		conta = &p.conta.ID
	}
	id, err := valor[int64](p.ctx, tx, `INSERT INTO conclusoes (treino_id, pessoa_id, dia, origem, valida, detalhe, conta_id)
		SELECT $1,$2,$3,$4,$5,$6,$7 WHERE $5 OR NOT EXISTS (SELECT 1 FROM conclusoes WHERE treino_id=$1 AND pessoa_id=$2 AND dia=$3 AND excluida_em IS NULL)
		ON CONFLICT DO NOTHING RETURNING id`, c.treino.ID, c.pessoa, c.dia, c.origem, c.valida, c.detalhe, conta)
	if err == errNaoExiste {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := p.auditar(tx, "treino.concluir", fmt.Sprintf("conclusao:%d treino:%d pessoa:%d", id, c.treino.ID, c.pessoa), "ok"); err != nil {
		return false, err
	}
	return true, p.pontuarTreino(tx, id, c)
}

// Questao é uma pergunta com as alternativas.
type Questao struct {
	ID           int64
	Enunciado    string
	Alternativas []Alternativa `db:"-"`
}

// Alternativa é uma resposta possível.
type Alternativa struct {
	ID        int64
	QuestaoID int64
	Texto     string
	Certa     bool
}

func (p *Pedido) questoes(c Consultor, treino int64) ([]Questao, error) {
	l, err := lista[Questao](p.ctx, c, `SELECT id, enunciado FROM questoes WHERE treino_id=$1 AND ativa ORDER BY ordem, id`, treino)
	if err != nil {
		return nil, err
	}
	as, err := lista[Alternativa](p.ctx, c, `SELECT a.id, a.questao_id, a.texto, a.certa FROM alternativas a JOIN questoes q ON q.id=a.questao_id WHERE q.treino_id=$1 AND q.ativa ORDER BY a.ordem`, treino)
	if err != nil {
		return nil, err
	}
	for i := range l {
		for _, a := range as {
			if a.QuestaoID == l[i].ID {
				l[i].Alternativas = append(l[i].Alternativas, a)
			}
		}
	}
	return l, nil
}

type contagem struct{ Rodada, Ciclo int }

func (p *Pedido) tentativasDe(c Consultor, a andamento) (contagem, error) {
	return um[contagem](p.ctx, c, `SELECT count(*) FILTER (WHERE rodada=$2) AS rodada, count(*) AS ciclo FROM tentativas WHERE andamento_id=$1`, a.ID, a.Rodada)
}

func (p *Pedido) telaQuestionario() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.lerCurso(p.s.Banco, id)
	if err != nil {
		return err
	}
	if !x.PodeOnline() || !x.T.TemQuestoes() || etapa(x.T, x.A) != etQuestoes {
		return p.ir(p.voltaTreino(), "")
	}
	qs, err := p.questoes(p.s.Banco, id)
	if err != nil {
		return err
	}
	for i := range qs { // ordem nova a cada abertura, para a posição não indicar a certa
		a := qs[i].Alternativas
		rand.Shuffle(len(a), func(x, y int) { a[x], a[y] = a[y], a[x] })
	}
	n, err := p.tentativasDe(p.s.Banco, x.A)
	if err != nil {
		return err
	}
	return p.mostrar("questionario", p.T("quest.titulo"), map[string]any{"T": x.T, "Questoes": qs, "Restam": x.T.QTentativas - n.Rodada, "ValePontos": x.T.Champions && n.Ciclo == 0})
}

// Codigo identifica a alternativa na tela. É cifrado: o número real segue a ordem do cadastro e poderia indicar a certa.
func (p *Pedido) Codigo(a Alternativa) string { return p.s.codigoAlternativa(a.QuestaoID, a.ID) }

func (s *Servidor) codigoAlternativa(questao, id int64) string {
	return base64.RawURLEncoding.EncodeToString(s.Cofre.Fechar(fmt.Sprintf("%020d", id), fmt.Sprintf("alternativa:%d", questao)))
}

func (s *Servidor) lerAlternativa(questao int64, codigo string) (int64, error) {
	b, err := base64.RawURLEncoding.DecodeString(codigo)
	if err != nil {
		return 0, err
	}
	t, err := s.Cofre.Abrir(b, fmt.Sprintf("alternativa:%d", questao))
	if err != nil {
		return 0, err
	}
	return strconv.ParseInt(t, 10, 64)
}

// responder corrige no servidor. A tela nunca recebe a alternativa certa.
func (p *Pedido) responder() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	var acertos, total, restam int
	aprovada, esgotou := false, false
	err = p.tx(func(tx pgx.Tx) error {
		x, err := p.abrirCurso(tx, id)
		if err != nil {
			return err
		}
		if !x.T.TemQuestoes() || etapa(x.T, x.A) != etQuestoes {
			return recusar("treino.falta_material")
		}
		qs, err := p.questoes(tx, id)
		if err != nil {
			return err
		}
		n, err := p.tentativasDe(tx, x.A)
		if err != nil {
			return err
		}
		if n.Rodada >= x.T.QTentativas { // o limite foi reduzido depois
			esgotou = true
			return p.novaRodada(tx, x.A)
		}
		escolhas := map[int64]int64{}
		for _, q := range qs {
			a, err := p.s.lerAlternativa(q.ID, p.form.Get("q"+strconv.FormatInt(q.ID, 10)))
			i := slices.IndexFunc(q.Alternativas, func(x Alternativa) bool { return x.ID == a })
			if err != nil || i < 0 {
				return recusar("quest.incompleto")
			}
			escolhas[q.ID] = a
			if q.Alternativas[i].Certa {
				acertos++
			}
		}
		total = len(qs)
		aprovada = acertos*100 >= x.T.QMinimo*total
		tid, err := valor[int64](p.ctx, tx, `INSERT INTO tentativas (andamento_id, rodada, numero, acertos, total, aprovada, criada_em) VALUES ($1,$2,$3,$4,$5,$6,$7) RETURNING id`,
			x.A.ID, x.A.Rodada, n.Ciclo+1, acertos, total, aprovada, p.Agora)
		if err != nil {
			return err
		}
		for q, a := range escolhas {
			if _, err := tx.Exec(p.ctx, `INSERT INTO respostas VALUES ($1,$2,$3)`, tid, q, a); err != nil {
				return err
			}
		}
		if x.T.Champions && n.Ciclo == 0 && acertos == total {
			r, err := p.regras(tx)
			if err != nil {
				return err
			}
			if err := p.lancar(tx, lancamento{pessoa: p.conta.PessoaID, valor: r.PontosQuestionario, fato: p.Hoje, origem: "questionario", tentativa: &tid, online: true}); err != nil {
				return err
			}
		}
		if aprovada {
			return p.concluirOnline(tx, x)
		}
		restam = x.T.QTentativas - n.Rodada - 1
		if restam == 0 {
			esgotou = true
			return p.novaRodada(tx, x.A)
		}
		return nil
	})
	switch {
	case err != nil:
		if f, ok := err.(*falha); ok && f.chave != "quest.incompleto" {
			return voltaPara(err, p.voltaTreino())
		}
		return err
	case aprovada:
		return p.ir(p.voltaTreino(), "quest.aprovada", acertos, total)
	case esgotou:
		p.avisar(true, "quest.esgotou", acertos, total)
		http.Redirect(p.w, p.r, p.voltaTreino(), http.StatusSeeOther)
		return nil
	}
	p.avisar(true, "quest.reprovada", acertos, total, restam)
	http.Redirect(p.w, p.r, p.r.URL.Path, http.StatusSeeOther)
	return nil
}

// novaRodada devolve a pessoa ao material, com novas tentativas.
func (p *Pedido) novaRodada(tx pgx.Tx, a andamento) error {
	_, err := tx.Exec(p.ctx, `UPDATE andamentos SET rodada=rodada+1, pdf_em=NULL, video_visto=0, video_em=NULL, declarada_em=NULL, declaracao=NULL WHERE id=$1`, a.ID)
	return err
}
