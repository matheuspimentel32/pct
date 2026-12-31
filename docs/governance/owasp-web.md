# Teste de segurança web, OWASP Top 10 (2025): pct

Fazer ao fechar cada fase e antes do G5, contra o servidor real em ambiente de teste, só com dados sintéticos. Roteiro em `testes.md`, seção 5. Confira a lista em https://owasp.org/Top10/2025/. **Teste feito pela IA não substitui a revisão de outra pessoa.**

Data: 2026-12-27 · Versão testada: demonstração local da funcionalidade 6 · Como: `scripts/ataque-web.py --banco-fora`, com 726 ataques em cerca de 10 segundos, mais os testes em Go citados abaixo

## Falhas encontradas

| # | Risco | Falha | Correção | Teste de regressão |
| --- | --- | --- | --- | --- |
| 1 | A01 | Envio de arquivo para um registro inexistente respondia 404 antes de conferir o CSRF | A conferência passou a vir primeiro | `TestTodasAsRotas` |
| 2 | — | Link da tela do simulador saía com os parâmetros escapados duas vezes, e o login local não funcionava no navegador. Só no simulador, não no PCT | Link montado no servidor | `TestDemonstracao`, que usa o link da tela |
| 3 | A08 | Um script com nome `.bat` ou `.ps1` passava como anexo de texto, e a administração o baixaria com esse nome | A extensão precisa combinar com o conteúdo | `TestReportes` |

Os 726 ataques da primeira versão não passaram. As outras acusações durante o preparo eram erros do próprio script.

## Resultado por risco

| Risco | Testado | Resultado | Falta |
| --- | --- | --- | --- |
| A01 Quebra de controle de acesso | Todas as rotas com quatro perfis; registros alheios por ID; retorno para outro site; caminhos de arquivo | Barrado | Revisão humana da tabela de rotas |
| A02 Configuração insegura | Cabeçalhos, CSP, métodos, host injetado, CORS, portas na rede | Barrado | Conferir de novo atrás do balanceador, com HTTPS |
| A03 Falhas na cadeia de suprimentos | `govulncheck` e `go.sum` a cada funcionalidade | Nenhuma falha conhecida | Rodar a cada mudança em CI |
| A04 Falhas criptográficas | Cookies, TLS obrigatório no banco, segredo do SSO cifrado, senha com PBKDF2 | Conforme | Rotação da `PCT_CHAVE` e criptografia do disco |
| A05 Injeção | 16 textos hostis em 21 filtros, IDs inválidos, texto guardado, fórmula em CSV | Barrado | — |
| A06 Desenho inseguro | Corpo e cabeçalho enormes, vídeo pulado pela API, envios simultâneos | Barrado | — |
| A07 Falhas de autenticação | Sessão após sair, token inventado, sessão fixada, 12 ataques ao retorno do SSO, força bruta | Barrado; limite por origem | Tenant real e MFA |
| A08 Falhas de integridade | CSRF ausente e trocado, outra origem, cinco arquivos falsos, pontos imutáveis | Barrado | — |
| A09 Falhas de registro e alerta | Acesso negado na auditoria; log sem e-mail, senha ou token | Conforme | Alertas no SIEM real |
| A10 Tratamento inadequado de erros | Banco desligado e religado, página inexistente | Sem detalhe interno; volta sozinho | — |

## Repetição em 2026-12-27, funcionalidade 7

Depois de a root ganhar todas as permissões: `scripts/ataque-web.py --banco-fora`, 726 ataques, nenhum passou.

## Repetição em 2026-12-27, funcionalidade 12

`scripts/ataque-web.py --banco-fora`, **859 ataques, nenhum passou**. Agora só roda numa cópia: na primeira rodada, um reporte com `<script>` ficou nos dados que o dono estava usando. O texto aparecia escapado, sem executar, mas não devia estar lá.

- Novos alvos: ações, ciclos, sessão, SIEM, relatório por ano e exclusão de categoria.
- Planilhas maliciosas: zip que se expande demais, milhares de linhas e textos, partes corrompidas e fórmulas. Todas recusadas ou lidas como texto.
- Questionário: a página e a resposta do servidor não dizem qual alternativa é a certa.
- 26 travas desligadas uma a uma: 25 derrubam algum teste. A que impede lançar ação para si mesmo na tela não derruba, porque o banco também recusa.

## Repetição em 2026-12-27, funcionalidade 13

O script agora roda nos dois modos: **882 ataques com login corporativo e 894 sem ele, nenhum passou**.

- Cadastro: perfil da root, e-mail com quebra de linha, vários e-mails, e-mail de outra pessoa, nome com script. Tudo recusado ou escapado.
- Senha provisória: só abre a troca de senha, não fica em cache e não aparece no log nem na auditoria.
- Login: a resposta e o tempo são parecidos para usuário que existe e que não existe; tentar muitos usuários da mesma origem bloqueia a origem.
- Com login corporativo ativo, cadastro, perfis e senha são recusados, e o e-mail não entra com senha.
- 19 travas desligadas uma a uma: 18 derrubam algum teste. A que recusa o perfil da root no cadastro é redundante com a lista fixa de perfis.

## Repetição em 2026-12-28, funcionalidade 14

`scripts/ataque-web.py --banco-fora` nos dois modos: **890 ataques com login corporativo e 1.136 sem ele, nenhum passou**.

- Sessão que só passou pela senha: tentada em todas as rotas; só abre o código ou o cadastro.
- Código: repetido, errado, em envios simultâneos e por força bruta. Tudo recusado.
- Troca de aparelho com senha errada e redefinição sobre si mesmo: recusadas nos testes em Go (`segundo_fator_test.go`).
- 29 travas desligadas uma a uma: 26 derrubam algum teste e 3 são redundantes com outra trava (`plans/segundo-fator.md`).

## Repetição em 2026-12-29, correções do primeiro teste

`scripts/ataque-web.py --banco-fora`, com login corporativo: **890 ataques, nenhum passou**. O modo sem login corporativo não foi repetido, porque o acesso não mudou.

## Repetição em 2026-12-29, exclusão sem registros

`scripts/ataque-web.py --banco-fora` nos dois modos: **904 ataques com login corporativo e 1.158 sem ele, nenhum passou**. As quatro rotas novas entram na conta. Risco novo: o usuário do banco passa a poder apagar treinamentos, questões, prévias e campanhas; conclusões, andamentos, resultados, avisos e pontos continuam sem essa permissão.

## Repetição em 2026-12-30, seis itens

`scripts/ataque-web.py --banco-fora` nos dois modos: **1.174 ataques com login corporativo e 1.448 sem ele, nenhum passou**. O roteiro ganhou os filtros do painel, as telas de fechamento e estes casos:

- **EICAR** em anexo, dentro de planilha e embutido em PDF: bloqueado, sem deixar arquivo no disco.
- **Ciclo:** fechar sem confirmação, sem observação ou fora de hora, e reabrir o que não está fechado: recusado.
- **Trilha, direto no banco com o usuário da aplicação:** UPDATE, DELETE, TRUNCATE, DROP, desligar os gatilhos e trocar de usuário: tudo recusado. A verificação de integridade continua sem divergência.

## Repetição em 2026-12-30, participação e datas do ciclo

`scripts/ataque-web.py --banco-fora` nos dois modos: **1.199 ataques com login corporativo e 1.479 sem ele, nenhum passou**. Casos novos:

- Mudar as datas de um ciclo que não está reaberto, mudar a própria participação, regra ou pessoa inválida e volta para outro site: recusado.
- Ponto para quem não participa, pela tela e direto no banco com o usuário da aplicação: recusado.
- UPDATE, DELETE e TRUNCATE no histórico de datas do ciclo: recusado.

## Repetição em 2026-12-31, versão com a validade guardada e o JIT desligado

`scripts/ataque-web.py --banco-fora` nos dois modos, em cópias novas: **1.199 ataques com login corporativo e 1.479 sem ele, nenhum passou**. `scripts/local.sh ensaio` nas mesmas cópias: 48 tabelas e 31 arquivos restaurados, iguais aos originais. Lista do OWASP conferida em https://top10.owasp.org/2025/: a edição 2025 continua a atual.

## Riscos abertos

- **Superusuário do banco:** pode desligar os bloqueios da trilha. A verificação por hash acusa alteração, mas não quem reescreve a cadeia inteira. A cópia no SIEM é a proteção complementar.
- **Antivírus:** reconhece o que está nas assinaturas. Arquivo verificado não é analisado de novo quando saem assinaturas novas.
- **Conta root:** acesso total só com senha, sem MFA, por decisão do dono. Quem tem acesso ao servidor pode redefinir essa senha com `pct root` e usá-la para decidir sobre si mesmo; fica na auditoria. Pela tela não é possível.
- **Senha inicial `root`:** quem alcançar o endereço antes do dono define a senha. Até a troca, só a tela de troca funciona. Decisão do dono.
- **Vídeo:** o sistema confere tempo e posição, não atenção. Alguém pode deixar tocando ou simular os avisos no tempo certo. A declaração assinada compensa.
- **Usuários locais:** o código do aplicativo não resiste a um site falso que o use na hora. Até o cadastro, no primeiro acesso, a conta só tem a senha. Quem administra pode redefinir a senha e o segundo fator de outra pessoa e entrar no lugar dela; são dois registros na auditoria.
- **Bloqueio de propósito:** quem souber a senha de alguém pode travar o login dela por 15 minutos, errando códigos.
- **Limite de login:** 10 erros por usuário e origem, 50 por origem. Numa empresa sem SSO, pessoas atrás do mesmo endereço dividem os 50. O login corporativo não é afetado.
- **Resultado de phishing no ranking:** quem conhece os valores pode deduzir algo pelos pontos. Por isso o colaborador vê só as dez primeiras posições.

## Não testado

- Segundo fator com um celular e um aplicativo autenticador reais.
- SIEM real, Entra ID e Microsoft 365 reais, HTTPS com certificado público, balanceador e AWS.
- Negação de serviço por volume.
- Antivírus com malware real, de propósito: só o EICAR foi usado.
