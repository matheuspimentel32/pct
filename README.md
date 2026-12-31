# pct

PCT, Programa de Conscientização e Treinamento em segurança.

## Ver funcionando

Precisa de Linux ou WSL com Go 1.26.12, PostgreSQL 18 instalado (não precisa estar ligado), `openssl` e `curl`.

```
cd ~/projetos/pct
scripts/local.sh
```

Abra http://localhost:8090 e entre com a conta root: usuário `root`, senha `root`, com troca obrigatória no primeiro acesso.

- **O banco nasce só com a conta root.** Não há usuário de teste nem de exemplo: a root cadastra as pessoas em Colaboradores.
- Quem for cadastrado sem login corporativo precisa de um aplicativo autenticador no celular no primeiro acesso.
- Login da Microsoft: configure, teste e ative na tela de login corporativo.
- Perdeu a senha da root: `scripts/local.sh root`.
- Desligar: `scripts/local.sh parar`. Apagar tudo e recomeçar: `scripts/local.sh apagar`.

O antivírus sobe junto e usa cerca de 1 GB de memória. Se o ClamAV não estiver instalado, o script baixa os pacotes do Ubuntu para `~/.cache`, sem `sudo`, e as assinaturas oficiais (cerca de 110 MB). Com pouca memória: `PCT_LOCAL_ANTIVIRUS=minima scripts/local.sh`, que só reconhece o arquivo de teste.

Tudo fica em `.dados/`, fora do Git. O PostgreSQL do projeto usa a porta 55490 e não mexe em outro que já exista.

## Desenvolver

| Comando | Para quê |
| --- | --- |
| `git config core.hooksPath scripts/git-hooks` | Uma vez por cópia: barra segredo e push na `main` |
| `scripts/verificar.sh` | Tudo antes do commit: build, lint, testes com banco real, vulnerabilidades e segredos |
| `.github/workflows/verificar.yml` | O mesmo `scripts/verificar.sh`, no GitHub, a cada push e pull request |
| `scripts/ataque-web.py --banco-fora` | Ataque na ordem do OWASP Top 10. Rode com e sem login corporativo. Só roda numa cópia descartável (`PCT_LOCAL_ATAQUE=1`, `PCT_LOCAL_DADOS` e portas próprias), porque cria pessoas fictícias e deixa registros hostis nela |
| `scripts/local.sh ensaio` | Backup, restauração e comparação |

| Pasta | Conteúdo |
| --- | --- |
| `cmd/pct` | O programa |
| `internal/simulador`, `internal/demo` | Apoio dos testes automatizados. Não entra no programa |
| `internal/web` | Rotas, telas, textos e SQL |
| `internal/regras` | Prazos, validade e leitura de CSV e MP4 |
| `internal/banco` | Conexão e migrações |
| `internal/antivirus` | Conversa com o ClamAV |
| `implantacao` | Configuração do ClamAV |
| `internal/entra` | Login e diretório da Microsoft |

## Documentos

- `docs/spec.md`: pedido, respostas e suposições
- `docs/governance/gate-log.md`: estado atual e decisões
- `docs/governance/checklist-g5.md`: o que falta para uso real
- `docs/governance/owasp-web.md`: ataque web e resultado
- `docs/aws.md`: roteiro para a AWS
