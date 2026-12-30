package web

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"

	"pct/internal/regras"
	"pct/internal/seguranca"
)

var errCSRF = errors.New("csrf")

const (
	tipoVideo = "video/mp4"
	tipoPDF   = "application/pdf"
	mega      = int64(1) << 20
)

// recebido é um arquivo já gravado em disco, ou só na memória quando é para ler e descartar.
type recebido struct {
	nome, tipo, chave string
	tamanho           int64
	sha               []byte
	segundos          *int
	bytes             []byte
}

// receber lê um formulário com arquivo. O CSRF vem antes do arquivo e é conferido antes de gravar qualquer byte.
// O arquivo só volta daqui depois de aprovado pelo antivírus.
// limites diz os tipos aceitos e o tamanho máximo de cada um; o tipo "memoria" lê sem gravar.
func (p *Pedido) receber(campo string, limites map[string]int64) (rec *recebido, err error) {
	var maior int64
	for _, n := range limites {
		maior = max(maior, n)
	}
	p.r.Body = http.MaxBytesReader(p.w, p.r.Body, maior+2*mega)
	c := http.NewResponseController(p.w)
	prazo := time.Now().Add(time.Minute + time.Duration(maior/mega)*2*time.Second)
	_, _ = c.SetReadDeadline(prazo), c.SetWriteDeadline(prazo.Add(30*time.Second))
	mr, err := p.r.MultipartReader()
	if err != nil {
		return nil, errCSRF
	}
	p.form = url.Values{}
	defer func() {
		if err != nil {
			p.descartar(rec)
			rec = nil
		}
	}()
	var lidos int64
	for {
		parte, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return rec, recusar("erro.envio")
		}
		if parte.FileName() == "" {
			b, err := io.ReadAll(io.LimitReader(parte, mega+1))
			lidos += int64(len(b))
			if err != nil || lidos > mega {
				return rec, recusar("erro.envio")
			}
			if parte.FormName() != campo {
				p.form.Add(parte.FormName(), string(b))
			}
			continue
		}
		if !seguranca.Igual(p.conta.csrf, p.form.Get("csrf")) {
			return rec, errCSRF
		}
		if parte.FormName() != campo || rec != nil {
			return rec, recusar("erro.envio")
		}
		if rec, err = p.gravarArquivo(parte, parte.FileName(), limites); err != nil {
			return rec, err
		}
	}
	if !seguranca.Igual(p.conta.csrf, p.form.Get("csrf")) {
		return rec, errCSRF
	}
	return rec, nil
}

// nomeLimpo guarda só o nome, sem caminho nem caractere de controle.
func nomeLimpo(n string) string {
	n = path.Base(strings.ReplaceAll(n, "\\", "/"))
	n = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return -1
		}
		return r
	}, strings.ToValidUTF8(n, ""))
	if n = cortar(n, 200); n == "" || n == "." || n == "/" {
		return "arquivo"
	}
	return n
}

// tipoDe reconhece o arquivo pelo conteúdo. O nome e o tipo informados pelo navegador não valem.
func tipoDe(b []byte) string {
	switch {
	case len(b) > 12 && string(b[4:8]) == "ftyp":
		return tipoVideo
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return tipoPDF
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "image/jpeg"
	}
	return "text/plain"
}

// extensoes são as que combinam com cada tipo. Um script é texto, e com o nome original executaria em quem o baixasse.
var extensoes = map[string][]string{
	tipoVideo: {".mp4", ".m4v"}, tipoPDF: {".pdf"}, "image/png": {".png"}, "image/jpeg": {".jpg", ".jpeg"}, "text/plain": {".txt"},
}

func extensaoCombina(nome, tipo string) bool {
	e := strings.ToLower(path.Ext(nome))
	return e == "" || slices.Contains(extensoes[tipo], e)
}

func (p *Pedido) gravarArquivo(r io.Reader, nome string, limites map[string]int64) (*recebido, error) {
	ini := make([]byte, 512)
	n, err := io.ReadFull(r, ini)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, recusar("erro.envio")
	}
	if n == 0 {
		return nil, recusar("erro.arquivo_vazio")
	}
	r, nome = io.MultiReader(bytes.NewReader(ini[:n]), r), nomeLimpo(nome)
	if lim, ok := limites["memoria"]; ok {
		b, err := io.ReadAll(io.LimitReader(r, lim+1))
		if err != nil {
			return nil, recusar("erro.envio")
		}
		if int64(len(b)) > lim {
			return nil, recusar("erro.arquivo_grande", lim/mega)
		}
		sha := sha256.Sum256(b)
		if err := p.aprovar(nome, sha[:], bytes.NewReader(b)); err != nil {
			return nil, err
		}
		return &recebido{nome: nome, tamanho: int64(len(b)), sha: sha[:], bytes: b}, nil
	}
	tipo := tipoDe(ini[:n])
	lim, ok := limites[tipo]
	if !ok || !extensaoCombina(nome, tipo) {
		return nil, recusar("erro.arquivo_tipo")
	}
	x := &recebido{nome: nome, tipo: tipo, chave: strings.ToLower(rand.Text())}
	espera := pastaQuarentena + "/" + x.chave
	f, err := p.s.raiz.OpenFile(espera, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close(); p.s.apagarArquivo(espera) }() // aprovado, já não está mais ali
	h := sha256.New()
	x.tamanho, err = io.Copy(io.MultiWriter(f, h), io.LimitReader(r, lim+1))
	if err != nil {
		if errors.Is(err, os.ErrInvalid) || strings.Contains(err.Error(), "no space") {
			return x, err
		}
		return x, recusar("erro.envio")
	}
	if x.tamanho > lim {
		return x, recusar("erro.arquivo_grande", lim/mega)
	}
	x.sha = h.Sum(nil)
	if err := p.aprovar(nome, x.sha, io.NewSectionReader(f, 0, x.tamanho)); err != nil {
		return x, err
	}
	switch tipo {
	case tipoVideo:
		s, err := regras.DuracaoMP4(f, x.tamanho)
		if err != nil {
			return x, recusar("erro.arquivo_video")
		}
		x.segundos = &s
	case "text/plain":
		b := make([]byte, x.tamanho)
		if _, err := f.ReadAt(b, 0); err != nil && err != io.EOF {
			return x, err
		}
		if bytes.ContainsRune(b, 0) || !bytes.Equal(bytes.ToValidUTF8(b, nil), b) {
			return x, recusar("erro.arquivo_tipo")
		}
	}
	if err := f.Sync(); err != nil {
		return x, err
	}
	return x, p.s.raiz.Rename(espera, x.chave)
}

// descartar apaga do disco um arquivo que não chegou a ser registrado.
func (p *Pedido) descartar(x *recebido) {
	if x != nil && x.chave != "" {
		p.s.apagarArquivo(x.chave)
	}
}

func (s *Servidor) apagarArquivo(chave string) {
	if chave == "" {
		return
	}
	if err := s.raiz.Remove(chave); err != nil && !errors.Is(err, os.ErrNotExist) {
		s.Log.Error("apagar arquivo", "erro", err)
	}
}

func (p *Pedido) registrarArquivo(tx pgx.Tx, x *recebido) (int64, error) {
	var id int64
	err := tx.QueryRow(p.ctx, `INSERT INTO arquivos (chave, nome, tipo, tamanho, sha256, segundos, conta_id, verificado_em) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
		x.chave, x.nome, x.tipo, x.tamanho, x.sha, x.segundos, p.conta.ID, p.Agora).Scan(&id)
	return id, err
}

// aposentarArquivo marca como removido e devolve a chave, para apagar do disco depois de confirmar a transação.
func aposentarArquivo(ctx context.Context, tx pgx.Tx, id *int64) (string, error) {
	if id == nil {
		return "", nil
	}
	return valor[string](ctx, tx, `UPDATE arquivos SET removido_em=now() WHERE id=$1 RETURNING chave`, *id)
}

// liberado é a condição para entregar um arquivo.
const liberado = `verificado_em IS NOT NULL AND ameaca='' AND removido_em IS NULL`

// enviarArquivo entrega o conteúdo já verificado. Vídeo aceita pedidos por trecho, para o navegador avançar e voltar.
func (p *Pedido) enviarArquivo(id int64, baixar bool) error {
	a, err := um[struct {
		Chave, Nome, Tipo string
		Tamanho           int64
	}](p.ctx, p.s.Banco, `SELECT chave, nome, tipo, tamanho FROM arquivos WHERE id=$1 AND `+liberado, id)
	if err != nil {
		return err
	}
	f, err := p.s.raiz.Open(a.Chave)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	h := p.w.Header()
	h.Set("Content-Type", a.Tipo)
	if a.Tipo == "text/plain" {
		h.Set("Content-Type", "text/plain; charset=utf-8")
	}
	modo := "inline"
	if baixar {
		modo = "attachment"
	}
	h.Set("Content-Disposition", mime.FormatMediaType(modo, map[string]string{"filename": a.Nome}))
	if a.Tipo == tipoPDF {
		// o leitor de PDF do navegador precisa destas duas permissões
		h.Set("Content-Security-Policy", "default-src 'none'; object-src 'self'; style-src 'unsafe-inline'; frame-ancestors 'none'")
	}
	_ = http.NewResponseController(p.w).SetWriteDeadline(time.Now().Add(time.Minute + time.Duration(a.Tamanho/mega)*2*time.Second))
	http.ServeContent(p.w, p.r, "", time.Time{}, f)
	return nil
}
