# Registro de dependências: pct

Cada linha é uma aprovação do Gate 2. Nenhuma biblioteca é instalada antes de ter linha aqui.

| Data | Pacote e versão | Para que serve | Biblioteca padrão descartada porque | Mantenedor e última versão | Licença | Vulnerabilidades conhecidas conferidas | Pacote existe no registro oficial (sim/não) | Aprovado por |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| 2026-12-27 | `github.com/jackc/pgx/v5` v5.13.0 | Acesso ao PostgreSQL | A biblioteca padrão não traz driver | jackc, 5.14.1 em 2026-12-26 | MIT | Sim, OSV: as conhecidas foram corrigidas até a 5.9.2 | sim, proxy.golang.org | matheuspimentel32 (por delegação na resposta 3) |
| 2026-12-27 | `github.com/coreos/go-oidc/v3` v3.22.0 | Validar o login do Entra ID | Daria para escrever, mas é código sensível sem revisão de outra pessoa | CoreOS, 3.22.0 em 2026-12-03 | Apache-2.0 | Sim, OSV: nenhuma | sim | idem |
| 2026-12-27 | `golang.org/x/oauth2` v0.38.0 | Troca de código e tokens do Entra ID | Mesma razão | Equipe do Go, 0.38.0 em 2026-11-06 | BSD-3 | Sim, OSV: corrigidas na 0.27.0 | sim | idem |
| 2026-12-27 | `github.com/go-jose/go-jose/v4` v4.1.9 (indireta) | Usada pelo go-oidc | — | go-jose, 4.1.9 em 2026-11-05 | Apache-2.0 | Sim, OSV: corrigidas até a 4.1.6 | sim | idem |
| 2026-12-27 | `pgpassfile`, `pgservicefile`, `puddle/v2`, `x/sync`, `x/text` (indiretas) | Usadas pelo pgx | — | jackc e equipe do Go | MIT e BSD-3 | `govulncheck` | sim | idem |
| 2026-12-27 | `golang.org/x/vuln` v1.10.0 e `honnef.co/go/tools` v0.8.2 (ferramentas) | `govulncheck` e `staticcheck`. Não entram no programa | — | Equipe do Go e Dominik Honnef | BSD-3 e MIT | Sim | sim | idem |
| 2026-12-30 | ClamAV 1.5.5: `clamav-daemon` e `clamav-freshclam` (serviço, não entra no `go.mod`) | Verificar todo arquivo enviado | Não há antivírus na biblioteca padrão. O protocolo do `clamd` é falado com código próprio | Cisco Talos, pacote do Ubuntu 26.04 | GPL-2.0 | Atualizações de segurança pelo Ubuntu | sim, repositório do Ubuntu | matheuspimentel32 |
| 2026-12-30 | `actions/checkout` v7.0.1 e `actions/setup-go` v7.0.0 (CI, não entram no programa), fixadas por hash | Baixar o código e instalar o Go de `go.mod` no runner | Não se aplica | GitHub; 7.0.1 em 2026-07-20 e 7.0.0 em 2026-07-16 | MIT | Sim, avisos do GitHub: nenhum | sim, github.com/actions | matheuspimentel32 |
| 2026-12-30 | `gitleaks` 8.16.0 (ferramenta, não entra no programa) | Procurar segredos no commit e no histórico. Já era usado, sem registro | Não há equivalente | gitleaks, pacote do Ubuntu 26.04; 8.30.1 no projeto de origem | MIT | Não conferidas à parte; atualizações pelo Ubuntu | sim, repositório do Ubuntu | matheuspimentel32 |

Notas:

- Versão fixada no arquivo de lock. Hash verificado quando a ferramenta permitir.
- Pacote sugerido pela IA: confirmar que existe e que o nome não é uma variação enganosa de outro.
- Remover do registro e do projeto as bibliotecas que deixarem de ser usadas.
- Estratégia: só entra versão publicada há pelo menos 14 dias e sem falha conhecida. Por isso `pgx` ficou na 5.13.0: a 5.14.0 e a 5.14.1 saíram em 25 e 26/12/2026.
- Senha da conta root usa PBKDF2 da biblioteca padrão (`crypto/pbkdf2`), sem `x/crypto`.
