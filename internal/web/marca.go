package web

import (
	"bytes"
	"context"
	"image"
	_ "image/jpeg" // aceita JPG além de PNG
	"image/png"
	"net/http"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	limiteLogo = 1 * mega
	ladoLogo   = 2000 // pontos; imagem maior ocuparia memória demais ao abrir
)

func (s *Servidor) marca(ctx context.Context) (Marca, error) {
	m, err := um[Marca](ctx, s.Banco, `SELECT nome, verificada_em IS NOT NULL AS tem_logo, sozinha AND verificada_em IS NOT NULL AS sozinha, versao FROM marca`)
	if err == errNaoExiste {
		return Marca{}, nil
	}
	return m, err
}

func (p *Pedido) telaAparencia() error { return p.mostrar("aparencia", p.T("aparencia.titulo"), nil) }

// refazerLogo abre a imagem e grava outra, em PNG. Nada do arquivo original é guardado nem servido.
func refazerLogo(b []byte) ([]byte, error) {
	c, tipo, err := image.DecodeConfig(bytes.NewReader(b))
	if err != nil || (tipo != "png" && tipo != "jpeg") {
		return nil, recusar("aparencia.tipo")
	}
	if c.Width < 1 || c.Height < 1 || c.Width > ladoLogo || c.Height > ladoLogo {
		return nil, recusar("aparencia.tamanho", ladoLogo)
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, recusar("aparencia.tipo")
	}
	var o bytes.Buffer
	if err := png.Encode(&o, img); err != nil {
		return nil, err
	}
	if o.Len() > 8*int(mega) {
		return nil, recusar("aparencia.tamanho", ladoLogo)
	}
	return o.Bytes(), nil
}

func (p *Pedido) salvarAparencia() error {
	rec, err := p.receber("logo", map[string]int64{"memoria": limiteLogo})
	if err != nil {
		return err
	}
	nome, err := p.texto("nome", 80, true)
	if err != nil {
		return err
	}
	modo, err := p.escolha("modo", "junto", "sozinho")
	if err != nil {
		return err
	}
	var img []byte
	if rec != nil {
		if img, err = refazerLogo(rec.bytes); err != nil {
			return err
		}
	}
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if img == nil {
			t, err := tx.Exec(p.ctx, `UPDATE marca SET nome=$1, sozinha=$2, versao=versao+1`, nome, modo == "sozinho")
			if err != nil {
				return err
			}
			if t.RowsAffected() == 0 {
				return recusar("erro.sem_arquivo")
			}
		} else if _, err := tx.Exec(p.ctx, `INSERT INTO marca (nome, sozinha, imagem, versao, verificada_em) VALUES ($1,$2,$3,$4,$5) ON CONFLICT (unica) DO UPDATE SET nome=$1, sozinha=$2, imagem=$3, versao=marca.versao+1, verificada_em=$5`,
			nome, modo == "sozinho", img, p.Agora.Unix(), p.Agora); err != nil {
			return err
		}
		return p.auditar(tx, "aparencia.salvar", "", "ok")
	}), "/gestao/aparencia", "geral.salvo")
}

func (p *Pedido) removerLogo() error {
	return p.seguido(p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `DELETE FROM marca`); err != nil {
			return err
		}
		return p.auditar(tx, "aparencia.remover", "", "ok")
	}), "/gestao/aparencia", "aparencia.removida")
}

// verLogo é pública porque o logo aparece também na tela de entrada.
func (p *Pedido) verLogo() error {
	x, err := um[struct {
		Imagem []byte
		Versao int64
	}](p.ctx, p.s.Banco, `SELECT imagem, versao FROM marca WHERE verificada_em IS NOT NULL`)
	if err != nil {
		return err
	}
	h := p.w.Header()
	h.Set("Content-Type", "image/png")
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", `"logo-`+strconv.FormatInt(x.Versao, 10)+`"`)
	http.ServeContent(p.w, p.r, "", time.Time{}, bytes.NewReader(x.Imagem))
	return nil
}
