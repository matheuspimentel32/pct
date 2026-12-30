package web

import (
	"context"
	"errors"
	"time"
)

// intervaloSincronizar fica um minuto abaixo de uma hora porque as tarefas são conferidas a cada minuto.
const intervaloSincronizar = 59 * time.Minute

// Tarefas roda em segundo plano até o contexto acabar: limpeza, sincronização de hora em hora, conferência diária da auditoria e avisos por e-mail.
func (s *Servidor) Tarefas(ctx context.Context) {
	if err := auditar(ctx, s.Banco, nil, "sistema.iniciar", "", "ok"); err != nil {
		s.Log.Error("registro do início", "erro", err)
	}
	siem := make(chan struct{})
	go func() { defer close(siem); s.repetirSIEM(ctx) }()
	defer func() {
		<-siem
		c, fim := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer fim()
		if err := errors.Join(auditar(c, s.Banco, nil, "sistema.parar", "", "ok"), s.enviarSIEM(c)); err != nil {
			s.Log.Error("registro da parada", "erro", err)
		}
	}()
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

// repetirSIEM confere a fila a cada poucos segundos, para um login da root chegar logo ao SIEM.
func (s *Servidor) repetirSIEM(ctx context.Context) {
	t := time.NewTicker(5 * time.Second)
	defer t.Stop()
	for {
		s.cuidar(ctx, "siem", s.enviarSIEM)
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
	}{{"limpeza", s.limpar}, {"sincronização", s.sincronizarDaHora}, {"trilha", s.verificarDoDia}, {"antivírus", s.cuidarAntivirus}, {"avisos", func(c context.Context) error { _, err := s.avisar(c); return err }}} {
		s.cuidar(ctx, t.nome, t.fn)
	}
}

func (s *Servidor) cuidar(ctx context.Context, nome string, fn func(context.Context) error) {
	defer func() {
		if e := recover(); e != nil {
			s.Log.Error("pânico em tarefa", "tarefa", nome, "erro", e)
		}
	}()
	c, fim := context.WithTimeout(ctx, 5*time.Minute)
	defer fim()
	if err := fn(c); err != nil && !errors.Is(err, context.Canceled) {
		s.Log.Error("tarefa", "tarefa", nome, "erro", err)
	}
}

// limpar apaga sessões vencidas, sobras de envio e e-mails guardados em prévias que ninguém confirmou.
func (s *Servidor) limpar(ctx context.Context) error {
	agora := s.Agora()
	if _, err := s.Banco.Exec(ctx, `DELETE FROM sessoes WHERE criada_em < $1`, agora.Add(-prazoSessao)); err != nil {
		return err
	}
	if err := s.limparQuarentena(); err != nil {
		return err
	}
	_, err := s.Banco.Exec(ctx, `UPDATE importacoes SET linhas=NULL WHERE linhas IS NOT NULL AND criada_em < $1`, agora.Add(-prazoImportacao))
	return err
}

// sincronizarDaHora mantém pessoas e perfis iguais ao diretório. Quem sai do Entra perde o acesso aqui em até uma hora.
func (s *Servidor) sincronizarDaHora(ctx context.Context) error {
	if cli, _, err := s.entraAtivo(ctx); err != nil || cli == nil {
		return err
	}
	// quem conseguir marcar a hora faz o trabalho; outra instância encontra a marca e sai
	t, err := s.Banco.Exec(ctx, `UPDATE tarefas SET tentada_em=$1 WHERE nome='sincronizar' AND tentada_em <= $2`, s.Agora(), s.Agora().Add(-intervaloSincronizar))
	if err != nil || t.RowsAffected() == 0 {
		return err
	}
	_, err = s.sincronizar(ctx, nil)
	return err
}
