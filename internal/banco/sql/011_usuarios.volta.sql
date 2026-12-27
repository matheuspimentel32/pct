-- Recusa voltar se houver usuário local: a versão anterior não sabe guardar a senha dele, e a pessoa ficaria sem acesso.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM contas WHERE pessoa_id IS NOT NULL AND senha IS NOT NULL) THEN
    RAISE EXCEPTION 'há usuários com senha no PCT: a versão anterior só conhece o login corporativo';
  END IF;
END $$;
ALTER TABLE contas DROP CONSTRAINT contas_provisoria;
ALTER TABLE contas DROP CONSTRAINT contas_check;
ALTER TABLE contas ADD CONSTRAINT contas_check CHECK (
  (pessoa_id IS NOT NULL AND login IS NULL AND senha IS NULL AND senha_estado IS NULL)
  OR (pessoa_id IS NULL AND login IS NOT NULL AND senha IS NOT NULL AND senha_estado IS NOT NULL));
ALTER TABLE contas DROP provisoria_ate;
