package demo

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"pct/internal/banco"
	"pct/internal/seguranca"
)

// TestMain também atende ao ataque web (scripts/ataque-web.py), que precisa de pessoas numa cópia descartável:
//
//	simulador semear   grava as pessoas fictícias em um banco vazio
//	simulador servir   atende o login e o Graph fictícios, só em endereço local
func TestMain(m *testing.M) {
	if len(os.Args) != 2 || os.Args[1] != "semear" && os.Args[1] != "servir" {
		os.Exit(m.Run())
	}
	ctx, fim := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := rodar(ctx, os.Args[1])
	fim()
	if err != nil {
		fmt.Fprintln(os.Stderr, "simulador:", err)
		os.Exit(1)
	}
}

func rodar(ctx context.Context, comando string) error {
	if os.Getenv("PCT_AMBIENTE") != "teste" {
		return errors.New("só funciona com PCT_AMBIENTE=teste")
	}
	segredo := os.Getenv("PCT_SIMULADOR_SEGREDO")
	if len(segredo) < 16 {
		return errors.New("defina PCT_SIMULADOR_SEGREDO com pelo menos 16 caracteres")
	}
	if comando == "semear" {
		return semear(ctx, segredo)
	}
	return servir(ctx, segredo)
}

func semear(ctx context.Context, segredo string) error {
	cofre, err := seguranca.NovoCofre(os.Getenv("PCT_CHAVE"))
	if err != nil {
		return err
	}
	fuso, err := time.LoadLocation("America/Sao_Paulo")
	if err != nil {
		return err
	}
	b, err := banco.Abrir(ctx, os.Getenv("PCT_DB_URL"))
	if err != nil {
		return err
	}
	defer b.Close()
	return Semear(ctx, b, Config{Cofre: cofre, Arquivos: os.Getenv("PCT_ARQUIVOS"), Segredo: segredo, Agora: time.Now(), Localizacao: fuso, SemSSO: os.Getenv("PCT_SIMULADOR_SEM_SSO") == "1"})
}

// soLocal recusa qualquer endereço que outra máquina alcance: o simulador deixa entrar como qualquer pessoa.
func soLocal(endereco string) error {
	h, _, err := net.SplitHostPort(endereco)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(h); ip == nil || !ip.IsLoopback() {
		return errors.New("o simulador só atende em 127.0.0.1")
	}
	return nil
}

func servir(ctx context.Context, segredo string) error {
	end := os.Getenv("PCT_SIMULADOR_ENDERECO")
	if end == "" {
		end = "127.0.0.1:8091"
	}
	if err := soLocal(end); err != nil {
		return err
	}
	s := Diretorio(time.Now(), segredo)
	s.URL = os.Getenv("PCT_ENTRA_URL")
	h := &http.Server{Addr: end, Handler: s, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 30 * time.Second}
	falhou := make(chan error, 1)
	go func() { falhou <- h.ListenAndServe() }()
	select {
	case err := <-falhou:
		return err
	case <-ctx.Done():
		c, fim := context.WithTimeout(context.Background(), 5*time.Second)
		defer fim()
		return h.Shutdown(c)
	}
}

func TestSoLocal(t *testing.T) {
	for e, quer := range map[string]bool{"127.0.0.1:8091": true, "[::1]:8091": true, "0.0.0.0:8091": false, ":8091": false, "192.168.0.10:8091": false, "exemplo.test:80": false, "x": false} {
		if (soLocal(e) == nil) != quer {
			t.Error(e)
		}
	}
	t.Setenv("PCT_AMBIENTE", "producao")
	if rodar(context.Background(), "servir") == nil {
		t.Error("fora do ambiente de teste, o simulador não pode subir")
	}
}
