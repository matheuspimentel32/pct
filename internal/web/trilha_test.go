package web

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"pct/internal/banco"
)

// mexer altera a trilha como faria quem tem a senha do dono das tabelas: desliga os gatilhos, muda e religa.
func (a *ambiente) mexer(sql ...string) {
	a.t.Helper()
	a.exec(`ALTER TABLE auditoria DISABLE TRIGGER USER; ALTER TABLE auditoria_elos DISABLE TRIGGER USER; ALTER TABLE auditoria_elos DROP CONSTRAINT IF EXISTS auditoria_elos_auditoria_id_fkey`)
	for _, s := range sql {
		a.exec(s)
	}
	a.exec(`ALTER TABLE auditoria ENABLE TRIGGER USER; ALTER TABLE auditoria_elos ENABLE TRIGGER USER`)
}

func (a *ambiente) conferir() verificacao {
	a.t.Helper()
	var v verificacao
	err := pgx.BeginFunc(context.Background(), a.b, func(tx pgx.Tx) (err error) {
		v, err = conferirTrilha(context.Background(), tx)
		return err
	})
	if err != nil {
		a.t.Fatal(err)
	}
	return v
}

func TestTrilhaVerificar(t *testing.T) {
	a := escola(t)
	ana := a.entrarComo(1, "administrador")
	ana.ver("/auditoria").tem(t, "A primeira verificação ainda não aconteceu")
	ana.seguir("/auditoria/verificar").tem(t, "Nenhuma divergência encontrada", "Íntegra", "Pedida por Ana Adm", "Posição na trilha", "Hash SHA-256")
	if s := a.txt(`SELECT resultado FROM auditoria WHERE acao='auditoria.verificar'`); s != "ok" {
		t.Error("a verificação fica na auditoria:", s)
	}
	for pessoa, grupo := range map[int64]string{3: "colaboradores", 5: "visualizador", 2: "conteudo"} {
		n := a.entrarComo(pessoa, grupo)
		n.enviar("/auditoria/verificar").deu(t, 404)
		n.ver("/").naoTem(t, "trilha")
	}

	// uma vez por dia, mesmo com duas instâncias
	ctx := context.Background()
	var g sync.WaitGroup
	for range 4 {
		g.Go(func() {
			if err := a.s.verificarDoDia(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	g.Wait()
	diarias := func() int { return a.conta(`SELECT count(*) FROM auditoria_verificacoes WHERE conta_id IS NULL`) }
	if diarias() != 1 {
		t.Error("verificações do dia:", diarias())
	}
	a.andar(23 * time.Hour)
	_ = a.s.verificarDoDia(ctx)
	if diarias() != 1 {
		t.Error("antes de um dia não repete")
	}
	a.andar(time.Hour)
	_ = a.s.verificarDoDia(ctx)
	if diarias() != 2 {
		t.Error("no dia seguinte verifica de novo:", diarias())
	}

	// divergência: a tela inicial avisa só quem pode ver a auditoria
	id := a.conta(`SELECT min(id)+2 FROM auditoria`)
	a.mexer(fmt.Sprintf(`UPDATE auditoria SET acao='x' WHERE id=%d`, id))
	a.andar(24 * time.Hour)
	a.s.rodada(ctx)
	ana, caio := a.entrarComo(1, "administrador"), a.entrarComo(3, "colaboradores")
	quer := fmt.Sprintf("Primeiro registro divergente: nº %d (conteúdo alterado)", id)
	ana.ver("/").tem(t, quer, `href="/auditoria"`)
	ana.ver("/auditoria").tem(t, "Divergente", quer, "Verificação diária")
	ana.seguir("/auditoria/verificar").tem(t, quer)
	caio.ver("/").naoTem(t, "trilha")
	if s := a.txt(`SELECT DISTINCT resultado FROM auditoria WHERE acao='auditoria.verificar' AND detalhe LIKE 'primeiro%'`); s != "falha" {
		t.Error("resultado:", s)
	}
	if !strings.Contains(a.log.String(), "trilha de auditoria divergente") {
		t.Error("o log precisa avisar")
	}
	// parada por dias: também avisa
	a.mexer(fmt.Sprintf(`UPDATE auditoria SET acao='login.sso' WHERE id=%d`, id))
	a.exec(`INSERT INTO auditoria_verificacoes (quando, conferidos, posicao, hash) VALUES ('2026-12-01 12:00-03', 0, 0, '')`)
	a.entrarComo(1, "administrador").ver("/").tem(t, "não acontece desde 01/12/2026")
}

// Cada jeito de mexer na trilha é apontado, com o primeiro registro que não confere.
func TestTrilhaDivergente(t *testing.T) {
	a := escola(t)
	ctx := context.Background()
	for i := range 20 {
		if err := auditar(ctx, a.b, nil, "teste", fmt.Sprint("treino:", i), "ok", "ação “ção” 1:x|2 ✓"); err != nil {
			t.Fatal(err)
		}
	}
	a.entrarComo(3, "colaboradores") // registro com conta, IP e navegador
	base := a.conta(`SELECT max(id) FROM auditoria`) - 15
	if v := a.conferir(); v.Divergente != nil || int(v.Conferidos) != a.conta(`SELECT count(*) FROM auditoria`) {
		t.Fatal("deveria estar íntegra:", v)
	}
	a.exec(`CREATE TABLE copia_a AS SELECT * FROM auditoria; CREATE TABLE copia_e AS SELECT * FROM auditoria_elos`)
	refazer := `DELETE FROM auditoria_elos; DELETE FROM siem_fila; DELETE FROM auditoria; INSERT INTO auditoria OVERRIDING SYSTEM VALUE SELECT * FROM copia_a; INSERT INTO auditoria_elos SELECT * FROM copia_e`
	recalcular := `DO $$ DECLARE a auditoria; h bytea := ''; n bigint := 0; BEGIN DELETE FROM auditoria_elos;
		FOR a IN SELECT * FROM auditoria ORDER BY id LOOP n := n+1; h := auditoria_hash(h, n, a); INSERT INTO auditoria_elos VALUES (n, a.id, h); END LOOP; END $$`
	verificou := func() { // guarda até onde a trilha estava íntegra
		if _, err := a.s.verificarTrilha(ctx, nil, func(tx pgx.Tx, r, d string) error { return nil }); err != nil {
			t.Fatal(err)
		}
	}
	casos := []struct {
		nome, sql string
		id        int
		motivo    string
	}{
		{"detalhe", `UPDATE auditoria SET detalhe='outro' WHERE id=$1`, base, "alterado"},
		{"data", `UPDATE auditoria SET quando=quando + interval '1 microsecond' WHERE id=$1`, base, "alterado"},
		{"autor", `UPDATE auditoria SET conta_id=(SELECT max(id) FROM contas) WHERE id=$1`, base, "alterado"},
		{"campo trocado de lugar", `UPDATE auditoria SET alvo='', ip=alvo WHERE id=$1`, base, "alterado"},
		{"hash do elo", `UPDATE auditoria_elos SET hash=sha256('x') WHERE auditoria_id=$1`, base, "alterado"},
		{"registro", `DELETE FROM auditoria WHERE id=$1`, base, "excluido"},
		{"registro e elo", `WITH e AS (DELETE FROM auditoria_elos WHERE auditoria_id=$1) DELETE FROM auditoria WHERE id=$1`, base + 1, "excluido"},
		{"elo", `DELETE FROM auditoria_elos WHERE auditoria_id=$1`, base, "sem_elo"},
		{"inserido sem elo", `INSERT INTO auditoria (acao, resultado) VALUES ('falso','ok')`, 0, "sem_elo"},
	}
	for _, c := range casos {
		sql := strings.ReplaceAll(c.sql, "$1", fmt.Sprint(base))
		a.mexer(sql)
		if c.id == 0 {
			c.id = a.conta(`SELECT max(id) FROM auditoria`)
		}
		if v := a.conferir(); v.Divergente == nil || int(*v.Divergente) != c.id || v.Motivo != c.motivo {
			t.Errorf("%s: esperava %d %s, veio %v %s", c.nome, c.id, c.motivo, v.Divergente, v.Motivo)
		}
		a.mexer(refazer)
		if v := a.conferir(); v.Divergente != nil {
			t.Fatal("deveria voltar a ficar íntegra depois de", c.nome, *v.Divergente, v.Motivo)
		}
	}
	// quem corta o fim ou refaz todos os hashes só é pego pela conferência anterior
	corte := fmt.Sprintf(`DELETE FROM auditoria_elos WHERE auditoria_id >= %d; DELETE FROM auditoria WHERE id >= %d`, base, base)
	a.mexer(corte)
	if v := a.conferir(); v.Divergente != nil {
		t.Error("sem conferência anterior, o corte no fim não aparece:", v)
	}
	a.mexer(refazer)
	verificou()
	a.mexer(corte)
	if v := a.conferir(); v.Divergente == nil || int(*v.Divergente) != base-1 || v.Motivo != "fim_cortado" {
		t.Error("corte no fim:", v)
	}
	a.mexer(refazer, fmt.Sprintf(`UPDATE auditoria SET detalhe='outro' WHERE id=%d`, base), recalcular)
	if v := a.conferir(); v.Divergente == nil || v.Motivo != "alterado" {
		t.Error("trilha recalculada:", v)
	}
	a.exec(`DROP TABLE copia_a, copia_e`)
}

// Muitas gravações ao mesmo tempo, com travas cruzadas e transações desfeitas: nenhuma falha e nenhum buraco.
func TestTrilhaAoMesmoTempo(t *testing.T) {
	a := escola(t)
	ctx := context.Background()
	var g sync.WaitGroup
	for i := range 24 {
		g.Go(func() {
			for j := range 10 {
				err := pgx.BeginFunc(ctx, a.b, func(tx pgx.Tx) error {
					// metade registra antes de travar a pessoa, metade depois: se o elo travasse na hora, umas esperariam as outras para sempre
					passos := []func() error{
						func() error { return auditar(ctx, tx, nil, "teste", fmt.Sprintf("treino:%d", i), "ok") },
						func() error {
							_, err := tx.Exec(ctx, `UPDATE pessoas SET nome=nome WHERE id=$1`, 1+j%2)
							return err
						},
					}
					for k := range passos {
						if err := passos[(k+i)%2](); err != nil {
							return err
						}
					}
					if j%5 == 4 {
						return errNaoExiste // desfaz
					}
					return auditar(ctx, tx, nil, "teste", "", "ok")
				})
				if err != nil && err != errNaoExiste {
					t.Error(err)
				}
			}
		})
	}
	g.Wait()
	if v := a.conferir(); v.Divergente != nil || v.Conferidos < 24*8*2 {
		t.Error(v)
	}
}

// Os registros anteriores à migração ficam como estavam e entram na trilha na ordem do número.
func TestTrilhaDosRegistrosAntigos(t *testing.T) {
	a := novoAmbiente(t)
	ctx := context.Background()
	_, mig := urlsDeTeste()
	mudo := func(string) {}
	if err := banco.Migrar(ctx, mig, 14, mudo); err != nil {
		t.Fatal(err)
	}
	a.exec(`INSERT INTO auditoria (quando, acao, alvo, resultado, detalhe, ip) SELECT '2026-01-01'::timestamptz + n * interval '1.234567 s', 'antiga', 'pessoa:'||n, 'ok', 'ação '||n, '10.0.0.1' FROM generate_series(1,300) n`)
	foto := func() string {
		return a.txt(`SELECT md5(string_agg(a::text, '' ORDER BY id)) FROM auditoria a WHERE acao='antiga'`)
	}
	antes := foto()
	if err := banco.Migrar(ctx, mig, -1, mudo); err != nil {
		t.Fatal(err)
	}
	if foto() != antes {
		t.Error("os registros antigos mudaram")
	}
	if err := auditar(ctx, a.b, nil, "nova", "", "ok"); err != nil {
		t.Fatal(err)
	}
	if v := a.conferir(); v.Divergente != nil || v.Conferidos != 301 {
		t.Error(v)
	}
	if n := a.conta(`SELECT count(*) FROM auditoria_elos WHERE posicao=auditoria_id`); n != 301 {
		t.Error("ordem dos elos:", n)
	}
	if err := banco.Migrar(ctx, mig, 14, mudo); err != nil {
		t.Fatal(err)
	}
	if foto() != antes {
		t.Error("a volta mudou os registros")
	}
}
