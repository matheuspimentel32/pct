# Plano: limite de tentativas na troca de senha

Origem: releitura do código de acesso em 2026-12-31 (`checklist-g5.md`, Revisão humana). Toca em autenticação, zona proibida. **Situação: Gate 1 aprovado pelo dono em 2026-12-31, com o pedido de deixar os números configuráveis no painel e com ordem de atualizar o Git em seguida. Parte 1 entregue. Parte 2 espera o Gate 3.**

## Problema

`POST /senha` conferia a senha atual sem limite. Quem pegasse uma sessão aberta podia tentar adivinhá-la sem parar.

## Parte 1: o limite (entregue)

- 10 erros na senha atual, por conta, bloqueiam a troca por 15 minutos. Vale para a root e para os usuários locais; quem entra pela Microsoft não tem senha no PCT.
- A contagem soma todas as sessões da conta. A conta fica travada durante a conferência, para envios simultâneos não passarem do limite.
- Bloqueada, nem a senha certa troca, para a resposta não revelar que ela acertou. O login não é afetado.
- A contagem pertence à senha em vigor: se a administração gerar outra, recomeça do zero.
- Auditoria: `senha.trocar` com resultado `falha` (senha incorreta) ou `negado` (limite de tentativas). O que foi digitado não é gravado.

Arquivos: `internal/web/acesso.go`, `acesso_test.go`, `textos/pt-BR.json` e `textos/en-US.json`. Sem migração.

## Parte 2: configurável no painel (espera o Gate 3)

Os dois números precisam ficar no banco, o que exige uma migração. O plano aprovado no Gate 1 dizia "sem migração", porque ainda não previa a configuração.

## Fora do escopo

A senha provisória da root continua sem vencer, por decisão do dono em 2026-12-31.

## Visto pela IA (2026-12-31)

- `scripts/verificar.sh`: 140 testes, sem falha nem teste pulado; lint, vulnerabilidades e segredos sem achado.
- `TestLimiteNaTrocaDeSenha` falha sem o limite e falha sem a trava da conta (16 envios simultâneos conferidos, em vez de 10).
- `scripts/ataque-web.py --banco-fora`: 1.199 ataques com SSO e 1.479 sem SSO, nenhum passou.

## Não verificado

- O bloqueio visto por uma pessoa no navegador.
