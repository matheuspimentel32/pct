// Comando pct: Programa de Conscientização e Treinamento.
//
//	pct migrar [versão]   aplica as migrações (usa PCT_MIGRAR_DB_URL)
//	pct servir            atende as páginas (usa PCT_DB_URL)
//	pct root              gera uma senha provisória para a conta root, se a senha foi perdida
//	pct encerrar-sessoes  encerra todas as sessões, por exemplo depois de restaurar um backup
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"pct/internal/banco"
	"pct/internal/seguranca"
	"pct/internal/web"
)

func main() {
	ctx, fim := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer fim()
	if err := rodar(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "pct:", err)
		os.Exit(1)
	}
}

func rodar(ctx context.Context, args []string) error {
	if len(args) == 0 {
		return errors.New("uso: pct migrar [versão] | servir | root | encerrar-sessoes")
	}
	switch args[0] {
	case "migrar":
		alvo := -1
		if len(args) > 1 {
			n, err := strconv.Atoi(args[1])
			if err != nil || n < 0 {
				return errors.New("versão inválida")
			}
			alvo = n
		}
		url, err := exigir("PCT_MIGRAR_DB_URL")
		if err != nil {
			return err
		}
		return banco.Migrar(ctx, url, alvo, func(s string) { fmt.Println(s) })
	case "servir":
		return servir(ctx)
	case "root":
		return comBanco(ctx, func(b *pgxpool.Pool) error {
			senha, err := web.TrocarRoot(ctx, b)
			if err == nil {
				mostrarSenha(senha)
			}
			return err
		})
	case "encerrar-sessoes":
		return comBanco(ctx, func(b *pgxpool.Pool) error {
			t, err := b.Exec(ctx, `DELETE FROM sessoes`)
			if err == nil {
				fmt.Println("sessões encerradas:", t.RowsAffected())
			}
			return err
		})
	}
	return fmt.Errorf("comando desconhecido: %s", args[0])
}

func exigir(nome string) (string, error) {
	v := os.Getenv(nome)
	if v == "" {
		return "", fmt.Errorf("defina a variável %s", nome)
	}
	return v, nil
}

func ou(nome, padrao string) string {
	if v := os.Getenv(nome); v != "" {
		return v
	}
	return padrao
}

func comBanco(ctx context.Context, f func(*pgxpool.Pool) error) error {
	url, err := exigir("PCT_DB_URL")
	if err != nil {
		return err
	}
	b, err := banco.Abrir(ctx, url)
	if err != nil {
		return err
	}
	defer b.Close()
	return f(b)
}

// mostrarSenha escreve só no terminal, nunca no log.
func mostrarSenha(senha string) {
	fmt.Printf("\nSenha provisória da conta root (aparece só agora): %s\nA troca é obrigatória no primeiro acesso.\n\n", senha)
}

func opcoes() (web.Opcoes, error) {
	var o web.Opcoes
	chave, err := exigir("PCT_CHAVE")
	if err != nil {
		return o, err
	}
	if o.Cofre, err = seguranca.NovoCofre(chave); err != nil {
		return o, err
	}
	if o.URL, err = exigir("PCT_URL"); err != nil {
		return o, err
	}
	if o.Arquivos, err = exigir("PCT_ARQUIVOS"); err != nil {
		return o, err
	}
	o.Antivirus = os.Getenv("PCT_ANTIVIRUS")
	for _, x := range strings.Fields(strings.ReplaceAll(os.Getenv("PCT_PROXIES"), ",", " ")) {
		_, rede, err := net.ParseCIDR(x)
		if err != nil {
			return o, fmt.Errorf("PCT_PROXIES: %w", err)
		}
		o.Proxies = append(o.Proxies, rede)
	}
	o.EntraURL, o.GraphURL = "https://login.microsoftonline.com", "https://graph.microsoft.com"
	if os.Getenv("PCT_AMBIENTE") == "teste" {
		o.EntraURL, o.GraphURL = ou("PCT_ENTRA_URL", o.EntraURL), ou("PCT_GRAPH_URL", o.GraphURL)
		o.Simulado = os.Getenv("PCT_ENTRA_URL") != ""
	} else if os.Getenv("PCT_ENTRA_URL")+os.Getenv("PCT_GRAPH_URL") != "" {
		return o, errors.New("PCT_ENTRA_URL e PCT_GRAPH_URL só valem com PCT_AMBIENTE=teste")
	}
	o.Log = slog.New(slog.NewJSONHandler(os.Stderr, nil))
	return o, nil
}

func servir(ctx context.Context) error {
	o, err := opcoes()
	if err != nil {
		return err
	}
	return comBanco(ctx, func(b *pgxpool.Pool) error {
		o.Banco = b
		s, err := web.Novo(o)
		if err != nil {
			return err
		}
		criou, err := web.CriarRoot(ctx, b)
		if err != nil {
			return fmt.Errorf("preparar a conta root (as migrações foram aplicadas?): %w", err)
		}
		if criou {
			fmt.Print("\nConta root criada. Entre com usuário root e senha root: a troca é obrigatória no primeiro acesso.\n\n")
		}
		h := &http.Server{
			Addr: ou("PCT_ENDERECO", "127.0.0.1:8090"), Handler: s,
			ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 2 * time.Minute,
			MaxHeaderBytes: 32 << 10, ErrorLog: slog.NewLogLogger(o.Log.Handler(), slog.LevelWarn),
		}
		tarefas := make(chan struct{})
		go func() { defer close(tarefas); s.Tarefas(ctx) }()
		falhou := make(chan error, 1)
		go func() { falhou <- h.ListenAndServe() }()
		o.Log.Info("no ar", "endereco", h.Addr, "url", o.URL)
		select {
		case err := <-falhou:
			return err
		case <-ctx.Done():
			c, fim := context.WithTimeout(context.Background(), 15*time.Second)
			defer fim()
			err := h.Shutdown(c)
			select { // espera o e-mail ou a sincronização em curso
			case <-tarefas:
			case <-c.Done():
			}
			return err
		}
	})
}
