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
2. **Camada visual (o modal)** — a cara, **já neste repositório**. Uma página
   única embutida no binário (`go:embed`, sem framework, sem CDN) que simula
   um app de chat de IA e abre o visualizador sobre ele. Ela não tem motor
   próprio: conversa com o servidor MCP do próprio binário via `POST /mcp`,
   chamando as mesmas ferramentas que um app de chat chamaria. Blocos
   agrupados e rotulados, arrastar para reordenar, ocultar/mostrar, presets,
   instrução em português, salvar disposição, “ver original” e permissão da
   IA visível e pausável.
3. **Fallback textual** — onde o chat não embutir UI, as ferramentas já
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

Sem a flag `--http`, nada muda: o binário continua falando MCP em stdio
para os apps de chat conectarem.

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
*“guarda essa disposição pras próximas lojas”*.

## Ferramentas expostas

| Ferramenta | O que faz |
|---|---|
| `abrir_url` | Busca a página (ou recebe `html` já obtido), desmonta em blocos semânticos, classifica o tipo da página (loja/notícia/vaga/genérico), conta rastreadores removidos e aplica a disposição salva para aquele tipo. Propaganda nasce oculta. Página que depende de JS é renderizada no navegador headless local, se houver um (`renderizar_js` força/desliga; retorno traz `origem_html` e `aviso` quando pode vir incompleta). |
| `listar_blocos` | Lista os blocos na disposição atual. `incluir_ocultos: true` mostra também o que está escondido, marcado — transparência. |
| `reorganizar` | Reorganiza por preset (`essencial`, `compra`, `leitura`, `completo`) ou por instrução em pt-BR: “só o essencial”, “esconde comentários”, “preço primeiro”, “salário primeiro”, “mostra avaliações”, “só preço e foto”. Instrução não entendida é erro — nunca fingimos que fizemos. |
| `definir_disposicao` | Salva a preferência do usuário por tipo de página (preset, ordem de tipos e/ou tipos ocultos), persistida em arquivo JSON local. Sem argumentos de disposição, salva a disposição atual da página aberta. |
| `ver_original` | Devolve URL e HTML original da página aberta, do jeito que o site a fez. |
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
  mas continuam na lista, marcados como ocultos, com contagem de
  rastreadores removidos. `ver_original` sempre mostra a página como ela é.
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
  `completo` e o `ver_original` são a rede de segurança.

## Roadmap

- [x] Servidor MCP via stdio com as seis ferramentas acima
- [x] Extração e classificação de blocos só com stdlib
- [x] Presets + instruções em pt-BR + disposições salvas por tipo de página
- [x] Camada visual: transporte HTTP (`POST /mcp`) + UI embutida no binário
      (`--http :8080`), o modal recompositor sobre um chat simulado,
      consumindo o MCP de verdade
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
internal/estado/        sessão, permissão da IA e disposições persistidas
internal/mcp/           protocolo MCP (JSON-RPC 2.0 em stdio e HTTP) e ferramentas
internal/render/        renderização JS via navegador headless local + heurística
internal/webui/         camada visual embutida (index.html via go:embed)
```
