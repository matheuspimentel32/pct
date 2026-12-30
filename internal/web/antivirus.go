package web

import (
	"context"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/antivirus"
)

const (
	pastaQuarentena = "quarentena" // dentro da pasta de arquivos: o arquivo espera ali a resposta do antivírus

	intervaloAntivirus = 5*time.Minute - 10*time.Second // as tarefas são conferidas a cada minuto
	tempoRevisao       = 2 * time.Minute                // por rodada, para a revisão do acervo não atrasar as outras tarefas
	assinaturasVelhas  = 3 * 24 * time.Hour             // o ClamAV publica assinaturas todo dia
)

// motivoAntivirus dá nome curto à falha, para guardar e traduzir. O detalhe técnico fica só no log.
func motivoAntivirus(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, antivirus.ErrEndereco):
		return "endereco"
	case errors.Is(err, antivirus.ErrLimite):
		return "limite"
	case errors.Is(err, antivirus.ErrSenha):
		return "senha"
	case errors.Is(err, antivirus.ErrResposta):
		return "resposta"
	case errors.Is(err, antivirus.ErrTeste):
		return "teste"
	}
	return "conexao"
}

// doArquivo diz se o problema é daquele arquivo, e não do serviço.
func doArquivo(motivo string) bool { return motivo == "limite" || motivo == "senha" }

// aprovar só devolve nil quando o antivírus respondeu que o arquivo está limpo.
func (p *Pedido) aprovar(nome string, sha []byte, r io.Reader) error {
	// a resposta demora: um vídeo grande leva perto de um minuto. Fechar a tela não cancela, para a ameaça ficar registrada.
	p.ctx = context.WithoutCancel(p.ctx)
	c, prazo := http.NewResponseController(p.w), time.Now().Add(antivirus.Prazo+time.Minute)
	_, _ = c.SetReadDeadline(prazo), c.SetWriteDeadline(prazo)
	ameaca, err := p.s.antivirus.Verificar(p.ctx, r)
	arquivo := "arquivo: " + nome + "; SHA-256: " + hex.EncodeToString(sha)
	motivo := motivoAntivirus(err)
	switch {
	case err == nil && ameaca == "":
		return nil
	case err == nil:
		if err := p.auditar(p.s.Banco, "arquivo.bloquear", "", "negado", arquivo, "ameaça: "+ameaca); err != nil {
			return err
		}
		return recusar("antivirus.bloqueado")
	case motivo == "senha":
		if err := p.auditar(p.s.Banco, "arquivo.recusar", "", "negado", arquivo, "motivo: "+motivo); err != nil {
			return err
		}
		return recusar("antivirus.recusado_senha")
	}
	p.s.Log.Error("antivírus", "motivo", motivo, "erro", err)
	if err := p.auditar(p.s.Banco, "arquivo.recusar", "", "falha", arquivo, "motivo: "+motivo); err != nil {
		return err
	}
	if motivo == "limite" {
		return recusar("antivirus.recusado_limite")
	}
	if err := p.s.anotarFalha(p.ctx, motivo); err != nil {
		return err
	}
	return recusar("antivirus.recusado")
}

// anotarFalha guarda desde quando o serviço falha. A próxima conferência com sucesso limpa.
func (s *Servidor) anotarFalha(ctx context.Context, motivo string) error {
	_, err := s.Banco.Exec(ctx, `UPDATE antivirus SET falhou_em=coalesce(falhou_em,$1), falha=$2`, s.Agora(), motivo)
	return err
}

type situacaoAntivirus struct {
	ConferidoEm   *time.Time
	Versao        string
	AssinaturasEm *time.Time
	FalhouEm      *time.Time
	Falha         string
}

// Velhas diz se as assinaturas estão atrasadas ou sem data, que é o caso de um serviço sem a base oficial.
func (a situacaoAntivirus) Velhas(agora time.Time) bool {
	return a.AssinaturasEm == nil || agora.Sub(*a.AssinaturasEm) > assinaturasVelhas
}

func (s *Servidor) situacaoAntivirus(ctx context.Context) (situacaoAntivirus, error) {
	return um[situacaoAntivirus](ctx, s.Banco, `SELECT conferido_em, versao, assinaturas_em, falhou_em, falha FROM antivirus`)
}

// conferirAntivirus pergunta a versão e envia o arquivo de teste. A auditoria registra quando a situação muda e quando alguém pede.
func (s *Servidor) conferirAntivirus(ctx context.Context, registrar func(resultado, detalhe string) error) error {
	antes, err := s.situacaoAntivirus(ctx)
	if err != nil {
		return err
	}
	versao, assinaturas, falha := s.antivirus.Situacao(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	motivo, resultado, detalhe := motivoAntivirus(falha), "ok", versao
	if falha != nil {
		s.Log.Error("antivírus", "motivo", motivo, "erro", falha)
		resultado, detalhe = "falha", "motivo: "+motivo
		_, err = s.Banco.Exec(ctx, `UPDATE antivirus SET conferido_em=$1, falhou_em=coalesce(falhou_em,$1), falha=$2`, s.Agora(), motivo)
	} else {
		_, err = s.Banco.Exec(ctx, `UPDATE antivirus SET conferido_em=$1, versao=$2, assinaturas_em=$3, falhou_em=NULL, falha=''`, s.Agora(), versao, assinaturas)
	}
	if err != nil {
		return err
	}
	if registrar != nil {
		return registrar(resultado, detalhe)
	}
	if antes.ConferidoEm == nil || (antes.FalhouEm == nil) != (falha == nil) {
		return auditar(ctx, s.Banco, nil, "antivirus.conferir", "", resultado, detalhe)
	}
	return nil
}

// cuidarAntivirus confere o serviço e verifica o que foi guardado antes de existir antivírus.
func (s *Servidor) cuidarAntivirus(ctx context.Context) error {
	t, err := s.Banco.Exec(ctx, `UPDATE tarefas SET tentada_em=$1 WHERE nome='antivirus' AND tentada_em <= $2`, s.Agora(), s.Agora().Add(-intervaloAntivirus))
	if err != nil || t.RowsAffected() == 0 {
		return err
	}
	if err := s.conferirAntivirus(ctx, nil); err != nil {
		return err
	}
	if a, err := s.situacaoAntivirus(ctx); err != nil || a.FalhouEm != nil {
		return err
	}
	return s.revisarAcervo(ctx)
}

// revisarAcervo verifica os arquivos guardados sem verificação. Até lá, eles não são entregues a ninguém.
func (s *Servidor) revisarAcervo(ctx context.Context) error {
	if err := s.revisarLogo(ctx); err != nil {
		return err
	}
	l, err := lista[struct {
		ID    int64
		Chave string
	}](ctx, s.Banco, `SELECT id, chave FROM arquivos WHERE verificado_em IS NULL AND ameaca='' AND removido_em IS NULL ORDER BY id`)
	if err != nil {
		return err
	}
	var problemas error
	for inicio := time.Now(); len(l) > 0 && time.Since(inicio) < tempoRevisao; l = l[1:] {
		f, err := s.raiz.Open(l[0].Chave)
		if err != nil { // continua bloqueado; os outros não esperam por ele
			problemas = errors.Join(problemas, err)
			continue
		}
		ameaca, err := s.antivirus.Verificar(ctx, f)
		_ = f.Close()
		motivo := motivoAntivirus(err)
		switch {
		case err == nil && ameaca == "":
			_, err = s.Banco.Exec(ctx, `UPDATE arquivos SET verificado_em=$2 WHERE id=$1`, l[0].ID, s.Agora())
		case err == nil:
			err = s.retirarAmeaca(ctx, l[0].ID, l[0].Chave, ameaca)
		case doArquivo(motivo): // não dá para verificar: fica guardado e bloqueado
			err = pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `UPDATE arquivos SET ameaca=$2 WHERE id=$1`, l[0].ID, "nao_verificado:"+motivo); err != nil {
					return err
				}
				return auditar(ctx, tx, nil, "arquivo.reter", alvo("arquivo", l[0].ID), "falha", "motivo: "+motivo)
			})
		case ctx.Err() != nil:
			return ctx.Err()
		default:
			return errors.Join(problemas, err, s.anotarFalha(ctx, motivo))
		}
		if err != nil {
			return errors.Join(problemas, err)
		}
	}
	return problemas
}

// retirarAmeaca apaga o arquivo e guarda nome, hash e ameaça. O treinamento que o usava fica sem ele, e quem não concluiu recomeça.
func (s *Servidor) retirarAmeaca(ctx context.Context, id int64, chave, ameaca string) error {
	err := pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		for _, col := range []string{"video_id", "pdf_id"} {
			ts, err := lista[struct{ ID int64 }](ctx, tx, `UPDATE treinos SET `+col+`=NULL, material=material+1, versao=versao+1 WHERE `+col+`=$1 RETURNING id`, id)
			if err != nil {
				return err
			}
			for _, t := range ts {
				if err := auditar(ctx, tx, nil, "treino.material", alvo("treino", t.ID), "ok", "retirado pelo antivírus"); err != nil {
					return err
				}
			}
		}
		x, err := um[struct {
			Nome   string
			Sha256 []byte
		}](ctx, tx, `UPDATE arquivos SET ameaca=$2, verificado_em=$3, removido_em=$3 WHERE id=$1 RETURNING nome, sha256`, id, ameaca, s.Agora())
		if err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "arquivo.retirar", alvo("arquivo", id), "negado", "arquivo: "+x.Nome+"; SHA-256: "+hex.EncodeToString(x.Sha256), "ameaça: "+ameaca)
	})
	if err != nil {
		return err
	}
	s.apagarArquivo(chave)
	return nil
}

func (s *Servidor) revisarLogo(ctx context.Context) error {
	x, err := um[struct{ Imagem []byte }](ctx, s.Banco, `SELECT imagem FROM marca WHERE verificada_em IS NULL`)
	if err == errNaoExiste {
		return nil
	}
	if err != nil {
		return err
	}
	ameaca, err := s.antivirus.Verificar(ctx, strings.NewReader(string(x.Imagem)))
	if motivo := motivoAntivirus(err); err != nil {
		if doArquivo(motivo) {
			return err // sem verificação, o logo continua escondido
		}
		return errors.Join(err, s.anotarFalha(ctx, motivo))
	}
	if ameaca == "" {
		_, err := s.Banco.Exec(ctx, `UPDATE marca SET verificada_em=$1 WHERE verificada_em IS NULL AND imagem=$2`, s.Agora(), x.Imagem)
		return err
	}
	return pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM marca WHERE imagem=$1`, x.Imagem); err != nil {
			return err
		}
		return auditar(ctx, tx, nil, "arquivo.retirar", "", "negado", "arquivo: logo", "ameaça: "+ameaca)
	})
}

// limparQuarentena apaga o que sobrou de um envio interrompido por queda do programa.
func (s *Servidor) limparQuarentena() error {
	d, err := s.raiz.Open(pastaQuarentena)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }()
	l, err := d.ReadDir(-1)
	if err != nil {
		return err
	}
	for _, x := range l {
		i, err := x.Info()
		if err != nil || time.Since(i.ModTime()) < 2*time.Hour { // pode ser de um envio em curso, também de outra instância
			continue
		}
		if err := s.raiz.Remove(pastaQuarentena + "/" + x.Name()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

func (p *Pedido) telaAntivirus() error {
	a, err := p.s.situacaoAntivirus(p.ctx)
	if err != nil {
		return err
	}
	n, err := um[struct{ Verificados, Esperando, Retidos, Retirados int }](p.ctx, p.s.Banco, `SELECT count(*) FILTER (WHERE verificado_em IS NOT NULL AND removido_em IS NULL) AS verificados,
		count(*) FILTER (WHERE verificado_em IS NULL AND ameaca='' AND removido_em IS NULL) AS esperando, count(*) FILTER (WHERE verificado_em IS NULL AND ameaca<>'' AND removido_em IS NULL) AS retidos,
		count(*) FILTER (WHERE verificado_em IS NOT NULL AND ameaca<>'') AS retirados FROM arquivos`)
	if err != nil {
		return err
	}
	return p.mostrar("antivirus", p.T("antivirus.titulo"), map[string]any{"A": a, "N": n, "Velhas": a.Velhas(p.Agora)})
}

// verificarAntivirus é o botão da tela. O resultado aparece nela mesma.
func (p *Pedido) verificarAntivirus() error {
	if err := p.s.conferirAntivirus(p.ctx, func(resultado, detalhe string) error {
		return p.auditar(p.s.Banco, "antivirus.conferir", "", resultado, detalhe)
	}); err != nil {
		return err
	}
	return p.ir("/gestao/antivirus", "antivirus.conferido")
}

// alertasAntivirus vão para a tela inicial de quem cuida do sistema.
func (p *Pedido) alertasAntivirus() (l []alerta, err error) {
	a, err := p.s.situacaoAntivirus(p.ctx)
	if err != nil {
		return nil, err
	}
	switch {
	case a.FalhouEm != nil:
		l = append(l, alerta{p.T("antivirus.alerta_fora", p.Hora(a.FalhouEm)), "/gestao/antivirus"})
	case a.ConferidoEm == nil: // sistema recém-instalado: a primeira conferência acontece no primeiro minuto
	case a.AssinaturasEm == nil:
		l = append(l, alerta{p.T("antivirus.alerta_sem_data"), "/gestao/antivirus"})
	case a.Velhas(p.Agora):
		l = append(l, alerta{p.T("antivirus.alerta_velhas", p.Data(a.AssinaturasEm)), "/gestao/antivirus"})
	}
	n, err := um[struct{ Recusados, Retirados, Retidos int }](p.ctx, p.s.Banco, `SELECT count(*) FILTER (WHERE acao='arquivo.recusar' AND quando > $1) AS recusados,
		count(*) FILTER (WHERE acao='arquivo.retirar') AS retirados, count(*) FILTER (WHERE acao='arquivo.reter') AS retidos
		FROM auditoria WHERE quando > $2 AND (acao IN ('arquivo.retirar','arquivo.reter') OR (acao='arquivo.recusar' AND resultado='falha'))`, p.Agora.Add(-24*time.Hour), p.Agora.Add(-7*24*time.Hour))
	if err != nil {
		return nil, err
	}
	for _, x := range []struct {
		n           int
		chave, acao string
	}{{n.Recusados, "antivirus.alerta_recusados", "arquivo.recusar"}, {n.Retirados, "antivirus.alerta_retirados", "arquivo.retirar"}, {n.Retidos, "antivirus.alerta_retidos", "arquivo.reter"}} {
		if x.n > 0 {
			l = append(l, alerta{p.N(x.chave, x.n), "/auditoria?acao=" + x.acao})
		}
	}
	return l, nil
}
