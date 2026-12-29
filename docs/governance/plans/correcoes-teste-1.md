# Plano: correções do primeiro teste do dono

Origem: relatório "PCT: roteiro e resultado dos testes", de 2026-12-29, feito em `localhost:8090`. O dono pediu a correção dos oito pontos, com a solução sugerida em cada um. Sem migração, sem biblioteca nova e sem mudança em autenticação ou permissões.

| Nº | Problema | O que mudou |
| --- | --- | --- |
| 8 | "Continuar para a declaração" não fazia nada | O link levava ao mesmo endereço, e o navegador só rolava a tela. Agora leva a um endereço diferente, e a declaração abre |
| 1 | Importação ignorava linhas sem avisar | A prévia de presença, notas e phishing lista a linha do arquivo, o e-mail e o motivo. O total de ignoradas de presença e notas vai para a auditoria |
| 2 | Presença com data anterior à turma | Recusada no registro manual e na importação do Teams. Notas antigas do Forms continuam aceitas: podem ser de antes da turma |
| 3 | Segurança da Informação e Diretoria no ranking | Fora do ranking nos dados de demonstração. Departamento novo continua participando; a administração desmarca em Departamentos |
| 4 | Admissão futura | Recusada no cadastro e na ficha. A que vem do Entra é mantida e não impede salvar o resto |
| 5 | Pontos em data sem ciclo | Registra e avisa que não entram no ranking. A explicação também fica ao lado do campo |
| 6 | Ajuste idêntico em dobro | Recusado quando pessoa, pontos, data e motivo são iguais, mesmo em envios simultâneos |
| 7 | "entre 1 e 1.073741824e+09" | "O formulário expirou ou é inválido. Abra a página de novo e reenvie.", em todas as telas com campo oculto de versão |

## Verificação

- Falha do vídeo reproduzida num Chrome real com o endereço antigo e resolvida com o novo, assistindo ao vídeo até o fim.
- 12 correções desligadas uma a uma: todas derrubam algum teste. A do departamento na demonstração foi conferida na tela.
- Ataque web numa cópia com SSO: 890, nenhum passou. Telas alteradas em 7 tamanhos e 2 idiomas, sem problema.

## Regras a confirmar pelo dono

Nada mudou nestes pontos, à espera da resposta:

1. Quem está fora do público-alvo e participa conclui e pontua.
2. O prazo de 15 dias vale só para contestar pontos registrados; para pontuação não registrada não há prazo.
3. Campanhas e treinamentos podem repetir o nome e não podem ser excluídos.
4. Treinamento desativado sai do total de concluídos, e os pontos ficam.
