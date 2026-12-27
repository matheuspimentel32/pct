package web

import (
	"bytes"
	"context"
	"net/mail"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
)

const (
	avisosPorVez     = 25 // pessoas por rodada de um minuto, abaixo do limite de envio de uma caixa do Exchange Online
	avisosTentativas = 5
)

type configAvisos struct {
	AvisosAtivos    bool
	AvisosRemetente string
	AvisosPrazo     int
	AvisosIdioma    string
	JanelaRenovacao int
}

const sqlConfigAvisos = `SELECT avisos_ativos, avisos_remetente, avisos_prazo, avisos_idioma, janela_renovacao FROM configuracao`

// chaveAviso identifica um aviso: o mesmo tipo só sai uma vez por renovação.
type chaveAviso struct {
	Pessoa, Treino int64
	Tipo           string
	Base           int64
}

// aAvisar lista os avisos que cabem hoje, já enviados ou não.
func (s *Servidor) aAvisar(ctx context.Context, c Consultor, hoje time.Time) (map[chaveAviso]Caso, error) {
	l, err := s.casos(ctx, c, 0, 0, hoje, false)
	r := map[chaveAviso]Caso{}
	for _, x := range l {
		for _, t := range x.Avisos {
			r[chaveAviso{x.PessoaID, x.TreinoID, t, x.UltimaID}] = x
		}
	}
	return r, err
}

func (p *Pedido) telaAvisos() error {
	cfg, err := um[configAvisos](p.ctx, p.s.Banco, sqlConfigAvisos)
	if err != nil {
		return err
	}
	ativa, err := p.s.lerSSO(p.ctx, p.s.Banco, "ativa")
	if err != nil {
		return err
	}
	l, err := p.s.aAvisar(p.ctx, p.s.Banco, p.Hoje)
	if err != nil {
		return err
	}
	feitos, err := lista[chaveAviso](p.ctx, p.s.Banco, `SELECT pessoa_id AS pessoa, treino_id AS treino, tipo, base FROM avisos WHERE estado IN ('enviado','falhou')`)
	if err != nil {
		return err
	}
	ja := map[chaveAviso]bool{}
	for _, f := range feitos {
		ja[f] = true
	}
	pessoas := map[int64]bool{}
	for k := range l {
		if !ja[k] {
			pessoas[k.Pessoa] = true
		}
	}
	n, err := um[struct {
		Enviados, Falhas int
		Ultimo           *time.Time
	}](p.ctx, p.s.Banco, `SELECT count(*) FILTER (WHERE estado='enviado') AS enviados, count(*) FILTER (WHERE estado='falhou') AS falhas, max(enviado_em) AS ultimo FROM avisos`)
	if err != nil {
		return err
	}
	return p.mostrar("avisos", p.T("avisos.titulo"), map[string]any{"C": cfg, "SSO": ativa != nil, "Avisar": len(pessoas), "N": n})
}

func (p *Pedido) salvarAvisos() error {
	rem, err := p.texto("remetente", 254, false)
	if err != nil {
		return err
	}
	rem = strings.ToLower(rem)
	if rem != "" {
		if e, err := mail.ParseAddress(rem); err != nil || e.Address != rem || strings.ContainsAny(rem, "/?#\\ ") {
			return recusar("avisos.remetente_invalido")
		}
	}
	val, err := p.numero("dias_validade", 0, 180)
	if err != nil {
		return err
	}
	prazo, err := p.numero("dias_prazo", 0, 29)
	if err != nil {
		return err
	}
	idioma, err := p.escolha("idioma", string(ptBR), string(enUS))
	if err != nil {
		return err
	}
	ativo := p.marcado("ativo")
	if ativo && rem == "" {
		return recusar("avisos.falta_remetente")
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		c, err := um[configAvisos](p.ctx, tx, sqlConfigAvisos+` FOR UPDATE`)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE configuracao SET avisos_ativos=$1, avisos_remetente=$2, avisos_prazo=$3, avisos_idioma=$4, janela_renovacao=$5`, ativo, rem, prazo, idioma, val); err != nil {
			return err
		}
		var m mudancas
		m.campo("ativo", c.AvisosAtivos, ativo)
		m.campo("remetente", c.AvisosRemetente, rem)
		m.campo("dias antes da validade", c.JanelaRenovacao, val)
		m.campo("dias antes do prazo", c.AvisosPrazo, prazo)
		m.campo("idioma", c.AvisosIdioma, idioma)
		return p.auditar(tx, "avisos.salvar", "", "ok", m.texto())
	}), "/gestao/avisos", "geral.salvo")
}

// itemAviso é uma linha do e-mail.
type itemAviso struct {
	ID       int64
	PessoaID int64
	TreinoID int64
	Tipo     string
	Base     int64
	Titulo   string    `db:"-"`
	Data     time.Time `db:"-"`
}

type cartaAviso struct {
	Idioma
	Nome, URL string
	Marca     string
	Itens     []itemAviso
}

// reservar escolhe quem avisar agora. A próxima tentativa já fica marcada antes do envio:
// se o sistema cair no meio, o aviso volta à fila em vez de se perder ou se repetir sem parar.
func (s *Servidor) reservar(ctx context.Context, agora time.Time) (itens []itemAviso, devidos map[chaveAviso]Caso, err error) {
	err = pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727006)`); err != nil {
			return err
		}
		if devidos, err = s.aAvisar(ctx, tx, diaDe(agora)); err != nil {
			return err
		}
		pessoas, treinos, tipos, bases := []int64{}, []int64{}, []string{}, []int64{}
		for k := range devidos {
			pessoas, treinos, tipos, bases = append(pessoas, k.Pessoa), append(treinos, k.Treino), append(tipos, k.Tipo), append(bases, k.Base)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO avisos (pessoa_id, treino_id, tipo, base, proxima_em, criado_em) SELECT p, t, k, b, $5, $5 FROM unnest($1::bigint[], $2::bigint[], $3::text[], $4::bigint[]) x(p,t,k,b) ON CONFLICT DO NOTHING`,
			pessoas, treinos, tipos, bases, agora); err != nil {
			return err
		}
		// quem concluiu ou saiu do público antes do envio não precisa mais do aviso
		if _, err := tx.Exec(ctx, `UPDATE avisos a SET estado='dispensado' WHERE estado='pendente' AND NOT EXISTS
			(SELECT 1 FROM unnest($1::bigint[], $2::bigint[], $3::text[], $4::bigint[]) x(p,t,k,b) WHERE p=a.pessoa_id AND t=a.treino_id AND k=a.tipo AND b=a.base)`, pessoas, treinos, tipos, bases); err != nil {
			return err
		}
		itens, err = lista[itemAviso](ctx, tx, `UPDATE avisos SET tentativas=tentativas+1, proxima_em=$1::timestamptz + make_interval(hours => (2 ^ tentativas)::int)
			WHERE estado='pendente' AND proxima_em <= $1 AND pessoa_id IN (SELECT DISTINCT pessoa_id FROM avisos WHERE estado='pendente' AND proxima_em <= $1 ORDER BY pessoa_id LIMIT $2)
			RETURNING id, pessoa_id, treino_id, tipo, base`, agora, avisosPorVez)
		return err
	})
	return itens, devidos, err
}

// avisar envia um e-mail por pessoa, com tudo o que ela precisa saber. Devolve quantos saíram.
func (s *Servidor) avisar(ctx context.Context) (int, error) {
	agora := s.Agora()
	cfg, err := um[configAvisos](ctx, s.Banco, sqlConfigAvisos)
	if err != nil || !cfg.AvisosAtivos || !regras.HoraDeAvisar(agora.In(fuso)) {
		return 0, err
	}
	cli, _, err := s.entraAtivo(ctx)
	if err != nil || cli == nil {
		return 0, err
	}
	itens, casos, err := s.reservar(ctx, agora)
	if err != nil || len(itens) == 0 {
		return 0, err
	}
	por, ids := map[int64][]itemAviso{}, []int64{}
	for _, i := range itens {
		t, err := valor[string](ctx, s.Banco, `SELECT titulo FROM treinos WHERE id=$1`, i.TreinoID)
		if err != nil {
			return 0, err
		}
		c := casos[chaveAviso{i.PessoaID, i.TreinoID, i.Tipo, i.Base}]
		i.Titulo = t
		if i.Tipo == regras.AvisoPrazo {
			i.Data = *c.Vence
		} else {
			i.Data = *c.ValidoAte
		}
		if por[i.PessoaID] == nil {
			ids = append(ids, i.PessoaID)
		}
		por[i.PessoaID] = append(por[i.PessoaID], i)
	}
	slices.Sort(ids)
	m, err := s.marca(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, id := range ids {
		if ctx.Err() != nil {
			return n, ctx.Err() // o que faltou volta à fila na próxima tentativa
		}
		q, err := um[struct{ Nome, Email string }](ctx, s.Banco, `SELECT nome, email FROM pessoas WHERE id=$1`, id)
		if err != nil {
			return n, err
		}
		l := por[id]
		slices.SortFunc(l, func(a, b itemAviso) int { return a.Data.Compare(b.Data) })
		idioma := Idioma(cfg.AvisosIdioma)
		// se o mesmo treinamento tem os dois avisos, o do prazo já diz tudo
		mostrar := slices.DeleteFunc(slices.Clone(l), func(x itemAviso) bool {
			return x.Tipo == regras.AvisoVenceu && slices.ContainsFunc(l, func(y itemAviso) bool { return y.TreinoID == x.TreinoID && y.Tipo == regras.AvisoPrazo })
		})
		assunto := idioma.N("email.assunto", len(mostrar))
		var b bytes.Buffer
		if err := s.telas["email"].ExecuteTemplate(&b, "email", cartaAviso{idioma, q.Nome, s.URL, m.Nome, mostrar}); err != nil {
			return n, err
		}
		erro := cli.Enviar(ctx, cfg.AvisosRemetente, q.Email, assunto, b.String())
		var doBanco []int64
		for _, i := range l {
			doBanco = append(doBanco, i.ID)
		}
		// grava mesmo se o sistema estiver parando: o e-mail já saiu
		g := context.WithoutCancel(ctx)
		if erro != nil {
			s.Log.Warn("aviso por e-mail", "erro", erro)
			if _, err := s.Banco.Exec(g, `UPDATE avisos SET estado='falhou' WHERE id = ANY($1) AND tentativas >= $2`, doBanco, avisosTentativas); err != nil {
				return n, err
			}
			if err := auditar(g, s.Banco, nil, "aviso.enviar", alvo("pessoa", id), "falha"); err != nil {
				return n, err
			}
			continue
		}
		n++
		if _, err := s.Banco.Exec(g, `UPDATE avisos SET estado='enviado', enviado_em=$2 WHERE id = ANY($1)`, doBanco, s.Agora()); err != nil {
			return n, err
		}
		if err := auditar(g, s.Banco, nil, "aviso.enviar", alvo("pessoa", id), "ok"); err != nil {
			return n, err
		}
	}
	return n, nil
}
