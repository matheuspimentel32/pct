# Plano: segunda rodada, com o feedback do dono

Origem: teste do dono em 2026-12-27, respostas em `docs/spec.md` ("Feedback do primeiro teste"). Gates 1 a 4 pré-aprovados por ele, na mesma branch e no mesmo pull request.

| Funcionalidade | Conteúdo | Migração |
| --- | --- | --- |
| 8. Acesso, auditoria e SIEM | Login com usuário e senha e botão da Microsoft; root/root com troca obrigatória e regra de senha; sessão configurável; auditoria com quem, IP, detalhe e resultado; envio ao SIEM | 007 |
| 9. Telas e textos | Início com listas que abrem, menu sempre marcado, largura dos textos, sem ponto separador, favicon na raiz, departamento "Participa do Security Champions", excluir categoria digitando "confirmar", sem férias e licenças | 008 |
| 10. Treinamentos | Sugestões na busca, coluna Obrigatoriedade, material em toda a demonstração, relatório por ano, alternativas embaralhadas | — |
| 11. Security Champions | Ciclos com nome e datas, encerramento automático; tela "Ações e pontos" com ações próprias; phishing com seis situações e planilha de nove colunas; reporte entra em análise | 009 |
| 12. Fechamento | Ataque web, medição de telas, travas desligadas uma a uma, documentos, demonstração nova | — |

## Desenho do envio ao SIEM

- O gatilho do banco põe cada registro de auditoria em uma fila, na mesma transação da ação. O programa entrega a fila a cada cinco segundos e só apaga o que foi aceito. Pode repetir um registro se cair no meio; nunca perde.
- Dois transportes: syslog com TLS (RFC 5424, um registro por linha) e HTTPS com até dois cabeçalhos de autenticação. Quatro formatos: LEEF 2.0, CEF, JSON do Splunk e JSON por linha. Tudo com a biblioteca padrão.
- O certificado é sempre conferido. Endereço do próprio servidor e de metadados da nuvem é recusado depois de resolvido o nome, e redirecionamento não é seguido.
- A chave fica cifrada no cofre e só é reaproveitada para o mesmo endereço. Mudar o destino avisa o destino antigo.
- Syslog não confirma o recebimento. Quem precisa de confirmação usa HTTPS.

## Riscos aceitos pelo dono

- **root/root em toda instalação**, inclusive produção. Entre subir o sistema e a troca, quem alcançar o endereço pode definir a senha. Atenuação: enquanto a senha for a de fábrica, só a troca funciona, o login corporativo não liga, e o registro do primeiro acesso fica na auditoria. Recomendação em `docs/aws.md`: abrir o endereço para a rede só depois da troca.
