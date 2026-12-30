# Levar o PCT para a AWS

Roteiro para o Gate 5. **Nada daqui foi executado:** o sistema só rodou neste computador, com dados sintéticos. Fatos da AWS conferidos na documentação oficial em 2026-12-27.

## Banco: RDS para PostgreSQL

| Item | O que fazer | Por quê |
| --- | --- | --- |
| Versão | 18, a mesma dos testes. Em 2026-12-27 a mais nova no RDS era a 18.7 | As migrações foram ensaiadas na 18 |
| Criptografia | Ligar **na criação**, com chave KMS | Não dá para ligar depois na mesma instância |
| TLS | `rds.force_ssl=1`, padrão da versão 15 em diante | O PCT já recusa conexão sem `verify-full` |
| Rede | Sub-rede privada, sem acesso público; porta aberta só para o PCT | |
| Backup | Ligar os automáticos, definir a retenção e ensaiar a restauração | Pendência do Gate 5 |

O PCT não usa extensão nem superusuário. O usuário mestre do RDS roda isto uma vez, com senhas geradas e guardadas no Secrets Manager:

```sql
CREATE ROLE pct_migrator LOGIN PASSWORD '...';
CREATE ROLE pct_app LOGIN PASSWORD '...';
GRANT pct_migrator TO CURRENT_USER;
CREATE DATABASE pct OWNER pct_migrator;
-- conectado ao banco pct:
REVOKE ALL ON DATABASE pct FROM PUBLIC;
GRANT CONNECT ON DATABASE pct TO pct_app;
REVOKE CREATE ON SCHEMA public FROM PUBLIC;
CREATE SCHEMA pct AUTHORIZATION pct_migrator;
GRANT USAGE ON SCHEMA pct TO pct_app;
```

Certificado do servidor: baixar https://truststore.pki.rds.amazonaws.com/global/global-bundle.pem e apontar `sslrootcert` para ele. A documentação exemplifica `verify-full` com o certificado de uma autoridade só; o pacote completo deve servir, mas confirme no primeiro teste.

## Programa

Um binário só, sem dependência do sistema: `CGO_ENABLED=0 go build -trimpath -o pct ./cmd/pct`. Não gere nem leve o `cmd/simulador`.

| Variável | Conteúdo |
| --- | --- |
| `PCT_DB_URL` | `postgres://pct_app:...@<rds>:5432/pct?sslmode=verify-full&sslrootcert=/caminho/global-bundle.pem` |
| `PCT_MIGRAR_DB_URL` | Igual, com `pct_migrator`. **Só na hora de migrar**, nunca no serviço |
| `PCT_CHAVE` | 32 bytes em base64 (`openssl rand -base64 32`). Cifra o segredo do SSO. Perdeu, precisa cadastrar o segredo de novo |
| `PCT_URL` | Endereço público com `https://`. Liga cookie seguro e HSTS |
| `PCT_ARQUIVOS` | Pasta de vídeos, PDFs e anexos, em disco cifrado |
| `PCT_ANTIVIRUS` | Endereço do `clamd`: `unix:/run/clamav/clamd.ctl` ou `tcp:10.0.1.20:3310`. Vazio, **todo envio de arquivo é recusado** |
| `PCT_ENDERECO` | Onde ouvir. Padrão `127.0.0.1:8090` |
| `PCT_PROXIES` | Faixas de rede do balanceador, para o limite de login usar o endereço real de quem acessa |

`PCT_AMBIENTE`, `PCT_ENTRA_URL` e `PCT_GRAPH_URL` são só de teste e não devem existir em produção.

- HTTPS termina no balanceador, com redirecionamento de HTTP. O PCT não fica exposto direto.
- Segredos no Secrets Manager, entregues como variável de ambiente. Nunca em imagem ou repositório.
- Com mais de uma instância, `PCT_ARQUIVOS` precisa ser compartilhada (EFS cifrado). As tarefas em segundo plano já se coordenam pelo banco.
- Saída de rede só para o banco, `login.microsoftonline.com` e `graph.microsoft.com`, e do `freshclam` para `database.clamav.net`.
- `/saude` responde 200 com o banco no ar e 503 sem ele. O log sai em JSON na saída de erro.

## Antivírus

Todo arquivo enviado passa pelo ClamAV (`clamd`) antes de ser guardado. Sem resposta, com erro ou acima do limite, o PCT recusa.

1. No mesmo servidor do PCT: `sudo apt install clamav-daemon clamav-freshclam`. O `freshclam` atualiza as assinaturas sozinho e precisa de saída para `database.clamav.net`.
2. Juntar as opções de `implantacao/clamd.conf` ao `/etc/clamav/clamd.conf`, trocando as que já existirem. **`AlertExceedsMax yes` é obrigatória:** o padrão responde "limpo" ao arquivo grande demais, que não foi verificado.
3. `sudo systemctl restart clamav-daemon` e apontar `PCT_ANTIVIRUS` para o socket (`LocalSocket` do mesmo arquivo). O usuário do PCT precisa poder usar o socket.
4. Em **Configurações, Antivírus**, clicar em **Conferir agora**. A tela mostra a data das assinaturas e envia o EICAR, o arquivo de teste padrão, que não faz mal.

- **O `clamd` não tem senha nem criptografia.** Prefira o socket local. Em outro servidor, só na rede interna, com o grupo de segurança aceitando apenas o PCT. O PCT recusa endereço público.
- Reserve 2 GB de memória para ele: com as assinaturas oficiais ocupa cerca de 1 GB, e pode dobrar durante a atualização. O disco temporário guarda uma segunda cópia de cada vídeo durante a verificação.
- **Tempo do balanceador:** a resposta de um vídeo de 500 MB só sai depois da verificação, que levou de 30 a 60 segundos neste computador e pode chegar a cinco minutos. O padrão do ALB, 60 segundos sem dados, corta o envio: use 360.
- Arquivos guardados antes do antivírus ficam bloqueados e são verificados aos poucos, a partir do primeiro minuto.
- Alertar no SIEM: `arquivo.bloquear` e `arquivo.retirar` (gravidade 9) e `antivirus.conferir` com resultado `falha` (8).
- Antivírus reduz o risco, não elimina: ameaça nova pode passar. Os outros controles (tipo conferido, download como anexo, CSP) continuam valendo.

## Entra ID

1. Registrar um aplicativo de um locatário só, com retorno `https://<endereço>/sso/retorno`.
2. Permissões de aplicativo no Graph, com consentimento do administrador: as listadas na tela **Login corporativo (SSO)** e, para e-mail, `Mail.Send`.
3. **Restringir o `Mail.Send` à caixa remetente** no Exchange Online. Sem isso, o aplicativo consegue enviar por qualquer caixa da empresa.
4. Criar os quatro grupos, exigir MFA por acesso condicional e anotar o vencimento do segredo.

## Ordem da implantação

1. Backup do banco, se já houver dados.
2. `pct migrar` com `pct_migrator`.
3. `pct servir`, com o balanceador aberto só para o seu IP. A conta inicial é `root`, senha `root`.
4. Entrar na mesma hora e trocar a senha, que é a única coisa permitida nesse momento. Guardar a nova no cofre.
5. Configurar o SSO, testar e ativar. Só então abrir o endereço para a rede da empresa. **Empresa sem SSO:** pule esta etapa e cadastre os usuários em **Colaboradores, Novo usuário**. Nesse modo o PCT não envia e-mail, e o acesso é só com senha: prefira deixá-lo na rede interna.
6. Ligar o envio ao SIEM em **Configurações, Envio ao SIEM**, e criar no SIEM o alerta para a ação `login.root`.

## Trilha de auditoria

O usuário da aplicação (`pct_app`) só insere e lê a auditoria. Alterar, excluir e truncar é negado a ele por permissão e, a qualquer usuário, por gatilho. Cada registro leva um hash que inclui o do anterior, conferido todo dia e pelo botão **Verificar integridade**, em Auditoria.

**Limite que continua existindo:** o superusuário do banco e o dono das tabelas (`pct_migrator`) conseguem desligar os gatilhos, mudar registros e refazer todos os hashes. No RDS, isso inclui o usuário mestre. Por isso:

- A senha do `pct_migrator` e a do usuário mestre ficam no cofre, fora do servidor da aplicação, e são usadas só na migração.
- **A cópia no SIEM é a proteção complementar.** Cada registro vai com o número, a posição e o hash (`chainPosition` e `chainHash`). Quem suspeitar de alteração compara o hash do SIEM com o da tela de Auditoria: se diferem, o banco foi mexido depois do envio.
- Alertar no SIEM a ação `auditoria.verificar` com resultado `falha`, que sai com gravidade 10.

## SIEM

| Ferramenta | Formato | Forma de envio | O que preparar |
| --- | --- | --- | --- |
| IBM QRadar | LEEF 2.0 | Syslog com TLS, porta 6514 | Fonte de log do protocolo TLS Syslog; o identificador da origem é o nome do endereço do PCT |
| Microsoft Sentinel | CEF | Syslog com TLS | Servidor Linux com rsyslog e o conector CEF via AMA |
| Splunk | JSON do Splunk | HTTPS para `/services/collector/event` | Cabeçalho `Authorization`, valor `Splunk <chave>` |
| Google SecOps | JSON por linha | HTTPS | Feed do tipo webhook; cabeçalhos `X-goog-api-key` e `X-Webhook-Access-Key` |

A saída do PCT para o SIEM precisa estar liberada no grupo de segurança. **Não verificado:** nenhum desses produtos foi testado de verdade; os formatos seguem a documentação dos fabricantes.

Para voltar uma versão: `pct migrar <número>` e o binário anterior. A volta apaga os dados das tabelas que a ida criou.

## Restauração

Ensaiada localmente com `scripts/local.sh ensaio`: restaura em outro banco e compara linhas e arquivos. Na AWS:

1. Restaurar o banco no RDS e a pasta de arquivos do mesmo momento ou de um posterior.
2. Apontar `PCT_DB_URL` para o banco restaurado.
3. `pct encerrar-sessoes` e `pct root`, porque sessões e senha do backup não podem voltar a valer. Se o backup for de quando ainda não havia SSO, os usuários locais voltam com as senhas daquele dia: ative o SSO de novo, ou gere novas provisórias. O segundo fator deles só funciona com a mesma `PCT_CHAVE`; sem ela, redefina o de cada um.
