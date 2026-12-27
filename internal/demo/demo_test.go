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

	"pct/internal/banco"
	"pct/internal/seguranca"
	"pct/internal/web"
)

var enderecos = regexp.MustCompile(`(?:href|src)="(/[^"#]*)`)

// A demonstração inteira: semear, entrar com cada perfil pelo simulador e abrir todas as telas alcançáveis por link.
func TestDemonstracao(t *testing.T) {
	app, mig := os.Getenv("PCT_TESTE_DB_URL"), os.Getenv("PCT_TESTE_MIGRAR_DB_URL")
	if app == "" || mig == "" {
		t.Fatal("rode por scripts/verificar.sh: falta o banco de teste")
	}
	ctx := context.Background()
	if err := banco.Migrar(ctx, mig, -1, func(string) {}); err != nil {
		t.Fatal(err)
	}
	b, err := banco.Abrir(ctx, app)
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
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
	s, err := web.Novo(web.Opcoes{Banco: b, Cofre: cofre, URL: base, Arquivos: pasta, EntraURL: hs.URL, GraphURL: hs.URL, Simulado: true, Log: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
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
	entrarRoot := func() (*http.Client, int) {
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
				cli, st = entrarRoot()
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
