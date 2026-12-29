package web

import (
	"fmt"

	"github.com/jackc/pgx/v5"
)

// O que conta como registro. Serve só para mostrar ou não o botão: quem recusa a exclusão é a chave estrangeira do banco.
const (
	sqlTreinoUsado   = `SELECT EXISTS (SELECT 1 FROM conclusoes WHERE treino_id=$1) OR EXISTS (SELECT 1 FROM andamentos WHERE treino_id=$1) OR EXISTS (SELECT 1 FROM avisos WHERE treino_id=$1)`
	sqlCampanhaUsada = `SELECT EXISTS (SELECT 1 FROM resultados WHERE campanha_id=$1)`
)

// exclusao é o que a tela de confirmação mostra. O tipo também é o começo das chaves de texto.
type exclusao struct {
	Tipo, Nome, Volta string
	Usado             bool
}

func (p *Pedido) telaExcluirTreino() error {
	t, err := p.treinoDaRota()
	if err != nil {
		return err
	}
	usado, err := valor[bool](p.ctx, p.s.Banco, sqlTreinoUsado, t.ID)
	if err != nil {
		return err
	}
	return p.mostrar("excluir", p.T("treino.excluir"), exclusao{"treino", t.Titulo, fmt.Sprintf("/gestao/treinos/%d", t.ID), usado})
}

func (p *Pedido) telaExcluirCampanha() error {
	c, err := p.campanhaDaRota(p.s.Banco)
	if err != nil {
		return err
	}
	usada, err := valor[bool](p.ctx, p.s.Banco, sqlCampanhaUsada, c.ID)
	if err != nil {
		return err
	}
	return p.mostrar("excluir", p.T("campanha.excluir"), exclusao{"campanha", c.Nome, fmt.Sprintf("/gestao/phishing/%d", c.ID), usada})
}

// apagar executa as exclusões em ordem. O banco recusa quando existe registro, mesmo que ele tenha acabado de surgir.
func (p *Pedido) apagar(tx pgx.Tx, id int64, recusa string, sqls ...string) error {
	for _, sql := range sqls {
		_, err := tx.Exec(p.ctx, sql, id)
		if codigoSQL(err) == "23503" {
			return recusar(recusa)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// excluirTreino apaga o treinamento sem registros, com questões, público, prévias e material.
func (p *Pedido) excluirTreino() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	if !p.confirmou() {
		return recusar("tema.nao_confirmou")
	}
	var velhos []string
	err = p.tx(func(tx pgx.Tx) error {
		// as prévias vêm antes do treinamento, na mesma ordem de quem confirma uma importação: assim um não trava o outro
		if err := p.apagar(tx, id, "treino.tem_registros", `DELETE FROM importacoes WHERE treino_id=$1`); err != nil {
			return err
		}
		t, err := um[struct {
			Titulo         string
			VideoID, PdfID *int64
		}](p.ctx, tx, `SELECT titulo, video_id, pdf_id FROM treinos WHERE id=$1 FOR UPDATE`, id)
		if err != nil {
			return err
		}
		if err := p.apagar(tx, id, "treino.tem_registros",
			`DELETE FROM alternativas WHERE questao_id IN (SELECT id FROM questoes WHERE treino_id=$1)`,
			`DELETE FROM questoes WHERE treino_id=$1`,
			`DELETE FROM treino_areas WHERE treino_id=$1`,
			`DELETE FROM treino_pessoas WHERE treino_id=$1`,
			`DELETE FROM treinos WHERE id=$1`); err != nil {
			return err
		}
		for _, a := range []*int64{t.VideoID, t.PdfID} {
			chave, err := aposentarArquivo(p.ctx, tx, a)
			if err != nil {
				return err
			}
			velhos = append(velhos, chave)
		}
		return p.auditar(tx, "treino.excluir", alvo("treino", id), "ok", "título: "+t.Titulo)
	})
	if err != nil {
		return voltaPara(err, fmt.Sprintf("/gestao/treinos/%d", id))
	}
	for _, chave := range velhos {
		p.s.apagarArquivo(chave)
	}
	return p.ir("/gestao/treinos", "geral.excluido")
}

// excluirCampanha apaga a campanha sem resultados, com as prévias de importação.
func (p *Pedido) excluirCampanha() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	if !p.confirmou() {
		return recusar("tema.nao_confirmou")
	}
	err = p.tx(func(tx pgx.Tx) error {
		c, err := p.campanhaDaRota(tx)
		if err != nil {
			return err
		}
		if err := p.apagar(tx, id, "campanha.tem_registros", `DELETE FROM importacoes WHERE campanha_id=$1`, `DELETE FROM campanhas WHERE id=$1`); err != nil {
			return err
		}
		return p.auditar(tx, "campanha.excluir", alvo("campanha", id), "ok", "nome: "+c.Nome)
	})
	return p.seguido(voltaPara(err, fmt.Sprintf("/gestao/phishing/%d", id)), "/gestao/phishing", "geral.excluido")
}
