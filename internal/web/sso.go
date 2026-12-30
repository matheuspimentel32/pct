package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"

	"pct/internal/entra"
	"pct/internal/seguranca"
)

// gruposDoEntra são os perfis que vêm do diretório, na ordem das telas.
var gruposDoEntra = []string{"colaboradores", "visualizador", "conteudo", "administrador"}

const prazoLogin = 10 * time.Minute

// entraGuardado evita refazer a conexão com o Entra a cada login.
type entraGuardado struct {
	mu     sync.Mutex
	config int64
	cli    *entra.Cliente
	grupos map[string]string // ID no Entra → grupo do PCT
}

type configSSO struct {
	ID        int64
	Estado    string
	Locatario string
	Cliente   string
	Segredo   []byte
	Vence     time.Time
	TestadaEm *time.Time
	AtivadaEm *time.Time
	Versao    int
	Grupos    map[string]string `db:"-"` // grupo do PCT → ID no Entra
}

const colunasSSO = `id, estado, locatario::text AS locatario, cliente::text AS cliente, segredo, vence, testada_em, ativada_em, versao`

// lerSSO devolve a configuração ativa ou o rascunho, ou nil.
func (s *Servidor) lerSSO(ctx context.Context, c Consultor, estado string) (*configSSO, error) {
	x, err := um[configSSO](ctx, c, `SELECT `+colunasSSO+` FROM sso_config WHERE estado=$1`, estado)
	if err == errNaoExiste {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	type par struct{ Grupo, EntraID string }
	l, err := lista[par](ctx, c, `SELECT grupo, entra_id::text AS entra_id FROM sso_grupos WHERE config_id=$1`, x.ID)
	if err != nil {
		return nil, err
	}
	x.Grupos = map[string]string{}
	for _, g := range l {
		x.Grupos[g.Grupo] = g.EntraID
	}
	return &x, nil
}

func (s *Servidor) conectarEntra(c *configSSO) (*entra.Cliente, error) {
	segredo, err := s.Cofre.Abrir(c.Segredo, "sso:"+c.Cliente)
	if err != nil {
		return nil, err
	}
	return entra.Novo(entra.Config{Locatario: c.Locatario, Cliente: c.Cliente, Segredo: segredo, EntraURL: s.EntraURL, GraphURL: s.GraphURL}), nil
}

// entraAtivo devolve o cliente da configuração ativa e o mapa de grupos. Sem configuração ativa, devolve nil.
func (s *Servidor) entraAtivo(ctx context.Context) (*entra.Cliente, map[string]string, error) {
	c, err := s.lerSSO(ctx, s.Banco, "ativa")
	if err != nil || c == nil {
		return nil, nil, err
	}
	s.entra.mu.Lock()
	defer s.entra.mu.Unlock()
	if s.entra.config != c.ID || s.entra.cli == nil {
		cli, err := s.conectarEntra(c)
		if err != nil {
			return nil, nil, err
		}
		s.entra.config, s.entra.cli, s.entra.grupos = c.ID, cli, map[string]string{}
		for g, id := range c.Grupos {
			s.entra.grupos[id] = g
		}
	}
	return s.entra.cli, s.entra.grupos, nil
}

// ssoLiberado exige configuração ativa e a senha inicial da root já trocada.
func (s *Servidor) ssoLiberado(ctx context.Context) (bool, error) {
	return valor[bool](ctx, s.Banco, `SELECT EXISTS (SELECT 1 FROM sso_config WHERE estado='ativa')
		AND NOT EXISTS (SELECT 1 FROM contas WHERE login=$1 AND senha_estado='inicial')`, loginRoot)
}

type idaSSO struct {
	State, Nonce, Verificador, Volta string
	Ate                              time.Time
}

func (s *Servidor) cookieSSO() string {
	if s.seguro {
		return "__Host-pct-sso"
	}
	return "pct-sso"
}

func (s *Servidor) retornoSSO() string { return s.URL + "/sso/retorno" }

func (p *Pedido) ssoEntrar() error {
	ok, err := p.s.ssoLiberado(p.ctx)
	if err != nil {
		return err
	}
	if !ok {
		return p.mostrarEntrar(http.StatusConflict, "entrar.sem_sso")
	}
	cli, _, err := p.s.entraAtivo(p.ctx)
	if err != nil {
		return err
	}
	ida := idaSSO{State: seguranca.Token(), Nonce: seguranca.Token(), Verificador: oauth2.GenerateVerifier(), Volta: caminhoLocal(p.q("volta")), Ate: p.Agora.Add(prazoLogin)}
	end, err := cli.Ida(p.s.retornoSSO(), ida.State, ida.Nonce, ida.Verificador)
	if err != nil {
		p.s.Log.Error("login corporativo", "erro", err)
		return p.mostrarEntrar(http.StatusBadGateway, "entrar.indisponivel")
	}
	b, err := json.Marshal(ida)
	if err != nil {
		return err
	}
	p.s.gravarCookie(p.w, p.s.cookieSSO(), base64.RawURLEncoding.EncodeToString(p.s.Cofre.Fechar(string(b), "login-sso")), prazoLogin)
	http.Redirect(p.w, p.r, end, http.StatusSeeOther)
	return nil
}

func (p *Pedido) lerIda() (ida idaSSO, ok bool) {
	ck, err := p.r.Cookie(p.s.cookieSSO())
	if err != nil {
		return
	}
	p.s.gravarCookie(p.w, p.s.cookieSSO(), "", 0) // vale uma vez
	b, err := base64.RawURLEncoding.DecodeString(ck.Value)
	if err != nil {
		return
	}
	t, err := p.s.Cofre.Abrir(b, "login-sso")
	if err != nil || json.Unmarshal([]byte(t), &ida) != nil || p.Agora.After(ida.Ate) {
		return
	}
	return ida, seguranca.Igual(ida.State, p.r.URL.Query().Get("state"))
}

var motivoLogin = map[string]string{"pedido_invalido": "pedido inválido ou vencido", "bloqueado": "login corporativo bloqueado", "recusado_no_entra": "recusado no Entra", "token": "resposta do Entra inválida",
	"diretorio": "diretório indisponível", "sem_grupo": "fora dos grupos com acesso", "desligado": "colaborador sem acesso"}

func (p *Pedido) ssoRetorno() error {
	negar := func(conta *int64, motivo, resultado string, status int, chave string) error {
		if err := p.auditarComo(p.s.Banco, conta, "login.sso", "", resultado, motivoLogin[motivo]); err != nil {
			return err
		}
		return p.mostrarEntrar(status, chave)
	}
	ida, ok := p.lerIda()
	if !ok {
		return negar(nil, "pedido_invalido", "falha", http.StatusBadRequest, "entrar.expirou")
	}
	if ok, err := p.s.ssoLiberado(p.ctx); err != nil {
		return err
	} else if !ok {
		return negar(nil, "bloqueado", "negado", http.StatusConflict, "entrar.sem_sso")
	}
	codigo := p.r.URL.Query().Get("code")
	if codigo == "" {
		return negar(nil, "recusado_no_entra", "falha", http.StatusUnauthorized, "entrar.falhou")
	}
	cli, grupos, err := p.s.entraAtivo(p.ctx)
	if err != nil {
		return err
	}
	oid, err := cli.Volta(p.ctx, p.s.retornoSSO(), codigo, ida.Nonce, ida.Verificador)
	if err != nil {
		p.s.Log.Warn("login corporativo", "erro", err)
		return negar(nil, "token", "falha", http.StatusUnauthorized, "entrar.falhou")
	}
	u, err := cli.Usuario(p.ctx, oid)
	var meus []string
	if err == nil {
		ids := make([]string, 0, len(grupos))
		for id := range grupos {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		meus, err = cli.GruposDe(p.ctx, oid, ids)
	}
	if err != nil {
		p.s.Log.Error("consulta ao diretório", "erro", err)
		return negar(nil, "diretorio", "falha", http.StatusBadGateway, "entrar.indisponivel")
	}
	var codigos []string
	for _, id := range meus {
		if g, ok := grupos[strings.ToLower(id)]; ok {
			codigos = append(codigos, g)
		}
	}
	var conta int64
	motivo := ""
	err = p.tx(func(tx pgx.Tx) error {
		if err := travarDiretorio(p.ctx, tx); err != nil {
			return err
		}
		if len(codigos) == 0 {
			// quem perdeu todos os grupos perde o acesso; quem nunca teve não é cadastrado
			motivo = "sem_grupo"
			_, err := tx.Exec(p.ctx, `DELETE FROM conta_grupos WHERE conta_id IN (SELECT c.id FROM contas c JOIN pessoas p ON p.id=c.pessoa_id WHERE p.entra_id=$1)`, oid)
			return err
		}
		x, err := gravarDoDiretorio(p.ctx, tx, u)
		if err != nil {
			return err
		}
		if conta, err = gravarGrupos(p.ctx, tx, x.ID, codigos); err != nil {
			return err
		}
		if x.Situacao != "ativo" {
			motivo = "desligado"
			return nil
		}
		if p.conta != nil { // troca de conta no mesmo navegador
			if _, err := tx.Exec(p.ctx, `DELETE FROM sessoes WHERE id=$1`, p.conta.sessao); err != nil {
				return err
			}
		}
		if err := p.auditarComo(tx, &conta, "login.sso", alvo("conta", conta), "ok"); err != nil {
			return err
		}
		_, err = p.abrirSessao(tx, conta, false) // o segundo fator é o do Entra
		return err
	})
	if err != nil {
		return err
	}
	switch motivo {
	case "":
		return p.ir(ida.Volta, "")
	case "desligado":
		return negar(&conta, motivo, "negado", http.StatusForbidden, "entrar.sem_acesso")
	}
	return negar(nil, motivo, "negado", http.StatusForbidden, "entrar.sem_acesso")
}

// telaSSO mostra a configuração. O segredo nunca volta para a tela.
func (p *Pedido) telaSSO() error {
	ativa, err := p.s.lerSSO(p.ctx, p.s.Banco, "ativa")
	if err != nil {
		return err
	}
	rascunho, err := p.s.lerSSO(p.ctx, p.s.Banco, "rascunho")
	if err != nil {
		return err
	}
	f := rascunho
	if f == nil {
		f = ativa
	}
	if f == nil {
		f = &configSSO{Grupos: map[string]string{}}
	}
	versao := 0
	if rascunho != nil {
		versao = rascunho.Versao
	}
	type campo struct {
		Grupo, ID   string
		Obrigatorio bool
	}
	var grupos []campo
	for _, g := range gruposDoEntra {
		grupos = append(grupos, campo{g, f.Grupos[g], g != "visualizador"})
	}
	locais, err := contarUsuarios(p.ctx, p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("sso", p.T("sso.titulo"), map[string]any{"Locais": locais, "Ativa": ativa, "Rascunho": rascunho, "F": f, "Versao": versao, "Grupos": grupos, "Retorno": p.s.retornoSSO(),
		"TemSegredo": f.ID != 0, "Vencendo": ativa != nil && ativa.Vence.Before(p.Hoje.AddDate(0, 0, 30))})
}

func (p *Pedido) uuid(campo string, obrigatorio bool) (string, error) {
	v, err := p.texto(campo, 36, obrigatorio)
	if err != nil || (v == "" && !obrigatorio) {
		return "", err
	}
	if !entra.IDValido(v) {
		return "", recusar("sso.id_invalido")
	}
	return strings.ToLower(v), nil
}

func (p *Pedido) salvarSSO() error {
	loc, err := p.uuid("locatario", true)
	if err != nil {
		return err
	}
	cli, err := p.uuid("cliente", true)
	if err != nil {
		return err
	}
	vence, err := p.data("vence")
	if err != nil {
		return err
	}
	if vence.Before(p.Hoje) {
		return recusar("sso.vencido")
	}
	grupos, vistos := map[string]string{}, map[string]bool{}
	for _, g := range gruposDoEntra {
		id, err := p.uuid("grupo_"+g, g != "visualizador")
		if err != nil {
			return err
		}
		if id == "" {
			continue
		}
		if vistos[id] {
			return recusar("sso.grupo_repetido")
		}
		vistos[id], grupos[g] = true, id
	}
	versao, err := p.numero("versao", 0, 1<<30)
	if err != nil {
		return err
	}
	segredo := p.form.Get("segredo")
	if len(segredo) > 500 {
		return recusar("erro.longo", 500)
	}
	err = p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727003)`); err != nil {
			return err
		}
		rascunho, err := p.s.lerSSO(p.ctx, tx, "rascunho")
		if err != nil {
			return err
		}
		if (rascunho == nil && versao != 0) || (rascunho != nil && rascunho.Versao != versao) {
			return recusar("erro.versao")
		}
		var cifrado []byte
		if segredo != "" {
			cifrado = p.s.Cofre.Fechar(segredo, "sso:"+cli)
		} else {
			base := rascunho
			if base == nil {
				if base, err = p.s.lerSSO(p.ctx, tx, "ativa"); err != nil {
					return err
				}
			}
			// o segredo só pode ser reaproveitado no mesmo aplicativo
			if base == nil || base.Cliente != cli || base.Locatario != loc {
				return recusar("sso.falta_segredo")
			}
			cifrado = base.Segredo
		}
		var id int64
		if rascunho == nil {
			err = tx.QueryRow(p.ctx, `INSERT INTO sso_config (estado, locatario, cliente, segredo, vence, conta_id) VALUES ('rascunho',$1,$2,$3,$4,$5) RETURNING id`,
				loc, cli, cifrado, vence, p.conta.ID).Scan(&id)
		} else {
			id = rascunho.ID
			_, err = tx.Exec(p.ctx, `UPDATE sso_config SET locatario=$2, cliente=$3, segredo=$4, vence=$5, conta_id=$6, testada_em=NULL, versao=versao+1 WHERE id=$1`,
				id, loc, cli, cifrado, vence, p.conta.ID)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `DELETE FROM sso_grupos WHERE config_id=$1`, id); err != nil {
			return err
		}
		for g, e := range grupos {
			if _, err := tx.Exec(p.ctx, `INSERT INTO sso_grupos VALUES ($1,$2,$3)`, id, g, e); err != nil {
				return err
			}
		}
		return p.auditar(tx, "sso.salvar", alvo("sso", id), "ok")
	})
	if err != nil {
		return err
	}
	return p.ir("/gestao/sso", "sso.salva")
}

// testarSSO usa o rascunho para ler os grupos no diretório. Só um rascunho testado pode ser ativado.
func (p *Pedido) testarSSO() error {
	r, err := p.s.lerSSO(p.ctx, p.s.Banco, "rascunho")
	if err != nil {
		return err
	}
	if r == nil {
		return voltaPara(recusar("sso.sem_rascunho"), "/gestao/sso")
	}
	cli, err := p.s.conectarEntra(r)
	if err != nil {
		return err
	}
	if _, err = cli.Ida(p.s.retornoSSO(), "teste", "teste", "teste"); err == nil {
		for _, g := range gruposDoEntra {
			id := r.Grupos[g]
			if id == "" {
				continue
			}
			var l []entra.Usuario
			if l, err = cli.Membros(p.ctx, id); err != nil {
				break
			}
			if len(l) > 0 && l[0].Ativo == nil {
				err = errors.New("sem permissão para ler os dados das pessoas")
				break
			}
			// ativar sem ninguém no grupo de administradores deixaria só a root no comando
			if g == "administrador" && len(l) == 0 {
				_ = p.auditar(p.s.Banco, "sso.testar", alvo("sso", r.ID), "falha")
				return voltaPara(recusar("sso.sem_admin"), "/gestao/sso")
			}
		}
	}
	if err != nil {
		p.s.Log.Warn("teste do login corporativo", "erro", err)
		if err := p.auditar(p.s.Banco, "sso.testar", alvo("sso", r.ID), "falha"); err != nil {
			return err
		}
		return voltaPara(recusar("sso.teste_falhou"), "/gestao/sso")
	}
	err = p.tx(func(tx pgx.Tx) error {
		// se o rascunho mudou durante o teste, o resultado não vale
		t, err := tx.Exec(p.ctx, `UPDATE sso_config SET testada_em=$3 WHERE id=$1 AND versao=$2 AND estado='rascunho'`, r.ID, r.Versao, p.Agora)
		if err != nil {
			return err
		}
		if t.RowsAffected() == 0 {
			return voltaPara(recusar("erro.versao"), "/gestao/sso")
		}
		return p.auditar(tx, "sso.testar", alvo("sso", r.ID), "ok")
	})
	if err != nil {
		return err
	}
	return p.ir("/gestao/sso", "sso.testada")
}

func (p *Pedido) ativarSSO() error {
	versao, err := p.numero("versao", 1, 1<<30)
	if err != nil {
		return voltaPara(err, "/gestao/sso")
	}
	err = p.tx(func(tx pgx.Tx) error {
		if _, err := tx.Exec(p.ctx, `SELECT pg_advisory_xact_lock(727003)`); err != nil {
			return err
		}
		id, err := valor[int64](p.ctx, tx, `SELECT id FROM sso_config WHERE estado='rascunho' AND versao=$1 AND testada_em IS NOT NULL FOR UPDATE`, versao)
		if err == errNaoExiste {
			return recusar("sso.falta_teste")
		}
		if err != nil {
			return err
		}
		n, err := contarUsuarios(p.ctx, tx)
		if err != nil {
			return err
		}
		if n > 0 && !p.confirmou() {
			return recusar("sso.nao_confirmou")
		}
		if _, err := tx.Exec(p.ctx, `UPDATE sso_config SET estado='substituida', segredo='' WHERE estado='ativa'`); err != nil {
			return err
		}
		if _, err := tx.Exec(p.ctx, `UPDATE sso_config SET estado='ativa', ativada_em=$2, conta_id=$3 WHERE id=$1`, id, p.Agora, p.conta.ID); err != nil {
			return err
		}
		if n, err = desativarUsuarios(p.ctx, tx); err != nil {
			return err
		}
		return p.auditar(tx, "sso.ativar", alvo("sso", id), "ok", fmt.Sprintf("usuários com senha desativados: %d", n))
	})
	if err != nil {
		return voltaPara(err, "/gestao/sso")
	}
	return p.ir("/gestao/sso", "sso.ativada")
}

func (p *Pedido) telaPerfis() error {
	type perfil struct {
		Codigo  string
		EntraID *string
		Pessoas int
	}
	l, err := lista[perfil](p.ctx, p.s.Banco, `SELECT g.codigo, (SELECT sg.entra_id::text FROM sso_grupos sg JOIN sso_config c ON c.id=sg.config_id WHERE c.estado='ativa' AND sg.grupo=g.codigo) AS entra_id,
		(SELECT count(*) FROM conta_grupos cg JOIN contas c ON c.id=cg.conta_id JOIN pessoas p ON p.id=c.pessoa_id WHERE cg.grupo=g.codigo AND p.situacao='ativo') AS pessoas
		FROM grupos g WHERE g.codigo <> 'emergencia' ORDER BY g.ordem`)
	if err != nil {
		return err
	}
	ativo, err := p.ssoAtivo(p.s.Banco)
	if err != nil {
		return err
	}
	return p.mostrar("perfis", p.T("perfis.titulo"), map[string]any{"Perfis": l, "SSO": ativo})
}
