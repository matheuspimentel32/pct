package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

// A trilha encadeia os registros da auditoria: cada elo leva o hash do anterior. O banco grava os elos;
// a conferência é refeita aqui, por outro caminho, para que uma função trocada no banco não confira a si mesma.

const (
	loteTrilha       = 5000
	intervaloTrilha  = 24*time.Hour - time.Minute // as tarefas são conferidas a cada minuto
	atrasoTrilha     = 3 * 24 * time.Hour         // sem conferência por mais tempo que isso, a tela inicial avisa
	motivoAlterado   = "alterado"
	motivoExcluido   = "excluido"
	motivoSemElo     = "sem_elo"
	motivoFimCortado = "fim_cortado"
)

// verificacao é o resultado de uma conferência. Divergente é o número do primeiro registro que não confere.
type verificacao struct {
	Quando     time.Time
	Quem       *string // vazio: conferência diária
	Conferidos int64
	Posicao    int64
	Hash       []byte
	Divergente *int64
	Motivo     string
}

// Atrasada diz que a conferência diária parou de acontecer.
func (v verificacao) Atrasada(agora time.Time) bool { return agora.Sub(v.Quando) > atrasoTrilha }

// elo é um registro com o lugar dele na trilha. Sem o registro, os campos vêm vazios.
type elo struct {
	Posicao     int64
	AuditoriaID int64
	Hash        []byte
	Existe      bool
	Quando      *time.Time
	ContaID     *int64
	Acao        string
	Alvo        string
	Resultado   string
	Detalhe     string
	IP          string
	Navegador   string
	Rota        string
	Pedido      string
}

// calcular repete a conta da função auditoria_hash do banco. O tamanho antes de cada campo impede que dois registros diferentes deem o mesmo texto.
func (e elo) calcular(anterior []byte) []byte {
	conta := ""
	if e.ContaID != nil {
		conta = strconv.FormatInt(*e.ContaID, 10)
	}
	h := sha256.New()
	h.Write(anterior)
	for _, v := range []string{strconv.FormatInt(e.Posicao, 10), strconv.FormatInt(e.AuditoriaID, 10), strconv.FormatInt(e.Quando.UnixMicro(), 10), conta,
		e.Acao, e.Alvo, e.Resultado, e.Detalhe, e.IP, e.Navegador, e.Rota, e.Pedido} {
		h.Write([]byte(strconv.Itoa(len(v)) + ":" + v))
	}
	return h.Sum(nil)
}

const sqlElos = `SELECT e.posicao, e.auditoria_id, e.hash, a.id IS NOT NULL AS existe, a.quando, a.conta_id, coalesce(a.acao,'') AS acao, coalesce(a.alvo,'') AS alvo, coalesce(a.resultado,'') AS resultado,
	coalesce(a.detalhe,'') AS detalhe, coalesce(a.ip,'') AS ip, coalesce(a.navegador,'') AS navegador, coalesce(a.rota,'') AS rota, coalesce(a.pedido,'') AS pedido
	FROM auditoria_elos e LEFT JOIN auditoria a ON a.id=e.auditoria_id WHERE e.posicao > $1 ORDER BY e.posicao LIMIT $2`

// conferirTrilha percorre a trilha do começo até o primeiro registro que não confere.
func conferirTrilha(ctx context.Context, tx pgx.Tx) (v verificacao, err error) {
	v.Hash = []byte{}
	// a conferência que foi mais longe denuncia quem cortar o fim da trilha ou refazer todos os hashes
	antes, err := lista[struct {
		Posicao int64
		Hash    []byte
	}](ctx, tx, `SELECT posicao, hash FROM auditoria_verificacoes ORDER BY posicao DESC, id DESC LIMIT 1`)
	if err != nil {
		return v, err
	}
	achou := func(id int64, motivo string) { v.Divergente, v.Motivo = &id, motivo }
	var ultimo int64
	for v.Divergente == nil {
		l, err := lista[elo](ctx, tx, sqlElos, v.Posicao, loteTrilha)
		if err != nil {
			return v, err
		}
		for _, e := range l {
			h := []byte(nil)
			if e.Posicao != v.Posicao+1 || !e.Existe {
				achou(e.AuditoriaID, motivoExcluido)
				break
			}
			if h = e.calcular(v.Hash); !bytes.Equal(h, e.Hash) || (len(antes) > 0 && e.Posicao == antes[0].Posicao && !bytes.Equal(h, antes[0].Hash)) {
				achou(e.AuditoriaID, motivoAlterado)
				break
			}
			v.Posicao, v.Hash, ultimo = e.Posicao, h, e.AuditoriaID
			v.Conferidos++
		}
		if len(l) < loteTrilha {
			break
		}
	}
	solto, err := valor[*int64](ctx, tx, `SELECT min(a.id) FROM auditoria a WHERE NOT EXISTS (SELECT 1 FROM auditoria_elos e WHERE e.auditoria_id=a.id)`)
	if err != nil {
		return v, err
	}
	if solto != nil && (v.Divergente == nil || *solto < *v.Divergente) {
		achou(*solto, motivoSemElo)
	}
	if v.Divergente == nil && len(antes) > 0 && antes[0].Posicao > v.Posicao {
		achou(ultimo, motivoFimCortado)
	}
	return v, nil
}

// verificarTrilha lê tudo de um mesmo instante e só depois grava o resultado, em outra transação: o próprio registro da conferência também entra na trilha.
func (s *Servidor) verificarTrilha(ctx context.Context, conta *int64, gravar func(tx pgx.Tx, resultado, detalhe string) error) (v verificacao, err error) {
	err = pgx.BeginTxFunc(ctx, s.Banco, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		v, err = conferirTrilha(ctx, tx)
		return err
	})
	if err != nil {
		return v, err
	}
	v.Quando = s.Agora()
	return v, pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO auditoria_verificacoes (quando, conta_id, conferidos, posicao, hash, divergente, motivo) VALUES ($1,$2,$3,$4,$5,$6,$7)`,
			v.Quando, conta, v.Conferidos, v.Posicao, v.Hash, v.Divergente, v.Motivo); err != nil {
			return err
		}
		if v.Divergente == nil {
			return gravar(tx, "ok", fmt.Sprintf("registros conferidos: %d; hash: %x", v.Conferidos, v.Hash))
		}
		return gravar(tx, "falha", fmt.Sprintf("primeiro registro divergente: %d; motivo: %s; registros conferidos: %d", *v.Divergente, v.Motivo, v.Conferidos))
	})
}

// verificarDoDia confere a trilha uma vez por dia. Quem conseguir marcar a hora faz o trabalho; outra instância encontra a marca e sai.
func (s *Servidor) verificarDoDia(ctx context.Context) error {
	t, err := s.Banco.Exec(ctx, `UPDATE tarefas SET tentada_em=$1 WHERE nome='verificar_auditoria' AND tentada_em <= $2`, s.Agora(), s.Agora().Add(-intervaloTrilha))
	if err != nil || t.RowsAffected() == 0 {
		return err
	}
	v, err := s.verificarTrilha(ctx, nil, func(tx pgx.Tx, r, d string) error { return auditar(ctx, tx, nil, "auditoria.verificar", "", r, d) })
	if err == nil && v.Divergente != nil {
		s.Log.Error("trilha de auditoria divergente", "registro", *v.Divergente, "motivo", v.Motivo)
	}
	return err
}

func (p *Pedido) verificarAuditoria() error {
	v, err := p.s.verificarTrilha(p.ctx, &p.conta.ID, func(tx pgx.Tx, r, d string) error { return p.auditar(tx, "auditoria.verificar", "", r, d) })
	if err != nil {
		return err
	}
	if v.Divergente != nil {
		return voltaPara(recusar("trilha.divergente", *v.Divergente, p.T("trilha.motivo_"+v.Motivo)), "/auditoria")
	}
	return p.ir("/auditoria", "trilha.integra", v.Conferidos)
}

// ultimaVerificacao devolve nil quando a trilha ainda não foi conferida.
func (p *Pedido) ultimaVerificacao() (*verificacao, error) {
	l, err := lista[verificacao](p.ctx, p.s.Banco, `SELECT v.quando, CASE WHEN v.conta_id IS NOT NULL THEN coalesce(q.nome, k.login) END AS quem, v.conferidos, v.posicao, v.hash, v.divergente, v.motivo
		FROM auditoria_verificacoes v LEFT JOIN contas k ON k.id=v.conta_id LEFT JOIN pessoas q ON q.id=k.pessoa_id ORDER BY v.id DESC LIMIT 1`)
	if err != nil || len(l) == 0 {
		return nil, err
	}
	return &l[0], nil
}

// alerta é um aviso da tela inicial para quem administra, com o endereço onde ele se resolve.
type alerta struct{ Texto, Endereco string }

func (p *Pedido) alertas() (l []alerta, err error) {
	if p.Pode("auditoria.ver") {
		v, err := p.ultimaVerificacao()
		if err != nil {
			return nil, err
		}
		switch {
		case v == nil: // sistema recém-instalado: a primeira conferência acontece no primeiro minuto
		case v.Divergente != nil:
			l = append(l, alerta{p.T("trilha.divergente", *v.Divergente, p.T("trilha.motivo_"+v.Motivo)), "/auditoria"})
		case v.Atrasada(p.Agora):
			l = append(l, alerta{p.T("trilha.atrasada", p.Hora(v.Quando)), "/auditoria"})
		}
	}
	if p.Pode("sistema.gerir") {
		a, err := p.alertasAntivirus()
		return append(l, a...), err
	}
	return l, nil
}
