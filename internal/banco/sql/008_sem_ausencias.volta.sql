-- Recria a tabela vazia: os períodos apagados na ida não voltam.
CREATE TABLE ausencias (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  pessoa_id bigint NOT NULL REFERENCES pessoas,
  inicio date NOT NULL,
  fim date NOT NULL,
  conta_id bigint NOT NULL REFERENCES contas,
  CHECK (fim >= inicio AND fim - inicio <= 1100)
);
CREATE INDEX ausencias_pessoa ON ausencias (pessoa_id, inicio);
CREATE TRIGGER ausencias_propria BEFORE INSERT OR UPDATE ON ausencias
  FOR EACH ROW EXECUTE FUNCTION recusar_decisao_propria('conta_id');
GRANT SELECT, INSERT, DELETE ON ausencias TO pct_app;
