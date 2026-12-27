package web

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/entra"
)

var errSumiria = errors.New("a sincronização faria sumir mais da metade dos colaboradores")

func travarDiretorio(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(727002)`)
	return err
}

type gravada struct {
	ID       int64
	Situacao string
	Nova     bool
}

func cortar(v string, n int) string {
	r := []rune(strings.TrimSpace(v))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}

// gravarDoDiretorio cria ou atualiza a pessoa. O ID do Entra identifica; o e-mail só liga um cadastro que ainda não tem ID.
// O desligamento e a admissão registrados no PCT prevalecem.
func gravarDoDiretorio(ctx context.Context, tx pgx.Tx, u entra.Usuario) (gravada, error) {
	email := u.Email()
	nome := cortar(u.Nome, 200)
	if nome == "" {
		nome = cortar(email, 200)
	}
	if email == "" || len(email) > 254 || !entra.IDValido(u.ID) {
		return gravada{}, errors.New("pessoa do diretório sem e-mail ou ID válido")
	}
	oid := strings.ToLower(u.ID)
	var area *int64
	if d := cortar(u.Departamento, 120); d != "" {
		var id int64
		err := tx.QueryRow(ctx, `INSERT INTO areas (nome) VALUES ($1) ON CONFLICT (lower(nome)) DO UPDATE SET nome=areas.nome RETURNING id`, d).Scan(&id)
		if err != nil {
			return gravada{}, err
		}
		area = &id
	}
	// e-mail reaproveitado por outra pessoa: o cadastro antigo fica com seu histórico, sem o e-mail
	if _, err := tx.Exec(ctx, `UPDATE pessoas SET email='antigo-'||id||'@invalido' WHERE email=$1 AND entra_id<>$2`, email, oid); err != nil {
		return gravada{}, err
	}
	const campos = `nome=$2, email=$3, area_id=coalesce($4, area_id), admissao=coalesce(admissao, $5), entra_id=$1,
		situacao=CASE WHEN situacao='desligado' THEN situacao ELSE 'ativo' END`
	for _, onde := range []string{`entra_id=$1`, `email=$3 AND entra_id IS NULL`} {
		x, err := um[gravada](ctx, tx, `UPDATE pessoas SET `+campos+` WHERE `+onde+` RETURNING id, situacao, false AS nova`, oid, nome, email, area, u.DataAdmissao())
		if err != errNaoExiste {
			return x, err
		}
	}
	return um[gravada](ctx, tx, `INSERT INTO pessoas (entra_id, nome, email, area_id, admissao) VALUES ($1,$2,$3,$4,$5) RETURNING id, situacao, true AS nova`, oid, nome, email, area, u.DataAdmissao())
}

// gravarGrupos troca os grupos da conta pelos que vieram do diretório.
func gravarGrupos(ctx context.Context, tx pgx.Tx, pessoa int64, grupos []string) (conta int64, err error) {
	err = tx.QueryRow(ctx, `INSERT INTO contas (pessoa_id) VALUES ($1) ON CONFLICT (pessoa_id) DO UPDATE SET pessoa_id=excluded.pessoa_id RETURNING id`, pessoa).Scan(&conta)
	if err != nil {
		return 0, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM conta_grupos WHERE conta_id=$1 AND grupo <> ALL($2)`, conta, grupos); err != nil {
		return 0, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO conta_grupos SELECT $1, unnest($2::text[]) ON CONFLICT DO NOTHING`, conta, grupos)
	return conta, err
}

type resultadoSinc struct{ Encontradas, Criadas, Sumidas int }

// sincronizar lê os grupos no diretório e atualiza pessoas, departamentos e perfis.
// Lê tudo antes de gravar: uma falha no meio não altera nada.
func (s *Servidor) sincronizar(ctx context.Context, conta *int64) (r resultadoSinc, err error) {
	defer func() {
		if err == nil {
			return
		}
		res := "falha"
		if errors.Is(err, errSumiria) {
			res = "recusada"
		}
		_, e1 := s.Banco.Exec(ctx, `INSERT INTO sincronizacoes (quando, resultado, encontradas, sumidas, conta_id) VALUES ($1,$2,$3,$4,$5)`, s.Agora(), res, r.Encontradas, r.Sumidas, conta)
		if e2 := auditar(ctx, s.Banco, conta, "diretorio.sincronizar", "", "falha", res); e1 != nil || e2 != nil {
			s.Log.Error("registro da sincronização", "erro", errors.Join(e1, e2))
		}
	}()
	cli, grupos, err := s.entraAtivo(ctx)
	if err != nil {
		return r, err
	}
	if cli == nil {
		return r, recusar("pessoas.sem_sso")
	}
	pessoas, perfis := map[string]entra.Usuario{}, map[string][]string{}
	for id, g := range grupos {
		l, err := cli.Membros(ctx, id)
		if err != nil {
			return r, err
		}
		for _, u := range l {
			if u.Ativo == nil {
				return r, errors.New("sem permissão para ler os dados das pessoas")
			}
			if !*u.Ativo || u.Email() == "" {
				continue // conta desativada no diretório conta como não encontrada
			}
			pessoas[u.ID] = u
			perfis[u.ID] = append(perfis[u.ID], g)
		}
	}
	r.Encontradas = len(pessoas)
	ids := make([]string, 0, len(pessoas))
	for id := range pessoas {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	err = pgx.BeginFunc(ctx, s.Banco, func(tx pgx.Tx) error {
		if err := travarDiretorio(ctx, tx); err != nil {
			return err
		}
		// a proteção contra sumiço em massa só conta quem já veio do diretório: um usuário local pode nunca ter existido lá
		ativos, err := valor[int](ctx, tx, `SELECT count(*) FROM pessoas WHERE situacao='ativo' AND entra_id IS NOT NULL`)
		if err != nil {
			return err
		}
		vistas := make([]int64, 0, len(ids))
		for _, id := range ids {
			x, err := gravarDoDiretorio(ctx, tx, pessoas[id])
			if err != nil {
				return err
			}
			if x.Nova {
				r.Criadas++
			}
			vistas = append(vistas, x.ID)
			if _, err := gravarGrupos(ctx, tx, x.ID, perfis[id]); err != nil {
				return err
			}
		}
		sumiram, err := lista[struct{ DoDiretorio bool }](ctx, tx, `UPDATE pessoas SET situacao='nao_encontrado' WHERE situacao='ativo' AND id <> ALL($1) RETURNING entra_id IS NOT NULL AS do_diretorio`, vistas)
		if err != nil {
			return err
		}
		r.Sumidas = len(sumiram)
		conhecidas := 0
		for _, x := range sumiram {
			if x.DoDiretorio {
				conhecidas++
			}
		}
		if conhecidas*2 > ativos {
			return errSumiria
		}
		if _, err := tx.Exec(ctx, `DELETE FROM conta_grupos WHERE conta_id IN (SELECT id FROM contas WHERE pessoa_id <> ALL($1))`, vistas); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO sincronizacoes (quando, resultado, encontradas, criadas, sumidas, conta_id) VALUES ($1,'ok',$2,$3,$4,$5)`,
			s.Agora(), r.Encontradas, r.Criadas, r.Sumidas, conta); err != nil {
			return err
		}
		return auditar(ctx, tx, conta, "diretorio.sincronizar", "", "ok", fmt.Sprintf("encontrados: %d; novos: %d; não encontrados: %d", r.Encontradas, r.Criadas, r.Sumidas))
	})
	return r, err
}

func (p *Pedido) sincronizarAgora() error {
	ctx, fim := context.WithTimeout(p.ctx, 50*time.Second)
	defer fim()
	r, err := p.s.sincronizar(ctx, &p.conta.ID)
	var f *falha
	switch {
	case errors.As(err, &f):
		return voltaPara(err, "/pessoas")
	case errors.Is(err, errSumiria):
		return voltaPara(recusar("pessoas.sinc_recusada", r.Sumidas), "/pessoas")
	case err != nil:
		p.s.Log.Error("sincronização", "erro", err)
		return voltaPara(recusar("pessoas.sinc_falhou"), "/pessoas")
	}
	return p.ir("/pessoas", "pessoas.sinc_ok", r.Encontradas, r.Criadas, r.Sumidas)
}
