package demo

import (
	"context"
	"encoding/base64"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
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
	"pct/internal/web"
)

var enderecos = regexp.MustCompile(`(?:href|src)="(/[^"#]*)`)

// bancoNovo devolve um banco migrado e vazio, e uma conexão do dono das tabelas.
func bancoNovo(t *testing.T) (*pgxpool.Pool, *pgx.Conn) {
	t.Helper()
	app, mig := os.Getenv("PCT_TESTE_DB_URL"), os.Getenv("PCT_TESTE_MIGRAR_DB_URL")
	if app == "" || mig == "" {
		t.Fatal("rode por scripts/verificar.sh: falta o banco de teste")
	}
	ctx := context.Background()
	cfg, err := pgx.ParseConfig(mig)
	if err != nil {
		t.Fatal(err)
	}
	cfg.RuntimeParams["search_path"] = "pct"
	dono, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dono.Close(ctx) })
	// as migrações se recusam a voltar com pontos, ciclos e senhas de pessoas: apaga os do teste anterior
	if _, err := dono.Exec(ctx, `DO $$ BEGIN IF to_regclass('pct.lancamentos') IS NOT NULL THEN
		ALTER TABLE lancamentos DISABLE TRIGGER USER; ALTER TABLE contestacoes DISABLE TRIGGER USER; ALTER TABLE ciclos DISABLE TRIGGER USER;
		ALTER TABLE ciclo_fechamentos DISABLE TRIGGER USER; ALTER TABLE ciclo_reaberturas DISABLE TRIGGER USER; ALTER TABLE ciclo_resultados DISABLE TRIGGER USER; DELETE FROM ciclo_resultados; DELETE FROM ciclo_reaberturas; DELETE FROM ciclo_fechamentos;
		UPDATE contestacoes SET lancamento_id=NULL; DELETE FROM lancamentos; DELETE FROM ciclos;
		UPDATE contas SET senha=NULL, senha_estado=NULL, provisoria_ate=NULL WHERE pessoa_id IS NOT NULL; END IF; END $$`); err != nil {
		t.Fatal(err)
	}
	for _, v := range []int{0, -1} {
		if err := banco.Migrar(ctx, mig, v, func(string) {}); err != nil {
			t.Fatal(err)
		}
	}
	b, err := banco.Abrir(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(b.Close)
	return b, dono
}

// A demonstração inteira: semear, entrar com cada perfil pelo simulador e abrir todas as telas alcançáveis por link.
func TestDemonstracao(t *testing.T) {
	ctx := context.Background()
	b, dono := bancoNovo(t)
	cofre, _ := seguranca.NovoCofre(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	pasta, fuso := t.TempDir(), time.FixedZone("Brasília", -3*3600)
	c := Config{Cofre: cofre, Arquivos: pasta, Segredo: "segredo-da-demonstracao", Agora: time.Now(), Localizacao: fuso}
	if err := Semear(ctx, b, c); err != nil {
		t.Fatal(err)
	}
	if err := Semear(ctx, b, c); err != errComDados {
		t.Error("semear em banco com dados:", err)
	}
	sim := Diretorio(c.Agora, c.Segredo)
	hs := httptest.NewServer(sim)
	defer hs.Close()
	sim.URL = hs.URL
	h := httptest.NewUnstartedServer(nil)
	base := "http://" + h.Listener.Addr().String()
	av, err := falso.Novo()
	if err != nil {
		t.Fatal(err)
	}
	defer av.Parar()
	s, err := web.Novo(web.Opcoes{Banco: b, Cofre: cofre, URL: base, Arquivos: pasta, Antivirus: av.Endereco(), EntraURL: hs.URL, GraphURL: hs.URL, Simulado: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dono.Exec(ctx, `UPDATE pct.arquivos SET verificado_em=now()`); err != nil { // o que a tarefa do antivírus faz no primeiro minuto
		t.Fatal(err)
	}
	h.Config.Handler = s
	h.Start()
	defer h.Close()

	entrar := func(pessoa int, idioma string) (*http.Client, int) {
		pote, _ := cookiejar.New(nil)
		cli := &http.Client{Jar: pote, Timeout: 20 * time.Second}
		cli.CheckRedirect = func(r *http.Request, _ []*http.Request) error {
			r.Header.Set("Accept-Language", idioma)
			return nil
		}
		r, err := cli.Get(base + "/sso/entrar?volta=/")
		if err != nil {
			t.Error(err)
			return cli, 0
		}
		tela, _ := io.ReadAll(r.Body)
		_ = r.Body.Close()
		// o clique na tela do simulador, com o link como o navegador o lê
		m := regexp.MustCompile(`href="(\?[^"]*` + oid(pessoa-1) + `[^"]*)"`).FindSubmatch(tela)
		if m == nil {
			t.Error("a tela do simulador não tem a pessoa", pessoa)
			return cli, 0
		}
		u, err := r.Request.URL.Parse(html.UnescapeString(string(m[1])))
		if err != nil {
			t.Error(err)
			return cli, 0
		}
		if r, err = cli.Get(u.String()); err != nil {
			t.Error(err)
			return cli, 0
		}
		_ = r.Body.Close()
		return cli, r.StatusCode
	}
	if _, st := entrar(len(pessoas)+1, "pt-BR"); st != 403 {
		t.Error("quem não está em nenhum grupo deveria ser recusado:", st)
	}
	var g sync.WaitGroup
	for _, x := range []struct {
		pessoa, minimo int
		idioma         string
	}{{0, 300, "pt-BR"}, {1, 300, "pt-BR"}, {1, 300, "en-US"}, {3, 100, "pt-BR"}, {5, 60, "en-US"}, {6, 200, "pt-BR"}} {
		g.Go(func() {
			nome := "root"
			var cli *http.Client
			var st int
			if x.pessoa == 0 {
				cli, st = entrarRoot(t, base)
			} else {
				nome = fmt.Sprintf("%s (%s)", pessoas[x.pessoa-1].nome, x.idioma)
				cli, st = entrar(x.pessoa, x.idioma)
			}
			if st != 200 {
				t.Error(nome, "não entrou:", st)
				return
			}
			vistos, fila := map[string]bool{"/": true}, []string{"/"}
			for len(fila) > 0 && len(vistos) < 3000 {
				u := fila[0]
				fila = fila[1:]
				req, _ := http.NewRequest("GET", base+u, nil)
				req.Header.Set("Accept-Language", x.idioma)
				r, err := cli.Do(req)
				if err != nil {
					t.Error(nome, u, err)
					return
				}
				corpo, _ := io.ReadAll(r.Body)
				_ = r.Body.Close()
				if r.StatusCode != 200 {
					t.Errorf("%s: %s devolveu %d", nome, u, r.StatusCode)
				}
				if !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
					continue
				}
				if !strings.Contains(string(corpo), `<html lang="`+x.idioma+`"`) {
					t.Errorf("%s: %s em outro idioma", nome, u)
				}
				for _, m := range enderecos.FindAllStringSubmatch(string(corpo), -1) {
					if l := html.UnescapeString(m[1]); !vistos[l] {
						vistos[l] = true
						fila = append(fila, l)
					}
				}
			}
			if len(vistos) < x.minimo {
				t.Errorf("%s: só %d telas alcançadas", nome, len(vistos))
			}
			t.Log(nome, len(vistos), "endereços")
		})
	}
	g.Wait()
}

// entrarRoot faz o primeiro acesso da root: entra com root/root e troca a senha.
func entrarRoot(t *testing.T, base string) (*http.Client, int) {
	t.Helper()
	pote, _ := cookiejar.New(nil)
	cli := &http.Client{Jar: pote, Timeout: 20 * time.Second}
	r, err := cli.PostForm(base+"/entrar", url.Values{"login": {"root"}, "senha": {"root"}})
	if err != nil {
		t.Error(err)
		return cli, 0
	}
	tela, _ := io.ReadAll(r.Body)
	_ = r.Body.Close()
	csrf := regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindSubmatch(tela)
	if r.Request.URL.Path != "/senha" || csrf == nil {
		t.Error("o primeiro acesso da root deveria pedir a troca de senha, foi para", r.Request.URL.Path)
		return cli, 0
	}
	if r, err = cli.PostForm(base+"/senha", url.Values{"csrf": {string(csrf[1])}, "atual": {"root"}, "nova": {"Uma senha de teste 42!"}, "repetir": {"Uma senha de teste 42!"}}); err != nil {
		t.Error(err)
		return cli, 0
	}
	_ = r.Body.Close()
	return cli, r.StatusCode
}

// A empresa sem login corporativo: todos são usuários locais, e ativar o login corporativo liga cada um ao mesmo cadastro.
func TestDemonstracaoSemSSO(t *testing.T) {
	ctx := context.Background()
	b, dono := bancoNovo(t)
	cofre, _ := seguranca.NovoCofre(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	c := Config{Cofre: cofre, Arquivos: t.TempDir(), Segredo: "segredo-da-demonstracao", Agora: time.Now(), Localizacao: time.UTC, SemSSO: true}
	if err := Semear(ctx, b, c); err != nil {
		t.Fatal(err)
	}
	conta := func(sql string) (n int) {
		t.Helper()
		if err := dono.QueryRow(ctx, sql).Scan(&n); err != nil {
			t.Fatal(sql, err)
		}
		return n
	}
	if n := conta(`SELECT count(*) FROM conta_grupos g JOIN contas c ON c.id=g.conta_id JOIN pessoas p ON p.id=c.pessoa_id WHERE g.grupo='colaboradores' AND p.entra_id IS NULL`); n != len(pessoas) {
		t.Error("todos deveriam ter o perfil de colaboração:", n)
	}
	sim := Diretorio(c.Agora, c.Segredo)
	hs := httptest.NewServer(sim)
	defer hs.Close()
	sim.URL = hs.URL
	h := httptest.NewUnstartedServer(nil)
	base := "http://" + h.Listener.Addr().String()
	av, err := falso.Novo()
	if err != nil {
		t.Fatal(err)
	}
	defer av.Parar()
	s, err := web.Novo(web.Opcoes{Banco: b, Cofre: cofre, URL: base, Arquivos: c.Arquivos, Antivirus: av.Endereco(), EntraURL: hs.URL, GraphURL: hs.URL, Simulado: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := dono.Exec(ctx, `UPDATE pct.arquivos SET verificado_em=now()`); err != nil { // o que a tarefa do antivírus faz no primeiro minuto
		t.Fatal(err)
	}
	h.Config.Handler = s
	h.Start()
	defer h.Close()
	root, st := entrarRoot(t, base)
	if st != 200 {
		t.Fatal("a root não entrou:", st)
	}
	abrir := func(caminho string) string {
		t.Helper()
		r, err := root.Get(base + caminho)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		x, _ := io.ReadAll(r.Body)
		return string(x)
	}
	enviar := func(caminho, quer string, campos url.Values) {
		t.Helper()
		campos.Set("csrf", regexp.MustCompile(`name="csrf" value="([^"]+)"`).FindStringSubmatch(abrir("/gestao/sso"))[1])
		r, err := root.PostForm(base+caminho, campos)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Body.Close()
		if x, _ := io.ReadAll(r.Body); !strings.Contains(string(x), quer) {
			t.Errorf("%s: %d, faltou %q", caminho, r.StatusCode, quer)
		}
	}
	enviar("/pessoas/1/senha", `id="provisoria"`, url.Values{})
	pontos := conta(`SELECT count(*) FROM lancamentos`)
	enviar("/gestao/sso/testar", "Conexão testada", url.Values{})
	enviar("/gestao/sso/ativar", "Login corporativo ativado", url.Values{"versao": {"1"}, "confirmacao": {"confirmar"}})
	enviar("/sincronizar", "Novos: 0. Não encontrados: 0.", url.Values{})
	if n := conta(`SELECT count(*) FROM pessoas WHERE entra_id IS NOT NULL`); n != len(pessoas) || conta(`SELECT count(*) FROM pessoas`) != n || conta(`SELECT count(*) FROM lancamentos`) != pontos {
		t.Error("cada um deveria continuar com o cadastro e os pontos de antes:", n)
	}
	if conta(`SELECT count(*) FROM contas WHERE pessoa_id IS NOT NULL AND senha IS NOT NULL`) != 0 {
		t.Error("sobrou senha de usuário local")
	}
}
