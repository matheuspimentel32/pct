package web

import (
	"context"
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
	ativo, err := p.ssoAtivo(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("pessoas", p.T("pessoas.titulo"), map[string]any{"SSO": ativo, "Linhas": l, "Areas": areas, "Busca": busca, "Area": area, "Situacao": sit, "Ultima": u})
}

// Pessoa é a ficha de um colaborador.
type Pessoa struct {
	ID          int64
	Nome        string
	Email       string
	Area        *string
	AreaID      *int64
	Admissao    *time.Time
	Situacao    string
	Ranking     string
	Versao      int
	Participa   bool
	Grupos      []string
	UltimoLogin *time.Time
	SenhaEstado string // nenhuma, provisoria ou definida
	TemFator    bool
}

// sqlParticipa deixa de fora quem saiu: marcado como desligado ou não encontrado no Entra. Os pontos continuam guardados.
const sqlParticipa = `(p.situacao = 'ativo' AND CASE p.ranking WHEN 'fora' THEN false WHEN 'dentro' THEN true ELSE NOT coalesce(a.fora_ranking, false) END)`

func (p *Pedido) pessoa(id int64) (Pessoa, error) { return lerPessoa(p.ctx, p.s.Banco, id) }

func lerPessoa(ctx context.Context, c Consultor, id int64) (Pessoa, error) {
	return um[Pessoa](ctx, c, `SELECT p.id, p.nome, p.email, a.nome AS area, p.area_id, p.admissao, p.situacao, p.ranking, p.versao, `+sqlParticipa+` AS participa,
		array(SELECT cg.grupo FROM contas c JOIN conta_grupos cg ON cg.conta_id=c.id JOIN grupos g ON g.codigo=cg.grupo WHERE c.pessoa_id=p.id ORDER BY g.ordem) AS grupos,
		(SELECT ultimo_acesso FROM contas c WHERE c.pessoa_id=p.id) AS ultimo_login,
		coalesce((SELECT senha_estado FROM contas c WHERE c.pessoa_id=p.id), 'nenhuma') AS senha_estado,
		EXISTS (SELECT 1 FROM contas c WHERE c.pessoa_id=p.id AND `+sqlTemFator+`) AS tem_fator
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
	ativo, err := p.ssoAtivo(p.s.Banco)
	if err != nil {
		return err
	}
	areas, err := p.areas()
	if err != nil {
		return err
	}
	return p.mostrar("pessoa", p.T("pessoa.titulo"), map[string]any{"P": x, "Propria": id == p.conta.PessoaID, "SSO": ativo, "Areas": areas, "AreaID": deref(x.AreaID), "Perfis": gruposDoEntra})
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
	local := p.form.Has("email") // a tela só mostra nome, e-mail e departamento quando eles são mantidos aqui
	var d dadosUsuario
	if local {
		if d, err = p.lerUsuario(); err != nil {
			return err
		}
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if local {
			if err := p.exigirLocal(tx); err != nil {
				return err
			}
		}
		antes, err := um[struct {
			Nome     string
			Email    string
			AreaID   *int64
			Admissao *time.Time
			Situacao string
			Ranking  string
			Versao   int
		}](p.ctx, tx, `SELECT nome, email, area_id, admissao, situacao, ranking, versao FROM pessoas WHERE id=$1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		if antes.Versao != versao {
			return recusar("erro.versao")
		}
		// a data futura que veio do Entra não impede salvar o resto da ficha
		if adm != nil && adm.After(p.Hoje) && (antes.Admissao == nil || !adm.Equal(*antes.Admissao)) {
			return recusar("erro.futuro")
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
		if local {
			if _, err := tx.Exec(p.ctx, `UPDATE pessoas SET nome=$2, email=$3, area_id=$4 WHERE id=$1`, id, d.nome, d.email, d.area); err != nil {
				return erroUsuario(err)
			}
			m.campo("nome", antes.Nome, d.nome)
			m.longo("e-mail", antes.Email != d.email)
			m.campo("departamento", antes.AreaID, d.area)
		}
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
	ativa, fora := p.marcado("ativa"), !p.marcado("participa")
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
		m.campo("participa do Security Champions", !antes.ForaRanking, !fora)
		return p.auditar(tx, "area.salvar", alvo("area", id), "ok", m.texto())
	})
	return p.seguido(voltaPara(err, volta), "/areas", "geral.salvo")
}
