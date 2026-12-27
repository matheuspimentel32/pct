package web

import (
	"time"

	"github.com/jackc/pgx/v5"
)

// Area é um departamento.
type Area struct {
	ID          int64
	Nome        string
	Ativa       bool
	ForaRanking bool
	Pessoas     int
}

func (p *Pedido) areas() ([]Area, error) {
	return lista[Area](p.ctx, p.s.Banco, `SELECT a.*, (SELECT count(*) FROM pessoas WHERE area_id=a.id AND situacao='ativo') AS pessoas FROM areas a ORDER BY simples(nome)`)
}

func (p *Pedido) telaPessoas() error {
	busca, area, sit := p.q("busca"), p.qid("area"), p.q("situacao")
	type linha struct {
		ID       int64
		Nome     string
		Area     *string
		Situacao string
	}
	l, err := lista[linha](p.ctx, p.s.Banco, `SELECT p.id, p.nome, a.nome AS area, p.situacao FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id
		WHERE ($1='' OR strpos(simples(p.nome||' '||p.email), simples($1))>0) AND ($2::bigint=0 OR p.area_id=$2) AND ($3='' OR p.situacao=$3)
		ORDER BY simples(p.nome), p.id`, busca, area, sit)
	if err != nil {
		return err
	}
	areas, err := p.areas()
	if err != nil {
		return err
	}
	type sinc struct {
		Quando    time.Time
		Resultado string
	}
	ultima, err := lista[sinc](p.ctx, p.s.Banco, `SELECT quando, resultado FROM sincronizacoes ORDER BY id DESC LIMIT 1`)
	if err != nil {
		return err
	}
	var u any
	if len(ultima) > 0 {
		u = ultima[0]
	}
	return p.mostrar("pessoas", p.T("pessoas.titulo"), map[string]any{"Linhas": l, "Areas": areas, "Busca": busca, "Area": area, "Situacao": sit, "Ultima": u})
}

// Pessoa é a ficha de um colaborador.
type Pessoa struct {
	ID          int64
	Nome        string
	Email       string
	Area        *string
	Admissao    *time.Time
	Situacao    string
	Ranking     string
	Versao      int
	Participa   bool
	Grupos      []string
	UltimoLogin *time.Time
}

// sqlParticipa deixa de fora quem saiu: marcado como desligado ou não encontrado no Entra. Os pontos continuam guardados.
const sqlParticipa = `(p.situacao = 'ativo' AND CASE p.ranking WHEN 'fora' THEN false WHEN 'dentro' THEN true ELSE NOT coalesce(a.fora_ranking, false) END)`

func (p *Pedido) pessoa(id int64) (Pessoa, error) {
	return um[Pessoa](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, p.admissao, p.situacao, p.ranking, p.versao, `+sqlParticipa+` AS participa,
		array(SELECT cg.grupo FROM contas c JOIN conta_grupos cg ON cg.conta_id=c.id JOIN grupos g ON g.codigo=cg.grupo WHERE c.pessoa_id=p.id ORDER BY g.ordem) AS grupos,
		(SELECT ultimo_acesso FROM contas c WHERE c.pessoa_id=p.id) AS ultimo_login
		FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id WHERE p.id=$1`, id)
}

func (p *Pedido) telaPessoa() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	x, err := p.pessoa(id)
	if err != nil {
		return err
	}
	type ausencia struct {
		ID          int64
		Inicio, Fim time.Time
	}
	aus, err := lista[ausencia](p.ctx, p.s.Banco, `SELECT id, inicio, fim FROM ausencias WHERE pessoa_id=$1 ORDER BY inicio DESC`, id)
	if err != nil {
		return err
	}
	return p.mostrar("pessoa", p.T("pessoa.titulo"), map[string]any{"P": x, "Ausencias": aus, "Propria": id == p.conta.PessoaID})
}

// outraPessoa barra a ação do administrador sobre a própria ficha.
func (p *Pedido) outraPessoa() (int64, error) {
	id, err := p.id("id")
	if err != nil {
		return 0, err
	}
	if id == p.conta.PessoaID {
		return 0, voltaPara(recusar("erro.proprio"), "/pessoas/"+p.r.PathValue("id"))
	}
	return id, nil
}

func (p *Pedido) salvarPessoa() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	var adm *time.Time
	if p.form.Get("admissao") != "" {
		d, err := p.data("admissao")
		if err != nil {
			return err
		}
		adm = &d
	}
	sit, err := p.escolha("situacao", "ativo", "nao_encontrado", "desligado")
	if err != nil {
		return err
	}
	rk, err := p.escolha("ranking", "area", "fora", "dentro")
	if err != nil {
		return err
	}
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		antes, err := um[struct {
			Admissao *time.Time
			Situacao string
			Ranking  string
			Versao   int
		}](p.ctx, tx, `SELECT admissao, situacao, ranking, versao FROM pessoas WHERE id=$1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		if antes.Versao != versao {
			return recusar("erro.versao")
		}
		if _, err := tx.Exec(p.ctx, `UPDATE pessoas SET admissao=$2, situacao=$3, ranking=$4, versao=versao+1 WHERE id=$1`, id, adm, sit, rk); err != nil {
			return err
		}
		if sit != "ativo" {
			if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE conta_id IN (SELECT id FROM contas WHERE pessoa_id=$1)`, id); err != nil {
				return err
			}
		}
		var m mudancas
		m.campo("admissão", antes.Admissao, adm)
		m.campo("situação", antes.Situacao, sit)
		m.campo("ranking", antes.Ranking, rk)
		return p.auditar(tx, "pessoa.alterar", alvo("pessoa", id), "ok", m.texto())
	}), p.r.URL.Path, "geral.salvo")
}

// seguido redireciona se deu certo. Se não, devolve o erro.
func (p *Pedido) seguido(err error, para, chave string, args ...any) error {
	if err != nil {
		return err
	}
	return p.ir(para, chave, args...)
}

func (p *Pedido) criarAusencia() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	volta := "/pessoas/" + p.r.PathValue("id")
	ini, err := p.data("inicio")
	if err != nil {
		return voltaPara(err, volta)
	}
	fim, err := p.data("fim")
	if err != nil {
		return voltaPara(err, volta)
	}
	if fim.Before(ini) || fim.Sub(ini) > 1100*24*time.Hour {
		return voltaPara(recusar("pessoa.periodo"), volta)
	}
	err = p.tx(func(tx pgx.Tx) error {
		if _, err := valor[int64](p.ctx, tx, `SELECT id FROM pessoas WHERE id=$1 FOR UPDATE`, id); err != nil {
			return err
		}
		junto, err := valor[bool](p.ctx, tx, `SELECT EXISTS (SELECT 1 FROM ausencias WHERE pessoa_id=$1 AND inicio<=$3 AND fim>=$2)`, id, ini, fim)
		if err != nil {
			return err
		}
		if junto {
			return recusar("pessoa.sobreposta")
		}
		if _, err := tx.Exec(p.ctx, `INSERT INTO ausencias (pessoa_id, inicio, fim, conta_id) VALUES ($1,$2,$3,$4)`, id, ini, fim, p.conta.ID); err != nil {
			return err
		}
		return p.auditar(tx, "ausencia.criar", alvo("pessoa", id), "ok")
	})
	return p.seguido(voltaPara(err, volta), volta, "geral.salvo")
}

func (p *Pedido) excluirAusencia() error {
	id, err := p.outraPessoa()
	if err != nil {
		return err
	}
	aus, err := p.id("ausencia")
	if err != nil {
		return err
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		t, err := tx.Exec(p.ctx, `DELETE FROM ausencias WHERE id=$1 AND pessoa_id=$2`, aus, id)
		if err != nil {
			return err
		}
		if t.RowsAffected() == 0 {
			return errNaoExiste
		}
		return p.auditar(tx, "ausencia.excluir", alvo("pessoa", id), "ok")
	}), "/pessoas/"+p.r.PathValue("id"), "geral.excluido")
}

func (p *Pedido) telaAreas() error {
	l, err := p.areas()
	if err != nil {
		return err
	}
	return p.mostrar("areas", p.T("areas.titulo"), l)
}

func (p *Pedido) telaAreaNova() error {
	return p.mostrar("area", p.T("area.nova"), Area{Ativa: true})
}

func (p *Pedido) telaArea() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	a, err := um[Area](p.ctx, p.s.Banco, `SELECT * FROM areas WHERE id=$1`, id)
	if err != nil {
		return err
	}
	return p.mostrar("area", p.T("area.titulo"), a)
}

func (p *Pedido) salvarArea() error {
	var id int64
	volta := "/areas/nova"
	var err error
	if p.form.Get("id") != "" {
		if id, err = p.numeroID("id"); err != nil {
			return voltaPara(err, "/areas")
		}
		volta = "/areas/" + p.form.Get("id")
	}
	nome, err := p.texto("nome", 120, true)
	if err != nil {
		return voltaPara(err, volta)
	}
	ativa, fora := p.marcado("ativa"), p.marcado("fora")
	err = p.tx(func(tx pgx.Tx) error {
		antes, err := um[Area](p.ctx, tx, `SELECT * FROM areas WHERE id=$1 FOR UPDATE`, id)
		if err != nil && err != errNaoExiste {
			return err
		}
		if id == 0 {
			err = tx.QueryRow(p.ctx, `INSERT INTO areas (nome, ativa, fora_ranking) VALUES ($1,$2,$3) RETURNING id`, nome, ativa, fora).Scan(&id)
		} else {
			err = tx.QueryRow(p.ctx, `UPDATE areas SET nome=$2, ativa=$3, fora_ranking=$4 WHERE id=$1 RETURNING id`, id, nome, ativa, fora).Scan(&id)
		}
		if codigoSQL(err) == "23505" {
			return recusar("area.repetida")
		}
		if err == pgx.ErrNoRows {
			return errNaoExiste
		}
		if err != nil {
			return err
		}
		var m mudancas
		m.campo("nome", antes.Nome, nome)
		m.campo("ativo", antes.Ativa, ativa)
		m.campo("fora do Security Champions", antes.ForaRanking, fora)
		return p.auditar(tx, "area.salvar", alvo("area", id), "ok", m.texto())
	})
	return p.seguido(voltaPara(err, volta), "/areas", "geral.salvo")
}
