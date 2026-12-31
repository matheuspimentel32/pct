# Plano: limite de tentativas na troca de senha

Origem: releitura do código de acesso em 2026-12-31 (`checklist-g5.md`, Revisão humana). Toca em autenticação, zona proibida. **Situação: Gate 1 aprovado pelo dono em 2026-12-31, com o pedido de deixar os números configuráveis no painel e com ordem de atualizar o Git em seguida. Partes 1 e 2 entregues. Gates 3 e 4 aprovados em 2026-12-31.**

## Problema

`POST /senha` conferia a senha atual sem limite. Quem pegasse uma sessão aberta podia tentar adivinhá-la sem parar.

## Parte 1: o limite (entregue)

- 10 erros na senha atual, por conta, bloqueiam a troca por 15 minutos. Vale para a root e para os usuários locais; quem entra pela Microsoft não tem senha no PCT.
- A contagem soma todas as sessões da conta. A conta fica travada durante a conferência, para envios simultâneos não passarem do limite.
- Bloqueada, nem a senha certa troca, para a resposta não revelar que ela acertou. O login não é afetado.
- A contagem pertence à senha em vigor: se a administração gerar outra, recomeça do zero.
- Auditoria: `senha.trocar` com resultado `falha` (senha incorreta) ou `negado` (limite de tentativas). O que foi digitado não é gravado.

Arquivos: `internal/web/acesso.go`, `acesso_test.go`, `textos/pt-BR.json` e `textos/en-US.json`. Sem migração.

## Parte 2: configurável no painel (entregue)

- Configurações > "Sessão e senha", quadro "Limite na troca de senha": de 3 a 50 erros (padrão 10) e de 5 a 1.440 minutos (padrão 15).
- Só altera quem tem `acesso.gerir`. Vale na hora para todos. Auditoria: `senha.limite`, com o valor antigo e o novo.
- O teto de 1.440 minutos é o tempo que as falhas ficam guardadas (24 horas).
- Os limites do login e do segundo fator não mudam.

O plano do Gate 1 dizia "sem migração", porque ainda não previa a configuração. Migração 019, ida:

```sql
ALTER TABLE configuracao
  ADD senha_erros int NOT NULL DEFAULT 10 CHECK (senha_erros BETWEEN 3 AND 50),
  ADD senha_minutos int NOT NULL DEFAULT 15 CHECK (senha_minutos BETWEEN 5 AND 1440);
```

Volta: `ALTER TABLE configuracao DROP senha_erros, DROP senha_minutos;`

Rollback: `pct migrar 18` e o binário anterior. Perde só os números escolhidos; o limite volta a 10 erros e 15 minutos.

Risco: muitos erros com poucos minutos enfraquecem a proteção; muitos minutos podem deixar alguém até um dia sem trocar a senha.

## Fora do escopo

A senha provisória da root continua sem vencer, por decisão do dono em 2026-12-31.

## Visto pela IA: parte 1 (2026-12-31)

- `scripts/verificar.sh`: 140 testes, sem falha nem teste pulado; lint, vulnerabilidades e segredos sem achado.
- `TestLimiteNaTrocaDeSenha` falha sem o limite e falha sem a trava da conta (16 envios simultâneos conferidos, em vez de 10).
- `scripts/ataque-web.py --banco-fora`: 1.199 ataques com SSO e 1.479 sem SSO, nenhum passou.

## Visto pela IA: parte 2 (2026-12-31)

- `scripts/verificar.sh`: 141 testes, sem falha nem teste pulado. Ida, volta e ida da 019 com esquema idêntico.
- `TestLimiteDaTrocaConfiguravel` falha se os erros ou os minutos configurados forem ignorados.
- 019 aplicada sobre os dados da demonstração, em cópia: 40 tabelas comparadas, iguais.
- Telas `/gestao/sessao` e `/gestao`: 7 tamanhos e 2 idiomas, sem problema.
- `scripts/ataque-web.py --banco-fora`: 1.485 ataques sem SSO, nenhum passou. Com SSO, a primeira rodada acusou 1 de 1.203: a planilha-bomba foi recusada, mas em 12,6 s, e o teste aceita até 10 s. Havia várias suítes rodando juntas. Repetida sozinha: nenhum passou. Causa provável: a carga.

## Não verificado

- O bloqueio e o quadro novo vistos por uma pessoa no navegador.
