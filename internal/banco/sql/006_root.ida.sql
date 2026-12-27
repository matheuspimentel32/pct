-- Decisão do dono: a conta de emergência tem todas as permissões.
INSERT INTO papel_permissoes SELECT 'emergencia', codigo FROM permissoes ON CONFLICT DO NOTHING;
