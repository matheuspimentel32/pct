-- Usuários locais: enquanto não há login corporativo ativo, a conta de uma pessoa pode ter senha própria.
ALTER TABLE contas ADD provisoria_ate timestamptz;
ALTER TABLE contas DROP CONSTRAINT contas_check;
ALTER TABLE contas ADD CONSTRAINT contas_check CHECK (
  (pessoa_id IS NOT NULL AND login IS NULL AND (senha IS NULL) = (senha_estado IS NULL) AND senha_estado IS DISTINCT FROM 'inicial')
  OR (pessoa_id IS NULL AND login IS NOT NULL AND senha IS NOT NULL AND senha_estado IS NOT NULL));
ALTER TABLE contas ADD CONSTRAINT contas_provisoria CHECK (provisoria_ate IS NULL OR senha_estado = 'provisoria');
