-- Limite de erros na troca de senha, configurável no painel. Os padrões são os que já valiam.
ALTER TABLE configuracao
  ADD senha_erros int NOT NULL DEFAULT 10 CHECK (senha_erros BETWEEN 3 AND 50),
  ADD senha_minutos int NOT NULL DEFAULT 15 CHECK (senha_minutos BETWEEN 5 AND 1440);
