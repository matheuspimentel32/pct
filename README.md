# pct

PCT, Programa de Conscientização e Treinamento em segurança. Projeto de teste, somente com dados sintéticos.

## Ver funcionando

Precisa de Linux ou WSL com Go 1.26.12, PostgreSQL 18 instalado (não precisa estar ligado), `openssl` e `curl`.

```
cd ~/projetos/pct
scripts/local.sh
```

Abra http://localhost:8090, clique em **Entrar com a Microsoft** e escolha uma pessoa fictícia:

| Pessoa | Perfil |
| --- | --- |
| Ana Exemplo | Administrador |
| Fábio Simulado | Administrador de Conteúdo |
| Carla Modelo | Visualizador |
| Elisa Fictícia | Colaborador |
| Tadeu Sem Acesso | Fora do programa: vê a recusa |

- Conta root: usuário `root`, senha `root`, com troca obrigatória no primeiro acesso. Se perder a nova senha: `scripts/local.sh root`.
- Empresa sem login corporativo: crie outra cópia com `PCT_LOCAL_SEM_SSO=1` e outras portas (exemplo em `scripts/ataque-web.py`). Os usuários são cadastrados em Colaboradores e, no primeiro acesso, precisam de um aplicativo autenticador no celular.
- E-mails que o sistema "enviou": http://localhost:8091. Eles só saem de segunda a sexta, das 8h às 18h, depois de ativados em Configurações.
- Desligar: `scripts/local.sh parar`. Apagar tudo e recomeçar: `scripts/local.sh apagar`.

O antivírus sobe junto e usa cerca de 1 GB de memória. Se o ClamAV não estiver instalado, o script baixa os pacotes do Ubuntu para `~/.cache`, sem `sudo`, e as assinaturas oficiais (cerca de 110 MB). Com pouca memória: `PCT_LOCAL_ANTIVIRUS=minima scripts/local.sh`, que só reconhece o arquivo de teste.

Tudo fica em `.dados/`, fora do Git. O PostgreSQL do projeto usa a porta 55490 e não mexe em outro que já exista.

## Desenvolver

| Comando | Para quê |
| --- | --- |
| `git config core.hooksPath scripts/git-hooks` | Uma vez por cópia: barra segredo e push na `main` |
| `scripts/verificar.sh` | Tudo antes do commit: build, lint, testes com banco real, vulnerabilidades e segredos |
| `.github/workflows/verificar.yml` | O mesmo `scripts/verificar.sh`, no GitHub, a cada push e pull request |
| `scripts/ataque-web.py --banco-fora` | Ataque na ordem do OWASP Top 10. Rode com e sem login corporativo. Só roda numa cópia (`PCT_LOCAL_DADOS` e portas próprias), porque deixa registros hostis nos dados |
| `scripts/local.sh ensaio` | Backup, restauração e comparação |

| Pasta | Conteúdo |
| --- | --- |
| `cmd/pct` | O programa |
| `cmd/simulador`, `internal/simulador`, `internal/demo` | Entra ID de mentira e dados fictícios. Só para teste |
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
