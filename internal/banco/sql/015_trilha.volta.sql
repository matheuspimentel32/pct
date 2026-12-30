-- Os registros da auditoria ficam. Perdem-se os elos e o histórico de verificações.
DELETE FROM tarefas WHERE nome = 'verificar_auditoria';
DROP TABLE auditoria_verificacoes;
DROP TRIGGER auditoria_encadear ON auditoria;
DROP FUNCTION encadear_auditoria();
DROP FUNCTION auditoria_hash(bytea, bigint, auditoria);
DROP TABLE auditoria_elos;
DROP TRIGGER auditoria_imutavel ON auditoria;
