// Comando simulador: dados fictícios e um Entra ID de mentira, para ver o PCT funcionando neste computador.
//
//	simulador semear   grava as pessoas e os treinamentos fictícios em um banco vazio
//	simulador servir   atende o login e o Graph fictícios, só em endereço local
//
// Não faz parte do programa de produção e só funciona com PCT_AMBIENTE=teste.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"pct/internal/banco"
	"pct/internal/demo"
	"pct/internal/seguranca"
)

func main() {
	ctx, fim := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer fim()
	if err := rodar(ctx, os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "simulador:", err)
		os.Exit(1)
	}
}

func rodar(ctx context.Context, args []string) error {
	if os.Getenv("PCT_AMBIENTE") != "teste" {
		return errors.New("só funciona com PCT_AMBIENTE=teste")
	}
	segredo := os.Getenv("PCT_SIMULADOR_SEGREDO")
	if len(segredo) < 16 {
		return errors.New("defina PCT_SIMULADOR_SEGREDO com pelo menos 16 caracteres")
	}
	if len(args) == 1 && args[0] == "semear" {
		return semear(ctx, segredo)
	}
	if len(args) == 1 && args[0] == "servir" {
		return servir(ctx, segredo)
	}
	return errors.New("uso: simulador semear | servir")
}

func semear(ctx context.Context, segredo string) error {
	cofre, err := seguranca.NovoCofre(os.Getenv("PCT_CHAVE"))
	if err != nil {
		return err
	}
	senha := os.Getenv("PCT_SIMULADOR_ROOT")
	if seguranca.SenhaFraca(senha) {
		return errors.New("defina PCT_SIMULADOR_ROOT com uma senha forte")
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
	return demo.Semear(ctx, b, demo.Config{Cofre: cofre, Arquivos: os.Getenv("PCT_ARQUIVOS"), Segredo: segredo, SenhaRoot: senha, Agora: time.Now(), Localizacao: fuso})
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
	s := demo.Diretorio(time.Now(), segredo)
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
