// Package simulador imita o Microsoft Entra ID e o Microsoft Graph, só para teste com pessoas fictícias.
// Não entra no programa pct: quem o usa são os testes e o comando cmd/simulador.
package simulador

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"html/template"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Pessoa do diretório fictício.
type Pessoa struct {
	ID, Nome, Email, Departamento, Admissao string
	Desativada                              bool
	Grupos                                  []string
}

// Mensagem que o sistema tentou enviar.
type Mensagem struct {
	De, Para, Assunto string
	HTML              string
	Quando            time.Time
}

type codigo struct {
	pessoa, nonce, desafio, retorno string
	quando                          time.Time
}

// Simulador é um locatário fictício.
type Simulador struct {
	Mu                          sync.Mutex
	URL                         string // endereço público do simulador
	Locatario, Cliente, Segredo string
	Pessoas                     []Pessoa
	Grupos                      map[string]string // ID → nome
	Caixa                       []Mensagem
	PorPagina                   int
	Falhar                      map[string]int                // rota do Graph → status, para testar erro
	Alterar                     func(claims map[string]any)   // altera o id_token, para testar ataque
	Assinar                     func([]byte) (string, []byte) // troca a assinatura, para testar ataque
	Proximo                     func(endereco string) string  // troca o nextLink, para testar ataque
	chave                       *rsa.PrivateKey
	codigos                     map[string]codigo
}

// Novo prepara o simulador, com chave de assinatura própria.
func Novo() *Simulador {
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return &Simulador{chave: k, codigos: map[string]codigo{}, Falhar: map[string]int{}, PorPagina: 100, Grupos: map[string]string{}}
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func responder(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Simulador) assinar(claims map[string]any) string {
	cab, corpo := []byte(`{"alg":"RS256","typ":"JWT","kid":"teste"}`), []byte(nil)
	corpo, _ = json.Marshal(claims)
	if s.Assinar != nil {
		c, a := s.Assinar(corpo)
		return b64([]byte(c)) + "." + b64(corpo) + "." + b64(a)
	}
	t := b64(cab) + "." + b64(corpo)
	h := sha256.Sum256([]byte(t))
	a, _ := rsa.SignPKCS1v15(rand.Reader, s.chave, crypto.SHA256, h[:])
	return t + "." + b64(a)
}

func (s *Simulador) pessoa(id string) *Pessoa {
	for i := range s.Pessoas {
		if s.Pessoas[i].ID == id {
			return &s.Pessoas[i]
		}
	}
	return nil
}

func usuario(p Pessoa) map[string]any {
	m := map[string]any{"id": p.ID, "displayName": p.Nome, "mail": p.Email, "userPrincipalName": p.Email, "accountEnabled": !p.Desativada, "department": p.Departamento, "employeeHireDate": nil}
	if p.Admissao != "" {
		m["employeeHireDate"] = p.Admissao + "T00:00:00Z"
	}
	return m
}

func (s *Simulador) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	w.Header().Set("Cache-Control", "no-store")
	m := http.NewServeMux()
	base := "/" + s.Locatario
	m.HandleFunc("GET "+base+"/v2.0/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		responder(w, 200, map[string]any{
			"issuer": s.URL + base + "/v2.0", "authorization_endpoint": s.URL + base + "/oauth2/v2.0/authorize", "token_endpoint": s.URL + base + "/oauth2/v2.0/token",
			"jwks_uri": s.URL + base + "/keys", "id_token_signing_alg_values_supported": []string{"RS256"}, "response_types_supported": []string{"code"}, "subject_types_supported": []string{"pairwise"},
		})
	})
	m.HandleFunc("GET "+base+"/keys", func(w http.ResponseWriter, r *http.Request) {
		responder(w, 200, map[string]any{"keys": []any{map[string]any{"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "teste", "n": b64(s.chave.N.Bytes()), "e": "AQAB"}}})
	})
	m.HandleFunc("GET "+base+"/oauth2/v2.0/authorize", s.autorizar)
	m.HandleFunc("POST "+base+"/oauth2/v2.0/token", s.token)
	m.HandleFunc("GET /v1.0/users/{id}", s.graph("users", func(w http.ResponseWriter, r *http.Request) {
		if p := s.pessoa(r.PathValue("id")); p != nil {
			responder(w, 200, usuario(*p))
			return
		}
		responder(w, 404, map[string]any{"error": map[string]string{"code": "Request_ResourceNotFound"}})
	}))
	m.HandleFunc("POST /v1.0/users/{id}/checkMemberGroups", s.graph("checkMemberGroups", func(w http.ResponseWriter, r *http.Request) {
		var x struct{ GroupIds []string }
		p := s.pessoa(r.PathValue("id"))
		if json.NewDecoder(r.Body).Decode(&x) != nil || p == nil {
			responder(w, 400, nil)
			return
		}
		l := []string{}
		for _, g := range x.GroupIds {
			if slices.Contains(p.Grupos, g) {
				l = append(l, g)
			}
		}
		responder(w, 200, map[string]any{"value": l})
	}))
	m.HandleFunc("GET /v1.0/groups/{id}/transitiveMembers/microsoft.graph.user", s.graph("transitiveMembers", s.membros))
	m.HandleFunc("POST /v1.0/users/{de}/sendMail", s.graph("sendMail", func(w http.ResponseWriter, r *http.Request) {
		var x struct {
			Message struct {
				Subject      string
				Body         struct{ Content string }
				ToRecipients []struct{ EmailAddress struct{ Address string } }
			}
		}
		if json.NewDecoder(r.Body).Decode(&x) != nil || len(x.Message.ToRecipients) != 1 {
			responder(w, 400, nil)
			return
		}
		s.Caixa = append(s.Caixa, Mensagem{r.PathValue("de"), x.Message.ToRecipients[0].EmailAddress.Address, x.Message.Subject, x.Message.Body.Content, time.Now()})
		w.WriteHeader(http.StatusAccepted)
	}))
	m.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) { pagina(w, "caixa", s) })
	m.ServeHTTP(w, r)
}

func (s *Simulador) graph(rota string, f http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer app-"+s.Cliente {
			responder(w, 401, nil)
			return
		}
		if n := s.Falhar[rota]; n != 0 {
			responder(w, n, nil)
			return
		}
		f(w, r)
	}
}

func (s *Simulador) membros(w http.ResponseWriter, r *http.Request) {
	g := r.PathValue("id")
	if _, ok := s.Grupos[g]; !ok || r.Header.Get("ConsistencyLevel") != "eventual" {
		responder(w, 404, nil)
		return
	}
	l := []any{}
	for _, p := range s.Pessoas {
		if slices.Contains(p.Grupos, g) {
			l = append(l, usuario(p))
		}
	}
	de, _ := strconv.Atoi(r.URL.Query().Get("$skiptoken"))
	de = min(de, len(l))
	ate := min(de+s.PorPagina, len(l))
	x := map[string]any{"value": l[de:ate]}
	if ate < len(l) {
		end := s.URL + r.URL.Path + "?$skiptoken=" + strconv.Itoa(ate)
		if s.Proximo != nil {
			end = s.Proximo(end)
		}
		x["@odata.nextLink"] = end
	}
	responder(w, 200, x)
}

// autorizar mostra a escolha de pessoa, no lugar da senha da Microsoft.
func (s *Simulador) autorizar(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	retorno, err := url.Parse(q.Get("redirect_uri"))
	if err != nil || q.Get("client_id") != s.Cliente || q.Get("response_type") != "code" || q.Get("code_challenge_method") != "S256" || q.Get("state") == "" || q.Get("nonce") == "" {
		http.Error(w, "pedido de login inválido", http.StatusBadRequest)
		return
	}
	id := q.Get("pessoa")
	if id == "" {
		type opcao struct {
			Pessoa
			Link string
		}
		var l []opcao
		for _, p := range s.Pessoas {
			q.Set("pessoa", p.ID)
			l = append(l, opcao{p, "?" + q.Encode()})
		}
		pagina(w, "escolha", l)
		return
	}
	p := s.pessoa(id)
	if p == nil || p.Desativada {
		http.Error(w, "conta inexistente ou desativada", http.StatusForbidden)
		return
	}
	c := rand.Text()
	s.codigos[c] = codigo{p.ID, q.Get("nonce"), q.Get("code_challenge"), q.Get("redirect_uri"), time.Now()}
	v := retorno.Query()
	v.Set("code", c)
	v.Set("state", q.Get("state"))
	retorno.RawQuery = v.Encode()
	http.Redirect(w, r, retorno.String(), http.StatusFound)
}

func (s *Simulador) token(w http.ResponseWriter, r *http.Request) {
	recusa := func(c string) { responder(w, 400, map[string]string{"error": c}) }
	if r.PostFormValue("client_id") != s.Cliente || r.PostFormValue("client_secret") != s.Segredo {
		responder(w, 401, map[string]string{"error": "invalid_client", "error_description": "segredo recusado"})
		return
	}
	if r.PostFormValue("grant_type") == "client_credentials" {
		responder(w, 200, map[string]any{"token_type": "Bearer", "expires_in": 3600, "access_token": "app-" + s.Cliente})
		return
	}
	c, ok := s.codigos[r.PostFormValue("code")]
	delete(s.codigos, r.PostFormValue("code"))
	h := sha256.Sum256([]byte(r.PostFormValue("code_verifier")))
	if !ok || time.Since(c.quando) > time.Minute || b64(h[:]) != c.desafio || r.PostFormValue("redirect_uri") != c.retorno {
		recusa("invalid_grant")
		return
	}
	agora := time.Now()
	claims := map[string]any{"iss": s.URL + "/" + s.Locatario + "/v2.0", "aud": s.Cliente, "sub": "sub-" + c.pessoa, "oid": c.pessoa, "tid": s.Locatario,
		"nonce": c.nonce, "iat": agora.Unix(), "nbf": agora.Unix(), "exp": agora.Add(time.Hour).Unix()}
	if s.Alterar != nil {
		s.Alterar(claims)
	}
	responder(w, 200, map[string]any{"token_type": "Bearer", "expires_in": 3600, "access_token": "pessoa", "id_token": s.assinar(claims)})
}

var telas = template.Must(template.New("").Parse(`
{{define "topo"}}<!doctype html><html lang="pt-BR"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Simulador</title>
<style>body{font:1rem/1.5 system-ui,sans-serif;max-width:44rem;margin:0 auto;padding:1rem;background:#fff8e6;color:#222}a.p{display:block;padding:.7rem 1rem;margin:.4rem 0;background:#fff;border:1px solid #d9c58f;border-radius:.4rem;color:inherit;text-decoration:none}small{display:block;color:#5b5337}iframe{width:100%;height:22rem;border:1px solid #d9c58f;background:#fff}</style>
<p><strong>Simulador de teste.</strong> Não é a Microsoft. Todas as pessoas são fictícias.</p>{{end}}
{{define "escolha"}}{{template "topo"}}<h1>Entrar como</h1>{{range .}}<a class="p" href="{{.Link}}">{{.Nome}}<small>{{.Email}}</small><small>{{.Departamento}}{{if .Desativada}} (desativada){{end}}{{if not .Grupos}} (sem grupo){{end}}</small></a>{{end}}{{end}}
{{define "caixa"}}{{template "topo"}}<h1>E-mails enviados</h1>{{range .Caixa}}<details><summary>{{.Quando.Format "02/01 15:04"}} - {{.Para}} - {{.Assunto}}</summary><iframe sandbox srcdoc="{{.HTML}}"></iframe></details>{{else}}<p>Nenhum e-mail até agora.</p>{{end}}{{end}}
`))

func pagina(w http.ResponseWriter, nome string, d any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	var b strings.Builder
	if err := telas.ExecuteTemplate(&b, nome, d); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	_, _ = w.Write([]byte(b.String()))
}
