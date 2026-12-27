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
		{Metodo: "GET", Caminho: "/auditoria", Perm: "auditoria.ver", fn: (*Pedido).telaAuditoria},
	}
}
