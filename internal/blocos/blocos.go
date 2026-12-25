// Package blocos extrai e classifica os blocos semânticos de uma página HTML
// usando apenas a biblioteca padrão do Go.
//
// A ideia central do recompositor: o site fornece conteúdo, não interface.
// Em vez de renderizar a página como o site impõe, desmontamos o HTML em
// blocos com significado (título, preço, foto, avaliação, texto, ações,
// formulário, comentários, propaganda) e quem monta a tela é o usuário,
// com a IA reorganizando conforme as regras dele.
package blocos

import (
	"html"
	"net/url"
	"regexp"
	"strings"
)

// Tipo é a classificação semântica de um bloco.
type Tipo string

const (
	TipoTitulo     Tipo = "titulo"
	TipoPreco      Tipo = "preco"
	TipoFoto       Tipo = "foto"
	TipoAvaliacao  Tipo = "avaliacao"
	TipoTexto      Tipo = "texto"
	TipoAcao       Tipo = "acao"
	TipoLink       Tipo = "link"
	TipoFormulario Tipo = "formulario"
	TipoComentario Tipo = "comentario"
	TipoPropaganda Tipo = "propaganda"
)

// TiposValidos lista todos os tipos de bloco conhecidos.
var TiposValidos = []Tipo{
	TipoTitulo, TipoPreco, TipoFoto, TipoAvaliacao, TipoTexto,
	TipoAcao, TipoLink, TipoFormulario, TipoComentario, TipoPropaganda,
}

// TipoPagina classifica a página como um todo; é a chave das disposições
// salvas pelo usuário (a disposição de "loja" vale para as próximas lojas).
type TipoPagina string

const (
	PaginaLoja     TipoPagina = "loja"
	PaginaNoticia  TipoPagina = "noticia"
	PaginaVaga     TipoPagina = "vaga"
	PaginaGenerico TipoPagina = "generico"
)

// Bloco é uma unidade de significado extraída da página.
type Bloco struct {
	ID       string `json:"id"`
	Tipo     Tipo   `json:"tipo"`
	Rotulo   string `json:"rotulo"`
	Conteudo string `json:"conteudo"`
	URL      string `json:"url,omitempty"`
	Oculto   bool   `json:"oculto"`
	Ordem    int    `json:"ordem"`
}

// Pagina é o resultado da desmontagem de um HTML.
type Pagina struct {
	URL        string     `json:"url"`
	Titulo     string     `json:"titulo"`
	TipoPagina TipoPagina `json:"tipo_pagina"`
	Blocos     []Bloco    `json:"blocos"`
	// HTMLOriginal fica fora do JSON: ele só sai pela ferramenta
	// ver_original, quando o usuário pede explicitamente.
	HTMLOriginal string `json:"-"`
	// Rastreadores é a contagem de scripts/iframes de terceiros removidos
	// na desmontagem (transparência: nada some sem ser dito).
	Rastreadores int `json:"rastreadores_removidos"`
	// OrigemHTML diz como o HTML foi obtido: "estatico" (busca direta) ou
	// "renderizado_js" (DOM depois de executar o JavaScript no navegador
	// headless local). Transparência: a IA e o usuário sabem o que viram.
	OrigemHTML string `json:"origem_html,omitempty"`
}

// Visiveis devolve só os blocos não ocultos, na ordem atual.
func (p *Pagina) Visiveis() []Bloco {
	var out []Bloco
	for _, b := range p.Blocos {
		if !b.Oculto {
			out = append(out, b)
		}
	}
	return out
}

// --- Parser HTML mínimo (stdlib) -------------------------------------------

type no struct {
	tag    string
	attrs  map[string]string
	filhos []*no
	texto  string // só para nós de texto (tag == "#texto")
	pai    *no
}

var elementosVazios = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

var (
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)\b[^>]*>.*?</(script|style)\s*>`)
	reTag         = regexp.MustCompile(`(?s)<!--.*?-->|<![^>]*>|<\?[^>]*\?>|</?([a-zA-Z][a-zA-Z0-9-]*)((?:\s+[^<>]*?)?)(/?)>`)
	reAtributo    = regexp.MustCompile(`([a-zA-Z_:][-a-zA-Z0-9_:.]*)(?:\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+)))?`)
	reEspacos     = regexp.MustCompile(`\s+`)
)

// analisarHTML monta uma árvore simples a partir do HTML. Não é um parser
// completo da especificação (não trata toda a recuperação de erros dos
// navegadores), mas é robusto o bastante para páginas reais comuns:
// tags não fechadas, atributos sem aspas, comentários e scripts.
func analisarHTML(fonte string) *no {
	// Script/style: conteúdo é código, não conteúdo da página. Mantemos
	// as tags (para contar rastreadores) e removemos o miolo, que pode
	// conter "<" e ">" que confundiriam o parser.
	fonte = reScriptStyle.ReplaceAllString(fonte, "<$1></$2>")
	raiz := &no{tag: "#raiz", attrs: map[string]string{}}
	atual := raiz
	pos := 0
	for _, m := range reTag.FindAllStringSubmatchIndex(fonte, -1) {
		if m[0] > pos {
			adicionarTexto(atual, fonte[pos:m[0]])
		}
		pos = m[1]
		if m[2] < 0 { // comentário, doctype ou processing instruction
			continue
		}
		nome := strings.ToLower(fonte[m[2]:m[3]])
		bruto := fonte[m[0]:m[1]]
		if strings.HasPrefix(bruto, "</") {
			// Sobe até a tag correspondente, se existir.
			for n := atual; n != raiz; n = n.pai {
				if n.tag == nome {
					atual = n.pai
					break
				}
			}
			continue
		}
		// Fechamento implícito dos casos mais comuns.
		if (nome == "p" || nome == "li" || nome == "tr") && atual.tag == nome {
			atual = atual.pai
		}
		n := &no{tag: nome, attrs: analisarAtributos(fonte[m[4]:m[5]]), pai: atual}
		atual.filhos = append(atual.filhos, n)
		autofechada := m[6] >= 0 && fonte[m[6]:m[7]] == "/"
		if !elementosVazios[nome] && !autofechada {
			atual = n
		}
	}
	if pos < len(fonte) {
		adicionarTexto(atual, fonte[pos:])
	}
	return raiz
}

func adicionarTexto(pai *no, bruto string) {
	if strings.TrimSpace(bruto) == "" {
		return
	}
	pai.filhos = append(pai.filhos, &no{tag: "#texto", texto: bruto, pai: pai})
}

func analisarAtributos(bruto string) map[string]string {
	attrs := map[string]string{}
	for _, m := range reAtributo.FindAllStringSubmatch(bruto, -1) {
		valor := m[2]
		if valor == "" {
			valor = m[3]
		}
		if valor == "" {
			valor = m[4]
		}
		attrs[strings.ToLower(m[1])] = html.UnescapeString(valor)
	}
	return attrs
}

// textoDe devolve todo o texto visível sob um nó, normalizado.
func textoDe(n *no) string {
	var sb strings.Builder
	var andar func(*no)
	andar = func(x *no) {
		if x.tag == "#texto" {
			sb.WriteString(html.UnescapeString(x.texto))
			sb.WriteString(" ")
			return
		}
		if x.tag == "script" || x.tag == "style" || x.tag == "noscript" {
			return
		}
		for _, f := range x.filhos {
			andar(f)
		}
	}
	andar(n)
	return strings.TrimSpace(reEspacos.ReplaceAllString(sb.String(), " "))
}

// --- Classificação ----------------------------------------------------------

var (
	rePreco      = regexp.MustCompile(`R\$\s?\d{1,3}(?:\.\d{3})*(?:,\d{2})?`)
	reEstrelas   = regexp.MustCompile(`[★☆]{2,}|[0-5][.,]\d\s*(?:/|de)\s*5`)
	reAvaliacoes = regexp.MustCompile(`(?i)\d+\s*(?:avaliaç|avaliac|reviews?)`)
)

// marcadoresPropaganda são heurísticas de classe/id que denunciam anúncio,
// rastreador ou interrupção (cookie, popup, newsletter).
var marcadoresPropaganda = []string{
	"publicidade", "patrocinado", "sponsored", "anuncio", "anúncio",
	"banner", "cookie", "popup", "pop-up", "newsletter", "adsense",
	"ad-slot", "adslot", "advert", "promo-box", "modal-promo",
}

var marcadoresComentario = []string{
	"comentario", "comentário", "comment", "review-text", "depoimento",
}

var marcadoresAvaliacao = []string{
	"rating", "avaliacao", "avaliação", "stars", "estrelas", "score",
}

func contemMarcador(n *no, marcadores []string) bool {
	ident := strings.ToLower(n.attrs["class"] + " " + n.attrs["id"])
	// "ad" sozinho é comum demais (ex.: "header"); exige fronteira.
	for _, m := range marcadores {
		if strings.Contains(ident, m) {
			return true
		}
	}
	for _, parte := range strings.FieldsFunc(ident, func(r rune) bool {
		return r == '-' || r == '_' || r == ' '
	}) {
		if parte == "ad" || parte == "ads" {
			return true
		}
	}
	return false
}

func contextoPropaganda(n *no) bool {
	for x := n; x != nil; x = x.pai {
		if contemMarcador(x, marcadoresPropaganda) {
			return true
		}
	}
	return false
}

func contextoComentario(n *no) bool {
	for x := n; x != nil; x = x.pai {
		if contemMarcador(x, marcadoresComentario) {
			return true
		}
	}
	return false
}

type extrator struct {
	base         *url.URL
	blocos       []Bloco
	vistos       map[string]bool
	rastreadores int
	titulo       string
}

func (e *extrator) adicionar(tipo Tipo, rotulo, conteudo, link string, oculto bool) {
	conteudo = strings.TrimSpace(conteudo)
	if conteudo == "" && link == "" {
		return
	}
	if len([]rune(conteudo)) > 600 {
		conteudo = string([]rune(conteudo)[:600]) + "…"
	}
	chave := string(tipo) + "|" + conteudo + "|" + link
	if e.vistos[chave] || len(e.blocos) >= 200 {
		return
	}
	e.vistos[chave] = true
	e.blocos = append(e.blocos, Bloco{
		Tipo: tipo, Rotulo: rotulo, Conteudo: conteudo, URL: link, Oculto: oculto,
	})
}

func (e *extrator) resolver(link string) string {
	if link == "" || e.base == nil {
		return link
	}
	ref, err := url.Parse(link)
	if err != nil {
		return link
	}
	return e.base.ResolveReference(ref).String()
}

// Extrair desmonta o HTML de uma página em blocos semânticos.
// Propaganda e rastreadores nascem ocultos — mas continuam na lista,
// marcados, para o usuário poder ver o que foi escondido dele.
func Extrair(htmlFonte, urlPagina string) *Pagina {
	raiz := analisarHTML(htmlFonte)
	e := &extrator{vistos: map[string]bool{}}
	if u, err := url.Parse(urlPagina); err == nil {
		e.base = u
	}
	e.andar(raiz, false)
	p := &Pagina{
		URL:          urlPagina,
		Titulo:       e.titulo,
		Blocos:       e.blocos,
		HTMLOriginal: htmlFonte,
		Rastreadores: e.rastreadores,
	}
	p.TipoPagina = detectarTipoPagina(p)
	for i := range p.Blocos {
		p.Blocos[i].ID = idBloco(i)
		p.Blocos[i].Ordem = i
	}
	if p.Blocos == nil {
		p.Blocos = []Bloco{}
	}
	return p
}

func idBloco(i int) string {
	const digitos = "0123456789"
	if i == 0 {
		return "b0"
	}
	s := ""
	for i > 0 {
		s = string(digitos[i%10]) + s
		i /= 10
	}
	return "b" + s
}

// andar percorre a árvore classificando nós. Quando um nó vira bloco,
// não descemos nos filhos dele (evita duplicar o mesmo conteúdo).
func (e *extrator) andar(n *no, dentroDeLink bool) {
	switch n.tag {
	case "script", "style", "noscript", "svg", "head":
		if n.tag == "script" {
			e.rastreadores++
		}
		// O <title> mora no head; tratamos à parte abaixo.
		if n.tag == "head" {
			for _, f := range n.filhos {
				if f.tag == "title" {
					e.titulo = textoDe(f)
				}
				if f.tag == "script" {
					e.rastreadores++
				}
			}
		}
		return
	case "iframe":
		e.rastreadores++
		e.adicionar(TipoPropaganda, "Conteúdo embutido de terceiros",
			"iframe: "+e.resolver(n.attrs["src"]), e.resolver(n.attrs["src"]), true)
		return
	}

	// Propaganda: nasce oculta, mas registrada.
	if n.tag != "#raiz" && n.tag != "body" && n.tag != "html" && contemMarcador(n, marcadoresPropaganda) {
		texto := textoDe(n)
		if texto == "" {
			texto = "bloco de propaganda/rastreador (" + n.tag + ")"
		}
		e.adicionar(TipoPropaganda, "Propaganda", texto, "", true)
		return
	}

	switch n.tag {
	case "h1":
		texto := textoDe(n)
		if e.titulo == "" {
			e.titulo = texto
		}
		e.adicionar(TipoTitulo, "Título", texto, "", false)
		return
	case "h2", "h3", "h4", "h5", "h6":
		e.adicionar(TipoTexto, "Subtítulo", textoDe(n), "", contextoPropaganda(n))
		return
	case "img":
		src := e.resolver(n.attrs["src"])
		if src == "" {
			src = e.resolver(n.attrs["data-src"])
		}
		alt := strings.TrimSpace(n.attrs["alt"])
		if alt == "" {
			alt = "imagem"
		}
		// Ícones minúsculos e pixels de rastreio não são foto.
		if n.attrs["width"] == "1" || n.attrs["height"] == "1" {
			e.rastreadores++
			return
		}
		e.adicionar(TipoFoto, "Foto", alt, src, contextoPropaganda(n))
		return
	case "form":
		e.adicionar(TipoFormulario, "Formulário", descreverFormulario(n),
			e.resolver(n.attrs["action"]), false)
		return
	case "button":
		e.adicionar(TipoAcao, "Ação", textoDe(n), "", contextoPropaganda(n))
		return
	case "a":
		texto := textoDe(n)
		href := e.resolver(n.attrs["href"])
		if texto == "" {
			// Link só com imagem: deixa a foto aparecer.
			for _, f := range n.filhos {
				e.andar(f, true)
			}
			return
		}
		if ehAcao(n, texto) {
			e.adicionar(TipoAcao, "Ação", texto, href, contextoPropaganda(n))
		} else {
			e.adicionar(TipoLink, "Link", texto, href, contextoPropaganda(n))
		}
		return
	case "p", "li", "blockquote", "td", "figcaption", "span", "div", "section", "article":
		if e.classificarTexto(n) {
			return
		}
	}

	for _, f := range n.filhos {
		e.andar(f, dentroDeLink)
	}
}

// classificarTexto tenta transformar um elemento de texto em bloco.
// Devolve true se o nó foi consumido (não descer nos filhos).
func (e *extrator) classificarTexto(n *no) bool {
	texto := textoDe(n)
	if texto == "" {
		return false
	}
	oculto := contextoPropaganda(n)

	// Preço: elemento cujo texto é (quase) só o preço, ou marcado como tal.
	if preco := rePreco.FindString(texto); preco != "" {
		ident := strings.ToLower(n.attrs["class"] + " " + n.attrs["id"])
		if strings.Contains(ident, "preco") || strings.Contains(ident, "preço") ||
			strings.Contains(ident, "price") || len(texto) <= len(preco)+24 {
			e.adicionar(TipoPreco, "Preço", preco, "", oculto)
			return true
		}
	}

	// Avaliação: estrelas, nota x/5 ou contagem de avaliações.
	if reEstrelas.MatchString(texto) || contemMarcador(n, marcadoresAvaliacao) ||
		(reAvaliacoes.MatchString(texto) && len(texto) <= 80) {
		if len(texto) <= 120 {
			e.adicionar(TipoAvaliacao, "Avaliação", texto, "", oculto)
			return true
		}
	}

	// Só elementos "folha" de texto viram bloco de texto/comentário;
	// contêineres grandes descem para os filhos para não duplicar.
	if n.tag == "div" || n.tag == "section" || n.tag == "article" {
		if temFilhoBloco(n) {
			return false
		}
	}
	if len(texto) < 2 {
		return false
	}
	if contextoComentario(n) {
		e.adicionar(TipoComentario, "Comentário", texto, "", oculto)
		return true
	}
	// Span/div curto sem filhos de bloco provavelmente é rótulo solto;
	// só vira texto se tiver substância.
	if (n.tag == "span" || n.tag == "div") && len(texto) < 40 {
		return false
	}
	e.adicionar(TipoTexto, "Texto", texto, "", oculto)
	return true
}

func temFilhoBloco(n *no) bool {
	for _, f := range n.filhos {
		switch f.tag {
		case "p", "div", "section", "article", "ul", "ol", "table", "form",
			"h1", "h2", "h3", "h4", "h5", "h6", "blockquote", "figure":
			return true
		}
	}
	return false
}

var verbosAcao = []string{
	"comprar", "adicionar", "carrinho", "candidatar", "candidatura",
	"enviar", "assinar", "baixar", "download", "entrar", "login",
	"cadastrar", "continuar", "finalizar", "checkout", "aplicar",
	"inscrever", "participar", "quero", "ver oferta", "saiba mais",
}

func ehAcao(n *no, texto string) bool {
	ident := strings.ToLower(n.attrs["class"] + " " + n.attrs["id"] + " " + n.attrs["role"])
	if strings.Contains(ident, "btn") || strings.Contains(ident, "button") ||
		strings.Contains(ident, "cta") || strings.Contains(ident, "comprar") {
		return true
	}
	baixo := strings.ToLower(texto)
	if len(texto) <= 40 {
		for _, v := range verbosAcao {
			if strings.Contains(baixo, v) {
				return true
			}
		}
	}
	return false
}

// descreverFormulario resume os campos de um formulário sem expor valores.
func descreverFormulario(n *no) string {
	var campos []string
	var andar func(*no)
	andar = func(x *no) {
		switch x.tag {
		case "input", "select", "textarea":
			tipo := x.attrs["type"]
			if tipo == "" {
				tipo = x.tag
			}
			if tipo == "hidden" || tipo == "submit" {
				break
			}
			nome := x.attrs["placeholder"]
			if nome == "" {
				nome = x.attrs["name"]
			}
			if nome == "" {
				nome = x.attrs["aria-label"]
			}
			if nome == "" {
				nome = tipo
			}
			campos = append(campos, nome+" ("+tipo+")")
		}
		for _, f := range x.filhos {
			andar(f)
		}
	}
	andar(n)
	if len(campos) == 0 {
		return "formulário sem campos visíveis"
	}
	return "campos: " + strings.Join(campos, ", ")
}

// detectarTipoPagina classifica a página pelo conjunto de blocos.
func detectarTipoPagina(p *Pagina) TipoPagina {
	var temPreco, temAcaoCompra, temAcaoCandidatura bool
	textoGeral := strings.ToLower(p.Titulo)
	for _, b := range p.Blocos {
		textoGeral += " " + strings.ToLower(b.Conteudo)
		switch b.Tipo {
		case TipoPreco:
			temPreco = true
		case TipoAcao:
			baixo := strings.ToLower(b.Conteudo)
			if strings.Contains(baixo, "comprar") || strings.Contains(baixo, "carrinho") {
				temAcaoCompra = true
			}
			if strings.Contains(baixo, "candidat") || strings.Contains(baixo, "aplicar") {
				temAcaoCandidatura = true
			}
		}
	}
	switch {
	case temAcaoCandidatura || (strings.Contains(textoGeral, "vaga") &&
		(strings.Contains(textoGeral, "requisitos") || strings.Contains(textoGeral, "salário") ||
			strings.Contains(textoGeral, "salario"))):
		return PaginaVaga
	case temPreco && temAcaoCompra:
		return PaginaLoja
	case strings.Contains(textoGeral, "publicado em") ||
		strings.Contains(textoGeral, "por ") && strings.Contains(textoGeral, "atualizado em"):
		return PaginaNoticia
	case temPreco:
		return PaginaLoja
	default:
		// Notícia genérica: muito texto corrido e nenhum preço/ação.
		textos := 0
		for _, b := range p.Blocos {
			if b.Tipo == TipoTexto && len(b.Conteudo) > 120 {
				textos++
			}
		}
		if textos >= 3 {
			return PaginaNoticia
		}
		return PaginaGenerico
	}
}
