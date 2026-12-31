# Checklist de ameaças: pct

Preencher no G0 (o que se aplica) e conferir no G5. Marque "não se aplica" com uma frase de motivo, nunca em branco.

## OWASP Top 10 para aplicações LLM (2025)

Lista conforme conhecimento do autor do baseline. Confira nomes e descrições na página oficial do OWASP GenAI Security Project antes do G5.

| ID | Risco | Se aplica? | Controle no projeto | Conferido no G5 |
| --- | --- | --- | --- | --- |
| LLM01 | Injeção de prompt | Sim, na construção | Conteúdo de arquivos, páginas e do artifact tratado como dado | [ ] |
| LLM02 | Divulgação de informação sensível | Sim, na construção | Só dados sintéticos; `.env` bloqueado; `gitleaks` no commit | [ ] |
| LLM03 | Cadeia de suprimentos | Sim | `dependency-register.md`, `go.sum`, `govulncheck` | [ ] |
| LLM04 | Envenenamento de dados e de modelo | Não | O sistema não usa modelo de IA em execução | [ ] |
| LLM05 | Tratamento inadequado da saída | Sim, na construção | Código gerado passa por testes, lint e revisão no pull request | [ ] |
| LLM06 | Agência excessiva | Sim, na construção | Push só na `desenvolvimento`, sem produção nem credencial real | [ ] |
| LLM07 | Vazamento do prompt de sistema | Não | O sistema não usa modelo de IA em execução | [ ] |
| LLM08 | Fraquezas em vetores e embeddings | Não | O sistema não usa modelo de IA em execução | [ ] |
| LLM09 | Desinformação | Sim, na construção | Evidência separada em visto, confirmado e não verificado | [ ] |
| LLM10 | Consumo ilimitado | Sim, na construção | Sessão única, sem tarefas agendadas; subagente só para ler páginas públicas | [ ] |

Nomes conferidos em https://genai.owasp.org/llm-top-10/ em 2026-12-31. Existe também a edição 2026 (https://genai.owasp.org/top-10-for-llm-applications-2026/), que a página não diz se é a versão final. Os controles acima valem para ela:

| Edição 2026 | Edição 2025 |
| --- | --- |
| LLM01 Prompt Injection | LLM01 |
| LLM02 Sensitive Information Disclosure | LLM02 |
| LLM03 Excessive Agency | LLM06 |
| LLM04 Supply Chain | LLM03 |
| LLM05 Data and Model Poisoning | LLM04 |
| LLM06 Unbounded Consumption | LLM10 |
| LLM07 Misinformation | LLM09 |
| LLM08 Hidden Context Exposure | Sem equivalente exato; o mais próximo é LLM07. Não se aplica: o sistema não usa modelo de IA em execução |
| LLM09 Vector and Embedding Weaknesses | LLM08 |
| LLM10 Improper Output Handling | LLM05 |

## OWASP Top 10 para aplicações agênticas (2026)

Aplicar quando o assistente ou o próprio sistema executa comandos, edita arquivos ou chama ferramentas. Nomes copiados de https://genai.owasp.org/top-10-for-agentic-applications-2026/ em 2026-12-20 e conferidos de novo em 2026-12-31, sem mudança.

| ID | Risco | Se aplica? | Controle no projeto | Conferido no G5 |
| --- | --- | --- | --- | --- |
| ASI01 | Agent Goal Hijack | Sim | Objetivo fixado em `spec.md`; texto de terceiros não vira instrução | [ ] |
| ASI02 | Tool Misuse and Exploitation | Sim | Permissões do projeto e hooks de git | [ ] |
| ASI03 | Identity and Privilege Abuse | Sim | Sem credencial de produção; token do GitHub só do dono | [ ] |
| ASI04 | Agentic Supply Chain Vulnerabilities | Sim | Dependências com 14 dias de espera e hash | [ ] |
| ASI05 | Unexpected Code Execution (RCE) | Sim | Código roda só neste computador, com dados sintéticos | [ ] |
| ASI06 | Memory & Context Poisoning | Sim | Estado em arquivo versionado e revisável | [ ] |
| ASI07 | Insecure Inter-Agent Communication | Sim, pouco | Subagente só lê páginas públicas; a resposta é tratada como dado | [ ] |
| ASI08 | Cascading Failures | Não | Um único agente | [ ] |
| ASI09 | Human-Agent Trust Exploitation | Sim | Pull request sem merge; pendências explícitas | [ ] |
| ASI10 | Rogue Agents | Não | Sem agente em segundo plano | [ ] |

## OWASP Top 10 web (2025)

Se houver interface web ou API, o teste e o resultado ficam em `owasp-web.md`.

## Checklist de governança do OWASP (v1.1)

Consulte https://genai.owasp.org/initiatives/llm-applications-cybersecurity-and-governance-checklist/ no G5 e registre aqui o que foi coberto.
