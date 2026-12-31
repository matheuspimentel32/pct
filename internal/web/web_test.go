package web

import (
	"context"
	"encoding/base64"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/antivirus/falso"
	"pct/internal/banco"
	"pct/internal/seguranca"
)

// ambiente é um servidor de teste com banco real, relógio próprio e dados limpos.
type ambiente struct {
	t     *testing.T
	s     *Servidor
	h     *httptest.Server
	b     *pgxpool.Pool
	dono  *pgx.Conn // conexão do migrador, para preparar e conferir dados
	mu    sync.Mutex
	agora time.Time
	log   *strings.Builder
	av    *falso.Clamd
}

func (a *ambiente) relogio() time.Time { a.mu.Lock(); defer a.mu.Unlock(); return a.agora }
func (a *ambiente) andar(d time.Duration) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.agora = a.agora.Add(d)
}
func (a *ambiente) em(data string) {
	d, err := time.ParseInLocation("2006-01-02 15:04", data, fuso)
	if err != nil {
		a.t.Fatal(err)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.agora = d
}

func urlsDeTeste() (app, migrar string) {
	return os.Getenv("PCT_TESTE_DB_URL"), os.Getenv("PCT_TESTE_MIGRAR_DB_URL")
}

func novoAmbiente(t *testing.T) *ambiente {
	t.Helper()
	app, mig := urlsDeTeste()
	if app == "" || mig == "" {
		t.Skip("sem banco de teste: rode scripts/verificar.sh")
	}
	ctx := context.Background()
	cfg, _ := pgx.ParseConfig(mig)
	cfg.RuntimeParams["search_path"] = "pct"
	dono, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// apaga pontos, ciclos e senhas de pessoas do teste anterior e iguala as validades, porque cinco migrações se recusam a voltar com eles
	if _, err := dono.Exec(ctx, `DO $$ BEGIN IF to_regclass('pct.lancamentos') IS NOT NULL THEN
		ALTER TABLE lancamentos DISABLE TRIGGER USER; ALTER TABLE contestacoes DISABLE TRIGGER USER; UPDATE contestacoes SET lancamento_id=NULL; DELETE FROM lancamentos; END IF;
		IF to_regclass('pct.ciclo_datas') IS NOT NULL THEN ALTER TABLE ciclo_datas DISABLE TRIGGER USER; DELETE FROM ciclo_datas; ALTER TABLE ciclo_datas ENABLE TRIGGER USER; END IF;
		IF to_regclass('pct.ciclo_fechamentos') IS NOT NULL THEN ALTER TABLE ciclos DISABLE TRIGGER USER; ALTER TABLE ciclo_fechamentos DISABLE TRIGGER USER; ALTER TABLE ciclo_reaberturas DISABLE TRIGGER USER; ALTER TABLE ciclo_resultados DISABLE TRIGGER USER;
		DELETE FROM ciclo_resultados; DELETE FROM ciclo_reaberturas; DELETE FROM ciclo_fechamentos; END IF;
		IF to_regclass('pct.ciclos') IS NOT NULL THEN ALTER TABLE ciclos DISABLE TRIGGER USER; DELETE FROM ciclos; END IF;
		IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='pct' AND table_name='contas' AND column_name='provisoria_ate') THEN
		UPDATE contas SET senha=NULL, senha_estado=NULL, provisoria_ate=NULL WHERE pessoa_id IS NOT NULL; END IF;
		IF EXISTS (SELECT 1 FROM information_schema.columns WHERE table_schema='pct' AND table_name='conclusoes' AND column_name='validade') THEN
		ALTER TABLE conclusoes DISABLE TRIGGER USER; UPDATE conclusoes c SET validade=t.validade FROM treinos t WHERE t.id=c.treino_id; END IF; END $$`); err != nil {
		t.Fatal(err)
	}
	// volta tudo e refaz: cada teste começa com o banco vazio
	for _, v := range []int{0, -1} {
		if err := banco.Migrar(ctx, mig, v, func(string) {}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := banco.Abrir(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	cofre, _ := seguranca.NovoCofre(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	a := &ambiente{t: t, b: b, dono: dono, log: &strings.Builder{}}
	a.em("2026-12-26 15:00")
	if a.av, err = falso.Novo(); err != nil {
		t.Fatal(err)
	}
	a.s, err = Novo(Opcoes{Banco: b, Cofre: cofre, URL: "http://localhost", Arquivos: t.TempDir(), Antivirus: a.av.Endereco(), Agora: a.relogio, Log: slog.New(slog.NewTextHandler(&escritor{b: a.log}, nil))})
	if err != nil {
		t.Fatal(err)
	}
	a.h = httptest.NewServer(a.s)
	t.Cleanup(func() { a.h.Close(); a.av.Parar(); b.Close(); dono.Close(ctx) })
	return a
}

type escritor struct {
	mu sync.Mutex
	b  *strings.Builder
}

func (e *escritor) Write(p []byte) (int, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.b.Write(p)
}

func (a *ambiente) exec(sql string, args ...any) {
	a.t.Helper()
	if _, err := a.dono.Exec(context.Background(), sql, args...); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
}

func (a *ambiente) conta(sql string, args ...any) int {
	a.t.Helper()
	var n int
	if err := a.dono.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func (a *ambiente) txt(sql string, args ...any) string {
	a.t.Helper()
	var s string
	if err := a.dono.QueryRow(context.Background(), sql, args...).Scan(&s); err != nil {
		a.t.Fatalf("%s: %v", sql, err)
	}
	return s
}

// navegador guarda cookies e o CSRF de uma sessão, sem seguir redirecionamentos.
type navegador struct {
	a       *ambiente
	cookies map[string]string
	csrf    string
	conta   int64
}

type resposta struct {
	status int
	corpo  string
	cab    http.Header
}

func (a *ambiente) anonimo() *navegador { return &navegador{a: a, cookies: map[string]string{}} }

// entrarComo abre uma sessão direto no banco, com os grupos pedidos.
func (a *ambiente) entrarComo(pessoa int64, grupos ...string) *navegador {
	a.t.Helper()
	ctx := context.Background()
	var id int64
	if pessoa == 0 {
		a.exec(`INSERT INTO contas (login, senha, senha_estado) VALUES ('root','x','definida') ON CONFLICT DO NOTHING`)
		a.dono.QueryRow(ctx, `SELECT id FROM contas WHERE login='root'`).Scan(&id)
	} else {
		a.exec(`INSERT INTO contas (pessoa_id) VALUES ($1) ON CONFLICT DO NOTHING`, pessoa)
		a.dono.QueryRow(ctx, `SELECT id FROM contas WHERE pessoa_id=$1`, pessoa).Scan(&id)
	}
	a.exec(`DELETE FROM conta_grupos WHERE conta_id=$1`, id)
	for _, g := range grupos {
		a.exec(`INSERT INTO conta_grupos VALUES ($1,$2)`, id, g)
	}
	tk, csrf := seguranca.Token(), seguranca.Token()
	a.exec(`INSERT INTO sessoes (id, conta_id, csrf, criada_em, vista_em) VALUES ($1,$2,$3,$4,$4)`, seguranca.Resumo(tk), id, csrf, a.relogio())
	return &navegador{a: a, cookies: map[string]string{"pct": tk}, csrf: csrf, conta: id}
}

// vazou reconhece chave sem tradução, ponteiro e valor nulo que chegaram à tela.
var vazou = regexp.MustCompile(`\[[a-z_]+(\.[a-z0-9_]+)+\]|0xc0[0-9a-f]{6}|&lt;nil&gt;|%!\w`)

func (n *navegador) pedir(metodo, caminho, tipo string, corpo io.Reader, cab ...string) resposta {
	n.a.t.Helper()
	r, err := http.NewRequest(metodo, n.a.h.URL+caminho, corpo)
	if err != nil {
		n.a.t.Fatal(err)
	}
	if tipo != "" {
		r.Header.Set("Content-Type", tipo)
	}
	for k, v := range n.cookies {
		r.AddCookie(&http.Cookie{Name: k, Value: v})
	}
	for i := 0; i+1 < len(cab); i += 2 {
		r.Header.Set(cab[i], cab[i+1])
	}
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	x, err := c.Do(r)
	if err != nil {
		n.a.t.Fatal(err)
	}
	defer x.Body.Close()
	b, _ := io.ReadAll(x.Body)
	for _, ck := range x.Cookies() {
		if ck.MaxAge < 0 {
			delete(n.cookies, ck.Name)
		} else {
			n.cookies[ck.Name] = ck.Value
		}
	}
	if strings.HasPrefix(x.Header.Get("Content-Type"), "text/html") {
		if m := vazou.FindString(string(b)); m != "" {
			n.a.t.Errorf("%s %s mostra %q na tela", metodo, caminho, m)
		}
	}
	return resposta{x.StatusCode, string(b), x.Header}
}

func (n *navegador) ver(caminho string) resposta {
	n.a.t.Helper()
	return n.pedir("GET", caminho, "", nil)
}

// enviar manda um formulário com o CSRF da sessão. Os campos vêm em pares.
func (n *navegador) enviar(caminho string, pares ...string) resposta {
	n.a.t.Helper()
	f := url.Values{}
	if n.csrf != "" {
		f.Set("csrf", n.csrf)
	}
	for i := 0; i+1 < len(pares); i += 2 {
		f.Add(pares[i], pares[i+1])
	}
	return n.pedir("POST", caminho, "application/x-www-form-urlencoded", strings.NewReader(f.Encode()))
}

// seguir envia e devolve a tela para onde a resposta levou, onde aparece o aviso.
func (n *navegador) seguir(caminho string, pares ...string) resposta {
	n.a.t.Helper()
	r := n.enviar(caminho, pares...)
	if r.status != 303 {
		n.a.t.Fatalf("POST %s: esperava 303, veio %d: %s", caminho, r.status, resumo(r.corpo))
	}
	return n.ver(r.cab.Get("Location"))
}

var tags = regexp.MustCompile(`<[^>]*>|\s+`)

func resumo(h string) string {
	if i := strings.Index(h, "<main"); i >= 0 {
		h = h[i:]
	}
	h = strings.TrimSpace(tags.ReplaceAllString(h, " "))
	if len(h) > 600 {
		h = h[:600]
	}
	return h
}

func (r resposta) tem(t *testing.T, partes ...string) resposta {
	t.Helper()
	for _, p := range partes {
		if !strings.Contains(r.corpo, p) {
			t.Errorf("faltou %q na resposta %d: %s", p, r.status, resumo(r.corpo))
		}
	}
	return r
}

func (r resposta) naoTem(t *testing.T, partes ...string) resposta {
	t.Helper()
	for _, p := range partes {
		if strings.Contains(r.corpo, p) {
			t.Errorf("não deveria ter %q: %s", p, resumo(r.corpo))
		}
	}
	return r
}

func (r resposta) deu(t *testing.T, status int) resposta {
	t.Helper()
	if r.status != status {
		t.Errorf("esperava %d, veio %d: %s", status, r.status, resumo(r.corpo))
	}
	return r
}
