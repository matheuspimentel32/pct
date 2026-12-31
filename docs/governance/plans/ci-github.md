# Plano: verificação em CI no GitHub

Origem: `checklist-g5.md`, Processo. **Situação: Gates 1 e 2 aprovados pelo dono em 2026-12-30 e Gate 4 em 2026-12-31. Fechado.** Não toca em zona proibida: sem migração (não há Gate 3), sem mudança de acesso e sem segredo.

## Desenho

`.github/workflows/verificar.yml` prepara o ambiente e chama `scripts/verificar.sh`, sem mudar o script, a cada push e pull request.

- **Segurança:** o token do job só lê, nenhum segredo é usado e as actions ficam fixadas por hash.
- **PostgreSQL:** a imagem Ubuntu 26.04 já traz o 18.7.
- **ClamAV:** `clamav.sh` baixa o programa; o `apt` instala só as bibliotecas (`libclamav12`).

## Arquivos

| Arquivo | Mudança |
| --- | --- |
| `.github/workflows/verificar.yml` | Novo |
| `dependency-register.md` | `actions/checkout`, `actions/setup-go` e `gitleaks` |
| `README.md`, `gate-log.md`, `checklist-g5.md` | CI, decisões e estado. O item do checklist só é marcado após execução verde no GitHub |

## Suposições

1. Push em qualquer ramo dispara, inclusive o merge na `main`.
2. Com pull request aberto, cada push gera duas execuções: uma do ramo e outra do resultado do merge.
3. Pull request com conflito não roda até o conflito ser resolvido (regra do GitHub).
4. A cota gratuita, de US$ 12 por mês, dá cerca de 2.000 minutos. Estimativa: 5 a 8 minutos por execução. Sem forma de pagamento cadastrada, o CI para quando a cota acaba.
5. `ataque-web.py`, medição de telas, deploy e execução agendada ficam fora.

## Depende do dono

- Token do GitHub deste computador: **Actions: leitura**, para acompanhar as execuções (hoje responde 403), e provavelmente **Workflows: escrita**, para enviar o arquivo.
- `main` sem proteção: repositório privado em conta gratuita não aceita regras de proteção. O CI mostra a falha, mas não impede o merge. O item do checklist continua aberto.

## Como verificar

- Clone limpo, 2 CPUs e sem o cache de ferramentas, para simular o runner.
- Teste quebrado de propósito no clone: o script precisa terminar com erro.
- Depois do Gate 4: execução do push na `desenvolvimento`. A de pull request só quando o dono autorizar abrir um.

## Risco e volta

Risco baixo: não toca no programa, no banco nem no acesso. A volta é apagar o arquivo do workflow.

## Visto pela IA (2026-12-30)

- Clone limpo, antes da mudança: 139 testes passaram em 4 min 19 s; lint, vulnerabilidades e segredos sem achado.
- Com o teste quebrado: `FALHA teste-regras` e saída 1.

## Primeira execução no GitHub (2026-12-31)

- Commit f9e0ba3: **falhou**. PostgreSQL, ClamAV e o resto da verificação funcionaram no runner; só `TestTrilhaVerificar` caiu.
- Causa: o teste gravava `2026-12-01` sem fuso. O banco do runner usa UTC, e a tela, que mostra sempre o horário de Brasília, exibiu 30/11 às 21:00. O erro era do teste, não do PCT.
- Correção: o teste grava a hora com o fuso. Reproduzido com o banco em UTC (falha antes, passa depois) e conferido em Brasília; `TZ=UTC scripts/verificar.sh` passou com 139 testes.

- Commit fe19b66: **passou**, 139 testes em 3 min 15 s.

## Não verificado

- O disparo por pull request.
