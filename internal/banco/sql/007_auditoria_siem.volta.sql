DROP TRIGGER auditoria_siem ON auditoria;
DROP FUNCTION enfileirar_siem();
DROP TABLE siem_fila, siem;
DROP INDEX auditoria_conta;
ALTER TABLE auditoria DROP detalhe, DROP ip, DROP navegador, DROP rota, DROP pedido;
ALTER TABLE configuracao DROP sessao_minutos;
