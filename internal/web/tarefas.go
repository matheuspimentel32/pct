package web

import (
	"context"
	"errors"
	"time"
)

// horaSincronizar é a partir de quando a sincronização do dia pode rodar.
const horaSincronizar = 5

// Tarefas roda em segundo plano até o contexto acabar: limpeza, sincronização diária e avisos por e-mail.
func (s *Servidor) Tarefas(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		s.rodada(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// rodada executa cada tarefa separada: a falha de uma não impede as outras.
func (s *Servidor) rodada(ctx context.Context) {
	for _, t := range []struct {
		nome string
		fn   func(context.Context) error
	}{{"limpeza", s.limpar}, {"sincronização", s.sincronizarDoDia}, {"avisos", func(c context.Context) error { _, err := s.avisar(c); return err }}} {
		func() {
			defer func() {
				if e := recover(); e != nil {
					s.Log.Error("pânico em tarefa", "tarefa", t.nome, "erro", e)
				}
			}()
			c, fim := context.WithTimeout(ctx, 5*time.Minute)
			defer fim()
			if err := t.fn(c); err != nil && !errors.Is(err, context.Canceled) {
				s.Log.Error("tarefa", "tarefa", t.nome, "erro", err)
			}
		}()
	}
}

// limpar apaga sessões vencidas e e-mails guardados em prévias que ninguém confirmou.
func (s *Servidor) limpar(ctx context.Context) error {
	agora := s.Agora()
	if _, err := s.Banco.Exec(ctx, `DELETE FROM sessoes WHERE criada_em < $1`, agora.Add(-prazoPessoa.total)); err != nil {
		return err
	}
	_, err := s.Banco.Exec(ctx, `UPDATE importacoes SET linhas=NULL WHERE linhas IS NOT NULL AND criada_em < $1`, agora.Add(-prazoImportacao))
	return err
}

// sincronizarDoDia roda uma vez por dia. Se falhar, tenta de novo a cada hora.
func (s *Servidor) sincronizarDoDia(ctx context.Context) error {
	agora := s.Agora().In(fuso)
	if agora.Hour() < horaSincronizar {
		return nil
	}
	if cli, _, err := s.entraAtivo(ctx); err != nil || cli == nil {
		return err
	}
	meiaNoite := time.Date(agora.Year(), agora.Month(), agora.Day(), 0, 0, 0, 0, fuso)
	// quem conseguir marcar a hora faz o trabalho; outra instância encontra a marca e sai
	t, err := s.Banco.Exec(ctx, `UPDATE tarefas SET tentada_em=$1 WHERE nome='sincronizar' AND tentada_em <= $1::timestamptz - interval '1 hour'
		AND NOT EXISTS (SELECT 1 FROM sincronizacoes WHERE quando >= $2 AND resultado IN ('ok','recusada') AND conta_id IS NULL)`, agora, meiaNoite)
	if err != nil || t.RowsAffected() == 0 {
		return err
	}
	_, err = s.sincronizar(ctx, nil)
	return err
}
