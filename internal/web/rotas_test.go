package web

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// permissões que cada grupo deve ter. Escrito à mão de propósito: se o banco mudar, o teste acusa.
var esperado = map[string]string{
	"colaboradores": "participar",
	"visualizador":  "participar relatorios.ver ranking.completo",
	"conteudo":      "participar relatorios.ver conteudo.gerir",
	"administrador": "participar relatorios.ver ranking.completo conteudo.gerir champions.gerir pessoas.gerir acesso.gerir sistema.gerir auditoria.ver",
	"emergencia":    "participar relatorios.ver ranking.completo conteudo.gerir champions.gerir pessoas.gerir acesso.gerir sistema.gerir auditoria.ver",
}

// Percorre todas as rotas do código, com cada papel, sem login e sem CSRF.
func TestTodasAsRotas(t *testing.T) {
	a := novoAmbiente(t)
	a.exec(`INSERT INTO pessoas (id, nome, email) VALUES (901,'Teste Um','um@exemplo.test')`)
	param := regexp.MustCompile(`\{[^}]+\}`)
	publicas := map[string]bool{"/entrar": true, "/idioma": true, "/sso/entrar": true, "/sso/retorno": true, "/marca/logo": true}
	vistas := map[string]bool{}
	for _, r := range Rotas() {
		c := r.Metodo + " " + r.Caminho
		if vistas[c] {
			t.Error("rota repetida:", c)
		}
		vistas[c] = true
		if r.Perm == publica && !publicas[r.Caminho] {
			t.Error("rota pública não prevista:", c)
		}
		if r.Perm == publica {
			continue
		}
		cam := strings.Replace(r.Caminho, "{$}", "", 1)
		cam = param.ReplaceAllString(cam, "999999")
		anon := a.anonimo()
		if r.Metodo == "GET" {
			if x := anon.ver(cam); x.status != 303 || !strings.HasPrefix(x.cab.Get("Location"), "/entrar") {
				t.Errorf("%s sem login: %d", c, x.status)
			}
		} else {
			anon.enviar(cam).deu(t, 401)
		}
		for g, perms := range esperado {
			pessoa := int64(901)
			if g == "emergencia" {
				pessoa = 0
			}
			n := a.entrarComo(pessoa, g)
			tem := r.Perm == logada || strings.Contains(" "+perms+" ", " "+r.Perm+" ")
			antes := a.conta(`SELECT count(*) FROM auditoria WHERE acao='acesso.negado'`)
			if r.Metodo == "POST" {
				certo := n.csrf
				n.csrf = ""
				quer := 403
				if !tem {
					quer = 404
				}
				if x := n.enviar(cam); x.status != quer {
					t.Errorf("%s como %s sem CSRF: esperava %d, veio %d", c, g, quer, x.status)
				}
				n.csrf = certo
				continue
			}
			x := n.ver(cam)
			negou := a.conta(`SELECT count(*) FROM auditoria WHERE acao='acesso.negado'`) > antes
			if tem == negou {
				t.Errorf("%s como %s: permitido=%v, negado=%v, status %d", c, g, tem, negou, x.status)
			}
			if !tem && x.status != 404 {
				t.Errorf("%s como %s: esperava 404, veio %d", c, g, x.status)
			}
			if tem && x.status >= 500 {
				t.Errorf("%s como %s: %d", c, g, x.status)
			}
		}
	}
}

// Um formulário recusado sempre volta para uma tela que existe, com a mensagem.
func TestRecusaVoltaParaUmaTela(t *testing.T) {
	a := escola(t)
	n := a.entrarComo(1, "administrador")
	id := fmt.Sprint(a.treino(n, "", ""))
	a.exec(`INSERT INTO campanhas (id, nome, data, conta_id) OVERRIDING SYSTEM VALUE VALUES (901,'Teste','2026-01-05',$1)`, n.conta)
	a.exec(`INSERT INTO ciclos (id, nome, inicio, fim) OVERRIDING SYSTEM VALUE VALUES (901,'2026','2026-01-01','2026-12-31')`)
	troca := map[string]string{"/treinos/{id}": id, "/pessoas/{id}": "3", "/areas/{id}": "901", "/temas/{id}": "901", "/acoes/{id}": "1", "/phishing/{id}": "901", "/ciclos/{id}": "901"}
	recusas := 0
	for _, r := range Rotas() {
		if r.Metodo != "POST" || r.Perm == publica || r.Caminho == "/sair" || r.Caminho == "/idioma" {
			continue
		}
		c := r.Caminho
		for k, v := range troca {
			if strings.Contains(c, k) {
				c = strings.Replace(c, "{id}", v, 1)
			}
		}
		x := n.enviar(c)
		if strings.Contains(c, "{") || strings.HasSuffix(c, "/progresso") || x.status != 303 {
			continue // o progresso é chamado pelo reprodutor de vídeo, não por um formulário
		}
		recusas++
		if y := n.ver(x.cab.Get("Location")); y.status != 200 {
			t.Errorf("%s volta para %s, que responde %d", c, x.cab.Get("Location"), y.status)
		}
	}
	if recusas < 15 {
		t.Error("poucos formulários conferidos:", recusas)
	}
}

// Em qualquer tela, com qualquer conta, o menu marca exatamente um item: a pessoa sempre sabe onde está.
func TestMenuMarcaATela(t *testing.T) {
	a := escola(t)
	n := a.entrarComo(1, "administrador")
	id := a.treino(n, "", "")
	a.exec(`INSERT INTO campanhas (id, nome, data, conta_id) OVERRIDING SYSTEM VALUE VALUES (901,'Teste','2026-01-05',$1)`, n.conta)
	a.exec(`INSERT INTO ciclos (id, nome, inicio, fim) OVERRIDING SYSTEM VALUE VALUES (901,'2026','2026-01-01','2026-12-31')`)
	troca := map[string]string{"/treinos/{id}": fmt.Sprint(id), "/pessoas/{id}": "3", "/areas/{id}": "901", "/temas/{id}": "901", "/acoes/{id}": "1", "/phishing/{id}": "901", "/ciclos/{id}": "901", "/relatorios/{id}": fmt.Sprint(id)}
	onde := map[string]string{"/pessoas/3": "/pessoas", "/gestao/pessoas/3/pontos": "/pessoas", "/gestao/temas/901/excluir": "/gestao/temas", "/painel/obrigatorios": "/"}
	vistas := 0
	for _, r := range Rotas() {
		if r.Metodo != "GET" || r.Perm == publica {
			continue
		}
		c := strings.Replace(r.Caminho, "{$}", "", 1)
		for k, v := range troca {
			if strings.Contains(c, k) {
				c = strings.Replace(c, "{id}", v, 1)
			}
		}
		x := n.ver(c)
		if strings.Contains(c, "{") || x.status != 200 || !strings.Contains(x.cab.Get("Content-Type"), "html") {
			continue // arquivo, redirecionamento ou registro que este teste não cria
		}
		vistas++
		_, menu, _ := strings.Cut(x.corpo, "<nav")
		menu, _, _ = strings.Cut(menu, "</nav>")
		if q := strings.Count(menu, `aria-current="page"`); q != 1 {
			t.Errorf("%s: %d itens do menu marcados", c, q)
		}
		if e := onde[c]; e != "" && !strings.Contains(menu, `href="`+e+`" aria-current`) {
			t.Errorf("%s deveria marcar %s", c, e)
		}
	}
	if vistas < 40 {
		t.Error("poucas telas conferidas:", vistas)
	}
}

// Os dois dicionários têm as mesmas chaves e argumentos, e as telas não têm texto fixo nem chave inexistente.
func TestDicionariosETelas(t *testing.T) {
	arg := regexp.MustCompile(`\{\d\}`)
	for k, v := range textos[ptBR] {
		if strings.Contains(v+textos[enUS][k], "·") {
			t.Error("ponto separador em", k)
		}
		e, ok := textos[enUS][k]
		if !ok {
			t.Error("falta em inglês:", k)
			continue
		}
		pt, en := map[string]bool{}, map[string]bool{}
		for _, x := range arg.FindAllString(v, -1) {
			pt[x] = true
		}
		for _, x := range arg.FindAllString(e, -1) {
			en[x] = true
		}
		if len(pt) != len(en) {
			t.Errorf("argumentos diferentes em %s", k)
		}
	}
	if len(textos[ptBR]) != len(textos[enUS]) {
		t.Error("dicionários com tamanhos diferentes")
	}
	chave := regexp.MustCompile(`(?:\.T|\$\.T) "([^"]+)"`)
	plural := regexp.MustCompile(`(?:\.N|\$\.N) "([^"]+)"`)
	acao := regexp.MustCompile(`(?s)\{\{.*?\}\}`)
	tag := regexp.MustCompile(`(?s)<[^>]*>`)
	letra := regexp.MustCompile(`\pL{2,}`)
	livre := map[string]bool{"PCT": true}
	telas, _ := filepath.Glob("telas/*.html")
	usadas := map[string]bool{}
	comeca := func(p string) bool { // parte fixa de uma chave montada na hora
		for k := range textos[ptBR] {
			if strings.HasPrefix(k, p) {
				return true
			}
		}
		return false
	}
	montada := regexp.MustCompile(`print "([a-z_]+\.[^"]*)"`)
	for _, f := range telas {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		s := string(b)
		if strings.Contains(s, "·") {
			t.Errorf("%s usa ponto separador", f)
		}
		for _, m := range chave.FindAllStringSubmatch(s, -1) {
			usadas[m[1]] = true
			if _, ok := textos[ptBR][m[1]]; !ok {
				t.Errorf("%s usa a chave inexistente %s", f, m[1])
			}
		}
		for _, m := range montada.FindAllStringSubmatch(s, -1) {
			if !comeca(m[1]) {
				t.Errorf("%s usa o começo de chave inexistente %s", f, m[1])
			}
		}
		for _, m := range plural.FindAllStringSubmatch(s, -1) {
			for _, x := range []string{".um", ".n"} {
				if _, ok := textos[ptBR][m[1]+x]; !ok {
					t.Errorf("%s usa a chave inexistente %s", f, m[1]+x)
				}
			}
		}
		for _, p := range letra.FindAllString(tag.ReplaceAllString(acao.ReplaceAllString(s, ""), " "), -1) {
			if !livre[p] {
				t.Errorf("%s tem texto fixo: %q", f, p)
			}
		}
	}
	fontes, _ := filepath.Glob("*.go")
	noCodigo := regexp.MustCompile(`(?:\.T|\.N|recusar|\.ir|avisar)\((?:[^"()]*(?:\([^)]*\))?[^"()]*)"([a-z_]+(?:\.[a-z_0-9]+)+)"`)
	for _, f := range fontes {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, _ := os.ReadFile(f)
		for _, m := range noCodigo.FindAllStringSubmatch(string(b), -1) {
			_, a := textos[ptBR][m[1]]
			_, b := textos[ptBR][m[1]+".um"]
			a = a || (strings.HasSuffix(m[1], "_") && comeca(m[1]))
			if !a && !b {
				t.Errorf("%s usa a chave inexistente %s", f, m[1])
			}
		}
	}
}
