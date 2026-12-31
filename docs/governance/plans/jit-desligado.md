# Plano: JIT do PostgreSQL desligado na conexão do PCT

Origem: `checklist-g5.md`, Infraestrutura, e a causa registrada em `validade-da-conclusao.md`. **Situação: Gates 1 (opção 1) e 4 aprovados pelo dono em 2026-12-30. Fechado.** Não toca em zona proibida: sem migração (não há Gate 3), sem mudança de acesso, sem segredo e sem biblioteca nova.

## Problema

O PostgreSQL superestima o custo da consulta da tela Ciclos e a compila (JIT) antes de rodar. Com a CPU ocupada, a compilação passa do limite de 15 segundos e a tela dá erro 500.

## Medição de 2026-12-30

Testes de `internal/web` em banco temporário, PostgreSQL 18.7, dados sintéticos:

| | JIT ligado (hoje) | JIT desligado |
| --- | --- | --- |
| Consulta da tela Ciclos, média de 27 chamadas | 413 ms | 0,1 ms |
| Consultas diferentes do PCT que acionam o JIT | 1 de 723 | 0 |
| Tempo total das consultas do PCT | 16,1 s, dos quais 11,3 s de JIT | 5,8 s |

Com `jit=off` no endereço da conexão, o usuário `pct_app` conseguiu desligá-lo sem permissão extra, e os 104 testes de `internal/web` passaram em bancos novos.

## Opções

1. **No programa, em `banco.Abrir` (recomendada).** Uma linha, ao lado de `statement_timeout`. Vale em qualquer servidor e não depende de alguém lembrar.
2. **No servidor, com `ALTER DATABASE pct SET jit = off`.** Não muda o programa, mas vira mais um passo manual na AWS e em cada banco novo ou restaurado.

## Arquivos

| Arquivo | Mudança |
| --- | --- |
| `internal/banco/banco.go` | `RuntimeParams["jit"] = "off"` em `Abrir` |
| `internal/banco/banco_test.go` | Teste novo: a conexão aberta tem `jit` desligado pelo programa, mesmo com `jit=on` no endereço |
| `checklist-g5.md`, `gate-log.md` | Item marcado, com a evidência, e estado atual |

## Suposições

1. A conexão das migrações continua como está: não passa por `Abrir` nem atende telas.
2. A consulta da tela Ciclos não é reescrita: sem JIT, leva 0,1 ms.
3. Nenhuma consulta do PCT ganha com o JIT no volume testado. Com volume muito maior, um relatório pesado poderia ganhar; seria medido na época.

## Como verificar

- Tirar a linha e ver o teste novo falhar.
- Repetir a prova da CPU disputada na tela `/gestao/ciclos`, antes e depois.
- `scripts/verificar.sh` completo. Sem tela alterada, não há medição de telas.

## Risco e volta

Risco baixo: muda como a consulta é executada, e não o resultado. A volta é retirar a linha; não há dado a desfazer.

## Visto pela IA (2026-12-30)

- Teste novo `TestJITDesligado`: passa com a linha e falha sem ela.
- CPU disputada, com o banco preso a um núcleo e 90 processos nele: sem a linha, `/gestao/ciclos` deu 500 por limite de tempo (57014), depois de 58 s; com ela, 200 em 0,24 s. `/gestao/treinos` deu 200 nos dois casos.
- `scripts/verificar.sh` completo: 139 testes, sem falha nem teste pulado; lint, vulnerabilidades e segredos sem achado.

## Não verificado

- O RDS da AWS. A medição foi no PostgreSQL 18.7 deste computador.
- `scripts/ataque-web.py` não foi repetido: nenhuma rota, permissão ou entrada mudou.
- A demonstração em `localhost:8090` ainda roda a versão anterior.
