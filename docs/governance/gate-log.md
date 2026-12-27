# Registro de gates: pct

## Estado atual

Reescrever ao fechar cada funcionalidade. A sessão nova lê esta seção e o plano da funcionalidade; as tabelas abaixo são histórico.

- **Gate:** G0 aprovado; G1 a G4 pré-aprovados pelo dono para esta entrega
- **Pronto:** especificação, ficha de risco e plano geral
- **Aberto com o dono:** nada que impeça o trabalho
- **Próximo passo:** funcionalidade 1 de `plans/plano-geral.md`
- **Ambiente:** ramo `desenvolvimento`, Go 1.26.12 fixado em `go.mod`

## Decisões

Uma linha curta por decisão (até uns 300 caracteres; o detalhe fica no plano). A aprovação é sempre do dono do projeto, nunca do assistente de IA. Exceções ao baseline também entram aqui, com motivo e prazo. Decisão tomada por delegação entra como "por delegação, a confirmar" (baseline 5.1). Em G4, a evidência separa visto pela IA, confirmado pelo dono e não verificado.

| Data | Gate | Escopo (funcionalidade, pacote, migração) | Decisão (aprovado, ajustar, recusado, exceção, por delegação) | Evidência (arquivo, commit, plano) | Aprovado por |
| --- | --- | --- | --- | --- | --- |
| 2026-12-27 | G0 | Projeto pct | Aprovado | `spec.md`, `risk-impact.md` | matheuspimentel32 |
| 2026-12-27 | G1 a G4 | Todo o escopo da spec, com autenticação, permissões, migrações e dependências | **Exceção ao baseline 5 e 6**: aprovação prévia, sem revisão de cada diff. Motivo: trabalho independente até o fim. Prazo: até a revisão do pull request | Pedido e respostas de 2026-12-27 | matheuspimentel32 |
| 2026-12-27 | — | Push sem confirmação na `desenvolvimento` | Exceção: `ask` de `git push` retirado; `main` e push forçado bloqueados | `.claude/settings.json`, `scripts/git-hooks/pre-push` | matheuspimentel32 |
| 2026-12-27 | G2 | Go 1.26.12, pgx, go-oidc, oauth2 | Por delegação, a confirmar | `dependency-register.md` | matheuspimentel32 (respostas 2 e 3) |

## Funcionalidades fechadas

| Data | Funcionalidade | Pronto | Decisões | Pendências |
| --- | --- | --- | --- | --- |
|  |  |  |  |  |
