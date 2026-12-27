package web

// Rotas devolve todas as rotas do sistema com a permissão de cada uma.
func Rotas() []Rota {
	return []Rota{
		// Acesso
		{Metodo: "GET", Caminho: "/entrar", Perm: publica, fn: (*Pedido).telaEntrar},
		{Metodo: "POST", Caminho: "/entrar", Perm: publica, fn: (*Pedido).entrarRoot},
		{Metodo: "POST", Caminho: "/idioma", Perm: publica, fn: (*Pedido).trocarIdioma},
		{Metodo: "POST", Caminho: "/sair", Perm: logada, fn: (*Pedido).sair},
		{Metodo: "GET", Caminho: "/senha", Perm: logada, fn: (*Pedido).telaSenha},
		{Metodo: "POST", Caminho: "/senha", Perm: logada, fn: (*Pedido).trocarSenha},
		{Metodo: "GET", Caminho: "/{$}", Perm: logada, fn: (*Pedido).inicio},
		{Metodo: "GET", Caminho: "/gestao", Perm: logada, fn: (*Pedido).telaGestao},
		{Metodo: "GET", Caminho: "/gestao/emergencia", Perm: "acesso.gerir", fn: (*Pedido).telaEmergencia},
		{Metodo: "POST", Caminho: "/gestao/emergencia/redefinir", Perm: "acesso.gerir", fn: (*Pedido).redefinirRoot},
		{Metodo: "GET", Caminho: "/sso/entrar", Perm: publica, fn: (*Pedido).ssoEntrar},
		{Metodo: "GET", Caminho: "/sso/retorno", Perm: publica, fn: (*Pedido).ssoRetorno},
		{Metodo: "GET", Caminho: "/gestao/sso", Perm: "acesso.gerir", fn: (*Pedido).telaSSO},
		{Metodo: "POST", Caminho: "/gestao/sso", Perm: "acesso.gerir", fn: (*Pedido).salvarSSO},
		{Metodo: "POST", Caminho: "/gestao/sso/testar", Perm: "acesso.gerir", fn: (*Pedido).testarSSO},
		{Metodo: "POST", Caminho: "/gestao/sso/ativar", Perm: "acesso.gerir", fn: (*Pedido).ativarSSO},
		{Metodo: "GET", Caminho: "/gestao/perfis", Perm: "acesso.gerir", fn: (*Pedido).telaPerfis},
		// Pessoas
		{Metodo: "GET", Caminho: "/pessoas", Perm: "pessoas.gerir", fn: (*Pedido).telaPessoas},
		{Metodo: "GET", Caminho: "/pessoas/{id}", Perm: "pessoas.gerir", fn: (*Pedido).telaPessoa},
		{Metodo: "POST", Caminho: "/pessoas/{id}", Perm: "pessoas.gerir", fn: (*Pedido).salvarPessoa},
		{Metodo: "POST", Caminho: "/pessoas/{id}/ausencias", Perm: "pessoas.gerir", fn: (*Pedido).criarAusencia},
		{Metodo: "POST", Caminho: "/pessoas/{id}/ausencias/{ausencia}/excluir", Perm: "pessoas.gerir", fn: (*Pedido).excluirAusencia},
		{Metodo: "POST", Caminho: "/sincronizar", Perm: "pessoas.gerir", fn: (*Pedido).sincronizarAgora},
		{Metodo: "GET", Caminho: "/areas", Perm: "pessoas.gerir", fn: (*Pedido).telaAreas},
		{Metodo: "GET", Caminho: "/areas/nova", Perm: "pessoas.gerir", fn: (*Pedido).telaAreaNova},
		{Metodo: "GET", Caminho: "/areas/{id}", Perm: "pessoas.gerir", fn: (*Pedido).telaArea},
		{Metodo: "POST", Caminho: "/areas", Perm: "pessoas.gerir", fn: (*Pedido).salvarArea},
		// Sistema
		{Metodo: "GET", Caminho: "/auditoria", Perm: "auditoria.ver", fn: (*Pedido).telaAuditoria},
	}
}
