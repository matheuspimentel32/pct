DELETE FROM tarefas WHERE nome = 'antivirus';
DROP TABLE antivirus;
ALTER TABLE marca DROP verificada_em;
ALTER TABLE arquivos DROP verificado_em, DROP ameaca;
