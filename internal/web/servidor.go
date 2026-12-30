// Package web tem as rotas, as telas e o acesso aos dados do PCT.
package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"errors"
	"html/template"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/antivirus"
	"pct/internal/seguranca"
)

//go:embed telas/*.html
var arqTelas embed.FS

//go:embed estatico/*
var arqEstatico embed.FS

// Opcoes configura o servidor.
type Opcoes struct {
	Banco     *pgxpool.Pool
	Cofre     *seguranca.Cofre
	URL       string           // endereço público, por exemplo https://pct.exemplo.test
	Arquivos  string           // pasta de vídeos, PDFs e anexos
	Antivirus string           // endereço do clamd; vazio, nenhum arquivo é aceito
	Proxies   []*net.IPNet     // de quem aceitar X-Forwarded-For
	Agora     func() time.Time // relógio, trocado nos testes
	Log       *slog.Logger
	EntraURL  string // só muda em teste, para o simulador
	GraphURL  string
	Simulado  bool // login de teste: aceita um SIEM neste computador
}

// Servidor atende as páginas.
type Servidor struct {
	Opcoes
	telas     map[string]*template.Template
	estatico  map[string]arquivoEstatico
	seguro    bool // endereço público em https
	origem    *url.URL
	mux       http.Handler
	entra     entraGuardado
	antivirus *antivirus.Cliente
	raiz      *os.Root // pasta dos arquivos; não deixa sair dela
}

type arquivoEstatico struct {
	corpo []byte
	tipo  string
	etag  string
}

// Novo prepara telas, arquivos estáticos e rotas.
func Novo(o Opcoes) (*Servidor, error) {
	u, err := url.Parse(o.URL)
	if err != nil || u.Host == "" || u.Path != "" || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, errors.New("PCT_URL inválida: use só o endereço, como https://pct.exemplo.com")
	}
	if u.Scheme == "http" && u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1" {
		return nil, errors.New("PCT_URL sem https só é aceita em localhost")
	}
	if o.Agora == nil {
		o.Agora = time.Now
	}
	s := &Servidor{Opcoes: o, seguro: u.Scheme == "https", origem: u}
	if err := s.carregarTelas(); err != nil {
		return nil, err
	}
	if err := s.carregarEstatico(); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(o.Arquivos, 0o700); err != nil {
		return nil, err
	}
	if s.raiz, err = os.OpenRoot(o.Arquivos); err != nil {
		return nil, err
	}
	if err := s.raiz.MkdirAll(pastaQuarentena, 0o700); err != nil {
		return nil, err
	}
	if s.antivirus, err = antivirus.Novo(o.Antivirus); err != nil {
		return nil, err
	}
	s.mux = s.montarRotas()
	return s, nil
}

func (s *Servidor) carregarTelas() error {
	nomes, err := fs.Glob(arqTelas, "telas/*.html")
	if err != nil {
		return err
	}
	base, err := template.ParseFS(arqTelas, "telas/_*.html")
	if err != nil {
		return err
	}
	s.telas = map[string]*template.Template{}
	for _, n := range nomes {
		nome := strings.TrimSuffix(path.Base(n), ".html")
		if strings.HasPrefix(nome, "_") {
			continue
		}
		t, err := template.Must(base.Clone()).ParseFS(arqTelas, n)
		if err != nil {
			return err
		}
		s.telas[nome] = t.Option("missingkey=error")
	}
	return nil
}

func (s *Servidor) carregarEstatico() error {
	tipos := map[string]string{".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml", ".png": "image/png", ".ico": "image/x-icon"}
	s.estatico = map[string]arquivoEstatico{}
	lista, err := fs.ReadDir(arqEstatico, "estatico")
	if err != nil {
		return err
	}
	for _, e := range lista {
		b, err := arqEstatico.ReadFile("estatico/" + e.Name())
		if err != nil {
			return err
		}
		h := sha256.Sum256(b)
		s.estatico[e.Name()] = arquivoEstatico{b, tipos[path.Ext(e.Name())], `"` + hex.EncodeToString(h[:8]) + `"`}
	}
	return nil
}

func (s *Servidor) servirEstatico(w http.ResponseWriter, r *http.Request) {
	nome := r.PathValue("nome")
	if nome == "" { // /favicon.ico, que o navegador pede por conta própria
		nome = "favicon.ico"
	}
	a, ok := s.estatico[nome]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", a.tipo)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", a.etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(a.corpo))
}

func (s *Servidor) ServeHTTP(w http.ResponseWriter, r *http.Request) { s.mux.ServeHTTP(w, r) }

// proteger aplica cabeçalhos de segurança, origem dos envios, log e recuperação de erro.
func (s *Servidor) proteger(h http.Handler) http.Handler {
	origem := http.NewCrossOriginProtection()
	_ = origem.AddTrustedOrigin(s.origem.Scheme + "://" + s.origem.Host)
	origem.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, idiomaDoPedido(r).T("erro.origem"), http.StatusForbidden)
	}))
	interno := origem.Handler(h)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		inicio := time.Now()
		c := w.Header()
		c.Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; media-src 'self'; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'")
		c.Set("X-Content-Type-Options", "nosniff")
		c.Set("X-Frame-Options", "DENY")
		c.Set("Referrer-Policy", "same-origin")
		c.Set("Cross-Origin-Opener-Policy", "same-origin")
		c.Set("Cross-Origin-Resource-Policy", "same-origin")
		c.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=(), payment=()")
		c.Set("Cache-Control", "no-store")
		if s.seguro {
			c.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		g := &gravador{ResponseWriter: w, status: 200}
		defer func() {
			if e := recover(); e != nil {
				if e == http.ErrAbortHandler {
					panic(e)
				}
				s.Log.Error("pânico", "rota", r.Pattern, "erro", e)
				if !g.escreveu {
					http.Error(g, idiomaDoPedido(r).T("erro.interno"), http.StatusInternalServerError)
				}
			}
			// só o padrão da rota: o endereço completo poderia ter busca com nome de pessoa
			s.Log.Info("pedido", "metodo", r.Method, "rota", r.Pattern, "status", g.status, "ms", time.Since(inicio).Milliseconds())
		}()
		interno.ServeHTTP(g, r)
	})
}

type gravador struct {
	http.ResponseWriter
	status   int
	escreveu bool
}

func (g *gravador) WriteHeader(n int) {
	if !g.escreveu {
		g.status, g.escreveu = n, true
	}
	g.ResponseWriter.WriteHeader(n)
}
func (g *gravador) Write(b []byte) (int, error) { g.escreveu = true; return g.ResponseWriter.Write(b) }
func (g *gravador) Unwrap() http.ResponseWriter { return g.ResponseWriter }

func (s *Servidor) saude(w http.ResponseWriter, r *http.Request) {
	ctx, fim := context.WithTimeout(r.Context(), 2*time.Second)
	defer fim()
	w.Header().Set("Content-Type", "application/json")
	if s.Banco.Ping(ctx) != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte(`{"ok":false}`))
		return
	}
	_, _ = w.Write([]byte(`{"ok":true}`))
}

// ipOrigem devolve o endereço de quem chamou. Só confia no cabeçalho de um proxy conhecido.
func (s *Servidor) ipOrigem(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		h = r.RemoteAddr
	}
	confia := func(ip string) bool {
		x := net.ParseIP(ip)
		for _, n := range s.Proxies {
			if x != nil && n.Contains(x) {
				return true
			}
		}
		return false
	}
	lista := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(lista) - 1; i >= 0 && confia(h); i-- {
		ip := strings.TrimSpace(lista[i])
		if net.ParseIP(ip) == nil {
			break
		}
		h = ip
	}
	return h
}

// Consultor é o banco ou uma transação aberta.
type Consultor interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// lista lê várias linhas para uma estrutura, pelo nome das colunas.
func lista[T any](ctx context.Context, c Consultor, sql string, args ...any) ([]T, error) {
	r, err := c.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(r, pgx.RowToStructByNameLax[T])
}

// um lê uma linha. Sem linha, devolve errNaoExiste.
func um[T any](ctx context.Context, c Consultor, sql string, args ...any) (T, error) {
	r, err := c.Query(ctx, sql, args...)
	if err != nil {
		var z T
		return z, err
	}
	v, err := pgx.CollectExactlyOneRow(r, pgx.RowToStructByNameLax[T])
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errNaoExiste
	}
	return v, err
}

// valor lê uma única coluna de uma linha.
func valor[T any](ctx context.Context, c Consultor, sql string, args ...any) (T, error) {
	var v T
	err := c.QueryRow(ctx, sql, args...).Scan(&v)
	if errors.Is(err, pgx.ErrNoRows) {
		return v, errNaoExiste
	}
	return v, err
}

// codigoSQL devolve o código de erro do PostgreSQL, ou vazio.
func codigoSQL(err error) string {
	var e *pgconn.PgError
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}
