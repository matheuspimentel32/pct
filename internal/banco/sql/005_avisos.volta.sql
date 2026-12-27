DROP TABLE marca, tarefas, avisos;
UPDATE configuracao SET janela_renovacao = 1 WHERE janela_renovacao = 0;
ALTER TABLE configuracao DROP CONSTRAINT avisos_com_remetente, DROP CONSTRAINT configuracao_janela_renovacao_check,
  DROP avisos_ativos, DROP avisos_remetente, DROP avisos_prazo, DROP avisos_idioma;
ALTER TABLE configuracao ADD CONSTRAINT configuracao_janela_renovacao_check CHECK (janela_renovacao BETWEEN 1 AND 180);
