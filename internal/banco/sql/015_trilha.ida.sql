-- Trilha protegida: registro que não muda, encadeado por hash, com verificação guardada.
REVOKE UPDATE, DELETE, TRUNCATE ON auditoria FROM pct_app;
CREATE TRIGGER auditoria_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

-- O elo fica em outra tabela, gravada só pelo banco: a aplicação lê, mas não escreve.
CREATE TABLE auditoria_elos (
  posicao bigint PRIMARY KEY CHECK (posicao > 0),
  auditoria_id bigint NOT NULL UNIQUE REFERENCES auditoria,
  hash bytea NOT NULL CHECK (length(hash) = 32)
);
-- Cada campo leva o próprio tamanho na frente, para dois registros diferentes nunca darem o mesmo texto.
CREATE FUNCTION auditoria_hash(anterior bytea, pos bigint, a auditoria) RETURNS bytea LANGUAGE sql IMMUTABLE SET search_path = pct AS $$
  SELECT sha256(anterior || convert_to((SELECT string_agg(octet_length(v) || ':' || v, '' ORDER BY n) FROM unnest(ARRAY[pos::text, a.id::text,
    (extract(epoch FROM a.quando) * 1000000)::bigint::text, coalesce(a.conta_id::text, ''), a.acao, a.alvo, a.resultado, a.detalhe, a.ip, a.navegador, a.rota, a.pedido])
    WITH ORDINALITY x(v, n)), 'UTF8')) $$;
CREATE FUNCTION encadear_auditoria() RETURNS trigger LANGUAGE plpgsql SECURITY DEFINER SET search_path = pct, pg_temp AS $$
DECLARE u auditoria_elos;
BEGIN
  PERFORM pg_advisory_xact_lock(727008); -- uma gravação por vez, só no instante de confirmar a transação
  SELECT * INTO u FROM auditoria_elos ORDER BY posicao DESC LIMIT 1;
  INSERT INTO auditoria_elos VALUES (coalesce(u.posicao, 0) + 1, NEW.id, auditoria_hash(coalesce(u.hash, ''), coalesce(u.posicao, 0) + 1, NEW));
  RETURN NULL;
END $$;
REVOKE EXECUTE ON FUNCTION encadear_auditoria() FROM PUBLIC;
DO $$ -- os registros atuais entram na ordem em que foram numerados
DECLARE a auditoria; h bytea := ''; n bigint := 0;
BEGIN
  FOR a IN SELECT * FROM auditoria ORDER BY id LOOP
    n := n + 1; h := auditoria_hash(h, n, a);
    INSERT INTO auditoria_elos VALUES (n, a.id, h);
  END LOOP;
END $$;
-- Adiado para o fim da transação: a trava não cruza com as travas das ações, e a ordem é a de confirmação.
CREATE CONSTRAINT TRIGGER auditoria_encadear AFTER INSERT ON auditoria DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION encadear_auditoria();
CREATE TRIGGER auditoria_elos_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria_elos FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();

CREATE TABLE auditoria_verificacoes (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  quando timestamptz NOT NULL,
  conta_id bigint REFERENCES contas, -- vazio: verificação diária
  conferidos bigint NOT NULL,
  posicao bigint NOT NULL, -- último elo conferido e o hash dele: denuncia quem cortar o fim da trilha
  hash bytea NOT NULL,
  divergente bigint, -- primeiro registro que não confere; vazio quando está íntegra
  motivo text NOT NULL DEFAULT '' CHECK (motivo IN ('','alterado','excluido','sem_elo','fim_cortado')),
  CHECK ((divergente IS NULL) = (motivo = ''))
);
CREATE TRIGGER auditoria_verificacoes_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON auditoria_verificacoes FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
INSERT INTO tarefas VALUES ('verificar_auditoria', '2000-01-01');
GRANT SELECT ON auditoria_elos TO pct_app;
GRANT SELECT, INSERT ON auditoria_verificacoes TO pct_app;
