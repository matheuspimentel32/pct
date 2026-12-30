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

## Feedback do primeiro teste (2026-12-27)

| Assunto | Resposta do dono |
| --- | --- |
| Login | Tela comum de usuário e senha, com "entrar com a Microsoft" embaixo. Sem tela de conta de emergência |
| Senha inicial | "Coloca o usuário como root e senha root, não tem problema. [...] E aí, obrigatoriamente, precisa trocar a senha logo em seguida". Mínimo de 14 caracteres, com maiúsculas, minúsculas, números e especiais |
| Sessão | Configurável, 30 minutos por padrão |
| SIEM | "A minha empresa usa QRadar, mas pode ser compatível com Splunk, com Sentinel, com o do GCP." Sem e-mail: "só precisa que os logs vão para o SIEM" |
| Auditoria | Seguir o guia de logs da OWASP: quem fez, de qual IP e com informação suficiente |
| Treinamento por ano | O treinamento é o mesmo; o relatório precisa de opção para ver 2025, 2026, 2027. "Isso é só para coleta do relatório" |
| Fim do ciclo | A: na data final para de contar, mostra o ranking como preliminar e fecha sozinho após 15 dias, prazo para decidir o que está aberto |
| Ciclos | Nome e datas livres: 2026 anual, 2027 semestral, 2028 talvez trimestral |
| Pontuação | "Vamos juntar tudo em uma tela, ações e pontos", com possibilidade de criar ações |
| Phishing | "Todas essas situações serão parametrizadas", inclusive clicou e reportou. Excel com nome, e-mail, departamento, localização, gestor, recebeu, clicou, submeteu dados e reportou |
| Aprovação | A: gates 1 a 4 pré-aprovados também nesta rodada, na mesma branch e no mesmo pull request |

## Usuários dentro do PCT (2026-12-27)

Pedido do dono, sem alteração:

> Eu quero um outro ajuste. Eu sei que eu falei que a aplicação seria por SSO, mas eu quero a possibilidade de cadastro de usuários dentro da própria ferramenta. E quando habilitar o SSO, esses usuários seriam desativados, né? Eles não funcionariam mais. Mas eu quero que para uma empresa que não tem SSO, que não tem essa configuração ativa, quero que seja criado usuários dentro do próprio sistema, tá? E quando ativar o SSO, esses usuários não vão mais funcionar.

## Escopo

Quatro perfis, cada um somando ao anterior o que lhe cabe:

- **Colaborador:** início, treinamentos, questionário, reportes, ranking, pontuação e contestações próprias.
- **Visualizador:** mais relatórios de conclusão e ranking completo, só leitura.
- **Administrador de Conteúdo:** mais catálogo, categorias, declaração e relatórios.
- **Administrador:** tudo, inclusive colaboradores, departamentos, ações e pontos, campanhas, ciclos, SSO, avisos, identidade visual, sessão, SIEM e auditoria.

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
- Ciclos têm nome e datas livres e não se sobrepõem. Na data final o ciclo para de contar e o ranking fica preliminar; depois de 15 dias (configurável) fecha sozinho e fica fixo. Pontos decididos depois disso entram na data da decisão.
- Campanha de phishing: planilha Excel ou CSV com nome, e-mail, departamento, localização, gestor, recebeu, clicou, submeteu dados e reportou. O sistema fornece o modelo.

**Acesso e sistema**
- Perfis vêm dos grupos do Entra. Configuração de SSO só vale depois de testada e ativada.
- Conta `root` local, com senha inicial `root` e troca obrigatória no primeiro acesso. O login corporativo fica bloqueado até essa troca.
- Avisos por e-mail de segunda a sexta, das 8h às 18h, uma vez por renovação.

## Suposições (a confirmar)

1. **Desligado (respondida):** quem é desativado no Entra não consegue mais entrar. Se estiver com o PCT aberto, perde o acesso na sincronização seguinte, em até uma hora. Os pontos continuam guardados e visíveis aos administradores. A pessoa sai dos rankings, inclusive dos já encerrados.
2. **Root (respondida):** tem todas as permissões, inclusive decidir reportes, contestações e pontos de qualquer pessoa. Não é colaboradora: não tem treinamentos, pontos nem contestações próprias, e registra reporte sempre em nome de alguém.
3. **Ninguém registra algo a favor de si mesmo:** além de reporte, contestação e ajuste, vale para presença e resultado de phishing.
4. **Presença de 50%:** calculada sobre a duração cadastrada no treinamento, somando as entradas da mesma pessoa no relatório.
5. **Limite mensal do tipo de reporte:** o reporte que ultrapassa o limite recebe só o que falta para completá-lo.
6. **Selo "novo" no ranking:** pessoa admitida há menos de 90 dias.
7. **Vídeo e PDF juntos:** o vídeo é exigido e o PDF é complementar, como diz a tela. Só com PDF, é preciso abri-lo.
8. **Treinamento sem material e sem questionário:** só conclui por presença.
9. **Mudar a validade no cadastro** vale também para conclusões já feitas.
10. **Arquivos** (vídeo, PDF, anexos) ficam em disco, fora do git; o banco guarda nome, tamanho e hash.
11. **Senha inicial da `root` (respondida):** `root`, em toda instalação, com troca obrigatória. Senha perdida se recupera no servidor (`pct root`), com provisória aleatória, porque aí já pode haver dados. Segundo fator fica para o Gate 5.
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
31. **Reportes e contestações sem decisão** não impedem o ciclo de fechar na data. Se forem decididos depois, os pontos entram na data da decisão.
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
42. **SIEM recebe o e-mail de quem fez a ação**, porque sem isso o alerta não identifica a pessoa. Os registros anteriores à ativação não são enviados.
43. **Relatório por ano:** mostra quem concluiu naquele ano, inclusive quem já saiu, e não cobra quem foi admitido depois. O ano é o da conclusão.
44. **Férias e licenças:** removidas a pedido. A migração 008 apaga os períodos já cadastrados, e a volta não os recupera.
45. **Situações novas de phishing:** "clicou e reportou" e "informou dados e reportou" começam em 5 pontos. Todas as seis são configuráveis.
46. **Ação repetida:** quem já tem a mesma ação, na mesma data e com a mesma descrição, não pontua de novo. Assim um clique duplo não soma duas vezes. Ninguém lança ação a favor de si mesmo.
47. **Registros antigos** só tinham o mês. Na migração 010 eles ficam no dia 1.
48. **Reduzir os dias de ranking preliminar** pode fechar na hora um ciclo que já passou do novo prazo.
49. **Ciclo:** até cerca de três anos. Não pode ser criado já vencido, e ciclo definitivo não muda.
50. **Voltar as migrações 009 e 010** é recusado quando há dados que a versão anterior não saberia guardar.
51. **Usuário local entra com o e-mail** e uma senha com a mesma regra da root (14 caracteres, com maiúsculas, minúsculas, números e especiais). Só a administração e a root cadastram, definem perfis e geram senha. Não há cadastro pela própria pessoa.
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
