# OoT Companion

Companion de segunda tela para o **Ocarina of Time remake (Switch 2) rodando no Hookshot**, no navegador. Mostra o que já foi pego e o que falta: pedaços e recipientes de coração, Skulltulas Douradas, feijões, Grandes Fadas, masmorras, grutas e fontes de fadas, e todas as outras categorias dos 100%.

Um binário Go (biblioteca padrão + o pacote da bandeja), com a página (HTML + JS + CSS sem framework), os ícones e os dados embutidos. Nunca escreve no jogo nem nos saves.

## Como ele lê o progresso

1. **Saves** (sempre): segue o `progress.sav` mais novo (`~/.local/share/hookshot/save/<id>/slot_*`) e atualiza a página na hora em que o jogo salva.
2. **Memória do jogo** (quando o companion abre o jogo): lê as tabelas de progresso direto da memória, só leitura (`/proc/<pid>/mem`), **a cada 1 s** por padrão (tempo real). Cada leitura é uma cópia das tabelas (de centenas de KB a poucos MB): o jogo nunca é pausado nem "anexado" (não é ptrace), então não atrapalha o jogo. Se quiser menos, mude na ⚙ ou com `-every` (`30s`, `5m`…); o botão **↻ Ler agora** lê na hora, e a página mostra a última leitura e a próxima.

A parte mais pesada é só a primeira busca pelas tabelas, logo depois de abrir o jogo: ele lê um pedaço da memória por vez até achar; se ainda não achou (tela de título), tenta de novo em no máximo 30 s. Se o jogo for aberto por um wrapper, AppImage ou script que faz `exec`, o companion percebe a troca de programa e reabre a memória do processo novo.

Por que ele abre o jogo: no CachyOS (Yama `ptrace_scope = 1`) um programa só pode ler a memória dos processos que ele mesmo iniciou. Abrindo o jogo pelo companion, nada precisa ser mudado no sistema. O jogo roda no próprio grupo de processos: fechar o companion não fecha o jogo.

A memória só é usada quando concorda com o save mais novo (mesmo jogo, mesmo arquivo); na tela de título ou em outro arquivo, a página mostra o save. Ao fechar o jogo, volta para o save.

## Uso

Do código, com Go instalado (`sudo pacman -S --needed go`):

```bash
./run.sh -game ~/Games/Hookshot     # compila se o código mudou e abre; as opções vão para o companion
./build.sh                          # só compila: dist/oot-companion
./build-release.sh                  # os pacotes da release: dist/release/*.tar.gz + SHA256SUMS
```

Com o binário (pacote da release):

```bash
./oot-companion -game ~/Games/Hookshot            # pasta do jogo (ou o binário/AppImage)
# abra http://127.0.0.1:8787 e clique em "Iniciar o jogo" (o botão dourado do cabeçalho)
./oot-companion -launch                           # ou já abre o jogo ao iniciar
./oot-companion -prefix game-performance         # abre o jogo por um wrapper (como a opção da Steam)
./oot-companion -every 2m                         # lê a memória a cada 2 minutos em vez de 1 s
./oot-companion -lan                              # também na rede local (celular/tablet)
```

| Opção | |
|---|---|
| `-game <pasta ou binário>` | o Hookshot (salvo para a próxima vez; também dá para definir na página) |
| `-saves <pasta>` | a pasta com `slot_00`, `slot_01`… (padrão: encontrada sozinha) |
| `-prefix "<prefixo>"` | wrappers e variáveis na frente do jogo, como a opção de inicialização da Steam: `game-performance`, `gamemoderun mangohud`, `DXVK_HUD=1 game-performance`; `%command%` marca onde entra o jogo se não for no fim. Interpretado pelo `sh`. Salvo para a próxima vez (`-prefix -` apaga); também na ⚙ |
| `-every <intervalo>` | de quanto em quanto tempo ler a memória do jogo (padrão `1s`, mínimo `500ms`; salvo para a próxima vez) |
| `-no-tray` | sem ícone na bandeja |
| `-listen <endereço>` | padrão `127.0.0.1:8787` |
| `-lan` | escuta em `0.0.0.0` (rede local) |
| `-launch` | abre o jogo ao iniciar |
| `-remote-control` | deixa outras máquinas abrirem o jogo e mudarem a configuração (marcar itens, anexar vídeos e "Ler agora" sempre são permitidos) |

Configuração em `~/.config/oot-companion/`: `config.json`, `manual.json` (o que foi marcado à mão), `media.json` (vídeos e imagens anexados), `game.log` (saída do jogo) e, se quiser, `pt-BR.json` (veja abaixo).

## Primeira execução e configurações

O companion roda sozinho, com ou sem o jogo aberto. Na primeira execução (sem `~/.config/oot-companion/config.json`) ele abre o navegador direto nas configurações, com o básico:

- **Pasta ou binário do Hookshot**
- **IP**: `127.0.0.1` (só este computador) ou `0.0.0.0` (também na rede local: celular, tablet)
- **Porta** (padrão 8787)
- **Ler o jogo a cada** (tempo de sincronização; padrão `1s`)

Em "Mais opções": prefixo de inicialização, pasta dos saves e as categorias da barra lateral. Mudar o IP ou a porta move a página na hora (sem reiniciar) e o navegador vai para o endereço novo. Depois, as configurações abrem pela ⚙ da página ou por **Configurações** no ícone da bandeja. Sem sessão gráfica, o endereço das configurações aparece no terminal.

O botão **Iniciar o jogo** fica no cabeçalho, à direita da busca. Sem o jogo configurado ele vira **Configurar o jogo**; com o jogo aberto, **Jogo aberto**. Em outro aparelho da rede ele aparece desativado (abrir o jogo só no computador do companion, a não ser com `-remote-control`).

## Ícone na bandeja

Com uma sessão gráfica (D-Bus de sessão), o companion põe um ícone de ocarina na bandeja do sistema (StatusNotifierItem: KDE/Plasma, XFCE, Cinnamon e outros; no GNOME precisa da extensão AppIndicator). Clique esquerdo abre a página. Menu: **Abrir o companion**, **Iniciar o jogo**, **Configurações**, **Ler a memória agora**, uma linha de status (ao vivo/save, corações, Skulltulas, %) e **Parar o companion** (o jogo continua aberto). Sem sessão gráfica (ssh, servidor) ele roda sem o ícone.

## Na página

- **Barra lateral** com os ícones do jogo: Visão geral, as categorias principais (corações, recipientes, Skulltulas, feijões, Grandes Fadas, fontes de fadas, grutas, masmorras) e, em "Mais", o resto. Na ⚙ dá para esconder categorias do "Mais". Em tablets vira uma coluna só de ícones; no celular, uma barra de ícones no rodapé que rola para o lado. A janela do card ocupa a tela inteira no celular.
- **Criança / Adulto**: cada categoria separa os cards em *Criança*, *Adulto* e *Qualquer idade*, com a contagem de cada um; o seletor *Todos / Criança / Adulto* filtra. A idade vem da lógica do Boomerang (`internal/checklist/data/logic.json`); onde ela não diz, vem da categoria, da masmorra ou do texto.
- **Card aberto em janela**: clicar num card abre como encontrar, dica, o que você vai precisar (itens e idade, com as alternativas), o caminho pelo mapa a partir da Floresta Kokiri (criança) ou do Templo do Tempo (adulto), atalho por canção de teleporte, e **vídeos e imagens**. ← e → passam para o card anterior/próximo. Link direto: `#<categoria>/<id>` (ex.: `#heart_pieces/heart_pieces.012`).
- **Vídeos e imagens**: o companion não vem com vídeos (não há uma fonte livre e confiável de um vídeo por item). A janela tem botões de busca no YouTube (em inglês e em português) e na web; cole o link de um vídeo do YouTube (com `?t=` ele começa no ponto certo), de uma imagem ou de um `.mp4` e ele passa a aparecer embutido, em todos os aparelhos.
- **Português / inglês**: PT/EN no rodapé da barra lateral. Os nomes seguem a tradução brasileira mais comum; **se algum nome estiver diferente do seu jogo**, crie `~/.config/oot-companion/pt-BR.json` só com o que quer trocar e recarregue a página:

  ```json
  { "areas": { "Lost Woods": "Bosque Perdido" },
    "labels": { "HookshotItem": "Hookshot", "Hookshot": "Hookshot" },
    "items": { "heart_pieces.001": { "title": "Homem no telhado" } } }
  ```

  As chaves são as de `web/i18n/pt-BR.json` (seções `ui`, `categories`, `areas`, `labels`, `items`).
- **Busca** em tudo (nome, região, como achar), sem acento ou com. **Só o que falta** e **Por região** valem para todas as categorias.
- Itens que o jogo não informa (grutas, fontes de fadas, linhas sem regra no mapeamento) são marcados à mão na janela do card; a marcação fica no servidor e vale para todos os navegadores.
- Quando algo novo é pego, aparece um aviso no canto e o card entra em "Acabou de pegar" na Visão geral.
- **Flags que o jogo acabou de mudar** (Visão geral): ajuda a descobrir a flag de uma gruta: entre nela, veja o que mudou e adicione uma regra para o id dela em `internal/checklist/data/save-mapping.json`.

## Limitações (honestas)

- **Leitura da memória no Linux ainda não foi testada com o jogo de verdade.** O formato das tabelas vem do Boomerang (testado no Windows); o teste automático usa um "jogo falso" que monta as mesmas tabelas na memória dele, e o companion o encontra pelo mesmo caminho (`/proc/<pid>/mem`, com `ptrace_scope = 1`). Se o Hookshot do Linux guardar as tabelas de outro jeito, a página continua funcionando pelos saves.
- **Nomes em português**: escritos para este projeto seguindo a tradução brasileira mais comum; não foi possível conferir com o texto do remake. Corrija pelo `pt-BR.json` da sua configuração.
- **Caminho** no card é a rota mais curta pelo mapa de regiões da lógica, sem considerar os requisitos de cada passagem: uma direção, não uma promessa.
- **Grutas e fontes de fadas** são listas do N64 marcadas à mão (`internal/checklist/data/extra.json`); o remake pode ter mudado algumas.
- Recipientes de coração e alguns outros itens não têm regra fixa no mapeamento (o Boomerang os identifica por aprendizado); aparecem com `?` e podem ser marcados à mão.
- Só Linux.
- A bandeja usa uma dependência (`fyne.io/systray`, Go puro, sem cgo, que traz `godbus/dbus` e `golang.org/x/sys`); o resto é só biblioteca padrão.

## Desenvolvimento

```bash
go vet ./... && go test ./...      # inclui o teste de ponta a ponta com o jogo falso
./build.sh                         # dist/oot-companion para este PC; --arch amd64|arm64 para outro
./build-release.sh [amd64 arm64]   # dist/release/oot-companion-<versão>-linux-<arch>.tar.gz + SHA256SUMS
OOTC_DEMO_DIR=/tmp/demo go test -run TestWriteDemoSave ./internal/checklist   # um save de exemplo para olhar a página
```

A versão fica em `VERSION`. Os binários de desenvolvimento dizem `<VERSION>-dev+<commit>`; `OOTC_VERSION=x.y.z` força outra. Release: atualize `VERSION`, faça o merge na `main` e crie a tag `vX.Y.Z` (o CI confere que bate com `VERSION`, gera os pacotes com o mesmo `build-release.sh` e publica a release).

### Estrutura

```
build.sh, run.sh       compilar / compilar e rodar
build-release.sh       pacotes da release (o CI usa o mesmo)
VERSION                versão
cmd/oot-companion/     main: flags, liga tudo, servidor web e bandeja
internal/
  gamedata/            leitura do progress.sav (GameData) e as regras do mapeamento
  live/                acha e lê as tabelas de progresso na memória do jogo (/proc/<pid>/mem)
  checklist/           checklist dos 100%, catálogo (idade, região, caminho) e os dados embutidos (data/)
  engine/              segue o save e o jogo, publica o estado (saves.go, memory.go, changes.go)
  launcher/            acha e abre o jogo, com o prefixo
  config/              config.json
  store/               marcações à mão e vídeos/imagens anexados
  server/              página e API (JSON + SSE); o teste de ponta a ponta fica aqui
  tray/                ícone na bandeja
  testutil/            save falso, jogo falso e ajudantes para os testes
web/                   a página (HTML, JS, CSS), traduções (i18n/) e ícones (icons/), embutidos
```

## Créditos

O checklist, o mapeamento do save, a lógica (`internal/checklist/data/checklist.json`, `internal/checklist/data/save-mapping.json`, `internal/checklist/data/descriptions.json`, `internal/checklist/data/logic.json`, `internal/checklist/data/area-colors.json`), os ícones dos itens (`web/icons/`, desenhos próprios do projeto, não arte do jogo) e o formato do save e da memória vêm do [Boomerang Tracker](https://github.com/LucieTheFool/boomerang-tracker) (MIT, `internal/checklist/data/BOOMERANG-LICENSE`). O parser, as regras e a leitura da memória são portes em Go do código dele. Os ícones `grotto`, `fairy_fountain` e `triforce` e os textos em português foram feitos para este projeto.
