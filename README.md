# recompor
MCP pra estruturar a visualização de sites dentro de chats de IA.

Um **visualizador recompositor** para apps de chat de IA: em vez de abrir o
site do jeito que o site impõe — banner, pop-up, menu gigante, rodapé
infinito — ele desmonta a página em **blocos semânticos agrupados** (título,
preço, foto, avaliação, texto, ações, formulário, comentários) e quem monta
a tela é **o usuário**, definindo a disposição e o que a IA mostra.
Propaganda e rastreadores nascem ocultos, mas registrados: nada some sem o
usuário poder conferir.

> O navegador mostra a web como ela foi feita. O recompositor mostra a web
> como você quer ver.

## Arquitetura: MCP primeiro, UI sobre o mesmo motor

O produto tem três camadas:

1. **Servidor MCP** — o cérebro. Expõe as ferramentas de abrir, desmontar e
   reorganizar páginas via
   [Model Context Protocol](https://modelcontextprotocol.io). Qualquer app
   de chat que fala MCP conecta e ganha as ferramentas, sem negociação
   plataforma por plataforma. Roda **local, na máquina do usuário**: a página
   aberta e as preferências dele não saem do computador.
2. **Engine própria** — a IR, a cena e a animação. A página desmontada vira
   uma **representação intermediária** (`recompor/ir@1`): elementos tipados
   com contexto (preço com valor/moeda, avaliação com nota, formulário com
   campos) e ações possíveis como **verbos** (comparar, vigiar, executar,
   preencher, destacar…). A engine de cena calcula os frames (posição,
   tamanho, escala, opacidade) com regras próprias por tipo e, quando a
   conversa pede uma transformação, produz o **plano de animação como dado**
   (mover/crescer/aparecer/sumir por elemento, duração e easing nomeados). O
   renderizador atual desenha a cena como **SVG gerado em Go** — sem
   HTML/CSS/JS, sem DOM, sem script — com animação declarativa SMIL vinda do
   plano. Ver “A engine” abaixo.
3. **Camada visual (o modal)** — a casca de demonstração, **já neste
   repositório**. Uma página única embutida no binário (`go:embed`, sem
   framework, sem CDN) que simula um app de chat de IA e abre o visualizador
   sobre ele. Ela conversa com o servidor MCP do próprio binário via
   `POST /mcp` e exibe, no painel **Engine**, o SVG desenhado pela engine
   (`GET /cena.svg`). A casca ainda é HTML; o desenho da cena já não é.
4. **Fallback textual** — onde o chat não embutir UI, as ferramentas já
   devolvem os blocos em JSON estruturado, e a IA apresenta no formato que
   o chat tiver. Funciona em todo lugar desde o primeiro dia.

## Como compilar e rodar

Requer Go 1.23+. **Sem dependências externas** — só a biblioteca padrão,
compila offline.

```bash
go build -o recompor ./cmd/recompor
./recompor            # fala MCP (JSON-RPC 2.0) em stdio
```

Logs vão para `stderr`; `stdout` é o canal do protocolo.

### Camada visual

```bash
go run ./cmd/recompor --http :8080
# abra http://localhost:8080
```

O mesmo binário, com `--http`, serve a UI embutida em `GET /` e o MCP em
`POST /mcp` (JSON-RPC 2.0, CORS liberado para uso local). Na tela: um chat
de IA simulado ao fundo e o modal do visualizador sobre ele. Cole uma URL
(ou use os exemplos de loja/notícia/vaga), veja a página desmontada em
blocos, arraste para reordenar, oculte o que não quer, peça “preço
primeiro” ou “esconde comentários”, salve a disposição para as próximas
páginas daquele tipo, confira o “ver original” e pause a IA quando quiser
— pausada, ela não abre nem lê nada. Fechar o modal não perde a conversa:
dá para reabrir do cartão que fica no chat.

Na tela, o botão **Engine** mostra a cena desenhada pela engine própria
(SVG de `GET /cena.svg`); pedir “destaca o preço” na caixa de instrução
chama `transformar` e a cena anima a mudança. O botão **Abrir original ↗**
abre o site no navegador padrão da máquina, fora do recompor.

Sem a flag `--http`, nada muda: o binário continua falando MCP em stdio
para os apps de chat conectarem.

## A engine: significado, cena e animação sem clique

A visão de produto: **sem mouse e sem clique como modelo de interação**.
Mouse e toque foram a solução para uma época em que a máquina não entendia
nada — você apontava porque ela não sabia do que você falava. Se cada
elemento carrega contexto e significado, apontar vira redundante: a
**conversa é o controle**, e a **animação explica o que a IA entendeu**.

- **IR (`recompor/ir@1`)** — depois de desmontar o HTML, a página passa a
  existir como documento versionado de elementos tipados. Um preço não é um
  retângulo com texto: tem `contexto.valor`/`moeda` (só quando a página deu
  o número — nada é inventado) e verbos `comparar`, `vigiar`, `destacar`.
  Uma ação tem verbo `executar`, um formulário tem `preencher` e a lista de
  campos. Todo elemento aceita `destacar`/`ocultar`/`expandir`. Propaganda
  continua na IR, oculta e marcada.
- **Cena** — engine pura (sem I/O): IR + disposição (ordem, ocultos,
  destaque, expandidos, densidade) + área alvo → frames determinísticos,
  com regra própria por tipo (preço grande, título, foto com proporção,
  ação como faixa, texto fluindo com quebra de linhas estimada pela
  engine). Mesmo documento e mesma disposição = mesmos frames, sempre.
- **Animação como dado** — `transformar` compara a cena de antes com a de
  depois e devolve o plano: transições `mover`/`crescer`/`encolher`/
  `aparecer`/`sumir` por elemento, com `duracao_ms` e `easing`. Nenhum
  CSS/JS decide movimento; quem desenha só executa o plano. “Destaca o
  preço” faz o preço crescer e o resto se reorganizar ao redor — se a IA
  entendeu errado, o usuário corrige falando.
- **Renderização sem HTML/CSS/JS** — o primeiro alvo da engine é SVG
  gerado em Go (XML montado à mão, texto escapado, conteúdo da página nunca
  vira marcação nem script), com SMIL (`<animate>`/`<animateTransform>`)
  a partir do plano. A ferramenta `cena` devolve IR + frames + SVG;
  `GET /cena.svg?animado=1` serve a cena animada da última transformação.
- **Original fora** — `abrir_original` abre a URL no navegador padrão da
  máquina (`xdg-open`/`open`/`rundll32`, só http/https, respeitando a
  permissão pausada). O recompor não tenta ser o site nem prende ninguém:
  ele é a camada de entendimento, e o site continua a um pedido de
  distância. `ver_original` (HTML) fica para inspeção.

Testes:

```bash
go vet ./...
go test ./...
```

## Como conectar num app de chat que fala MCP

Aponte o app para o binário compilado. Exemplo de configuração (formato
comum aos clientes MCP; ajuste o caminho):

```json
{
  "mcpServers": {
    "recompositor": {
      "command": "/caminho/para/recompor",
      "args": []
    }
  }
}
```

Opcional: `--disposicoes /caminho/disposicoes.json` (ou a variável
`RECOMPOSITOR_DISPOSICOES`) muda onde as disposições salvas ficam. Por
padrão: pasta de configuração do usuário, em
`recompor/disposicoes.json`.

### Páginas que dependem de JavaScript

Muito site hoje só monta o conteúdo depois que o JavaScript roda — no HTML
puro vem uma casca vazia. O `abrir_url` percebe isso (raiz de SPA vazia
tipo `<div id="root"></div>`, `<noscript>` pedindo JS, quase nenhum
conteúdo extraível com scripts presentes) e, **se houver um navegador
headless já instalado na máquina** (Chrome, Chromium, Edge ou Brave),
renderiza a página com ele (`--headless --dump-dom`, perfil temporário
limpo, removido depois) e desmonta o DOM já executado. Nada é baixado e
nenhuma dependência entra no binário: o navegador é o do usuário, rodando
local.

- **Automático por padrão.** O parâmetro `renderizar_js` de `abrir_url`
  força (`true`) ou desliga (`false`); na camada visual há o controle
  “renderizar JS: automático/ligado/desligado”.
- **Transparência.** O retorno diz `origem_html`: `estatico` ou
  `renderizado_js`. Se a página parece depender de JS mas não há
  navegador (ou a renderização falha), o retorno traz um `aviso` dizendo
  que o conteúdo pode estar incompleto — nunca fingimos que renderizamos.
- **Apontar o navegador.** Descoberta automática pelo PATH e pelos
  caminhos padrão de instalação (Linux/macOS/Windows). Para apontar um
  específico: `--navegador /caminho/do/chrome` ou a variável
  `RECOMPOSITOR_NAVEGADOR`. Caminho apontado e inválido é erro na partida,
  não troca silenciosa por outro.
- **Sem login.** O perfil é temporário e limpo: sem cookies, sem a conta
  do usuário, sem tocar no perfil real dele. Páginas autenticadas
  continuam fora do escopo (ver roadmap).

Depois de conectado, peça no chat algo como: *“abre essa página pra mim”*,
*“só o essencial”*, *“esconde os comentários”*, *“preço primeiro”*,
*“destaca o preço”*, *“expande o texto”*, *“guarda essa disposição pras
próximas lojas”*, *“abre o original no meu navegador”*.

## Ferramentas expostas

| Ferramenta | O que faz |
|---|---|
| `abrir_url` | Busca a página (ou recebe `html` já obtido), desmonta em blocos semânticos, classifica o tipo da página (loja/notícia/vaga/genérico), conta rastreadores removidos e aplica a disposição salva para aquele tipo. Propaganda nasce oculta. Página que depende de JS é renderizada no navegador headless local, se houver um (`renderizar_js` força/desliga; retorno traz `origem_html` e `aviso` quando pode vir incompleta). |
| `listar_blocos` | Lista os blocos na disposição atual. `incluir_ocultos: true` mostra também o que está escondido, marcado — transparência. |
| `reorganizar` | Reorganiza por preset (`essencial`, `compra`, `leitura`, `completo`) ou por instrução em pt-BR: “só o essencial”, “esconde comentários”, “preço primeiro”, “salário primeiro”, “mostra avaliações”, “só preço e foto”. Devolve também o plano de animação da mudança. Instrução não entendida é erro — nunca fingimos que fizemos. |
| `definir_disposicao` | Salva a preferência do usuário por tipo de página (preset, ordem de tipos e/ou tipos ocultos), persistida em arquivo JSON local. Sem argumentos de disposição, salva a disposição atual da página aberta. |
| `cena` | Devolve a cena da engine própria: a IR (`recompor/ir@1`, elementos com contexto e verbos), os frames calculados e, com `incluir_svg`, o SVG desenhado sem HTML/CSS/JS. `largura`/`altura` são a área alvo. |
| `transformar` | Aplica uma intenção do chat sobre a cena (“destaca o preço”, “expande o texto”, “esconde comentários”, “preço primeiro”, ou preset) e devolve o **plano de animação** antes → depois, a cena nova e o SVG animado (SMIL). Modelo sem clique: a conversa pede sobre significados e a animação mostra o que a IA entendeu. |
| `abrir_original` | Abre a URL da página atual no **navegador padrão da máquina**, fora do recompor (`xdg-open`/`open`/`rundll32`). Só http/https; respeita a permissão pausada. É o caminho de produto para ver o site como ele é. |
| `ver_original` | Devolve URL e HTML original da página aberta, para inspeção. Para ver o site, o caminho é `abrir_original`. |
| `permissao_ia` | `consultar` / `pausar` / `retomar`. Pausada, nenhuma ferramenta de conteúdo funciona até o usuário retomar. |

Tipos de bloco: `titulo`, `preco`, `foto`, `avaliacao`, `texto`, `acao`,
`link`, `formulario`, `comentario`, `propaganda`.

## Permissões e confiança

A IA vendo a página do usuário é o recurso — e o medo. Por isso:

- **Tudo roda local.** O servidor busca a página da máquina do usuário e as
  disposições ficam num arquivo local. Não há nuvem no meio.
- **Permissão visível e pausável.** `permissao_ia: pausar` bloqueia abrir e
  ler qualquer página até o usuário retomar.
- **Nada é escondido em segredo.** Propaganda e rastreadores nascem ocultos,
  mas continuam na lista e na IR, marcados como ocultos, com contagem de
  rastreadores removidos. `abrir_original` sempre mostra o site como ele é,
  no navegador do usuário; `ver_original` expõe o HTML para inspeção.
- **Conteúdo da página nunca executa na cena.** O SVG da engine escapa todo
  texto/atributo e não contém script: um título malicioso vira texto, não
  marcação. Foto só vira imagem com URL http/https.
- **Sem login nesta versão.** O MVP lê páginas públicas; páginas logadas,
  senha e pagamento ficam para depois, sempre com o usuário no comando.
  Mesmo a renderização JS usa perfil temporário limpo, sem cookies nem a
  conta do usuário, e só abre `http`/`https`.

## Limitações conhecidas do MVP

- A extração é heurística (parser HTML próprio, só stdlib). Páginas que
  dependem de JavaScript são renderizadas com o navegador headless já
  instalado na máquina, se houver um; sem navegador, elas vêm do HTML
  estático, com aviso de que podem estar incompletas. A heurística de
  “precisa de JS” pode errar nos dois sentidos — `renderizar_js: true`
  força quando o usuário sabe que precisa.
- Uma página aberta por vez por sessão.
- Na camada visual, arrastar/ocultar blocos individuais vale para a página
  aberta; ao salvar, a disposição persistida é por **tipo** de bloco (ordem
  dos tipos + tipos totalmente ocultos), que é o que se aplica às próximas
  páginas daquele tipo.
- A classificação de blocos pode errar em layouts exóticos; o preset
  `completo` e o `abrir_original` são a rede de segurança.
- **SVG é o primeiro alvo da engine**, não o destino: ele prova o desenho
  sem HTML/CSS/JS e carrega a animação como SMIL, mas a quebra de linhas é
  estimativa da engine (largura média de caractere), foto é imagem externa
  referenciada e a interação continua sendo a conversa. Um renderizador
  nativo de janela, consumindo os mesmos frames e o mesmo plano, é passo
  futuro — a IR e a cena já foram desenhadas para isso.
- A casca de demonstração (`--http`) ainda desenha os cartões de bloco em
  HTML/CSS/JS ao lado do painel Engine; aposentar esse desenho e deixar só
  a cena da engine na tela é o próximo passo da camada visual.
- A extração de páginas JS ainda usa o navegador headless local como
  **fallback** (ver acima): a engine própria é de significado/cena/
  renderização, não um motor de browser completo.

## Roadmap

- [x] Servidor MCP via stdio com as ferramentas acima
- [x] Extração e classificação de blocos só com stdlib
- [x] Presets + instruções em pt-BR + disposições salvas por tipo de página
- [x] Camada visual: transporte HTTP (`POST /mcp`) + UI embutida no binário
      (`--http :8080`), o modal recompositor sobre um chat simulado,
      consumindo o MCP de verdade
- [x] Engine própria: IR versionada com contexto e verbos, cena/layout
      determinístico, plano de animação como dado, renderização SVG sem
      HTML/CSS/JS (SMIL a partir do plano), ferramentas `cena`/`transformar`
      e `abrir_original` no navegador padrão — modelo sem mouse/clique,
      conversa como controle
- [ ] Aposentar o desenho de blocos em HTML da casca de demonstração,
      deixando só a cena da engine na tela
- [ ] Renderizador nativo de janela consumindo os mesmos frames/plano
- [ ] O modal dentro de apps de chat reais (plugin/componente por plataforma)
- [x] Renderização de JS com o navegador headless já instalado na máquina
      (descoberta automática ou `--navegador`/`RECOMPOSITOR_NAVEGADOR`,
      perfil temporário limpo, decisão automática com aviso honesto)
- [ ] Páginas autenticadas, com o usuário no comando — continua pendente
- [ ] Ações na página com permissão visível (clicar, preencher formulário)
- [ ] Disposições compartilháveis (a “minha tela pra lojas” de uma pessoa
      servir de ponto de partida pra outra)

## Estrutura

```
cmd/recompor/   binário (stdio sem flags; camada visual com --http)
internal/blocos/        extração, classificação e reorganização de blocos
internal/ir/            representação intermediária: elementos com contexto e verbos
internal/cena/          engine de cena/layout, plano de animação e renderizador SVG
internal/estado/        sessão, permissão da IA e disposições persistidas
internal/mcp/           protocolo MCP (JSON-RPC 2.0 em stdio e HTTP) e ferramentas
internal/render/        renderização JS via navegador headless local + heurística
internal/webui/         casca de demonstração embutida (index.html via go:embed) + /cena.svg
```
