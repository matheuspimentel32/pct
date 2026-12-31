// Package banco abre a conexão com o PostgreSQL e aplica as migrações.
package banco

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed sql/*.sql
var arquivos embed.FS

// Abrir conecta o usuário da aplicação. Só aceita TLS com verificação completa do servidor.
func Abrir(ctx context.Context, url string) (*pgxpool.Pool, error) {
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return nil, errors.New("endereço do banco inválido") // o erro original traria a senha
	}
	if err := exigirTLS(&cfg.ConnConfig.Config.TLSConfig, cfg.ConnConfig.Fallbacks != nil, len(cfg.ConnConfig.Fallbacks)); err != nil {
		return nil, err
	}
	cfg.ConnConfig.RuntimeParams["application_name"] = "pct"
	cfg.ConnConfig.RuntimeParams["search_path"] = "pct"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "15000"
	cfg.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "30000"
	cfg.ConnConfig.RuntimeParams["jit"] = "off" // compilar a consulta da tela Ciclos demora mais que rodá-la e, sem CPU, estoura o limite acima
	return pgxpool.NewWithConfig(ctx, cfg)
}

// Migracao é um par de arquivos SQL, de ida e de volta.
type Migracao struct {
	Numero     int
	Nome       string
	Ida, Volta string
}

var nomeArquivo = regexp.MustCompile(`^(\d{3})_([a-z_]+)\.(ida|volta)\.sql$`)

// Migracoes lista as migrações embutidas no programa, em ordem.
func Migracoes() ([]Migracao, error) {
	nomes, err := fs.Glob(arquivos, "sql/*.sql")
	if err != nil {
		return nil, err
	}
	m := map[int]*Migracao{}
	for _, n := range nomes {
		p := nomeArquivo.FindStringSubmatch(n[len("sql/"):])
		if p == nil {
			return nil, fmt.Errorf("nome de migração inválido: %s", n)
		}
		num, _ := strconv.Atoi(p[1])
		b, err := arquivos.ReadFile(n)
		if err != nil {
			return nil, err
		}
		if m[num] == nil {
			m[num] = &Migracao{Numero: num, Nome: p[2]}
		}
		if p[3] == "ida" {
			m[num].Ida = string(b)
		} else {
			m[num].Volta = string(b)
		}
	}
	var l []Migracao
	for _, x := range m {
		if x.Ida == "" || x.Volta == "" {
			return nil, fmt.Errorf("migração %03d sem ida ou sem volta", x.Numero)
		}
		l = append(l, *x)
	}
	sort.Slice(l, func(i, j int) bool { return l[i].Numero < l[j].Numero })
	return l, nil
}

// Migrar leva o banco até a versão alvo, para frente ou para trás. Alvo negativo: a última.
// Cada passo roda numa transação, e uma trava impede duas migrações ao mesmo tempo.
func Migrar(ctx context.Context, url string, alvo int, avisar func(string)) error {
	cfg, err := pgx.ParseConfig(url)
	if err != nil {
		return errors.New("endereço do banco inválido")
	}
	if err := exigirTLS(&cfg.TLSConfig, cfg.Fallbacks != nil, len(cfg.Fallbacks)); err != nil {
		return err
	}
	cfg.RuntimeParams["search_path"] = "pct"
	con, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("conexão com o banco: %w", err)
	}
	defer con.Close(ctx)
	if _, err := con.Exec(ctx, `SELECT pg_advisory_lock(727001)`); err != nil {
		return err
	}
	if _, err := con.Exec(ctx, `CREATE TABLE IF NOT EXISTS versoes (numero int PRIMARY KEY, nome text NOT NULL, aplicada_em timestamptz NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	var atual int
	if err := con.QueryRow(ctx, `SELECT coalesce(max(numero),0) FROM versoes`).Scan(&atual); err != nil {
		return err
	}
	lista, err := Migracoes()
	if err != nil {
		return err
	}
	if alvo < 0 {
		alvo = lista[len(lista)-1].Numero
	}
	passo := func(m Migracao, sql, registro, sentido string, args ...any) error {
		err := pgx.BeginFunc(ctx, con, func(tx pgx.Tx) error {
			if _, err := tx.Exec(ctx, sql); err != nil {
				return err
			}
			_, err := tx.Exec(ctx, registro, args...)
			return err
		})
		if err != nil {
			return fmt.Errorf("migração %03d %s (%s): %w", m.Numero, m.Nome, sentido, err)
		}
		avisar(fmt.Sprintf("%03d %s: %s", m.Numero, m.Nome, sentido))
		return nil
	}
	for _, m := range lista {
		if m.Numero > atual && m.Numero <= alvo {
			if err := passo(m, m.Ida, `INSERT INTO versoes (numero, nome) VALUES ($1, $2)`, "ida", m.Numero, m.Nome); err != nil {
				return err
			}
		}
	}
	for i := len(lista) - 1; i >= 0; i-- {
		if m := lista[i]; m.Numero <= atual && m.Numero > alvo {
			if err := passo(m, m.Volta, `DELETE FROM versoes WHERE numero=$1`, "volta", m.Numero); err != nil {
				return err
			}
		}
	}
	return nil
}
