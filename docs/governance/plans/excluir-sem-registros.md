# Plano: excluir campanha e treinamento sem registros

Origem: regra 3 do dono em 2026-12-29 (`correcoes-teste-1.md`). **Situação: à espera da aprovação do dono, Gates 1 e 3.** Zona proibida: migração e permissões do banco. Nada foi programado nem aplicado.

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
