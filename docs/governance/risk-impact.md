# Ficha de risco e impacto: pct

Data: 2026-12-27 · Dono: matheuspimentel32 · Gate: G0

As suposições estão numeradas em `docs/spec.md`.

## 1. Finalidade
- **O que faz e para quem:** Programa de Conscientização e Treinamento em segurança, para colaboradores, visualizadores e administradores.
- **Fora do escopo:** uso com dados reais, hospedagem na AWS, tenant real do Entra ID e aplicativo de celular.

## 2. Dados
- **Tipos:** nome, e-mail, departamento, admissão, localização e gestor (só na campanha de phishing), conclusões, respostas de questionário, resultado de phishing, reportes com texto livre e anexo, pontos, auditoria com IP e navegador.
- **Só dados sintéticos?** Sim. 19 pessoas fictícias, com e-mail `@exemplo.test`.
- **Mais sensíveis em uso real:** resultado de phishing e texto dos reportes, porque podem expor ou constranger pessoas.

## 3. Uso de IA
- **Construção:** Claude Code, modelo Opus 5.6.
- **O sistema chama IA em execução?** Não.
- **O agente executa comandos?** Sim. OWASP Agêntico aplicado em `owasp-checklist.md`.

## 3.1 Interface
- **Web?** Sim. Português e inglês, favicon próprio e layout responsivo (baseline 7.1).
- **Como o dono vai testar:** navegador deste computador, `http://localhost:8090`.

## 4. Quem é afetado
- **Papéis:** Colaborador, Visualizador, Administrador de Conteúdo, Administrador e root (conta local).
- **Quem pode ser prejudicado:** quem clicou em phishing simulado, quem reportou algo delicado, quem perde pontos por erro.
- **Quem decide:** um administrador, nunca sobre si mesmo. Com um administrador só, quem decide sobre ele é a root.

## 5. Riscos principais
| Risco | Origem | Probabilidade | Impacto | Controle previsto |
| --- | --- | --- | --- | --- |
| Colaborador vê dado de outra pessoa | OWASP A01 | Média | Alto | Regra no servidor, "sem acesso" igual a "não existe", teste de todas as rotas |
| Resultado de phishing vaza pelo ranking | Privacidade | Média | Alto | O servidor envia só dez posições e a própria a quem não tem a permissão do ranking completo; a opção que liberava para todos saiu |
| Administrador se favorece | Fraude | Média | Médio | Bloqueio no servidor e no banco |
| Quem tem acesso ao servidor redefine a senha da root (`pct root`) e decide sobre si mesmo por ela. Pela tela não é possível (corrigido em 2026-12-31) | Fraude | Baixa | Médio | Aceito pelo dono; redefinição, entrada e decisões na auditoria; alerta no G5 |
| Senha da root vaza e dá acesso total | OWASP A07 | Baixa | Alto | Limite de tentativas, sessão que expira (30 min parada, configurável), auditoria. Sem segundo fator, aceito pelo dono em 2026-12-30; cofre e alerta de uso no G5 |
| Alguém chega antes do dono e define a senha da root | Senha inicial conhecida | Baixa | Alto | Aceito pelo dono; primeiro acesso com o endereço fechado; sem dados antes disso |
| Senha de usuário local vaza ou é adivinhada (empresa sem SSO) | OWASP A07 | Média | Médio | Senha de 14 caracteres, provisória de 7 dias, limite de tentativas, segundo fator obrigatório, auditoria |
| Site falso pede senha e código do usuário local e usa na hora | OWASP A07 | Baixa | Médio | Código vale uma vez e por pouco tempo; auditoria. Passkey ou SSO resolvem |
| Administrador redefine a senha e o segundo fator de outra pessoa e age no lugar dela | Fraude | Baixa | Médio | Dois registros na auditoria e no SIEM; o acesso da pessoa para de funcionar; alerta no G5 |
| Ativar o SSO com e-mails diferentes separa a pessoa do histórico | Integridade | Média | Médio | Aviso na tela e confirmação; conferir os e-mails antes |
| SIEM recebe dado pessoal | Privacidade | Média | Médio | Só o necessário (e-mail, IP, ação); sem segredos nem texto livre; TLS conferido |
| Login mal configurado deixa todos de fora | Operação | Média | Alto | Rascunho, teste e ativação; conta root |
| Arquivo malicioso enviado | OWASP A05 | Média | Alto | ClamAV antes de guardar, sem exceção; tipo real conferido, tamanho, download como anexo, CSP |
| Antivírus fora do ar para os envios | Operação | Média | Médio | Recusa com mensagem clara, alerta na tela inicial e no SIEM. O resto do sistema segue funcionando |
| Pontos duplicados | Integridade | Média | Médio | Índices únicos e lançamentos imutáveis |
| Pacote comprometido | OWASP A03 | Baixa | Alto | Três diretas, 14 dias de espera, `go.sum`, `govulncheck` |
| IA altera zona proibida sem revisão humana | Agência excessiva | Média | Alto | Exceção registrada, testes de acesso, revisão no pull request |

## 6. Decisões sobre as lacunas em aberto
| Tema | Decisão | Motivo |
| --- | --- | --- |
| Backup e restauração | Procedimento escrito e ensaiado com dados sintéticos | Resposta 13. Backup real no G5 |
| Gestão de vulnerabilidades | `govulncheck` a cada funcionalidade e antes do G5 | Resposta 13 |
| Ciclo de vida dos dados | Dados do desligado ficam guardados; acesso cortado em até uma hora; pontos guardados; fora do ranking | Resposta 12 e suposição 1. Prazo de retenção a definir com Privacidade no G5 |
| Monitoramento e incidentes | Log estruturado, tela de auditoria, rota de saúde e envio ao SIEM | Resposta 13. Alertas no SIEM real no G5 |

## 7. Risco residual e aprovação
- **Risco residual aceito:** código de acesso sem revisão de outra pessoa e login real não testado, até o G5.
- **Aprovado por (G0):** matheuspimentel32 em 2026-12-27, pelas respostas às perguntas.
