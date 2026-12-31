# Especificação do pct

Data: 2026-12-27. Dono: matheuspimentel32.

## Pedido original (trechos do dono, sem alteração)

> Crie o projeto "pct" em ~/projetos/pct. [...] Leia por inteiro o artifact https://claude.ai/artifact/Rj7CAchY7Qzd3XHViP3BGc. Ele é a referência de telas e regras.
>
> Trabalhe de forma independente até o fim, sem pedir aprovação. Aprovo previamente os Gates 1 a 4, inclusive autenticação, permissões, migrações e as dependências combinadas nas respostas. [...] Em dúvida nova, escolha a opção mais segura, registre a suposição e siga. Só dados sintéticos. Nunca envie .env, senhas ou chaves ao GitHub. Não apague nada fora de ~/projetos/pct e não mexa no pmo-si. [...] No fim, abra um pull request para a main, sem fazer o merge.

## Respostas do dono (2026-12-27)

| # | Pergunta | Resposta |
| --- | --- | --- |
| 1 | O que entra agora? | A: tudo o que está na demonstração |
| 2 | Linguagem? | "A que for mais segura. Pode escolher" |
| 3 | Dependências? | "As que forem necessárias e seguras. Pode escolher a estratégia" |
| 4 | Banco local? | A: PostgreSQL só do pct, em outra porta. "Lembre-se que em produção vai ser hospedado num PostgreSQL da AWS" |
| 5 | Login, sincronização e e-mail da Microsoft? | A: programado para o Entra ID e testado com simulador local |
| 6 | Administrador decide sobre si mesmo? | A: não. Servidor e banco bloqueiam |
| 7 | Push sem confirmar? | A: liberado só na branch `desenvolvimento`; push forçado e push na `main` bloqueados |
| 8 | Quando o vídeo conta como assistido? | A: 90% reproduzido, sem pular, "junto com o termo que o colaborador deve 'checkar' dizendo que viu o conteúdo" |
| 9 | Presença mínima no relatório do Teams? | "50% do treinamento" |
| 10 | Esgotou as tentativas do questionário? | A: revê o material, aceita a declaração de novo e recebe novas tentativas, sem pontos |
| 11 | Refazer treinamento vencido dá pontos? | A: sim, uma vez por renovação |
| 12 | Quem é desligado? | "Opção B [os dados ficam guardados], mas não entra no ranking" |
| 13 | Backup, vulnerabilidades e monitoramento? | A: ensaio de restauração com dados sintéticos, verificação a cada funcionalidade, log e rota de saúde. Backup real e alertas antes do uso real |
| 14 | Onde vai testar? | A: navegador deste computador, `localhost:8090`. "O layout deve ser responsivo" |

## Respostas sobre as suposições (2026-12-27)

| Suposição | Resposta |
| --- | --- |
| 1. Desligado perde o acesso na hora e some dos rankings encerrados? | "Perde porque é SSO. Precisa ser sincronizado a cada 1 hora, mas é importante manter registrado os pontos daquele desligado" |
| 2. A root cuida só de identidade, avisos, logo e auditoria? | "O root pode fazer absolutamente tudo" |
| 30. Administrador decide reporte que ele registrou em nome de outra pessoa? | "Sim" |

## Respostas sobre as suposições (2026-12-30)

| Assunto | Resposta do dono |
| --- | --- |
| Dependências do Gate 2 (Go, pgx, go-oidc, oauth2) | "Confirmo" |
| Usuários locais, suposições 51 a 57 | "Confirmo" |
| 9. Mudar a validade no cadastro vale para conclusões já feitas? | "Ok, siga a recomendação": cada conclusão guarda a sua validade. Plano em `docs/governance/plans/validade-da-conclusao.md` |
| 82. Verificar de novo arquivo já verificado? | "Desnecessário, apenas analise o arquivo durante seu primeiro upload" |
| 11 e 58. Segundo fator da root | "Ok, mas reforçando que não terá MFA no root" |
| 42. SIEM | "O SIEM vai ter os logs integrados com ele e não por email. Não sei qual o método de conexão, se é sysmom, syslog, etc, mas será assim" |
| 42. Endereço de quem fez a ação em cada registro do SIEM | "Sim, pode" |
| As outras 77 suposições | "Aceito todas" |

## Feedback do primeiro teste (2026-12-27)

| Assunto | Resposta do dono |
| --- | --- |
| Login | Tela comum de usuário e senha, com "entrar com a Microsoft" embaixo. Sem tela de conta de emergência |
| Senha inicial | "Coloca o usuário como root e senha root, não tem problema. [...] E aí, obrigatoriamente, precisa trocar a senha logo em seguida". Mínimo de 14 caracteres, com maiúsculas, minúsculas, números e especiais |
| Sessão | Configurável, 30 minutos por padrão |
| SIEM | "A minha empresa usa QRadar, mas pode ser compatível com Splunk, com Sentinel, com o do GCP." Sem e-mail: "só precisa que os logs vão para o SIEM" |
| Auditoria | Seguir o guia de logs da OWASP: quem fez, de qual IP e com informação suficiente |
| Treinamento por ano | O treinamento é o mesmo; o relatório precisa de opção para ver 2025, 2026, 2027. "Isso é só para coleta do relatório" |
| Fim do ciclo (substituída em 2026-12-30: fechamento manual) | A: na data final para de contar, mostra o ranking como preliminar e fecha sozinho após 15 dias, prazo para decidir o que está aberto |
| Ciclos | Nome e datas livres: 2026 anual, 2027 semestral, 2028 talvez trimestral |
| Pontuação | "Vamos juntar tudo em uma tela, ações e pontos", com possibilidade de criar ações |
| Phishing | "Todas essas situações serão parametrizadas", inclusive clicou e reportou. Excel com nome, e-mail, departamento, localização, gestor, recebeu, clicou, submeteu dados e reportou |
| Aprovação | A: gates 1 a 4 pré-aprovados também nesta rodada, na mesma branch e no mesmo pull request |

## Usuários dentro do PCT (2026-12-27)

Pedido do dono, sem alteração:

> Eu quero um outro ajuste. Eu sei que eu falei que a aplicação seria por SSO, mas eu quero a possibilidade de cadastro de usuários dentro da própria ferramenta. E quando habilitar o SSO, esses usuários seriam desativados, né? Eles não funcionariam mais. Mas eu quero que para uma empresa que não tem SSO, que não tem essa configuração ativa, quero que seja criado usuários dentro do próprio sistema, tá? E quando ativar o SSO, esses usuários não vão mais funcionar.

## Seis itens: ranking, ciclo, trilha, evidências, antivírus e painel (2026-12-30)

Pedido do dono, sem alteração. Desenho, SQL e decisões D1 a D4 em `docs/governance/plans/ciclo-trilha-evidencias-antivirus-painel.md`.

> Implemente no PCT os seis itens abaixo. Antes de codar, analise o que já existe, reaproveite e me apresente um plano curto. Siga a governança do projeto: PostgreSQL, mínimo de dependências, dados fictícios, PT-BR e EN-US, layout responsivo. Toda permissão deve ser validada no servidor, não só na tela.
>
> 1. RANKING
> - O Colaborador e o Administrador de Conteúdo veem somente as 10 primeiras posições. Empatados na 10ª posição aparecem todos.
> - A própria posição, se estiver fora das 10, aparece só para a pessoa, separada da lista.
> - O Administrador vê o ranking completo. Manter o acesso atual do Visualizador.
> - Remover a opção "Exibir o ranking completo a todos os colaboradores".
> - O servidor não deve enviar as demais posições a quem não pode vê-las.
>
> 2. FECHAMENTO FORMAL DO CICLO
> - Estados: Futuro, Em andamento, Resultado preliminar, Aguardando fechamento, Fechado.
> - O fim do prazo preliminar não torna mais o ciclo definitivo: ele passa a "Aguardando fechamento".
> - Somente o Administrador fecha, com resumo na tela, observação obrigatória e confirmação digitada.
> - Bloquear o fechamento se houver reporte sem decisão ou contestação aberta do ciclo, listando as pendências.
> - Ao fechar, gravar uma cópia imutável: participantes, posições, pontos, valores das ações, regras do ciclo, quem fechou e quando.
> - Ciclo fechado não recebe nem estorna pontos e não pode ser editado nem excluído. Lançamentos posteriores ficam só no histórico, com aviso.
> - Reabrir exige Administrador e justificativa. O fechamento anterior é preservado, e o novo gera outra versão.
> - Permitir exportar o resultado fechado em CSV.
>
> 3. TRILHA DE AUDITORIA PROTEGIDA
> - O usuário de banco da aplicação só pode inserir e consultar a auditoria, sem ser dono da tabela. As migrações usam outro usuário.
> - Bloquear também no banco UPDATE, DELETE e TRUNCATE nessa tabela.
> - Encadear os registros por hash, cada um incluindo o hash do anterior, tratando gravações simultâneas.
> - Criar a ação "Verificar integridade" para o Administrador, indicando o primeiro registro divergente, e uma verificação diária automática com alerta na tela inicial.
> - Preservar os registros atuais e iniciar o encadeamento a partir deles.
> - Documentar que o superusuário do banco ainda pode contornar os bloqueios, e que a cópia no SIEM é a proteção complementar.
>
> 4. PACOTE DE EVIDÊNCIAS POR COLABORADOR
> - O Administrador escolhe o colaborador e as datas inicial e final, e baixa um ZIP.
> - Conteúdo: dados cadastrais, treinamentos concluídos e pendentes, presenças, texto e data das declarações aceitas, notas e tentativas, versão do material, pontos e estornos, resultados de phishing, reportes e contestações com as decisões.
> - Formato: um resumo em HTML pronto para impressão, arquivos CSV e uma lista com o hash SHA-256 de cada arquivo.
> - Proteger os CSV contra fórmulas. Não incluir os anexos dos reportes, apenas nome e hash.
> - Registrar na auditoria quem gerou, de quem e o período. Não manter o ZIP no servidor após o download.
>
> 5. ANTIVÍRUS COM CLAMAV
> - Verificar todo arquivo enviado: anexos de reporte, vídeos, PDFs, planilhas e logo.
> - Usar o serviço clamd na rede interna, sem exposição externa, e manter as assinaturas atualizadas.
> - O arquivo fica em área temporária e só é armazenado, processado ou disponibilizado depois de aprovado.
> - Se houver ameaça: bloquear, apagar o temporário, mostrar "Arquivo bloqueado: possível ameaça detectada. Fale com a equipe de Segurança." e registrar na auditoria pessoa, arquivo, hash e ameaça.
> - Se o antivírus estiver indisponível, der erro ou exceder o limite: recusar o envio com mensagem clara e alertar o Administrador. Nunca aceitar sem verificação.
> - Compatibilizar os limites do ClamAV com os do PCT (vídeo de até 500 MB) e mostrar "Verificando arquivo" durante a análise.
> - Mostrar ao Administrador a situação do serviço e a data das assinaturas.
> - Verificar também os arquivos já armazenados.
>
> 6. PAINEL EXECUTIVO NA TELA INICIAL
> - Visível somente ao Administrador, acima das pendências pessoais dele. Os demais perfis mantêm a tela atual.
> - Mostrar: percentual de conclusão dos obrigatórios, conclusão por departamento, atrasados, e evolução de cliques, dados informados e reportes de phishing entre campanhas, em percentual de quem recebeu.
> - Mostrar também reportes sem decisão, contestações abertas e situação do ciclo.
> - Filtros por período e departamento. Cada indicador leva à lista correspondente.
> - Exibir o critério de cálculo de cada indicador e tratar a ausência de dados.
>
> FORA DO ESCOPO: visão do gestor, trilhas automáticas, dupla aprovação e qualquer item não citado. Não implemente.
>
> ENTREGA
> - Implementar um item por vez, com migração reversível quando possível e testes automatizados de sucesso, erro e permissão.
> - Testar o antivírus com o arquivo padrão EICAR, nunca com malware real.
> - Testar a tentativa de alterar e excluir registros de auditoria direto no banco com o usuário da aplicação.
> - Executar os testes de regressão e atualizar a documentação.
> - Ao final, listar o que mudou, o que ficou pendente e as decisões tomadas.
>
> Além disso, tire também essa mensagem da tela de login do PCT

## Ajustes: participação, datas do ciclo e provas (2026-12-30)

Pedido do dono, sem alteração. Desenho, SQL e provas em `docs/governance/plans/participacao-e-datas.md`.

> Ajustes no PCT:
>
> 1. Quem não participa do Security Champions não deve receber pontos novos de nenhuma origem, inclusive ajuste manual. Recusar com mensagem clara e manter o registro da conclusão dos treinamentos.
> 2. Permitir editar as datas de um ciclo reaberto, com justificativa e auditoria, sem alterar as versões já fechadas.
> 3. Criar a tela Participantes (só Administrador): nome, departamento, regra da pessoa, situação final, filtros e alteração em lote.
> 4. Testar e mostrar a evidência: UPDATE, DELETE e TRUNCATE na auditoria com o usuário da aplicação; envio com o ClamAV parado, que deve ser recusado; e vídeo próximo de 500 MB.
> 5. Fazer backup e recriar a base de demonstração.

## Escopo

Quatro perfis, cada um somando ao anterior o que lhe cabe:

- **Colaborador:** início, treinamentos, questionário, reportes, ranking, pontuação e contestações próprias.
- **Visualizador:** mais relatórios de conclusão e ranking completo, só leitura.
- **Administrador de Conteúdo:** mais catálogo, categorias, declaração e relatórios.
- **Administrador:** tudo, inclusive o painel na tela inicial, o fechamento do ciclo, o pacote de evidências, o antivírus, colaboradores, departamentos, ações e pontos, campanhas, ciclos, SSO, avisos, identidade visual, sessão, SIEM e auditoria.

## Regras lidas na demonstração

**Treinamentos**
- Obrigatoriedade: obrigatório, recomendado ou opcional. Obrigatório e recomendado ficam pendentes até a conclusão e voltam a ficar pendentes quando a validade termina. Opcional nunca fica pendente.
- O prazo (até 30 dias) vale para os obrigatórios. Conta a partir da data da turma, da admissão se for posterior, ou do fim da validade na renovação.
- A validade conta por colaborador, a partir de cada conclusão. A renovação abre alguns dias antes (30, configurável). Em validade curta, abre na metade do período.
- Público: todos, departamentos ou pessoas específicas.
- Conclusão online: material, declaração e questionário, quando exigido. Também conclui por presença manual, relatório do Teams ou notas importadas. Com "conclusão somente por presença", o material fica disponível, mas a conclusão vem da presença.
- Novo arquivo substitui o anterior, e quem não concluiu recomeça.
- Só o Administrador define se o treinamento vale para o Security Champions.
- O relatório de cada treinamento pode ser visto e exportado por ano.
- Categoria pode ser excluída, digitando "confirmar". Os treinamentos dela passam para outra, escolhida na hora.
- Treinamento sem conclusão, andamento nem aviso pode ser excluído, digitando "confirmar". Com registros, só desativado. A mesma regra vale para campanha de phishing sem resultados.

**Security Champions**
- Lançamentos nunca são apagados: correção é estorno e novo lançamento. Mudar o valor de uma regra não altera pontos já registrados.
- Todos os valores ficam em "Ações e pontos": treinamento, questionário, seis situações de phishing, tipos de reporte e ações criadas pela administração, que ela mesma lança para cada pessoa.
- Reporte: entra em análise e termina validado, recusado ou duplicado. Recusado e duplicado exigem resposta. Sair de validado estorna. Cada tipo tem pontos e limite mensal.
- Só a primeira tentativa do questionário, com 100% de acertos, dá pontos.
- Ranking: o Colaborador e o Administrador de Conteúdo veem as dez primeiras posições; a própria, se estiver fora delas, aparece separada, só para a pessoa. O Visualizador e o Administrador veem a lista completa. Não há opção que mude isso. Empate divide a posição. Participação por departamento, com exceção por pessoa.
- Contestação em até 15 dias do registro (configurável), uma por lançamento. Sem registro de pontos, o prazo conta da data da ocorrência.
- Quem está fora do público-alvo pode ter a participação registrada, mas não pontua.
- Ciclos têm nome e datas livres e não se sobrepõem. Situações: Futuro, Em andamento, Resultado preliminar (15 dias depois da data final, configurável), Aguardando fechamento e Fechado. Nada fecha sozinho.
- Só o Administrador fecha, em "Aguardando fechamento", sem reporte em análise nem contestação aberta do ciclo, com observação e a palavra "confirmar". Cada fechamento grava uma versão imutável: resultado, valores das ações, regras, quem e quando. Sai em CSV.
- Pontos e estornos que chegam depois do fechamento ficam na data do fato, só no histórico, com aviso. Reabrir pede justificativa, preserva a versão anterior e faz esses pontos contarem na seguinte.
- Campanha de phishing: planilha Excel ou CSV com nome, e-mail, departamento, localização, gestor, recebeu, clicou, submeteu dados e reportou. O sistema fornece o modelo.

**Acesso e sistema**
- Perfis vêm dos grupos do Entra. Configuração de SSO só vale depois de testada e ativada.
- Conta `root` local, com senha inicial `root` e troca obrigatória no primeiro acesso. O login corporativo fica bloqueado até essa troca.
- Avisos por e-mail de segunda a sexta, das 8h às 18h, uma vez por renovação.

## Suposições (todas respondidas ou aceitas pelo dono em 2026-12-30)

1. **Desligado (respondida):** quem é desativado no Entra não consegue mais entrar. Se estiver com o PCT aberto, perde o acesso na sincronização seguinte, em até uma hora. Os pontos continuam guardados e visíveis aos administradores. A pessoa sai dos rankings, inclusive dos já encerrados.
2. **Root (respondida):** tem todas as permissões, inclusive decidir reportes, contestações e pontos de qualquer pessoa. Não é colaboradora: não tem treinamentos, pontos nem contestações próprias, e registra reporte sempre em nome de alguém.
3. **Ninguém registra algo a favor de si mesmo:** além de reporte, contestação e ajuste, vale para presença e resultado de phishing.
4. **Presença de 50%:** calculada sobre a duração cadastrada no treinamento, somando as entradas da mesma pessoa no relatório.
5. **Limite mensal do tipo de reporte:** o reporte que ultrapassa o limite recebe só o que falta para completá-lo.
6. **Selo "novo" no ranking:** pessoa admitida há menos de 90 dias.
7. **Vídeo e PDF juntos:** o vídeo é exigido e o PDF é complementar, como diz a tela. Só com PDF, é preciso abri-lo.
8. **Treinamento sem material e sem questionário:** só conclui por presença.
9. **Mudar a validade no cadastro (respondida):** vale só para as próximas conclusões. Cada conclusão guarda a validade do dia em que foi registrada (migração 018).
10. **Arquivos** (vídeo, PDF, anexos) ficam em disco, fora do git; o banco guarda nome, tamanho e hash.
11. **Senha inicial da `root` (respondida):** `root`, em toda instalação, com troca obrigatória. Senha perdida se recupera no servidor (`pct root`), com provisória aleatória, porque aí já pode haver dados. Não terá segundo fator, nem no uso real (resposta de 2026-12-30).
12. **Fuso:** America/Sao_Paulo.
13. **Sincronização** que faria sumir mais da metade dos colaboradores ativos é recusada.
14. **Perfil no login:** lido sempre pelo Graph, e não pelo token. Por isso a permissão pedida é `GroupMember.Read.All`, e não `GroupMember.ReadBasic.All` como na demonstração: a consulta de grupos de uma pessoa exige a primeira.
15. **Conta desativada no Entra** conta como "não encontrado no diretório" e perde o acesso.
16. **E-mail reaproveitado:** quem identifica a pessoa é o ID do Entra. Se o e-mail passar para outra pessoa, ela recebe cadastro novo e não herda o histórico.
17. **Própria ficha:** administrador não altera a própria admissão, situação nem participação no ranking.
18. **Sem data de admissão:** o prazo conta a partir da entrada no PCT.
19. **Declaração sem material:** questionário sem vídeo nem PDF não pede declaração, exceto depois de esgotar as tentativas.
20. **Velocidade do vídeo:** aceita até 1,5x. Pular adiante não conta como assistido.
21. **Importação:** a data da participação é escolhida na prévia (padrão: data da turma). A prévia vale uma hora e só para quem enviou. Nota abaixo do mínimo não vira registro.
22. **Presença excluída** fica marcada como excluída, com autor e data. Não some do banco.
23. **Relatórios** listam só treinamentos disponíveis.
24. **Pontos por treinamento** saem uma vez por validade: presenças em dois dias do mesmo período não somam. Excluir a presença estorna.
25. **Ranking parcial:** quem empata até a 10ª posição aparece, mesmo que a lista passe de dez linhas.
26. **Pessoa repetida na planilha de phishing:** as linhas se somam. Se uma diz que clicou e outra que reportou, vale "clicou e reportou".
27. **Contestação:** a resposta é final; o ajuste que ela gera não pode ser contestado. Até cinco pedidos abertos sem registro de pontos por pessoa.
28. **Limite de 20 reportes por pessoa em 24 horas**, para a fila e o disco não serem enchidos.
29. **Anexo** precisa ter extensão que combine com o conteúdo (PNG, JPG, PDF ou TXT), só abre por download, e a leitura por administrador fica na auditoria.
30. **Reporte registrado por um administrador em nome de alguém** pode ser decidido por ele mesmo; o próprio reporte, não. (Respondida: sim.)
31. **Reportes e contestações sem decisão** impedem o fechamento do ciclo. Se chegarem depois dele, os pontos ficam só no histórico.
32. **Avisos reunidos:** cada pessoa recebe um e-mail por vez, com todos os avisos do momento, e cada aviso sai uma vez por renovação.
33. **Falha no envio:** até cinco tentativas, com espera de 1, 2, 4 e 8 horas. Quem conclui o treinamento antes do envio não é avisado.
34. **Sincronização a cada hora** (respondida), todos os dias. Se falhar, tenta de novo na hora seguinte. O administrador também pode sincronizar na hora, em Colaboradores.
35. **Logo da empresa** é regravado em PNG (até 2000 pontos de lado), fica no banco e aparece também na tela de entrada, sem login.
36. **Zero dias de antecedência** desliga o lembrete de validade e a renovação antecipada.
37. **Demonstração local:** pessoas, treinamentos e registros seguem o artifact, com datas contadas a partir do dia em que é criada. O login escolhe a pessoa numa tela que imita a da Microsoft e só atende neste computador.
38. **Vídeo aberto e não assistido:** o sistema confere o tempo decorrido e a posição, não a atenção da pessoa. Por isso a declaração continua obrigatória.
39. **Sair do Entra tira do ranking sem ação do administrador:** basta a sincronização não encontrar a pessoa. Se ela voltar ao Entra, volta ao ranking com os mesmos pontos.
40. **Sessão:** o tempo parado vai de 5 a 120 minutos e vale para todos, inclusive a root. Mesmo em uso, a sessão termina em 8 horas.
41. **Auditoria:** guarda nome da conta, IP, navegador, rota, identificador do pedido e o antes e depois das alterações. Senha, chave, token e texto digitado no login nunca são gravados. Textos livres (justificativa, motivo, descrição) aparecem só como "alterado".
42. **SIEM:** os registros vão por integração direta, nunca por mensagem de e-mail (respondida). O PCT envia por syslog com TLS ou por HTTPS; qual usar, o dono ainda não sabe. Cada registro traz o endereço de e-mail de quem fez a ação, porque sem isso o alerta não identifica a pessoa (respondida: "Sim, pode"). Os registros anteriores à ativação não são enviados.
43. **Relatório por ano:** mostra quem concluiu naquele ano, inclusive quem já saiu, e não cobra quem foi admitido depois. O ano é o da conclusão.
44. **Férias e licenças:** removidas a pedido. A migração 008 apaga os períodos já cadastrados, e a volta não os recupera.
45. **Situações novas de phishing:** "clicou e reportou" e "informou dados e reportou" começam em 5 pontos. Todas as seis são configuráveis.
46. **Ação repetida:** quem já tem a mesma ação, na mesma data e com a mesma descrição, não pontua de novo. Assim um clique duplo não soma duas vezes. Ninguém lança ação a favor de si mesmo.
47. **Registros antigos** só tinham o mês. Na migração 010 eles ficam no dia 1.
48. **Reduzir os dias de ranking preliminar** pode levar um ciclo já terminado a "Aguardando fechamento" na hora. Não fecha nada.
49. **Ciclo:** até cerca de três anos. Pode ser cadastrado depois de terminado, porque só aguarda o fechamento. O que já foi fechado uma vez não muda nome nem datas e não é excluído, mesmo reaberto.
50. **Voltar as migrações 009 e 010** é recusado quando há dados que a versão anterior não saberia guardar.
51. (51 a 57 confirmadas em 2026-12-30) **Usuário local entra com o e-mail** e uma senha com a mesma regra da root (14 caracteres, com maiúsculas, minúsculas, números e especiais). Só a administração e a root cadastram, definem perfis e geram senha. Não há cadastro pela própria pessoa.
52. **Senha provisória:** gerada pelo sistema, aparece uma única vez na tela de quem cadastrou, vale 7 dias e só serve para definir a senha. Não vai por e-mail, porque sem o login corporativo o PCT não envia e-mail.
53. **Esqueceu a senha:** a administração gera outra provisória. A senha antiga deixa de valer e as sessões são encerradas.
54. **Ativar o login corporativo** apaga as senhas, os perfis e as sessões de todos os usuários locais, depois de digitar "confirmar". Só a root continua com senha. Não há botão para voltar atrás.
55. **Mesma pessoa, mesmo e-mail:** quem entrar pela Microsoft com o mesmo e-mail continua com o cadastro, os treinamentos e os pontos. Quem não estiver no Entra fica como "não encontrado", com o histórico guardado. E-mail diferente vira cadastro novo.
56. **Limite de tentativas:** 10 erros por usuário e origem e 50 por origem, em 15 minutos. Assim ninguém bloqueia outra pessoa de outro endereço de propósito.
57. **Administração e senha dos outros:** quem administra pode gerar a senha provisória de outra pessoa e entrar no lugar dela. Fica na auditoria, e a pessoa percebe, porque a senha dela para de funcionar.
58. **Segundo fator dos usuários locais (pedido do dono):** código de aplicativo autenticador, obrigatório e pedido em todo login, sem "confiar neste aparelho". A **root fica de fora**, por decisão do dono. Quem entra pela Microsoft usa o segundo fator do Entra.
59. **Cadastro:** no primeiro acesso, depois de trocar a senha provisória. Sem ele, nenhuma outra tela abre.
60. **Dez códigos de recuperação**, de uso único, mostrados uma vez. Gerar novos cancela os anteriores.
61. **Trocar de celular** exige a senha e um código. O aparelho antigo vale até o novo ser confirmado.
62. **Perdeu o celular e os códigos:** a administração redefine, nunca o próprio. Gerar nova senha não apaga o segundo fator: são dois botões e dois registros na auditoria.
63. **Limite de códigos:** 10 errados por conta em 15 minutos, de qualquer origem. Só chega ao código quem acertou a senha.
64. **Ranking (pedido do dono):** Segurança da Informação e Diretoria não participam. Os pontos delas ficam no histórico. Departamento novo participa até a administração desmarcar.
65. **Data da presença** não pode ser anterior à data da turma. Vale para o registro manual e para o Teams, não para notas antigas.
66. **Pontos fora dos ciclos** são aceitos, com aviso: ficam no histórico e não entram no ranking.
67. **Ajuste repetido:** mesma pessoa, pontos, data e motivo é recusado. Para lançar outro igual de propósito, basta mudar o motivo.
68. **Fora do público-alvo (regra do dono):** vale o público do dia em que a participação é registrada. Pontos lançados antes da regra ficam.
69. **Nome repetido (regra do dono):** recusado em campanhas e em treinamentos, disponíveis ou não. Acento, maiúscula e espaço não diferenciam. Os que já repetiam ficam e podem ser editados. Nome de pessoa pode repetir.
70. **Treinamento desativado (regra do dono):** continua no total de concluídos de quem concluiu e está no público-alvo, mesmo depois da validade. Não aparece na lista nem nos relatórios.
71. **Registro que impede a exclusão:** presença excluída e resultado substituído também contam. Abrir o PDF ou assistir ao vídeo conta como andamento, inclusive para quem criou o treinamento, se estiver no público-alvo.
72. **Importação sem nenhum registro gravado** não impede a exclusão. A confirmação dela continua na auditoria.
73. **Ciclos definitivos antes desta versão** viram a versão 1, "fechado pelo sistema", com nome e departamento do dia da migração e sem cópia das regras, que não foram guardadas.
74. **Quem saiu da empresa** não aparece no ranking da tela, mas está na cópia e no CSV, que são só do Administrador.
75. **Contestação de um ponto** conta no ciclo do ponto contestado, para a pendência e para o ajuste.
76. **A root** também fecha e reabre ciclos, porque tem todas as permissões.
77. **Verificação da auditoria:** diária e pelo botão. Encontrada uma divergência, o alerta fica na tela inicial até uma verificação sem divergência; não há como "aceitar" uma. Sem verificação por três dias, a tela também avisa.
78. **Pacote de evidências:** cada item entra pela data em que aconteceu, dentro do período pedido. Os treinamentos pendentes são os do dia em que o pacote é gerado. Quem tem `pessoas.gerir` também pode gerar o próprio pacote; a geração fica na auditoria com o SHA-256 do ZIP.
79. **Arquivo com senha** é recusado, com orientação para enviar sem senha, porque não dá para verificar.
80. **Alertas do antivírus na tela inicial:** serviço indisponível, assinaturas com mais de três dias ou sem data, arquivos recusados sem verificação nas últimas 24 horas e arquivos guardados apagados ou bloqueados nos últimos sete dias. O serviço é conferido a cada cinco minutos.
81. **Ameaça em arquivo já guardado:** ele é apagado; ficam nome, hash e ameaça. O treinamento fica sem o material, e quem não concluiu recomeça. O que não dá para verificar fica guardado e bloqueado.
82. **Arquivo verificado não é verificado de novo** quando saem assinaturas novas (respondida: só no primeiro envio).
83. **Painel na tela inicial** só para quem tem as permissões "Colaboradores" e "Security Champions", que hoje são do Administrador e da root. A root, que antes ia direto para Configurações, agora vê o painel em Início.
84. **Conclusão dos obrigatórios:** a unidade é a pessoa em cada treinamento obrigatório disponível em que ela está no público-alvo. Sem período, conta quem está em dia hoje. Com período, conta quem concluiu dentro dele, e quem entrou depois do fim do período só entra se concluiu. Atrasados e situação do ciclo são sempre os de hoje.
85. **Percentuais do painel:** inteiros, sem mostrar 100% a quem não chegou lá nem 0% a quem começou. Sem ninguém na conta, a tela diz "Sem dados", e não 0%.
86. **Departamento no painel** é o atual da pessoa, inclusive em campanhas antigas. Há a opção "Sem departamento".
87. **Phishing no painel:** percentual de quem recebeu. Quem informou dados também conta como quem clicou. Campanha sem resultado não aparece.
88. **Cada número abre a sua lista com os mesmos filtros:** a de obrigatórios por pessoa é nova; reportes, contestações e campanha ganharam filtro de período e departamento, só para quem administra.
89. **Quem não participa** não recebe ponto novo. Conclusão, nota, resultado de phishing e decisão de reporte ficam registrados sem pontos, com aviso. Ação da administração, ajuste manual (inclusive negativo) e contestação com pontos são recusados. Estorno continua permitido, e os pontos antigos ficam.
90. **Vale a participação do momento do registro.** Quem passa a participar depois não recebe pontos pelo que já estava registrado.
91. **Datas do ciclo reaberto:** só elas mudam; o nome e a exclusão continuam bloqueados. O que ficar fora das novas datas sai do ranking e continua no histórico.
92. **Ciclo reaberto com o último dia por vir** volta a "Em andamento" e só pode ser fechado depois dele, sem novo prazo preliminar.
93. **Tela Participantes:** muda só a regra da pessoa; a do departamento continua em Departamentos. A root também usa. Ninguém muda a própria regra, e quem já tinha a regra escolhida não gera registro na auditoria.
94. **Limite na troca de senha** (aprovado em 2026-12-31): 10 erros na senha atual, por conta, bloqueiam a troca por 15 minutos. Os dois números mudam em Configurações > "Sessão e senha": de 3 a 50 erros e de 5 a 1.440 minutos (migração 019). O login não é afetado, e uma senha nova gerada pela administração zera a contagem.
