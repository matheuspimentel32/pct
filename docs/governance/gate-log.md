# Registro de gates: pct

## Estado atual

Reescrever ao fechar cada funcionalidade. A sessão nova lê esta seção e o plano da funcionalidade; as tabelas abaixo são histórico.

- **Gate:** G0 aprovado; G1 a G4 pré-aprovados pelo dono para esta entrega
- **Pronto:** funcionalidades 1 a 12. A segunda rodada (8 a 12) aplica o feedback do dono. Pull request 1 a revisar pelo dono
- **Aberto com o dono:** revisão do pull request e das suposições de `spec.md` (1, 2, 11, 30 e 34 já respondidas; 40 a 50 são da segunda rodada)
- **Próximo passo:** o dono testa de novo, revisa o pull request e `checklist-g5.md`. Depois do merge, a pré-aprovação dos Gates 1 a 4 termina
- **Ambiente:** ramo `desenvolvimento`, Go 1.26.12 fixado em `go.mod`; verificação completa em `scripts/verificar.sh`

## Decisões

Uma linha curta por decisão (até uns 300 caracteres; o detalhe fica no plano). A aprovação é sempre do dono do projeto, nunca do assistente de IA. Exceções ao baseline também entram aqui, com motivo e prazo. Decisão tomada por delegação entra como "por delegação, a confirmar" (baseline 5.1). Em G4, a evidência separa visto pela IA, confirmado pelo dono e não verificado.

| Data | Gate | Escopo (funcionalidade, pacote, migração) | Decisão (aprovado, ajustar, recusado, exceção, por delegação) | Evidência (arquivo, commit, plano) | Aprovado por |
| --- | --- | --- | --- | --- | --- |
| 2026-12-27 | G0 | Projeto pct | Aprovado | `spec.md`, `risk-impact.md` | matheuspimentel32 |
| 2026-12-27 | G1 a G4 | Todo o escopo da spec, com autenticação, permissões, migrações e dependências | **Exceção ao baseline 5 e 6**: aprovação prévia, sem revisão de cada diff. Motivo: trabalho independente até o fim. Prazo: até a revisão do pull request | Pedido e respostas de 2026-12-27 | matheuspimentel32 |
| 2026-12-27 | — | Push sem confirmação na `desenvolvimento` | Exceção: `ask` de `git push` retirado; `main` e push forçado bloqueados | `.claude/settings.json`, `scripts/git-hooks/pre-push` | matheuspimentel32 |
| 2026-12-27 | G2 | Go 1.26.12, pgx, go-oidc, oauth2 | Por delegação, a confirmar | `dependency-register.md` | matheuspimentel32 (respostas 2 e 3) |
| 2026-12-27 | G1, G3 | Root com todas as permissões, migração 006 | **Exceção ao baseline (menor privilégio) e à resposta 6**: "O root pode fazer absolutamente tudo". Risco: conta só com senha, e um administrador pode redefinir essa senha e decidir sobre si mesmo por ela | `spec.md`, suposição 2 | matheuspimentel32 |
| 2026-12-27 | G1 | Sincronização de hora em hora; pontos do desligado guardados; administrador decide reporte que registrou por outra pessoa | Aprovado | `spec.md`, suposições 1, 30 e 34 | matheuspimentel32 |
| 2026-12-27 | G1 a G4 | Segunda rodada: funcionalidades 8 a 12 | **Exceção ao baseline 5 e 6**, como na primeira: aprovação prévia, mesma branch e mesmo pull request. Prazo: até o merge | `spec.md`, `plans/rodada-2.md` | matheuspimentel32 ("a opção A") |
| 2026-12-27 | G1 | Senha inicial `root`/`root` em toda instalação, com troca obrigatória | **Exceção ao baseline (senha padrão)**. Motivo do dono: antes do primeiro acesso não há dados. Risco: quem alcançar o endereço antes dele define a senha | `plans/rodada-2.md`, `aws.md` | matheuspimentel32 |

## Funcionalidades fechadas

| Data | Funcionalidade | Pronto | Decisões | Pendências |
| --- | --- | --- | --- | --- |
| 2026-12-27 | 1. Base | Banco com TLS e migração 001 (ida, volta e ida de novo conferidas pelo schema), idiomas, layout, conta root, sessão, CSRF, auditoria, `/saude`. Visto pela IA: 16 testes, staticcheck, govulncheck e gitleaks sem achado; com CSRF ou permissão desligados, os testes falham | D1 a D7, D9 | Telas ainda não medidas (funcionalidade 6) |
| 2026-12-27 | 2. Login Entra, perfis, sincronização, pessoas e departamentos | Migração 002; OIDC com PKCE, state e nonce; segredo cifrado; rascunho, teste e ativação; sincronização que recusa sumiço em massa. Visto pela IA: 21 testes, com 12 ataques ao login (state, nonce, assinatura, emissor, locatário, código repetido), lint e vulnerabilidades sem achado | D2, D3, D5, D7; suposições 14 a 17 | **Não verificado:** Entra ID real; só o simulador |
| 2026-12-27 | 3. Treinamentos | Migração 003; catálogo, categorias, vídeo e PDF reconhecidos pelo conteúdo, declaração, questionário corrigido no servidor, presença, Teams, notas, relatórios e CSV. Visto pela IA: 37 testes, fuzzing dos leitores de MP4 e CSV, 5 travas desligadas uma a uma e pegas pelos testes, lint e vulnerabilidades sem achado | Suposições 18 a 23 | **Não verificado:** vídeo real no navegador e relatório real do Teams |
| 2026-12-27 | 4. Security Champions | Migração 004; regras, tipos, reportes com anexo, campanhas, contestações, ranking e encerramento de semestre; pontos imutáveis com estorno. Visto pela IA: 45 testes, com validações e encerramento simultâneos, 7 travas desligadas e pegas pelos testes, lint e vulnerabilidades sem achado | Suposições 24 a 31 | Telas ainda não medidas (funcionalidade 6) |
| 2026-12-27 | 5. Avisos e identidade visual | Migração 005; e-mail pelo Graph em horário comercial, com fila e nova tentativa; sincronização diária; limpeza; logo regravado em PNG. Visto pela IA: 49 testes, envio por quatro instâncias ao mesmo tempo sem repetir, 10 travas desligadas (8 pegas; 2 eram redundantes com outra trava), lint e vulnerabilidades sem achado | Suposições 32 a 36 | **Não verificado:** envio por uma caixa real do Microsoft 365 |
| 2026-12-27 | 6. Demonstração, ataque web, telas e documentos | `scripts/local.sh` com PostgreSQL próprio, simulador e dados fictícios; backup restaurado e comparado. Visto pela IA: 51 testes; todas as telas abertas em 4 perfis e 2 idiomas; 7 tamanhos sem rolagem nem alvo pequeno; 726 ataques barrados; login, vídeo e PDF conferidos no Chrome | Suposições 37 e 38 | **Não verificado:** celular e TV reais, Microsoft real, AWS. **Confirmado pelo dono:** nada ainda |
| 2026-12-27 | 7. Respostas às suposições | Migração 006 (só dados, com volta); sincronização de hora em hora; root com todas as permissões; quem sai do Entra perde o acesso e o ranking, e os pontos ficam. Visto pela IA: 54 testes, 10 travas desligadas e pegas pelos testes, 726 ataques barrados, 11 telas da root medidas em 7 tamanhos e 2 idiomas | Suposições 1, 2, 30, 34 e 39 | **Não verificado:** Entra ID real. **Confirmado pelo dono:** as regras, não o funcionamento |
| 2026-12-27 | 8. Acesso, auditoria e SIEM | Migração 007; login com usuário e senha e botão da Microsoft; regra de senha; sessão configurável; auditoria com quem, IP, antes e depois; envio em LEEF, CEF e JSON, por syslog com TLS ou HTTPS. Visto pela IA: testes com SIEM fictício fora do ar, quatro instâncias juntas, troca de destino e segredos fora do registro | Suposições 11 e 40 a 42 | **Não verificado:** QRadar, Sentinel, Splunk e Google reais |
| 2026-12-27 | 9. Telas e textos | Migração 008; início com listas que abrem, menu sempre marcado, largura dos textos, favicon na raiz, categoria excluída com "confirmar", férias e licenças removidas | Suposição 44 | — |
| 2026-12-27 | 10. Treinamentos | Sugestões na busca, coluna Obrigatoriedade, relatório por ano, material em toda a demonstração, alternativas com código cifrado e em ordem variável | Suposição 43 | **Não verificado:** relatório real do Teams |
| 2026-12-27 | 11. Security Champions | Migrações 009 e 010, ensaiadas com dados; ações e pontos numa tela, planilha de phishing em Excel e CSV, ciclos livres com encerramento automático. Visto pela IA: modelo aberto e salvo no Excel e importado de volta | Suposições 45 a 50 | **Não verificado:** planilha exportada por uma ferramenta real de phishing |
| 2026-12-27 | 12. Fechamento da segunda rodada | Visto pela IA: 68 testes; 859 ataques numa cópia, nenhum passou; 26 travas desligadas, 25 pegas pelos testes e 1 redundante com o banco; mais de 60 telas em 7 tamanhos e 2 idiomas sem rolagem nem alvo pequeno; lint, vulnerabilidades e segredos sem achado | — | **Não verificado:** SIEM, Entra e Teams reais; celular e TV. **Confirmado pelo dono:** nada ainda desta rodada |
