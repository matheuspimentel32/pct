package banco

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
)

func urls(t *testing.T) (app, migrar string) {
	app, migrar = os.Getenv("PCT_TESTE_DB_URL"), os.Getenv("PCT_TESTE_MIGRAR_DB_URL")
	if app == "" || migrar == "" {
		t.Skip("sem banco de teste: rode scripts/verificar.sh")
	}
	return
}

func schema(t *testing.T) string {
	p := strings.Fields(os.Getenv("PCT_TESTE_SCHEMA"))
	b, err := exec.Command(p[0], p[1:]...).Output()
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// estado junta o schema e as permissões dos papéis, que são dados mas mudam por migração.
func estado(t *testing.T, url string) string {
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(context.Background())
	var tem bool
	var perms string
	if err := c.QueryRow(context.Background(), `SELECT to_regclass('pct.papel_permissoes') IS NOT NULL`).Scan(&tem); err != nil {
		t.Fatal(err)
	}
	if tem {
		if err := c.QueryRow(context.Background(), `SELECT string_agg(papel||':'||permissao, ' ' ORDER BY papel, permissao) FROM pct.papel_permissoes`).Scan(&perms); err != nil {
			t.Fatal(err)
		}
	}
	return schema(t) + perms
}

// Cada migração vai e volta, e a volta devolve o estado idêntico ao anterior.
func TestIdaEVolta(t *testing.T) {
	_, url := urls(t)
	ctx := context.Background()
	mudo := func(string) {}
	if err := Migrar(ctx, url, 0, mudo); err != nil {
		t.Fatal(err)
	}
	lista, err := Migracoes()
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range lista {
		antes := estado(t, url)
		if err := Migrar(ctx, url, m.Numero, mudo); err != nil {
			t.Fatal(err)
		}
		depois := estado(t, url)
		if antes == depois {
			t.Errorf("%03d não mudou nada", m.Numero)
		}
		if err := Migrar(ctx, url, m.Numero-1, mudo); err != nil {
			t.Fatal(err)
		}
		if estado(t, url) != antes {
			t.Errorf("%03d: a volta não devolve o estado anterior", m.Numero)
		}
		if err := Migrar(ctx, url, m.Numero, mudo); err != nil {
			t.Fatal(err)
		}
		if estado(t, url) != depois {
			t.Errorf("%03d: a segunda ida difere da primeira", m.Numero)
		}
	}
	if err := Migrar(ctx, url, -1, mudo); err != nil {
		t.Fatal(err)
	}
}

// O usuário da aplicação não altera o schema nem reescreve a auditoria.
func TestPermissoesDaAplicacao(t *testing.T) {
	app, migrar := urls(t)
	ctx := context.Background()
	if err := Migrar(ctx, migrar, -1, func(string) {}); err != nil {
		t.Fatal(err)
	}
	b, err := Abrir(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	for _, sql := range []string{
		`CREATE TABLE x (a int)`, `ALTER TABLE pessoas ADD COLUMN x int`, `DROP TABLE auditoria`,
		`UPDATE auditoria SET acao='x'`, `DELETE FROM auditoria`, `TRUNCATE auditoria`, `TRUNCATE auditoria CASCADE`, `ALTER TABLE auditoria DISABLE TRIGGER USER`,
		`ALTER TABLE auditoria OWNER TO pct_app`, `DROP TRIGGER auditoria_encadear ON auditoria`, `DROP FUNCTION auditoria_hash(bytea, bigint, auditoria)`, `SELECT encadear_auditoria()`,
		`INSERT INTO auditoria_elos VALUES (999, 1, sha256('x'))`, `UPDATE auditoria_elos SET hash=sha256('x')`, `DELETE FROM auditoria_elos`, `TRUNCATE auditoria_elos`,
		`UPDATE auditoria_verificacoes SET divergente=NULL`, `DELETE FROM auditoria_verificacoes`, `TRUNCATE auditoria_verificacoes`,
		`UPDATE ciclo_fechamentos SET observacao='x'`, `DELETE FROM ciclo_resultados`, `DELETE FROM ciclo_reaberturas`, `UPDATE ciclo_datas SET justificativa='x'`, `DELETE FROM ciclo_datas`,
		`INSERT INTO papel_permissoes VALUES ('colaborador','acesso.gerir')`, `UPDATE grupos SET papel='administrador'`,
		`DELETE FROM versoes`, `DELETE FROM pessoas`,
		// a migração 013 deixa excluir treinamento e campanha, mas nenhum registro de alguém
		`DELETE FROM conclusoes`, `DELETE FROM andamentos`, `DELETE FROM tentativas`, `DELETE FROM respostas`, `DELETE FROM avisos`,
		`DELETE FROM resultados`, `DELETE FROM lancamentos`, `DELETE FROM arquivos`, `TRUNCATE treinos CASCADE`, `UPDATE campanhas SET nome='x'`,
	} {
		_, err := b.Exec(ctx, sql)
		if err == nil || !strings.Contains(err.Error(), "SQLSTATE 42501") {
			t.Errorf("%s deveria ser negado, veio %v", sql, err)
		}
	}
	if _, err := b.Exec(ctx, `INSERT INTO auditoria (acao, resultado) VALUES ('teste','ok')`); err != nil {
		t.Error(err)
	}
}

func TestExigeTLS(t *testing.T) {
	for _, u := range []string{
		"postgres://a@localhost/x?sslmode=disable", "postgres://a@localhost/x?sslmode=prefer",
		"postgres://a@localhost/x?sslmode=require", "postgres://a@localhost/x", "postgres://a:segredo@[::1/x",
	} {
		if b, err := Abrir(context.Background(), u); err == nil {
			b.Close()
			t.Errorf("%s deveria ser recusado", u)
		} else if strings.Contains(err.Error(), "segredo") {
			t.Error("o erro mostra a senha")
		}
		if Migrar(context.Background(), u, -1, nil) == nil {
			t.Errorf("migrar em %s deveria ser recusado", u)
		}
	}
}

// O programa desliga o JIT na conexão, sem depender do servidor nem do endereço.
func TestJITDesligado(t *testing.T) {
	app, _ := urls(t)
	ctx := context.Background()
	b, err := Abrir(ctx, app+"&jit=on")
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	var valor, origem string
	if err := b.QueryRow(ctx, `SELECT setting, source FROM pg_settings WHERE name='jit'`).Scan(&valor, &origem); err != nil {
		t.Fatal(err)
	}
	if valor != "off" || origem != "client" {
		t.Errorf("jit=%s, definido por %s", valor, origem)
	}
}

func TestBuscaSimples(t *testing.T) {
	_, url := urls(t)
	ctx := context.Background()
	if err := Migrar(ctx, url, -1, func(string) {}); err != nil {
		t.Fatal(err)
	}
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close(ctx)
	var s string
	if err := c.QueryRow(ctx, `SELECT pct.simples('Gestão ÀÉÎÕÜ Ção')`).Scan(&s); err != nil || s != "gestao aeiou cao" {
		t.Error(s, err)
	}
}
