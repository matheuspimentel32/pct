package web

import (
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

var limitesAnexo = map[string]int64{"image/png": 10 * mega, "image/jpeg": 10 * mega, tipoPDF: 10 * mega, "text/plain": 10 * mega}

// reportesPorDia evita que uma conta encha o disco ou a fila de análise.
const reportesPorDia = 20

// Reporte é um aviso de segurança enviado por uma pessoa.
type Reporte struct {
	ID        int64
	PessoaID  int64
	Autor     string
	PorAdmin  bool
	TipoID    int64
	Tipo      string
	TipoEn    string
	Outro     string
	Ocorrido  time.Time
	Descricao string
	AnexoID   *int64
	Anexo     *string
	AnexoOk   bool   // verificado pelo antivírus
	Ameaca    string // o anexo foi retirado ou retido
	Estado    string
	Resposta  string
	Versao    int
	CriadoEm  time.Time
}

const sqlReportes = `SELECT r.id, r.pessoa_id, p.nome AS autor, r.registrado_por IS NOT NULL AS por_admin, r.tipo_id, t.nome AS tipo, t.nome_en AS tipo_en, r.outro, r.ocorrido, r.descricao,
	r.anexo_id, a.nome AS anexo, coalesce(a.verificado_em IS NOT NULL AND a.ameaca='', false) AS anexo_ok, coalesce(a.ameaca,'') AS ameaca, r.estado, r.resposta, r.versao, r.criado_em
	FROM reportes r JOIN pessoas p ON p.id=r.pessoa_id JOIN tipos_reporte t ON t.id=r.tipo_id LEFT JOIN arquivos a ON a.id=r.anexo_id`

var estadosReporte = []string{"em_analise", "validado", "recusado", "duplicado"}

func (p *Pedido) telaReportes() error {
	estado := p.q("estado")
	if !slices.Contains(estadosReporte, estado) {
		estado = ""
	}
	gerir := p.Pode("champions.gerir")
	f, err := p.filtroDaLista(gerir)
	if err != nil {
		return err
	}
	ini, fim := f.Limites()
	l, err := lista[Reporte](p.ctx, p.s.Banco, sqlReportes+` WHERE ($1 OR r.pessoa_id=$2) AND ($3='' OR r.estado=$3) AND r.ocorrido BETWEEN $4 AND $5 AND ($6::bigint=0 OR coalesce(p.area_id,-1)=$6) ORDER BY r.id DESC`, gerir, p.conta.PessoaID, estado, ini, fim, f.Area)
	if err != nil {
		return err
	}
	return p.mostrar("reportes", p.T("reportes.titulo"), map[string]any{"Linhas": l, "Estado": estado, "Estados": estadosReporte, "Gerir": gerir, "F": f})
}

func (p *Pedido) telaReporteNovo() error {
	ts, err := p.acoes(p.s.Banco, usoReporte)
	if err != nil {
		return err
	}
	var ps []Escolhida
	if p.Pode("champions.gerir") {
		if ps, err = lista[Escolhida](p.ctx, p.s.Banco, `SELECT p.id, p.nome, p.email, a.nome AS area, p.id=$1 AS marcada, false AS fora FROM pessoas p LEFT JOIN areas a ON a.id=p.area_id WHERE p.situacao='ativo' ORDER BY simples(p.nome), p.id`, p.conta.PessoaID); err != nil {
			return err
		}
	}
	return p.mostrar("reporte_novo", p.T("reporte.novo"), map[string]any{"Tipos": slices.DeleteFunc(ts, func(t Acao) bool { return !t.Ativo }), "Pessoas": ps})
}

func (p *Pedido) criarReporte() error {
	rec, err := p.receber("anexo", limitesAnexo)
	if err != nil {
		return err
	}
	id, err := p.gravarReporte(rec)
	if err != nil {
		p.descartar(rec)
		return err
	}
	return p.ir(fmt.Sprintf("/reportes/%d", id), "reporte.enviado")
}

func (p *Pedido) gravarReporte(rec *recebido) (id int64, err error) {
	pessoa := p.conta.PessoaID
	var porConta *int64
	if p.Pode("champions.gerir") && p.form.Get("pessoa") != "" {
		if pessoa, err = p.numeroID("pessoa"); err != nil {
			return 0, err
		}
		if pessoa != p.conta.PessoaID {
			porConta = &p.conta.ID
		}
	}
	if pessoa == 0 {
		return 0, recusar("reporte.falta_pessoa") // a root sempre registra em nome de alguém
	}
	tipo, err := p.numeroID("categoria")
	if err != nil {
		return 0, err
	}
	outro, err := p.texto("outro", 200, false)
	if err != nil {
		return 0, err
	}
	dia, err := p.dataPassada("ocorrido")
	if err != nil {
		return 0, err
	}
	desc, err := p.texto("descricao", 5000, true)
	if err != nil {
		return 0, err
	}
	err = p.tx(func(tx pgx.Tx) error {
		t, err := um[Acao](p.ctx, tx, `SELECT * FROM tipos_reporte WHERE id=$1 AND ativo AND uso='reporte'`, tipo)
		if err == errNaoExiste {
			return recusar("erro.selecao")
		}
		if err != nil {
			return err
		}
		if t.Especificar && outro == "" {
			return recusar("reporte.especifique_falta")
		}
		// a linha da pessoa faz fila: envios ao mesmo tempo não passam do limite do dia
		ativo, err := valor[bool](p.ctx, tx, `SELECT situacao='ativo' FROM pessoas WHERE id=$1 FOR NO KEY UPDATE`, pessoa)
		if err == errNaoExiste || (err == nil && !ativo) {
			return recusar("erro.selecao")
		}
		if err != nil {
			return err
		}
		if porConta == nil {
			n, err := valor[int](p.ctx, tx, `SELECT count(*) FROM reportes WHERE pessoa_id=$1 AND registrado_por IS NULL AND criado_em > $2`, pessoa, p.Agora.Add(-24*time.Hour))
			if err != nil {
				return err
			}
			if n >= reportesPorDia {
				return recusar("reporte.muitos", reportesPorDia)
			}
		}
		var anexo *int64
		if rec != nil {
			a, err := p.registrarArquivo(tx, rec)
			if err != nil {
				return err
			}
			anexo = &a
		}
		if id, err = valor[int64](p.ctx, tx, `INSERT INTO reportes (pessoa_id, registrado_por, tipo_id, outro, ocorrido, descricao, anexo_id, criado_em) VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING id`,
			pessoa, porConta, tipo, outro, dia, desc, anexo, p.Agora); err != nil {
			return err
		}
		return p.auditar(tx, "reporte.criar", fmt.Sprintf("reporte:%d pessoa:%d", id, pessoa), "ok")
	})
	return id, err
}

// lerReporte só devolve o reporte a quem enviou e aos administradores. A leitura por outra pessoa fica na auditoria.
func (p *Pedido) lerReporte(acao string) (Reporte, error) {
	id, err := p.id("id")
	if err != nil {
		return Reporte{}, err
	}
	r, err := um[Reporte](p.ctx, p.s.Banco, sqlReportes+` WHERE r.id=$1 AND ($2 OR r.pessoa_id=$3)`, id, p.Pode("champions.gerir"), p.conta.PessoaID)
	if err != nil || r.PessoaID == p.conta.PessoaID {
		return r, err
	}
	return r, p.auditar(p.s.Banco, acao, fmt.Sprintf("reporte:%d pessoa:%d", id, r.PessoaID), "ok")
}

func (p *Pedido) telaReporte() error {
	r, err := p.lerReporte("reporte.ver")
	if err != nil {
		return err
	}
	ts, err := p.acoes(p.s.Banco, usoReporte)
	if err != nil {
		return err
	}
	return p.mostrar("reporte", p.T("reporte.titulo"), map[string]any{"R": r, "Tipos": slices.DeleteFunc(ts, func(t Acao) bool { return !t.Ativo && t.ID != r.TipoID }),
		"Estados": estadosReporte, "Gerir": p.Pode("champions.gerir"), "Propria": r.PessoaID == p.conta.PessoaID})
}

// baixarAnexo entrega sempre como download: o arquivo veio de outra pessoa e não deve abrir dentro do sistema.
func (p *Pedido) baixarAnexo() error {
	r, err := p.lerReporte("reporte.anexo")
	if err != nil {
		return err
	}
	if r.AnexoID == nil {
		return errNaoExiste
	}
	return p.enviarArquivo(*r.AnexoID, true)
}

// decidirReporte muda a situação e acerta os pontos: validar lança, sair de validado estorna, trocar o tipo refaz.
func (p *Pedido) decidirReporte() error {
	id, err := p.id("id")
	if err != nil {
		return err
	}
	volta := fmt.Sprintf("/reportes/%d", id)
	err = func() error {
		estado, err := p.escolha("estado", estadosReporte...)
		if err != nil {
			return err
		}
		tipo, err := p.numeroID("categoria")
		if err != nil {
			return err
		}
		resp, err := p.texto("resposta", 2000, false)
		if err != nil {
			return err
		}
		if resp == "" && (estado == "recusado" || estado == "duplicado") {
			return recusar("reporte.falta_resposta")
		}
		versao, err := p.numero("versao", 1, 1<<30)
		if err != nil {
			return err
		}
		return p.tx(func(tx pgx.Tx) error {
			r, err := um[Reporte](p.ctx, tx, sqlReportes+` WHERE r.id=$1 FOR UPDATE OF r`, id)
			if err != nil {
				return err
			}
			if r.PessoaID == p.conta.PessoaID {
				return recusar("erro.proprio")
			}
			if r.Versao != versao {
				return recusar("erro.versao")
			}
			t, err := um[Acao](p.ctx, tx, `SELECT * FROM tipos_reporte WHERE id=$1 AND (ativo OR id=$2) AND uso='reporte'`, tipo, r.TipoID)
			if err == errNaoExiste {
				return recusar("erro.selecao")
			}
			if err != nil {
				return err
			}
			if _, err := tx.Exec(p.ctx, `UPDATE reportes SET estado=$2, tipo_id=$3, resposta=$4, decidido_por=$5, decidido_em=$6, versao=versao+1 WHERE id=$1`, id, estado, tipo, resp, p.conta.ID, p.Agora); err != nil {
				return err
			}
			var m mudancas
			m.campo("situação", r.Estado, estado)
			m.campo("tipo", r.TipoID, tipo)
			if err := p.auditar(tx, "reporte.decidir", fmt.Sprintf("reporte:%d pessoa:%d tipo:%d", id, r.PessoaID, tipo), "ok", m.texto()); err != nil {
				return err
			}
			if estado == "validado" && r.Estado == "validado" && tipo == r.TipoID {
				return nil // só a resposta mudou
			}
			if err := p.estornarSe(tx, r.PessoaID, "reporte_id", id); err != nil {
				return err
			}
			if estado != "validado" {
				return nil
			}
			return p.pontuarReporte(tx, r, t)
		})
	}()
	return p.seguido(voltaPara(err, volta), volta, "geral.salvo")
}

func (p *Pedido) pontuarReporte(tx pgx.Tx, r Reporte, t Acao) error {
	v, err := p.valorDaAcao(tx, t, r.PessoaID, r.Ocorrido)
	if err != nil {
		return err
	}
	return p.lancar(tx, lancamento{pessoa: r.PessoaID, valor: v, fato: r.Ocorrido, origem: "reporte", reporte: &r.ID, tipo: &t.ID})
}
