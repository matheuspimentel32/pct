# Plano: segundo fator dos usuários locais

Origem: pedido do dono em 2026-12-28, "Pode habilitar MFA para usuários locais". **Situação: Gates 1 e 3 aprovados em 2026-12-28, com "Aprovo sem a root"; programado e verificado.** Zona proibida: autenticação, migração e segredos.

## Desenho

- **Código de aplicativo autenticador** (TOTP, RFC 6238: 6 dígitos, 30 segundos). Funciona com Microsoft Authenticator, Google Authenticator e outros, sem internet e sem e-mail.
- **Obrigatório** para todo usuário local, sem opção de desligar. Quem ainda não tem cadastra no próximo login, depois de trocar a senha provisória.
- **Root fora**, por decisão do dono: continua só com senha.
- **Quem entra pela Microsoft não muda.** O segundo fator dele é o do Entra.
- **Um ponto só de bloqueio:** a sessão nasce incompleta, e `atender` (`rotas.go`), que já barra quem precisa trocar a senha, só libera o resto depois do código. Sessão incompleta não mostra nome nem menu e recebe token novo quando se completa. A que espera o código vale 5 minutos; a que espera o cadastro segue os limites normais de sessão.
- **Ordem no login:** senha, código (se já cadastrado), troca da senha provisória, cadastro (se faltar). Entrar de novo só com a senha recomeça um cadastro que ficou no meio.
- **Segredo cifrado** no cofre que já existe (AES-256-GCM), amarrado à conta. Nunca vai para log, auditoria ou SIEM.
- **QR code** gerado no servidor, em SVG, com código próprio e sem biblioteca nova. A chave em texto aparece ao lado. Nada é enviado a site externo.
- **Dez códigos de recuperação**, de uso único, mostrados uma vez. No banco fica só o resumo com chave.
- **Sem dependência nova:** não há Gate 2.

## Telas e rotas

| Rota | Quem | O que faz |
| --- | --- | --- |
| `GET`/`POST /entrar/codigo` | sessão incompleta | Pede o código do aplicativo ou um de recuperação |
| `GET`/`POST /segundo-fator` | o próprio usuário local. Root e quem entra pela Microsoft recebem "não encontrado" | Cadastra e mostra os códigos de recuperação. Para trocar de celular, exige senha e código atual; o antigo vale até o novo ser confirmado |
| `POST /pessoas/{id}/segundo-fator` | `acesso.gerir` | Apaga o segundo fator de quem perdeu o celular e encerra as sessões. Nunca o próprio |

Redefinir a senha **não** apaga o segundo fator: são dois botões e dois registros na auditoria.

## Regras e casos de borda

- **Código repetido** é recusado, mesmo em dois envios simultâneos: o banco guarda o último intervalo usado. Aceita um intervalo antes e um depois, por diferença de relógio.
- **Tentativas:** 10 códigos errados por conta em 15 minutos, de qualquer origem. Só conta quem já acertou a senha.
- **Perdeu celular e códigos:** a administração redefine.
- **Administrador único que perde tudo:** a root redefine.
- **Ativar o SSO** apaga o segundo fator dos usuários locais, junto com a senha.
- **Confirmar um cadastro ou uma troca** encerra as outras sessões da conta e troca os códigos de recuperação.
- **Desligamento** encerra a sessão como hoje. Se a pessoa voltar, o segundo fator continua valendo.
- **Auditoria e SIEM:** cadastro, troca, código errado, bloqueio, uso de código de recuperação e redefinição.

## Migração 012

Ensaiada em 2026-12-28 num banco temporário, com root, usuário local e pessoa do SSO: contas preservadas, e o schema depois da volta é idêntico ao anterior.

Ida:

```sql
-- Segundo fator dos usuários locais, que entram com senha do PCT. A root não usa, por decisão do dono do projeto.
-- "novo" é o segredo que ainda espera o primeiro código certo.
CREATE TABLE segundo_fator (
  conta_id bigint PRIMARY KEY REFERENCES contas ON DELETE CASCADE,
  segredo bytea,
  novo bytea,
  ultimo_passo bigint NOT NULL DEFAULT 0,
  ativado_em timestamptz,
  CHECK (segredo IS NOT NULL OR novo IS NOT NULL),
  CHECK ((segredo IS NULL) = (ativado_em IS NULL))
);
CREATE TABLE codigos_recuperacao (
  conta_id bigint NOT NULL REFERENCES segundo_fator ON DELETE CASCADE,
  codigo bytea NOT NULL CHECK (length(codigo) = 32),
  usado_em timestamptz,
  PRIMARY KEY (conta_id, codigo)
);
-- As sessões já abertas ficam em false: o usuário local passa a precisar do código. A root e quem entra pela Microsoft não dependem disto.
ALTER TABLE sessoes ADD segundo_fator boolean NOT NULL DEFAULT false;
GRANT SELECT, INSERT, UPDATE, DELETE ON segundo_fator, codigos_recuperacao TO pct_app;
```

Volta:

```sql
-- A versão anterior trataria como completa uma sessão que ainda espera o código: por isso elas são encerradas.
DELETE FROM sessoes WHERE conta_id IN (SELECT id FROM contas WHERE senha IS NOT NULL);
ALTER TABLE sessoes DROP segundo_fator;
DROP TABLE codigos_recuperacao;
DROP TABLE segundo_fator;
```

- **Efeito da ida:** nenhum dado muda. O usuário local que estiver logado terá de cadastrar o segundo fator na página seguinte.
- **Rollback:** backup, `pct migrar 11` com a versão nova e só então o programa antigo. A ordem importa: o programa antigo trataria uma sessão incompleta como completa.
- **O que a volta não recupera:** os segundos fatores. Todos voltam a entrar só com senha, e quem usa senha precisa entrar de novo.

## Arquivos

- **Novos:** `internal/seguranca/totp.go`, `internal/regras/qr.go`, `internal/web/segundo_fator.go`, telas, testes e `sql/012_segundo_fator.*.sql`
- **Alterados:** `acesso.go`, `sessao.go`, `sso.go`, `rotas.go`, `rotas_lista.go`, `pedido.go`, `menu.go`, `pessoas.go`, `registro.go`, `usuarios.go`, quatro telas e o estilo, os dois dicionários, `scripts/ataque-web.py` e os documentos
- **Fora do repositório:** `testes/roteiro-pct.md`, com os passos novos

## Como verificar

- Vetores oficiais da RFC 6238; QR lido por um leitor independente, além do celular do dono.
- Sessão incompleta contra todas as rotas; código repetido, vencido, de outra conta e simultâneo; bloqueio; recuperação usada duas vezes; troca abandonada no meio; ativação do SSO.
- Cada trava desligada uma a uma, ataque web nos dois modos, telas em 7 tamanhos e 2 idiomas, `scripts/verificar.sh`.

## O que a verificação mostrou, em 2026-12-28

- Migração: ida, volta e contas preservadas, também nos testes automáticos.
- **29 travas desligadas uma a uma:** 26 derrubam algum teste. As outras 3 são redundantes com outra trava: permissão na sessão incompleta (a rota já barra), estado do cadastro (a sessão já foi encerrada) e código de recuperação de outra conta (a consulta já filtra pela conta).
- **Ataque web em cópias:** 890 com SSO e 1.136 sem SSO, nenhum passou.
- **Telas:** cadastro, códigos, pedido do código e ficha, em 7 tamanhos e 2 idiomas, sem problema.
- **QR code** das telas reais lido por um leitor independente, com a chave certa.
- **Não verificado:** leitura por um celular e um aplicativo reais; revisão do código por outra pessoa.

## Suposições

1. O segundo fator é pedido em todo login, sem "confiar neste aparelho".
2. Passkey e chave física ficam para depois: resistem a phishing, o que o código do aplicativo não faz, mas exigem HTTPS e mais código.
3. O relógio do servidor é sincronizado. Com mais de 30 segundos de diferença, os códigos podem falhar.

## Riscos que restam

- A root continua só com senha e tem todas as permissões. Decisão do dono.
- Até o primeiro acesso, a conta está protegida só pela senha: quem a tiver pode cadastrar o próprio celular. A provisória vale 7 dias.
- Um site falso pode pedir senha e código e usá-los na hora.
- Quem administra ainda pode redefinir senha **e** segundo fator de alguém e entrar no lugar dela. São dois registros na auditoria, e o alerta no SIEM continua no Gate 5.
- Quem souber a senha de alguém pode bloquear o login dela por 15 minutos, errando códigos de propósito.
- Se a `PCT_CHAVE` for perdida, ninguém passa pelo código: a root entra só com senha e redefine o segundo fator de cada um.
