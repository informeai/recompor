// Package mcp implementa o servidor MCP (Model Context Protocol) do
// recompositor, com JSON-RPC 2.0 em dois transportes sobre o mesmo
// núcleo: stdio delimitado por linhas (o que os apps de chat usam para
// conectar servidores locais) e HTTP POST /mcp (o que a camada visual
// embutida consome; ver http.go).
//
// Este é o "cérebro" do produto: qualquer chat que fala MCP conecta e
// ganha as ferramentas de abrir, desmontar e reorganizar páginas. A
// interface visual (o modal) consome estas mesmas ferramentas; onde ela
// não existir, o fallback é o texto estruturado que elas devolvem.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/estado"
	"github.com/informeai/recompor/internal/ir"
	"github.com/informeai/recompor/internal/render"
)

// VersaoProtocolo é a versão do MCP que este servidor declara.
const VersaoProtocolo = "2024-11-05"

// BuscarPagina busca o HTML de uma URL. Injetável para testes.
type BuscarPagina func(url string) (html string, urlFinal string, err error)

// RenderizadorJS executa o JavaScript de uma página e devolve o DOM já
// montado. Injetável para testes (navegador falso); a implementação real
// usa um navegador headless já instalado na máquina (internal/render).
type RenderizadorJS interface {
	Disponivel() bool
	Renderizar(url string) (html string, err error)
}

// Servidor é o servidor MCP do recompositor.
type Servidor struct {
	Sessao *estado.Sessao
	Buscar BuscarPagina
	// Renderizador é quem executa JS quando a página precisa (ou quando o
	// usuário força). Pode ser nil/indisponível: aí abrir_url devolve o
	// HTML estático com aviso honesto, nunca finge que renderizou.
	Renderizador RenderizadorJS
	// AbrirOriginal abre a URL no navegador padrão da máquina
	// (ferramenta abrir_original). Injetável para testes; nil usa o
	// comando do sistema (xdg-open/open/rundll32).
	AbrirOriginal AbrirNavegador
	// cena guarda a disposição visual e a última cena calculada —
	// o "antes" do próximo plano de animação.
	cena estadoCena
	// mu serializa o tratamento das requisições: a sessão guarda uma
	// página aberta por vez, e o transporte HTTP pode receber chamadas
	// concorrentes (no stdio elas já chegam uma a uma).
	mu sync.Mutex
}

// Novo cria um servidor com o buscador HTTP padrão e o navegador headless
// descoberto na máquina (flag/env/PATH/caminhos padrão; ver
// ConfigurarNavegador para apontar um explicitamente). Sem navegador, o
// servidor funciona igual — só não renderiza JS, e avisa quando faria
// diferença.
func Novo(sessao *estado.Sessao) *Servidor {
	caminho, _ := render.Descobrir("")
	return &Servidor{
		Sessao:       sessao,
		Buscar:       buscarHTTP,
		Renderizador: render.Novo(caminho),
	}
}

// ConfigurarNavegador aponta o navegador headless explicitamente (flag
// --navegador). Caminho inválido é erro: quem apontou precisa saber, em
// vez de o servidor trocar por outro navegador em silêncio.
func (s *Servidor) ConfigurarNavegador(caminho string) error {
	descoberto, err := render.Descobrir(caminho)
	if err != nil {
		return err
	}
	s.Renderizador = render.Novo(descoberto)
	return nil
}

func buscarHTTP(url string) (string, string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", "", fmt.Errorf("URL precisa começar com http:// ou https://: %q", url)
	}
	cliente := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "recompor/0.1 (+https://github.com/informeai/recompor)")
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	resp, err := cliente.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("buscar página: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("a página respondeu %s", resp.Status)
	}
	// Limite de 4 MiB: página maior que isso é cortada, não trava o chat.
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return "", "", fmt.Errorf("ler página: %w", err)
	}
	return string(corpo), resp.Request.URL.String(), nil
}

// --- JSON-RPC 2.0 -----------------------------------------------------------

type requisicao struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Metodo  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type resposta struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *erroRPC        `json:"error,omitempty"`
}

type erroRPC struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

// Servir lê requisições JSON-RPC de entrada (uma por linha) e escreve as
// respostas em saída, até a entrada fechar. Notificações (sem id) não
// recebem resposta, conforme o protocolo.
func (s *Servidor) Servir(entrada io.Reader, saida io.Writer) error {
	leitor := bufio.NewScanner(entrada)
	leitor.Buffer(make([]byte, 64*1024), 16<<20)
	escritor := bufio.NewWriter(saida)
	defer escritor.Flush()

	for leitor.Scan() {
		linha := strings.TrimSpace(leitor.Text())
		if linha == "" {
			continue
		}
		if dados, responder := s.tratarMensagem([]byte(linha)); responder {
			escritor.Write(dados)
			escritor.WriteByte('\n')
			escritor.Flush()
		}
	}
	return leitor.Err()
}

// tratarMensagem é o núcleo compartilhado pelos transportes stdio e
// HTTP: recebe uma mensagem JSON-RPC 2.0 e devolve a resposta já
// serializada. Notificações (sem id) devolvem responder == false —
// nenhum dos transportes responde a elas.
func (s *Servidor) tratarMensagem(dados []byte) (respostaJSON []byte, responder bool) {
	var req requisicao
	if err := json.Unmarshal(dados, &req); err != nil {
		resp := resposta{
			JSONRPC: "2.0",
			Error:   &erroRPC{Code: -32700, Message: "JSON inválido: " + err.Error()},
		}
		serializada, _ := json.Marshal(resp)
		return serializada, true
	}
	resp, responder := s.tratar(req)
	if !responder {
		return nil, false
	}
	serializada, _ := json.Marshal(resp)
	return serializada, true
}

func (s *Servidor) tratar(req requisicao) (resposta, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	notificacao := len(req.ID) == 0
	ok := func(result any) (resposta, bool) {
		return resposta{JSONRPC: "2.0", ID: req.ID, Result: result}, !notificacao
	}
	erro := func(code int, msg string) (resposta, bool) {
		return resposta{JSONRPC: "2.0", ID: req.ID,
			Error: &erroRPC{Code: code, Message: msg}}, !notificacao
	}

	switch req.Metodo {
	case "initialize":
		return ok(map[string]any{
			"protocolVersion": VersaoProtocolo,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo": map[string]any{
				"name":    "recompor",
				"version": "0.4.0",
			},
			"instructions": "Visualizador recompositor: abre páginas da web e as " +
				"devolve desmontadas em blocos semânticos agrupados (título, preço, " +
				"foto, avaliação, texto, ações), com propaganda oculta. O usuário " +
				"define a disposição; use reorganizar e definir_disposicao para " +
				"respeitar as regras dele. A engine própria desenha a cena sem " +
				"HTML/CSS/JS: cena devolve a IR (elementos com contexto e verbos) " +
				"+ frames + SVG, e transformar aceita intenções do chat " +
				"('destaca o preço') devolvendo o plano de animação da mudança. " +
				"Se o usuário quiser o site como ele é, abrir_original abre no " +
				"navegador padrão da máquina, fora do recompor.",
		})
	case "ping":
		return ok(map[string]any{})
	case "tools/list":
		return ok(map[string]any{"tools": definicoesFerramentas()})
	case "tools/call":
		var params struct {
			Nome       string          `json:"name"`
			Argumentos json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &params); err != nil {
			return erro(-32602, "parâmetros inválidos: "+err.Error())
		}
		return ok(s.chamarFerramenta(params.Nome, params.Argumentos))
	default:
		if strings.HasPrefix(req.Metodo, "notifications/") {
			return resposta{}, false
		}
		return erro(-32601, "método não encontrado: "+req.Metodo)
	}
}

// resultadoFerramenta monta o retorno padrão de uma ferramenta MCP:
// conteúdo textual (JSON estruturado) e, quando for o caso, isError.
func resultadoFerramenta(valor any) map[string]any {
	dados, _ := json.MarshalIndent(valor, "", "  ")
	return map[string]any{
		"content": []map[string]any{{"type": "text", "text": string(dados)}},
	}
}

func erroFerramenta(formato string, args ...any) map[string]any {
	return map[string]any{
		"content": []map[string]any{
			{"type": "text", "text": fmt.Sprintf(formato, args...)},
		},
		"isError": true,
	}
}

func definicoesFerramentas() []map[string]any {
	texto := func(descricao string) map[string]any {
		return map[string]any{"type": "string", "description": descricao}
	}
	numero := func(descricao string) map[string]any {
		return map[string]any{"type": "number", "description": descricao}
	}
	booleano := func(descricao string) map[string]any {
		return map[string]any{"type": "boolean", "description": descricao}
	}
	listaTexto := func(descricao string) map[string]any {
		return map[string]any{
			"type": "array", "items": map[string]any{"type": "string"},
			"description": descricao,
		}
	}
	objeto := func(props map[string]any, obrigatorios ...string) map[string]any {
		schema := map[string]any{"type": "object", "properties": props}
		if len(obrigatorios) > 0 {
			schema["required"] = obrigatorios
		}
		return schema
	}
	return []map[string]any{
		{
			"name": "abrir_url",
			"description": "Abre uma página da web e a devolve desmontada em blocos " +
				"semânticos agrupados (título, preço, foto, avaliação, texto, ações, " +
				"formulário, comentários), com propaganda e rastreadores ocultos. " +
				"Aplica automaticamente a disposição que o usuário salvou para " +
				"aquele tipo de página (loja/notícia/vaga/genérico). Se a página " +
				"depender de JavaScript (SPA vazia, noscript pedindo JS, quase " +
				"nenhum conteúdo no HTML puro), renderiza com o navegador headless " +
				"local, se houver um; o retorno diz a origem_html (estatico ou " +
				"renderizado_js) e traz aviso quando a página pode ter vindo " +
				"incompleta por falta de navegador.",
			"inputSchema": objeto(map[string]any{
				"url":  texto("URL da página (http/https)"),
				"html": texto("HTML já obtido, alternativa a buscar a URL (útil offline/testes)"),
				"renderizar_js": booleano("true força renderizar o JavaScript no " +
					"navegador headless local; false desliga; omitido = automático " +
					"(só quando a página parece depender de JS)"),
			}),
		},
		{
			"name": "listar_blocos",
			"description": "Lista os blocos da página aberta, na disposição atual. " +
				"Por padrão só os visíveis; incluir_ocultos mostra também o que " +
				"está escondido (inclusive propaganda), para transparência.",
			"inputSchema": objeto(map[string]any{
				"incluir_ocultos": booleano("incluir blocos ocultos na listagem"),
			}),
		},
		{
			"name": "reorganizar",
			"description": "Reorganiza os blocos da página aberta: por preset " +
				"(essencial, compra, leitura, completo) ou por instrução simples " +
				"em pt-BR ('só o essencial', 'esconde comentários', 'preço " +
				"primeiro', 'mostra avaliações').",
			"inputSchema": objeto(map[string]any{
				"preset":    texto("essencial | compra | leitura | completo"),
				"instrucao": texto("instrução em linguagem natural (pt-BR)"),
			}),
		},
		{
			"name": "definir_disposicao",
			"description": "Salva a disposição preferida do usuário para um tipo de " +
				"página (loja, notícia, vaga, genérico), persistida em arquivo " +
				"local. Sem preset/ordem/ocultos, salva a disposição atual da " +
				"página aberta. Vale para as próximas páginas daquele tipo.",
			"inputSchema": objeto(map[string]any{
				"tipo_pagina": texto("loja | noticia | vaga | generico (padrão: tipo da página aberta)"),
				"preset":      texto("preset a salvar: essencial | compra | leitura | completo"),
				"ordem":       listaTexto("ordem dos tipos de bloco, ex.: [\"preco\",\"foto\",\"titulo\"]"),
				"ocultos":     listaTexto("tipos de bloco a esconder, ex.: [\"comentario\",\"propaganda\"]"),
			}),
		},
		{
			"name": "ver_original",
			"description": "Devolve a URL e o HTML original da página aberta, " +
				"para inspeção — nada fica escondido do usuário sem ele poder " +
				"conferir. Para ver o site como ele é, o caminho de produto é " +
				"abrir_original (navegador padrão da máquina).",
			"inputSchema": objeto(map[string]any{}),
		},
		{
			"name": "cena",
			"description": "Devolve a cena atual da engine própria: a IR " +
				"(recompor/ir@1 — elementos tipados com contexto, ex. preço com " +
				"valor/moeda, e ações possíveis como verbos), os frames calculados " +
				"(posição/tamanho/escala/opacidade por elemento visível) e, com " +
				"incluir_svg, o SVG desenhado pela engine — sem HTML/CSS/JS. " +
				"largura/altura são a área alvo da cena.",
			"inputSchema": objeto(map[string]any{
				"largura":     numero("largura alvo da cena em px (padrão 800)"),
				"altura":      numero("altura mínima alvo da cena em px"),
				"incluir_svg": booleano("incluir o SVG da cena gerado pela engine"),
			}),
		},
		{
			"name": "transformar",
			"description": "Aplica uma intenção do chat sobre a cena e devolve o " +
				"plano de animação antes → depois (mover/crescer/aparecer/sumir " +
				"por elemento, com duração e easing), a cena nova e o SVG animado " +
				"(SMIL gerado pela engine). É o modelo sem mouse/clique: a conversa " +
				"pede sobre significados — 'destaca o preço', 'expande o texto', " +
				"'esconde comentários', 'preço primeiro' — e a animação mostra o " +
				"que a IA entendeu. Também aceita preset.",
			"inputSchema": objeto(map[string]any{
				"preset":      texto("essencial | compra | leitura | completo"),
				"instrucao":   texto("intenção em linguagem natural (pt-BR)"),
				"largura":     numero("largura alvo da cena em px (padrão: a última usada ou 800)"),
				"incluir_svg": booleano("incluir o SVG animado (padrão: true)"),
			}),
		},
		{
			"name": "abrir_original",
			"description": "Abre a URL da página atual no navegador padrão da " +
				"máquina, fora do recompor. É o caminho de produto para ver o " +
				"site como ele é; o recompor mostra a disposição da estrutura. " +
				"Só http/https e respeita a permissão da IA pausada.",
			"inputSchema": objeto(map[string]any{}),
		},
		{
			"name": "permissao_ia",
			"description": "Consulta, pausa ou retoma a permissão da IA de ver e " +
				"agir sobre as páginas. Pausada, nenhuma ferramenta de conteúdo " +
				"funciona até o usuário retomar.",
			"inputSchema": objeto(map[string]any{
				"acao": texto("consultar | pausar | retomar"),
			}, "acao"),
		},
	}
}

func (s *Servidor) chamarFerramenta(nome string, argumentos json.RawMessage) map[string]any {
	// A permissão é do usuário e é visível: pausada, a IA não vê página
	// nenhuma. Só a própria ferramenta de permissão continua acessível,
	// para o usuário poder retomar.
	if nome != "permissao_ia" && !s.Sessao.PermissaoIA {
		return erroFerramenta("permissão da IA pausada pelo usuário: " +
			"nenhuma página pode ser aberta ou lida até ele retomar (permissao_ia: retomar)")
	}

	switch nome {
	case "abrir_url":
		var args struct {
			URL          string `json:"url"`
			HTML         string `json:"html"`
			RenderizarJS *bool  `json:"renderizar_js"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.abrirURL(args.URL, args.HTML, args.RenderizarJS)
	case "listar_blocos":
		var args struct {
			IncluirOcultos bool `json:"incluir_ocultos"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.listarBlocos(args.IncluirOcultos)
	case "reorganizar":
		var args struct {
			Preset    string `json:"preset"`
			Instrucao string `json:"instrucao"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.reorganizar(args.Preset, args.Instrucao)
	case "definir_disposicao":
		var args struct {
			TipoPagina string   `json:"tipo_pagina"`
			Preset     string   `json:"preset"`
			Ordem      []string `json:"ordem"`
			Ocultos    []string `json:"ocultos"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.definirDisposicao(args.TipoPagina, args.Preset, args.Ordem, args.Ocultos)
	case "cena":
		var args struct {
			Largura    float64 `json:"largura"`
			Altura     float64 `json:"altura"`
			IncluirSVG bool    `json:"incluir_svg"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.ferramentaCena(args.Largura, args.Altura, args.IncluirSVG)
	case "transformar":
		var args struct {
			Preset     string  `json:"preset"`
			Instrucao  string  `json:"instrucao"`
			Largura    float64 `json:"largura"`
			IncluirSVG *bool   `json:"incluir_svg"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		incluirSVG := args.IncluirSVG == nil || *args.IncluirSVG
		return s.transformar(args.Preset, args.Instrucao, args.Largura, incluirSVG)
	case "abrir_original":
		return s.abrirOriginal()
	case "ver_original":
		return s.verOriginal()
	case "permissao_ia":
		var args struct {
			Acao string `json:"acao"`
		}
		if err := decodificar(argumentos, &args); err != nil {
			return erroFerramenta("%v", err)
		}
		return s.permissaoIA(args.Acao)
	default:
		return erroFerramenta("ferramenta desconhecida: %q", nome)
	}
}

func decodificar(bruto json.RawMessage, destino any) error {
	if len(bruto) == 0 {
		return nil
	}
	if err := json.Unmarshal(bruto, destino); err != nil {
		return fmt.Errorf("argumentos inválidos: %w", err)
	}
	return nil
}

// abrirURL busca o HTML puro primeiro e só acorda o navegador headless
// quando faz diferença: renderizar_js true força, false desliga, omitido
// decide pela heurística (SPA vazia, noscript pedindo JS, quase nenhum
// conteúdo extraível). Sem navegador ou com falha de renderização,
// devolve o resultado estático com aviso honesto — nunca finge que
// renderizou. origem_html no retorno diz como a página foi obtida.
func (s *Servidor) abrirURL(url, htmlFonte string, renderizarJS *bool) map[string]any {
	origem := "estatico"
	aviso := ""

	if htmlFonte != "" {
		// HTML já obtido não tem o que renderizar: não há URL para o
		// navegador abrir. Se ele parece depender de JS, avisa.
		pagina := blocos.Extrair(htmlFonte, url)
		if renderizarJS != nil && *renderizarJS {
			aviso = "renderizar_js ignorado: o HTML já veio pronto, sem URL para o navegador abrir"
		} else if renderizarJS == nil {
			if precisa, motivo := render.PrecisaJS(htmlFonte, pagina); precisa {
				aviso = "este HTML parece depender de JavaScript (" + motivo +
					") e pode estar incompleto; abra pela URL para renderizar"
			}
		}
		return s.entregarPagina(pagina, origem, aviso)
	}

	if url == "" {
		return erroFerramenta("informe 'url' (ou 'html' já obtido)")
	}
	buscado, urlFinal, err := s.Buscar(url)
	if err != nil {
		return erroFerramenta("%v", err)
	}
	htmlFonte, url = buscado, urlFinal
	pagina := blocos.Extrair(htmlFonte, url)

	forcar := renderizarJS != nil && *renderizarJS
	desligado := renderizarJS != nil && !*renderizarJS
	precisa, motivo := render.PrecisaJS(htmlFonte, pagina)

	if !desligado && (forcar || precisa) {
		switch {
		case s.Renderizador == nil || !s.Renderizador.Disponivel():
			aviso = "a página parece depender de JavaScript (" + motivo +
				"), mas nenhum navegador headless foi encontrado nesta máquina; " +
				"mostrando o HTML estático, que pode estar incompleto. " +
				"Instale Chrome/Chromium/Edge/Brave ou aponte um com " +
				"--navegador / RECOMPOSITOR_NAVEGADOR"
			if forcar && !precisa {
				aviso = "renderizar_js pedido, mas nenhum navegador headless foi " +
					"encontrado nesta máquina; mostrando o HTML estático. " +
					"Instale Chrome/Chromium/Edge/Brave ou aponte um com " +
					"--navegador / RECOMPOSITOR_NAVEGADOR"
			}
		default:
			dom, err := s.Renderizador.Renderizar(url)
			if err != nil {
				aviso = "a renderização com o navegador headless falhou (" +
					err.Error() + "); mostrando o HTML estático, que pode estar incompleto"
			} else if renderizada := blocos.Extrair(dom, url); len(renderizada.Visiveis()) > 0 ||
				len(pagina.Visiveis()) == 0 {
				pagina = renderizada
				origem = "renderizado_js"
			} else {
				aviso = "o navegador headless devolveu uma página sem blocos " +
					"visíveis; mantendo o HTML estático"
			}
		}
	}

	return s.entregarPagina(pagina, origem, aviso)
}

func (s *Servidor) entregarPagina(pagina *blocos.Pagina, origem, aviso string) map[string]any {
	pagina.OrigemHTML = origem
	// Página nova, cena nova: destaque/expandidos da anterior não
	// vazam para esta.
	s.cena.disposicao = cena.Disposicao{}
	s.cena.ultima = nil
	s.cena.ultimoPlano = nil
	aplicado := s.Sessao.Abrir(pagina)
	resultado := map[string]any{
		"url":                    pagina.URL,
		"titulo":                 pagina.Titulo,
		"tipo_pagina":            pagina.TipoPagina,
		"origem_html":            origem,
		"rastreadores_removidos": pagina.Rastreadores,
		"disposicao_aplicada":    aplicado,
		"blocos_visiveis":        pagina.Visiveis(),
		"blocos_ocultos":         len(pagina.Blocos) - len(pagina.Visiveis()),
	}
	if aviso != "" {
		resultado["aviso"] = aviso
	}
	return resultadoFerramenta(resultado)
}

func (s *Servidor) paginaAberta() (*blocos.Pagina, map[string]any) {
	if s.Sessao.Pagina == nil {
		return nil, erroFerramenta("nenhuma página aberta: use abrir_url primeiro")
	}
	return s.Sessao.Pagina, nil
}

func (s *Servidor) listarBlocos(incluirOcultos bool) map[string]any {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return erro
	}
	lista := pagina.Visiveis()
	if incluirOcultos {
		lista = pagina.Blocos
	}
	return resultadoFerramenta(map[string]any{
		"url":         pagina.URL,
		"tipo_pagina": pagina.TipoPagina,
		"origem_html": pagina.OrigemHTML,
		"blocos":      lista,
	})
}

func (s *Servidor) reorganizar(preset, instrucao string) map[string]any {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return erro
	}
	antes := s.calcularCena(ir.DePagina(pagina), 0, 0)
	var feito string
	switch {
	case preset != "":
		if err := blocos.AplicarPreset(pagina, preset); err != nil {
			return erroFerramenta("%v", err)
		}
		feito = "disposição '" + strings.ToLower(preset) + "' aplicada"
	case instrucao != "":
		descricao, err := blocos.AplicarInstrucao(pagina, instrucao)
		if err != nil {
			return erroFerramenta("%v", err)
		}
		feito = descricao
	default:
		return erroFerramenta("informe 'preset' ou 'instrucao'")
	}
	depois := cena.Calcular(ir.DePagina(pagina), s.cena.disposicao, s.cena.largura, s.cena.altura)
	s.cena.ultima = depois
	s.cena.ultimoPlano = cena.Planejar(antes, depois)
	return resultadoFerramenta(map[string]any{
		"feito":           feito,
		"plano_animacao":  s.cena.ultimoPlano,
		"blocos_visiveis": pagina.Visiveis(),
		"blocos_ocultos":  len(pagina.Blocos) - len(pagina.Visiveis()),
	})
}

func (s *Servidor) definirDisposicao(tipoPagina, preset string, ordem, ocultos []string) map[string]any {
	tipo := blocos.TipoPagina(strings.ToLower(strings.TrimSpace(tipoPagina)))
	if tipo == "" {
		pagina, erro := s.paginaAberta()
		if erro != nil {
			return erro
		}
		tipo = pagina.TipoPagina
	}
	switch tipo {
	case blocos.PaginaLoja, blocos.PaginaNoticia, blocos.PaginaVaga, blocos.PaginaGenerico:
	default:
		return erroFerramenta("tipo_pagina inválido: %q (loja | noticia | vaga | generico)", tipoPagina)
	}

	d := estado.Disposicao{Preset: strings.ToLower(strings.TrimSpace(preset))}
	if d.Preset != "" {
		if _, ok := blocos.Presets[d.Preset]; !ok {
			return erroFerramenta("preset desconhecido: %q (válidos: %s)",
				preset, strings.Join(blocos.NomesPresets(), ", "))
		}
	}
	var err error
	if d.Ordem, err = converterTipos(ordem); err != nil {
		return erroFerramenta("%v", err)
	}
	if d.Ocultos, err = converterTipos(ocultos); err != nil {
		return erroFerramenta("%v", err)
	}

	// Sem nada informado: salva a disposição atual da página aberta —
	// é o gesto natural de "gostei assim, guarda pra próxima".
	if d.Preset == "" && len(d.Ordem) == 0 && len(d.Ocultos) == 0 {
		pagina, erro := s.paginaAberta()
		if erro != nil {
			return erro
		}
		vistos := map[blocos.Tipo]bool{}
		for _, b := range pagina.Blocos {
			if !vistos[b.Tipo] {
				vistos[b.Tipo] = true
				d.Ordem = append(d.Ordem, b.Tipo)
			}
			if b.Oculto && !contemTipo(d.Ocultos, b.Tipo) {
				d.Ocultos = append(d.Ocultos, b.Tipo)
			}
		}
	}

	if err := s.Sessao.SalvarDisposicao(tipo, d); err != nil {
		return erroFerramenta("salvar disposição: %v", err)
	}
	return resultadoFerramenta(map[string]any{
		"salvo":       true,
		"tipo_pagina": tipo,
		"disposicao":  d,
		"arquivo":     s.Sessao.Arquivo(),
	})
}

func converterTipos(nomes []string) ([]blocos.Tipo, error) {
	var tipos []blocos.Tipo
	for _, nome := range nomes {
		t := blocos.Tipo(strings.ToLower(strings.TrimSpace(nome)))
		if !contemTipo(blocos.TiposValidos, t) {
			return nil, fmt.Errorf("tipo de bloco inválido: %q", nome)
		}
		tipos = append(tipos, t)
	}
	return tipos, nil
}

func contemTipo(lista []blocos.Tipo, alvo blocos.Tipo) bool {
	for _, t := range lista {
		if t == alvo {
			return true
		}
	}
	return false
}

func (s *Servidor) verOriginal() map[string]any {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return erro
	}
	return resultadoFerramenta(map[string]any{
		"url":           pagina.URL,
		"origem_html":   pagina.OrigemHTML,
		"html_original": pagina.HTMLOriginal,
	})
}

func (s *Servidor) permissaoIA(acao string) map[string]any {
	switch strings.ToLower(strings.TrimSpace(acao)) {
	case "pausar":
		s.Sessao.PermissaoIA = false
	case "retomar":
		s.Sessao.PermissaoIA = true
	case "consultar":
		// só lê
	default:
		return erroFerramenta("ação inválida: %q (consultar | pausar | retomar)", acao)
	}
	estadoPermissao := "ativa: a IA pode abrir e ler páginas"
	if !s.Sessao.PermissaoIA {
		estadoPermissao = "pausada: a IA não pode abrir nem ler páginas"
	}
	return resultadoFerramenta(map[string]any{
		"permissao_ia": s.Sessao.PermissaoIA,
		"estado":       estadoPermissao,
	})
}
