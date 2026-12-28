-- A versão anterior trataria como completa uma sessão que ainda espera o código: por isso elas são encerradas.
DELETE FROM sessoes WHERE conta_id IN (SELECT id FROM contas WHERE senha IS NOT NULL);
ALTER TABLE sessoes DROP segundo_fator;
DROP TABLE codigos_recuperacao;
DROP TABLE segundo_fator;
