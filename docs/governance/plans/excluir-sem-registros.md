# Plano: excluir campanha e treinamento sem registros

Origem: regra 3 do dono em 2026-12-29 (`correcoes-teste-1.md`). **Situação: Gates 1, 3 e 4 aprovados pelo dono em 2026-12-29. Os testes ficaram com a IA, a pedido dele.** Zona proibida: migração e permissões do banco.

## Desenho

- Botão **Excluir** na campanha e no cadastro do treinamento, só quando não há registros. A tela pede para digitar "confirmar", como em Categorias e em Ciclos.
- **Registro**, em treinamento: conclusão (mesmo excluída), andamento de quem já começou ou aviso criado para alguém. Em campanha: resultado, mesmo substituído.
- Com registros, o botão não aparece, e o envio direto é recusado com explicação. Treinamento com registros continua podendo ser desativado.
- Junto com o treinamento saem as questões, o público-alvo, as prévias de importação e o vídeo ou PDF.
- Quem pode: os mesmos perfis que hoje criam cada um (`conteudo.gerir` e `champions.gerir`). A auditoria guarda o nome do que foi excluído.

## Migração 013

O usuário do banco usado pelo sistema não tem permissão para apagar nessas tabelas. Nenhuma tabela ou dado muda.

Ida:

```sql
GRANT DELETE ON treinos, questoes, alternativas, importacoes, campanhas TO pct_app;
```

Volta:

```sql
REVOKE DELETE ON treinos, questoes, alternativas, importacoes, campanhas FROM pct_app;
```

**Rollback:** parar o sistema, aplicar a volta e subir o binário anterior. O que tiver sido excluído nesse meio-tempo só volta pelo backup.

**Risco:** uma falha no sistema poderia apagar treinamentos ou campanhas. O banco limita: conclusões, andamentos, resultados, avisos e pontos continuam sem permissão de exclusão, e a chave estrangeira recusa apagar o que tem registro.

## Ensaio (visto pela IA, em banco temporário)

- Ida, volta e ida de novo: a volta devolve permissões idênticas às de antes.
- Com a 013, treinamento sem registro foi apagado; com andamento, o banco recusou. Conclusões, andamentos e resultados: "permission denied".
- Depois da volta, apagar treinamento volta a dar "permission denied".

## O que foi feito

Código em `internal/web/exclusao.go`, tela em `telas/excluir.html`, quatro rotas novas. Dois detalhes que o desenho não previa:

- **Exclusão e registro ao mesmo tempo:** quem recusa é a chave estrangeira, e não uma consulta anterior. Ou tudo sai, ou o registro vence e nada sai. Quem perde a vez recebe "não existe", e não erro interno.
- **Ordem das travas:** as prévias saem antes do treinamento, como na confirmação de importação, para um não travar o outro.

O arquivo sai do disco, e a linha dele em `arquivos` fica marcada como removida, como já acontece na troca de material.

## Verificação (visto pela IA)

- 103 testes, 5 novos. 21 travas desligadas uma a uma: todas derrubam algum teste. A da troca de vídeo durante a exclusão passou na primeira rodada e ganhou um teste próprio.
- Migração em duas cópias com dados de demonstração criadas na versão anterior: ida, volta e ida de novo. 39 tabelas sem diferença, e só as cinco permissões mudaram.
- Ataque web em cópias: 904 com SSO e 1.158 sem SSO, nenhum passou.
- 6 telas em 7 tamanhos e 2 idiomas, sem rolagem nem alvo pequeno.
- Roteiro num Chrome real, numa cópia: criar, cancelar, errar a palavra e excluir treinamento e campanha; com registros, sem botão e com explicação; as duas exclusões na auditoria.
