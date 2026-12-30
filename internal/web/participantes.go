package web

import (
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"
)

const enderecoParticipantes = "/gestao/participantes"

// participante é uma linha da tela: a regra da pessoa e o resultado dela junto com o departamento e a situação.
type participante struct {
	ID        int64
	Nome      string
	Email     string
	Area      *string
	Situacao  string
	Ranking   string
	Participa bool
}

// Motivo diz de onde vem a situação final. A ordem é a mesma da função participa, no banco.
func (x participante) Motivo() string {
	switch {
	case x.Situacao != "ativo":
		return x.Situacao
	case x.Ranking != "area":
		return "pessoa"
	case x.Area == nil:
		return "sem_departamento"
	}
	return "departamento"
}

func (p *Pedido) telaParticipantes() error {
	busca, area, regra, final := p.q("busca"), p.qid("area"), p.q("regra"), p.q("final")
	l, err := lista[participante](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, p.situacao, p.ranking, `+sqlParticipa+` AS participa FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id
		WHERE ($1='' OR strpos(simples(p.nome||' '||p.email), simples($1))>0) AND ($2::bigint=0 OR p.area_id=$2) AND ($3='' OR p.ranking=$3) AND ($4='' OR `+sqlParticipa+`=($4='sim'))
		ORDER BY simples(p.nome), p.id`, busca, area, regra, final)
	if err != nil {
		return err
	}
	areas, err := p.areas()
	if err != nil {
		return err
	}
	sim, proprias := 0, 0
	for _, x := range l {
		if x.Participa {
			sim++
		}
		if x.ID == p.conta.PessoaID {
			proprias++
		}
	}
	return p.mostrar("participantes", p.T("participantes.titulo"), map[string]any{"Linhas": l, "Participam": sim, "Marcaveis": len(l) - proprias, "Eu": p.conta.PessoaID, "Areas": areas,
		"Busca": busca, "Area": area, "Regra": regra, "Final": final, "Volta": p.r.URL.RequestURI()})
}

// mudarParticipantes grava a mesma regra para várias pessoas, com um registro na auditoria para cada uma que mudou.
func (p *Pedido) mudarParticipantes() error {
	volta := caminhoLocal(p.form.Get("volta")) // devolve os filtros de quem enviou
	if volta != enderecoParticipantes && !strings.HasPrefix(volta, enderecoParticipantes+"?") {
		volta = enderecoParticipantes
	}
	regra, err := p.escolha("nova", "area", "dentro", "fora")
	if err != nil {
		return voltaPara(err, volta)
	}
	pessoas, err := p.ids("pessoa")
	if err != nil {
		return voltaPara(err, volta)
	}
	if len(pessoas) == 0 {
		return voltaPara(recusar("acoes.sem_pessoa"), volta)
	}
	slices.Sort(pessoas)
	pessoas = slices.Compact(pessoas)
	if slices.Contains(pessoas, p.conta.PessoaID) {
		return voltaPara(recusar("erro.proprio"), volta)
	}
	mudaram := 0
	err = p.tx(func(tx pgx.Tx) error {
		type atual struct {
			ID      int64
			Ranking string
		}
		l, err := lista[atual](p.ctx, tx, `SELECT id, ranking FROM pessoas WHERE id = ANY($1) ORDER BY id FOR UPDATE`, pessoas)
		if err != nil {
			return err
		}
		if len(l) != len(pessoas) {
			return recusar("erro.selecao")
		}
		for _, x := range l {
			if x.Ranking == regra {
				continue
			}
			if _, err := tx.Exec(p.ctx, `UPDATE pessoas SET ranking=$2, versao=versao+1 WHERE id=$1`, x.ID, regra); err != nil {
				return err
			}
			var m mudancas
			m.campo("ranking", x.Ranking, regra)
			if err := p.auditar(tx, "pessoa.alterar", alvo("pessoa", x.ID), "ok", m.texto()); err != nil {
				return err
			}
			mudaram++
		}
		return nil
	})
	return p.seguido(voltaPara(err, volta), volta, "participantes.mudaram", mudaram, len(pessoas)-mudaram)
}
