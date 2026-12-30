# Plano: participação, datas do ciclo reaberto, tela Participantes e provas

Origem: pedido do dono em 2026-12-30, com cinco itens. **Situação: Gates 1 e 3 aprovados em 2026-12-30; os cinco itens estão prontos e aguardam o Gate 4.** Backup anterior à recriação: `.dados/backup-antes-742b65f`, restaurado e conferido. Zonas proibidas: migração e regra de participação. Nenhuma permissão nova e nenhuma biblioteca nova.

## Desenho

**1. Sem pontos para quem não participa.** A checagem entra em `lancar`, por onde passam todas as origens, e também no banco. Vale a participação do momento do registro.

| Origem | O que acontece |
| --- | --- |
| Treinamento, questionário e presença importada | A conclusão e a nota ficam gravadas, sem pontos. Quem registra vê o aviso |
| Resultado de phishing | O resultado fica gravado, porque conta no painel, sem pontos |
| Reporte validado | A decisão fica gravada, sem pontos, com aviso |
| Ação da administração | Recusada por inteiro, com os nomes de quem não participa. Nada é gravado |
| Ajuste manual, inclusive negativo | Recusado |
| Contestação aceita | Recusada quando dá pontos; dá para responder recusando |
| Estorno | Continua permitido: corrige um ponto antigo |

Pontos já lançados ficam no histórico.

**2. Datas do ciclo reaberto.** Na tela Fechamentos, só com o ciclo reaberto: novas datas e justificativa obrigatória. Só as datas mudam; nome e exclusão continuam bloqueados. As versões fechadas guardam as datas delas. A mudança aparece na tela e na auditoria, com o antes e o depois. Se a data final nova ainda não passou, o ciclo volta a "Em andamento"; senão, segue "Aguardando fechamento". Ciclos não podem se sobrepor.

**3. Participantes.** Em Configurações, Security Champions, com a permissão `champions.gerir` (hoje Administrador e root). Colunas: nome, departamento, regra da pessoa (segue o departamento, sempre participa, nunca participa) e situação final, com o motivo. Filtros por nome, departamento, regra e situação. Em lote: marcar pessoas, escolher a regra e aplicar; um registro de auditoria por pessoa. Ninguém altera a própria participação.

**5. Demonstração.** Backup conferido e base recriada por último, já com a versão nova e dados que respeitam a regra 1.

## Migração 017, ida

```sql
-- Quem não participa do Security Champions não recebe ponto novo, de nenhuma origem. Estorno é correção e continua valendo.
CREATE FUNCTION participa(bigint) RETURNS boolean LANGUAGE sql STABLE SET search_path = pct AS
$$ SELECT p.situacao = 'ativo' AND CASE p.ranking WHEN 'fora' THEN false WHEN 'dentro' THEN true ELSE NOT coalesce(a.fora_ranking, false) END
   FROM pessoas p LEFT JOIN areas a ON a.id = p.area_id WHERE p.id = $1 $$;
CREATE FUNCTION exigir_participacao() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF NEW.estorno_de IS NULL AND participa(NEW.pessoa_id) IS NOT TRUE THEN
    RAISE EXCEPTION 'pessoa fora do Security Champions' USING ERRCODE = 'PCT04';
  END IF;
  RETURN NEW;
END $$;
CREATE TRIGGER lancamentos_participacao BEFORE INSERT ON lancamentos FOR EACH ROW EXECUTE FUNCTION exigir_participacao();

-- Datas de um ciclo reaberto: cada mudança fica registrada, com o antes, o depois e a justificativa.
CREATE TABLE ciclo_datas (
  id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  ciclo_id bigint NOT NULL REFERENCES ciclos,
  inicio_antes date NOT NULL,
  fim_antes date NOT NULL,
  inicio date NOT NULL,
  fim date NOT NULL CHECK (fim >= inicio),
  alterado_em timestamptz NOT NULL,
  alterado_por bigint NOT NULL REFERENCES contas,
  justificativa text NOT NULL CHECK (length(justificativa) BETWEEN 1 AND 2000)
);
CREATE TRIGGER ciclo_datas_imutavel BEFORE UPDATE OR DELETE OR TRUNCATE ON ciclo_datas FOR EACH STATEMENT EXECUTE FUNCTION recusar_alteracao();
GRANT SELECT, INSERT ON ciclo_datas TO pct_app;

-- Ciclo que já foi fechado: enquanto estiver reaberto, só as datas mudam. Excluir continua proibido.
CREATE OR REPLACE FUNCTION proteger_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE ciclo_id = OLD.id) THEN
    IF TG_OP = 'UPDATE' AND NOT ciclo_fechado(OLD.id) AND to_jsonb(NEW) - 'inicio' - 'fim' = to_jsonb(OLD) - 'inicio' - 'fim' THEN
      RETURN NEW;
    END IF;
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END $$;
```

## Migração 017, volta

```sql
-- Recusa voltar depois da primeira mudança de datas: a versão anterior não sabe guardar a justificativa.
DO $$ BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_datas) THEN
    RAISE EXCEPTION 'há ciclo reaberto com datas alteradas: a versão anterior não sabe representá-lo';
  END IF;
END $$;
CREATE OR REPLACE FUNCTION proteger_ciclo() RETURNS trigger LANGUAGE plpgsql SET search_path = pct AS $$
BEGIN
  IF EXISTS (SELECT 1 FROM ciclo_fechamentos WHERE ciclo_id = OLD.id) THEN
    RAISE EXCEPTION 'ciclo já fechado' USING ERRCODE = 'PCT03';
  END IF;
  RETURN CASE WHEN TG_OP = 'DELETE' THEN OLD ELSE NEW END;
END $$;
DROP TABLE ciclo_datas;
DROP TRIGGER lancamentos_participacao ON lancamentos;
DROP FUNCTION exigir_participacao();
DROP FUNCTION participa(bigint);
```

Ensaio em 2026-12-30, numa cópia e em transação desfeita: ida, volta e ida sem erro; ponto para quem não participa, troca de nome e exclusão de ciclo reaberto recusados; datas alteradas sem mudar a versão fechada.

## Item 4: provas (2026-12-30, cópia da versão 0175737, ClamAV 1.5.5 com assinaturas oficiais)

**Auditoria, direto no banco**

```text
pct_app=> SELECT current_user, (SELECT tableowner FROM pg_tables WHERE schemaname='pct' AND tablename='auditoria') AS dono, count(*) AS registros FROM pct.auditoria
pct_app|pct_migrator|4
pct_app=> SELECT string_agg(privilege_type, ', ') FROM information_schema.role_table_grants WHERE grantee='pct_app' AND table_schema='pct' AND table_name='auditoria'
INSERT, SELECT
pct_app=> UPDATE pct.auditoria SET acao='adulterado' WHERE id=1
ERROR:  permission denied for table auditoria
pct_app=> DELETE FROM pct.auditoria WHERE id=1
ERROR:  permission denied for table auditoria
pct_app=> TRUNCATE pct.auditoria
ERROR:  permission denied for table auditoria
pct_app=> TRUNCATE pct.auditoria CASCADE
ERROR:  permission denied for table auditoria
pct_app=> SELECT count(*) AS registros, count(*) FILTER (WHERE acao='adulterado') AS adulterados FROM pct.auditoria
4|0
--- segunda barreira: a mesma tentativa com o usuário das migrações, que é o dono da tabela
pct_migrator=> UPDATE pct.auditoria SET acao='adulterado' WHERE id=1
ERROR:  registro imutável
pct_migrator=> DELETE FROM pct.auditoria WHERE id=1
ERROR:  registro imutável
pct_migrator=> TRUNCATE pct.auditoria CASCADE
ERROR:  registro imutável
```

**ClamAV parado e religado**

Na segunda parte, a planilha foi até a prévia e o logo foi recusado por falta de um campo no roteiro; repetido com o campo, foi aceito.

```text
clamd parado (processo 898559 encerrado)
[ClamAV parado] arquivos no disco: 31; em quarentena: 0
  anexo de reporte (TXT)       HTTP 303: O arquivo não foi enviado porque o antivírus está indisponível. Tente mais tarde. A administração já recebeu um alerta.
  vídeo (MP4)                  HTTP 303: O arquivo não foi enviado porque o antivírus está indisponível. Tente mais tarde. A administração já recebeu um alerta.
  material (PDF)               HTTP 303: O arquivo não foi enviado porque o antivírus está indisponível. Tente mais tarde. A administração já recebeu um alerta.
  planilha de phishing (CSV)   HTTP 303: O arquivo não foi enviado porque o antivírus está indisponível. Tente mais tarde. A administração já recebeu um alerta.
  logo (PNG)                   HTTP 303: O arquivo não foi enviado porque o antivírus está indisponível. Tente mais tarde. A administração já recebeu um alerta.
[ClamAV parado] arquivos no disco: 31; em quarentena: 0
  tela Antivírus: rência feita. O resultado está abaixo. ← Configurações Antivírus Todo arquivo enviado passa pelo ClamAV antes de ser guardado. Sem resposta do antivírus, o envio é recusado. O antivírus não respondeu. Nenhum arquivo é aceito até ele voltar. Situação Indisponível Desde 30/12/2026 14:10 Data
  alerta na tela inicial: ['Antivírus indisponível desde 30/12/2026 14:10. Os arquivos enviados estão sendo recusados. Ver detalhes', '5 arquivos foram recusados sem verificação nas últimas 24 horas. Ver detalhes']
  auditoria: antivirus.conferir | falha | motivo: conexao
  auditoria: arquivo.recusar | falha | arquivo: l.png; SHA-256: d68523838ab1b211fcc11243f8e4b806b6e3e0411392bd27179fcbeda184cb93; motivo: conexao
  auditoria: arquivo.recusar | falha | arquivo: p.csv; SHA-256: c8c19ec02a2b8cb4d01e4360f00717a024b8ee8f40f53bdfddc23ea073aa2c95; motivo: conexao
  auditoria: arquivo.recusar | falha | arquivo: m.pdf; SHA-256: cfa3181c1ee36e8bce5e39f84959f4558ea7ba32c0e4539a8ab3c8ce8c716ec6; motivo: conexao
  auditoria: arquivo.recusar | falha | arquivo: v.mp4; SHA-256: 8904baa81b99790bf15cece638925f95489ff5acd666e67f28e966f2a423fd14; motivo: conexao
  auditoria: arquivo.recusar | falha | arquivo: a.txt; SHA-256: 935e3a397f7a6e736effffa0a4dd61d1073725939f7fca98899c4f3e6d07c59b; motivo: conexao
[ClamAV de volta] arquivos no disco: 31; em quarentena: 0
  anexo de reporte (TXT)       HTTP 303: Reporte enviado. Obrigado por avisar.
  vídeo (MP4)                  HTTP 303: Material enviado.
  material (PDF)               HTTP 303: Material enviado.
  planilha de phishing (CSV)   HTTP 303: Verificando arquivo. Um vídeo grande pode levar alguns minutos. Não feche esta tela.
  logo (PNG)                   HTTP 303: Selecione uma opção válida.
[ClamAV de volta] arquivos no disco: 32; em quarentena: 0
  tela Antivírus: rência feita. O resultado está abaixo. ← Configurações Antivírus Todo arquivo enviado passa pelo ClamAV antes de ser guardado. Sem resposta do antivírus, o envio é recusado. Situação Funcionando Data das assinaturas 30/12/2026 Versão ClamAV 1.5.5 Última conferência 30/12/2026 14:11 Conferi
  alerta na tela inicial: ['5 arquivos foram recusados sem verificação nas últimas 24 horas. Ver detalhes']
```

**Vídeo de 499 MB e, acima do limite, de 501 MB**

```text
enviado: 499.0 MB (523239424 bytes); HTTP 303 em 104.8 s
mensagem: Material enviado.
memória máxima: pct 36 MB; clamd 1083 MB
baixado: HTTP 200, 523239424 bytes; SHA-256 igual: 4df2a809cbb90047137599cd1a5e5f4424223b9830e447933b4087df12366c29
trecho do meio do vídeo: HTTP 206 bytes 400000000-400000999/523239424
video-grande.mp4|523239424|2026-12-30 14:08:16.764074-03|ameaca=''|4df2a809cbb90047137599cd1a5e5f4424223b9830e447933b4087df12366c29
enviado: 501.0 MB (525336576 bytes); HTTP 303 em 8.0 s
mensagem: O arquivo passa do limite de 500 MB.
memória máxima: pct 37 MB; clamd 976 MB
```

O arquivo é um MP4 válido da demonstração, completado com dados aleatórios. **Não verificado:** um vídeo gravado de verdade desse tamanho, enviado pelo navegador por uma pessoa.
