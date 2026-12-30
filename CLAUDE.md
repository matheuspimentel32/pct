# pct

Governança: seguir docs/governance/baseline.md, em toda sessão. Comece pela seção "Estado atual" de docs/governance/gate-log.md e diga em que gate estamos.
Especificação: docs/spec.md (se não existir, pergunte o que construir antes de qualquer outra coisa e salve a resposta lá).

## Stack
- Linguagem e runtime: Go 1.26.12 (fixado em go.mod), HTML no servidor, JavaScript mínimo
- Banco: PostgreSQL (único banco permitido). TLS na conexão. Produção prevista: PostgreSQL da AWS (docs/aws.md)
- Dependências: o mínimo. Biblioteca nova só após Gate 2 (docs/governance/dependency-register.md)

## Comandos
- tudo antes do commit (build, testes com banco, lint, vulnerabilidades): `scripts/verificar.sh`
- ver funcionando: `scripts/local.sh` e abrir http://localhost:8090
- integração: `scripts/governanca/pg-temp.sh` (banco temporário). SKIP não conta como teste rodado
- telas: `scripts/governanca/medir-telas.py`

## Convenções
- Funções pequenas e simples; clareza antes de abstração
- Todo código novo tem teste (roteiro: docs/governance/testes.md)
- Entrada externa e saída de IA são não confiáveis: validar. SQL sempre parametrizado
- Logs: autenticação, mudança de permissão e acesso a dados relevantes, com data, ator e resultado. Nunca segredos nem dados pessoais

## Acesso
- SSO com RBAC: usuário em grupo, grupo com papel, papel com permissões. Nada direto ao usuário
- Exceção do dono: sem SSO ativo, usuários locais com senha e segundo fator obrigatório; a root, só senha. Ativar o SSO desativa todos (docs/governance/plans/usuarios-locais.md e segundo-fator.md)
- Conta break glass local, fora do SSO. No teste individual, a root local cumpre o papel

## Interface web (baseline 7.1, em toda tela)
- Botão no canto superior direito: Português (Brasil) e English (US), com bandeira em SVG. Textos só nos dois dicionários
- Favicon SVG original. Responsivo do celular à TV, sem rolagem horizontal

## Zonas proibidas (propor plano e pedir aprovação antes de tocar)
A pré-aprovação de G1 a G4 valeu só para a primeira entrega e terminou no merge do pull request 1.
- Autenticação, autorização e permissões
- Migrações de schema (SQL de ida, de volta e rollback: Gate 3)
- .env, segredos e credenciais

## Regras de trabalho
- Somente dados sintéticos. Nunca dados reais ou da empresa
- Uma funcionalidade por sessão. Plano antes de código (Gate 1), com suposições listadas
- Gate 4: diff resumido, riscos, e o que foi visto pela IA, confirmado por mim e não verificado. Depois, um commit por funcionalidade. Push só na `desenvolvimento`; a `main` só muda por pull request
- Em caso de dúvida: duas opções com recomendação. Após três tentativas sem sucesso: parar e resumir o estado
- Ler só este arquivo, o estado atual e o plano. Ao fechar: atualizar o gate-log e sugerir /clear com o prompt da próxima sessão

## Compact instructions
Ao compactar, preservar: decisões de gate, arquivos alterados, testes e próximo passo.
