// Package entra fala com o Microsoft Entra ID (login) e com o Microsoft Graph (pessoas, grupos e e-mail).
package entra

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
	"golang.org/x/oauth2/clientcredentials"
)

// Config são os dados do aplicativo cadastrado no Entra.
type Config struct {
	Locatario, Cliente, Segredo string
	EntraURL, GraphURL          string // trocados só em teste
}

// Cliente guarda as chaves públicas e o token de aplicativo em memória.
type Cliente struct {
	cfg   Config
	http  *http.Client
	token oauth2.TokenSource

	mu   sync.Mutex
	prov *oidc.Provider
}

// Usuario é o que o PCT lê de cada pessoa do diretório.
type Usuario struct {
	ID                string  `json:"id"`
	Nome              string  `json:"displayName"`
	Mail              string  `json:"mail"`
	UserPrincipalName string  `json:"userPrincipalName"`
	Ativo             *bool   `json:"accountEnabled"`
	Departamento      string  `json:"department"`
	Admissao          *string `json:"employeeHireDate"`
}

const camposUsuario = "id,displayName,mail,userPrincipalName,accountEnabled,department,employeeHireDate"

// Email usa a caixa de correio e, sem ela, o nome de login.
func (u Usuario) Email() string {
	if u.Mail != "" {
		return strings.ToLower(u.Mail)
	}
	return strings.ToLower(u.UserPrincipalName)
}

// DataAdmissao devolve o dia, sem hora.
func (u Usuario) DataAdmissao() *time.Time {
	if u.Admissao == nil || len(*u.Admissao) < 10 {
		return nil
	}
	d, err := time.Parse("2006-01-02", (*u.Admissao)[:10])
	if err != nil || d.Year() < 1950 {
		return nil
	}
	return &d
}

// Novo não acessa a rede: a conexão é feita no primeiro uso.
func Novo(cfg Config) *Cliente {
	h := &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cc := clientcredentials.Config{ClientID: cfg.Cliente, ClientSecret: cfg.Segredo, TokenURL: cfg.EntraURL + "/" + cfg.Locatario + "/oauth2/v2.0/token",
		Scopes: []string{cfg.GraphURL + "/.default"}, AuthStyle: oauth2.AuthStyleInParams}
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, h)
	return &Cliente{cfg: cfg, http: h, token: cc.TokenSource(ctx)}
}

func (c *Cliente) provedor() (*oidc.Provider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.prov == nil {
		// o contexto fica guardado para renovar as chaves, por isso não é o do pedido
		p, err := oidc.NewProvider(oidc.ClientContext(context.Background(), c.http), c.cfg.EntraURL+"/"+c.cfg.Locatario+"/v2.0")
		if err != nil {
			return nil, fmt.Errorf("descoberta do Entra: %w", err)
		}
		c.prov = p
	}
	return c.prov, nil
}

func (c *Cliente) oauth(p *oidc.Provider, retorno string) *oauth2.Config {
	e := p.Endpoint()
	e.AuthStyle = oauth2.AuthStyleInParams
	return &oauth2.Config{ClientID: c.cfg.Cliente, ClientSecret: c.cfg.Segredo, Endpoint: e, RedirectURL: retorno, Scopes: []string{oidc.ScopeOpenID}}
}

// Ida devolve o endereço de login, com state, nonce e PKCE.
func (c *Cliente) Ida(retorno, state, nonce, verificador string) (string, error) {
	p, err := c.provedor()
	if err != nil {
		return "", err
	}
	return c.oauth(p, retorno).AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verificador), oauth2.SetAuthURLParam("prompt", "select_account")), nil
}

// Volta troca o código pelo token de identidade, confere tudo e devolve o ID do usuário no diretório.
func (c *Cliente) Volta(ctx context.Context, retorno, codigo, nonce, verificador string) (string, error) {
	p, err := c.provedor()
	if err != nil {
		return "", err
	}
	ctx = oidc.ClientContext(ctx, c.http)
	t, err := c.oauth(p, retorno).Exchange(ctx, codigo, oauth2.VerifierOption(verificador))
	if err != nil {
		return "", semCorpo("troca do código", err)
	}
	bruto, ok := t.Extra("id_token").(string)
	if !ok {
		return "", errors.New("resposta sem id_token")
	}
	id, err := p.Verifier(&oidc.Config{ClientID: c.cfg.Cliente, SupportedSigningAlgs: []string{oidc.RS256}}).Verify(ctx, bruto)
	if err != nil {
		return "", fmt.Errorf("id_token: %w", err)
	}
	var x struct {
		OID string `json:"oid"`
		TID string `json:"tid"`
	}
	if err := id.Claims(&x); err != nil {
		return "", err
	}
	if nonce == "" || id.Nonce != nonce {
		return "", errors.New("nonce diferente")
	}
	if !strings.EqualFold(x.TID, c.cfg.Locatario) {
		return "", errors.New("conta de outro locatário")
	}
	if !IDValido(x.OID) {
		return "", errors.New("id_token sem oid")
	}
	return strings.ToLower(x.OID), nil
}

// semCorpo tira a resposta do servidor da mensagem, que poderia levar dados para o log.
func semCorpo(onde string, err error) error {
	var r *oauth2.RetrieveError
	if errors.As(err, &r) {
		return fmt.Errorf("%s: %s %s", onde, r.ErrorCode, statusDe(r.Response))
	}
	return fmt.Errorf("%s: %w", onde, err)
}

func statusDe(r *http.Response) string {
	if r == nil {
		return ""
	}
	return r.Status
}

// IDValido confere o formato de um ID do Entra (UUID).
func IDValido(v string) bool {
	if len(v) != 36 {
		return false
	}
	for i, c := range v {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
		} else if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}

// ErroGraph é uma resposta de erro, sem o corpo.
type ErroGraph struct {
	Status int
	Rota   string
}

func (e *ErroGraph) Error() string { return "graph " + e.Rota + ": " + strconv.Itoa(e.Status) }

// chamar repete em caso de limite ou indisponibilidade curta. rota é o rótulo para o log, sem dados.
func (c *Cliente) chamar(ctx context.Context, metodo, endereco, rota string, envio, saida any) error {
	if !strings.HasPrefix(endereco, c.cfg.GraphURL+"/v1.0/") {
		return errors.New("graph " + rota + ": endereço de outro servidor recusado")
	}
	var corpo []byte
	if envio != nil {
		var err error
		if corpo, err = json.Marshal(envio); err != nil {
			return err
		}
	}
	for tentativa := 1; ; tentativa++ {
		t, err := c.token.Token()
		if err != nil {
			return semCorpo("token de aplicativo", err)
		}
		r, err := http.NewRequestWithContext(ctx, metodo, endereco, bytes.NewReader(corpo))
		if err != nil {
			return errors.New("graph " + rota + ": endereço inválido")
		}
		t.SetAuthHeader(r)
		r.Header.Set("ConsistencyLevel", "eventual")
		if corpo != nil {
			r.Header.Set("Content-Type", "application/json")
		}
		x, err := c.http.Do(r)
		if err != nil {
			var u *url.Error
			if errors.As(err, &u) {
				err = u.Err // sem o endereço, que tem o ID da pessoa
			}
			return fmt.Errorf("graph %s: %w", rota, err)
		}
		if (x.StatusCode == 429 || x.StatusCode == 503) && tentativa < 3 {
			_ = x.Body.Close()
			s, _ := strconv.Atoi(x.Header.Get("Retry-After"))
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(min(max(s, 0), 10))*time.Second + 200*time.Millisecond):
			}
			continue
		}
		defer func() { _ = x.Body.Close() }()
		if x.StatusCode < 200 || x.StatusCode > 299 {
			return &ErroGraph{x.StatusCode, rota}
		}
		if saida == nil {
			return nil
		}
		if err := json.NewDecoder(io.LimitReader(x.Body, 16<<20)).Decode(saida); err != nil {
			return fmt.Errorf("graph %s: resposta inválida", rota)
		}
		return nil
	}
}

func (c *Cliente) g(partes ...string) string {
	for i := range partes {
		partes[i] = url.PathEscape(partes[i])
	}
	return c.cfg.GraphURL + "/v1.0/" + strings.Join(partes, "/")
}

// Usuario lê uma pessoa pelo ID.
func (c *Cliente) Usuario(ctx context.Context, id string) (u Usuario, err error) {
	err = c.chamar(ctx, "GET", c.g("users", id)+"?$select="+camposUsuario, "users", nil, &u)
	if err == nil && !strings.EqualFold(u.ID, id) {
		err = errors.New("graph users: veio outra pessoa")
	}
	return u, err
}

// GruposDe devolve, entre os grupos pedidos (até 20), aqueles em que a pessoa está, direta ou indiretamente.
func (c *Cliente) GruposDe(ctx context.Context, id string, grupos []string) ([]string, error) {
	var x struct {
		Value []string `json:"value"`
	}
	err := c.chamar(ctx, "POST", c.g("users", id, "checkMemberGroups"), "checkMemberGroups", map[string]any{"groupIds": grupos}, &x)
	return x.Value, err
}

// Membros lista as pessoas de um grupo, inclusive as que estão em grupos dentro dele.
func (c *Cliente) Membros(ctx context.Context, grupo string) ([]Usuario, error) {
	var l []Usuario
	end := c.g("groups", grupo, "transitiveMembers", "microsoft.graph.user") + "?$count=true&$top=999&$select=" + camposUsuario
	for pagina := 0; end != ""; pagina++ {
		if pagina > 200 {
			return nil, errors.New("graph transitiveMembers: páginas demais")
		}
		var x struct {
			Value []Usuario `json:"value"`
			Mais  string    `json:"@odata.nextLink"`
		}
		if err := c.chamar(ctx, "GET", end, "transitiveMembers", nil, &x); err != nil {
			return nil, err
		}
		l = append(l, x.Value...)
		end = x.Mais
	}
	return l, nil
}

// Enviar manda um e-mail pela caixa indicada.
func (c *Cliente) Enviar(ctx context.Context, de, para, assunto, html string) error {
	return c.chamar(ctx, "POST", c.g("users", de, "sendMail"), "sendMail", map[string]any{
		"message": map[string]any{
			"subject":      assunto,
			"body":         map[string]string{"contentType": "HTML", "content": html},
			"toRecipients": []any{map[string]any{"emailAddress": map[string]string{"address": para}}},
		},
		"saveToSentItems": false,
	}, nil)
}
