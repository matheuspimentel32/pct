-- Cada conclusão guarda a validade em vigor quando foi registrada. Mudar o cadastro vale só para as próximas.
ALTER TABLE conclusoes ADD COLUMN validade int CHECK (validade BETWEEN 1 AND 3650);
UPDATE conclusoes c SET validade = t.validade FROM treinos t WHERE t.id = c.treino_id;
ALTER TABLE conclusoes ALTER COLUMN validade SET NOT NULL;
CREATE FUNCTION guardar_validade() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    SELECT validade INTO NEW.validade FROM treinos WHERE id = NEW.treino_id;
  ELSIF NEW.validade IS DISTINCT FROM OLD.validade THEN
    RAISE EXCEPTION 'registro imutável' USING ERRCODE = 'PCT02';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER conclusoes_validade BEFORE INSERT OR UPDATE ON conclusoes FOR EACH ROW EXECUTE FUNCTION guardar_validade();
