package web

import (
	"strings"

	"github.com/jackc/pgx/v5"
)

// Tema é uma categoria. Quando tem pai, é um assunto dentro dela.
type Tema struct {
	ID      int64
	PaiID   *int64
	Nome    string
	NomeEn  string
	Ativo   bool
	Treinos int
}

// temas devolve as categorias em ordem, cada uma seguida dos seus assuntos.
func (p *Pedido) temas() ([]Tema, error) {
	l, err := lista[Tema](p.ctx, p.s.Banco, `SELECT t.id, t.pai_id, t.nome, t.nome_en, t.ativo, (SELECT count(*) FROM treinos WHERE tema_id=t.id) AS treinos FROM temas t`)
	if err != nil {
		return nil, err
	}
	p.ordenar(l, func(t Tema) string { return p.Nome(t.Nome, t.NomeEn) })
	var r []Tema
	for _, t := range l {
		if t.PaiID != nil {
			continue
		}
		r = append(r, t)
		for _, f := range l {
			if f.PaiID != nil && *f.PaiID == t.ID {
				r = append(r, f)
			}
		}
	}
	return r, nil
}

func (p *Pedido) telaTemas() error {
	l, err := p.temas()
	if err != nil {
		return err
	}
	return p.mostrar("temas", p.T("temas.titulo"), l)
}

func (p *Pedido) mostrarTema(tela, titulo string, t Tema) error {
	l, err := p.temas()
	if err != nil {
		return err
	}
	pais := []Tema{}
	filhos := false
	for _, x := range l {
		if x.PaiID == nil && x.ID != t.ID && x.Ativo {
			pais = append(pais, x)
		}
		filhos = filhos || (x.PaiID != nil && *x.PaiID == t.ID)
	}
	return p.mostrar(tela, titulo, map[string]any{"T": t, "Pais": pais, "Todos": l, "TemFilhos": filhos, "Pai": deref(t.PaiID)})
}

func deref(v *int64) int64 {
	if v == nil {
		return 0
	}
	return *v
}

func (p *Pedido) telaTemaNovo() error {
	t := Tema{Ativo: true}
	if n := p.qid("pai"); n > 0 {
		t.PaiID = &n
	}
	return p.mostrarTema("tema", p.T("tema.nova"), t)
}

func (p *Pedido) telaTema() error { return p.temaDaRota("tema", "tema.titulo") }

func (p *Pedido) telaExcluirTema() error { return p.temaDaRota("tema_excluir", "tema.excluir") }

func (p *Pedido) temaDaRota(tela, titulo string) error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	t, err := um[Tema](p.ctx, p.s.Banco, `SELECT t.id, t.pai_id, t.nome, t.nome_en, t.ativo, (SELECT count(*) FROM treinos WHERE tema_id=t.id) AS treinos FROM temas t WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return p.mostrarTema(tela, p.T(titulo), t)
}

func (p *Pedido) salvarTema() error {
	var id int64
	var err error
	volta := "/gestao/temas/novo"
	if p.form.Get("id") != "" {
		if id, err = p.numeroID("id"); err != nil {
			return voltaPara(err, "/gestao/temas")
		}
		volta = "/gestao/temas/" + p.form.Get("id")
	}
	nome, err := p.texto("nome", 80, true)
	if err != nil {
		return voltaPara(err, volta)
	}
	en, err := p.texto("nome_en", 80, false)
	if err != nil {
		return voltaPara(err, volta)
	}
	var pai *int64
	if p.form.Get("pai") != "" {
		n, err := p.numeroID("pai")
		if err != nil {
			return voltaPara(err, volta)
		}
		pai = &n
	}
	err = p.tx(func(tx pgx.Tx) error {
		// dois níveis: assunto não pode ter assunto. A trava evita que duas alterações juntas criem um terceiro nível
		if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727004)`); err != nil {
			return err
		}
		if pai != nil {
			ok, err := valor[bool](p.ctx, tx, `SELECT $1::bigint <> $2::bigint AND EXISTS (SELECT 1 FROM temas WHERE id=$1 AND pai_id IS NULL) AND NOT EXISTS (SELECT 1 FROM temas WHERE pai_id=$2)`, *pai, id)
			if err != nil {
				return err
			}
			if !ok {
				return recusar("tema.niveis")
			}
		}
		antes, err := um[Tema](p.ctx, tx, `SELECT id, nome, nome_en, pai_id, ativo FROM temas WHERE id=$1 FOR UPDATE`, id)
		if err != nil && err != errNaoExiste {
			return err
		}
		if id == 0 {
			err = tx.QueryRow(p.ctx, `INSERT INTO temas (nome, nome_en, pai_id, ativo) VALUES ($1,$2,$3,$4) RETURNING id`, nome, en, pai, p.marcado("ativo")).Scan(&id)
		} else {
			err = tx.QueryRow(p.ctx, `UPDATE temas SET nome=$2, nome_en=$3, pai_id=$4, ativo=$5 WHERE id=$1 RETURNING id`, id, nome, en, pai, p.marcado("ativo")).Scan(&id)
		}
		if codigoSQL(err) == "23505" {
			return recusar("tema.repetida")
		}
		if err == pgx.ErrNoRows {
			return errNaoExiste
		}
		if err != nil {
			return err
		}
		var m mudancas
		m.campo("nome", antes.Nome, nome)
		m.campo("nome em inglês", antes.NomeEn, en)
		m.campo("categoria principal", antes.PaiID, pai)
		m.campo("ativa", antes.Ativo, p.marcado("ativo"))
		return p.auditar(tx, "tema.salvar", alvo("tema", id), "ok", m.texto())
	})
	return p.seguido(voltaPara(err, volta), "/gestao/temas", "geral.salvo")
}

// excluirTema exige a palavra de confirmação e transfere os treinamentos para outra categoria antes de excluir.
func (p *Pedido) excluirTema() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	volta := p.r.URL.Path
	if c := strings.ToLower(strings.TrimSpace(p.form.Get("confirmacao"))); c != "confirmar" && c != "confirm" { // as duas línguas valem
		return recusar("tema.nao_confirmou")
	}
	var destino int64
	if p.form.Get("destino") != "" {
		if destino, err = p.numeroID("destino"); err != nil || destino == id {
			return voltaPara(recusar("erro.selecao"), volta)
		}
	}
	err = p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727004)`); err != nil {
			return err
		}
		filhos, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM temas WHERE pai_id=$1)`, id)
		if err != nil {
			return err
		}
		if filhos {
			return recusar("tema.tem_assuntos")
		}
		if destino != 0 {
			_, err := tx.Exec(p.ctx, `UPDATE treinos SET tema_id=$2, versao=versao+1 WHERE tema_id=$1`, id, destino)
			if codigoSQL(err) == "23503" {
				return recusar("erro.selecao")
			}
			if err != nil {
				return err
			}
		}
		nome, err := valor[string](p.ctx, tx, `DELETE FROM temas WHERE id=$1 RETURNING nome`, id)
		if codigoSQL(err) == "23503" {
			return recusar("tema.em_uso")
		}
		if err != nil {
			return err
		}
		return p.auditar(tx, "tema.excluir", alvo("tema", id), "ok", "nome: "+nome)
	})
	return p.seguido(voltaPara(err, volta), "/gestao/temas", "geral.excluido")
}

func (p *Pedido) telaDeclaracao() error {
	d, err := um[textoDuplo](p.ctx, p.s.Banco, `SELECT declaracao AS pt, declaracao_en AS en FROM configuracao`)
	if err != nil {
		return err
	}
	return p.mostrar("declaracao", p.T("declaracao.titulo"), d)
}

type textoDuplo struct{ Pt, En string }

func (p *Pedido) salvarDeclaracao() error {
	pt, err := p.texto("texto", 2000, true)
	if err != nil {
		return err
	}
	en, err := p.texto("texto_en", 2000, false)
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET declaracao=$1, declaracao_en=$2`, pt, en); err != nil {
			return err
		}
		return p.auditar(tx, "declaracao.salvar", "", "ok", "texto alterado")
	}), "/gestao/declaracao", "geral.salvo")
}
