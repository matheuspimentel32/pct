DELETE FROM papel_permissoes WHERE papel='emergencia' AND permissao NOT IN ('acesso.gerir','sistema.gerir','auditoria.ver');
