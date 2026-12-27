# Plano geral do pct (G1)

Data: 2026-12-27. Pré-aprovado pelo dono. Suposições em `docs/spec.md`.

## Desenho

- Um programa em Go (`cmd/pct`), páginas montadas no servidor, sem framework. O JavaScript só ajuda: filtros, listas longas e acompanhamento do vídeo.
- `internal/banco` conexão e migrações · `internal/regras` cálculos puros (prazo, validade, CSV, MP4) · `internal/entra` login e Graph · `internal/web` rotas, telas e SQL · `internal/demo` dados sintéticos.
- `cmd/simulador` imita Entra ID e Graph, só para teste. É outro programa e não vai para produção.
- As rotas ficam numa tabela única, com a permissão de cada uma. O teste de acesso lê essa tabela.

## Decisões

| # | Tema | Escolha |
| --- | --- | --- |
| D1 | Sem permissão | Responde 404, igual a "não existe", e registra na auditoria |
| D2 | Papéis | Grupo do Entra → papel → permissões, em tabelas. Nada direto à pessoa. Lidos do banco a cada página |
| D3 | Sessão | Token aleatório no cookie, só o hash no banco. 8 h no máximo, 1 h parada. Root: 1 h e 15 min |
| D4 | CSRF | Token por sessão, `SameSite=Lax` e checagem de origem da biblioteca padrão |
| D5 | Decisão própria | Recusada no servidor e por gatilho no banco |
| D6 | Pontos e auditoria | O usuário da aplicação só pode inserir e ler, nunca alterar nem apagar |
| D7 | Segredo do SSO | Cifrado no banco (AES-256-GCM), com chave fora dele |
| D8 | Vídeo | O servidor lê a duração do MP4 e só aceita avanço compatível com o tempo decorrido |
| D9 | AWS | SQL sem extensão nem superusuário; TLS `verify-full` obrigatório |

## Funcionalidades, na ordem

| # | Entrega | Migração | Zona proibida |
| --- | --- | --- | --- |
| 1 | Base: banco, idiomas, layout, conta root, sessão, auditoria, saúde | 001 | Autenticação, permissões |
| 2 | Login Entra, perfis, sincronização, colaboradores, departamentos | 002 | Autenticação, permissões, segredos |
| 3 | Treinamentos: catálogo, material, declaração, questionário, presença, relatórios | 003 | Permissões |
| 4 | Security Champions: reportes, pontos, ranking, phishing, contestações, semestres | 004 | Permissões |
| 5 | Avisos por e-mail e identidade visual | 005 | Segredos |
| 6 | Demonstração local, ataque web, medição de telas, restauração, documentos | — | — |

## Volta das migrações

Cada migração tem SQL de ida e de volta, ensaiados em banco temporário com dados. A volta devolve o schema anterior, mas **apaga os dados das tabelas que a ida criou**. Antes de voltar em ambiente real, faça backup.

## Erros e bordas a testar

Duas decisões ao mesmo tempo, formulário em duas abas, papel retirado com sessão aberta, arquivo falso, CSV do Teams em UTF-16, virada de dia, semestre encerrado, dupla conclusão, banco fora do ar.
