-- Tempo de sessão configurável, auditoria com origem e detalhe, e envio dos registros ao SIEM.
ALTER TABLE configuracao ADD sessao_minutos int NOT NULL DEFAULT 30 CHECK (sessao_minutos BETWEEN 5 AND 120);

ALTER TABLE auditoria
  ADD detalhe text NOT NULL DEFAULT '',
  ADD ip text NOT NULL DEFAULT '',
  ADD navegador text NOT NULL DEFAULT '',
  ADD rota text NOT NULL DEFAULT '',
  ADD pedido text NOT NULL DEFAULT '';
CREATE INDEX auditoria_conta ON auditoria (conta_id, id);

CREATE TABLE siem (
  unica boolean PRIMARY KEY DEFAULT true CHECK (unica),
  ativo boolean NOT NULL DEFAULT false,
  transporte text NOT NULL DEFAULT 'syslog' CHECK (transporte IN ('syslog','https')),
  formato text NOT NULL DEFAULT 'leef' CHECK (formato IN ('leef','cef','splunk','json')),
  host text NOT NULL DEFAULT '',
  porta int NOT NULL DEFAULT 6514 CHECK (porta BETWEEN 1 AND 65535),
  url text NOT NULL DEFAULT '',
  cabecalho1 text NOT NULL DEFAULT '',
  cabecalho2 text NOT NULL DEFAULT '',
  segredo bytea,                        -- valores dos cabeçalhos, cifrados
  certificado text NOT NULL DEFAULT '', -- autoridade interna que assina o certificado do SIEM
  enviado_em timestamptz,
  falhou_em timestamptz,
  falha text NOT NULL DEFAULT '',
  versao int NOT NULL DEFAULT 1
);
INSERT INTO siem DEFAULT VALUES;

-- Fila de envio: o registro entra na mesma transação da ação e só sai depois de entregue.
CREATE TABLE siem_fila (auditoria_id bigint PRIMARY KEY REFERENCES auditoria);
CREATE FUNCTION enfileirar_siem() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM siem WHERE ativo) THEN
    INSERT INTO siem_fila VALUES (NEW.id);
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER auditoria_siem AFTER INSERT ON auditoria FOR EACH ROW EXECUTE FUNCTION enfileirar_siem();

GRANT SELECT, UPDATE ON siem TO pct_app;
GRANT SELECT, INSERT, DELETE ON siem_fila TO pct_app;
