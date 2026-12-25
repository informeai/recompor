package render

import (
	"regexp"
	"strings"

	"github.com/informeai/recompor/internal/blocos"
)

// A heurística de "esta página depende de JavaScript?" decide se vale
// acordar o navegador headless no modo automático. Ela é conservadora nos
// dois sentidos: página com conteúdo de verdade nunca renderiza à toa
// (navegador é lento), e página vazia com cara de SPA sempre tenta.

var (
	// Raiz típica de SPA ainda vazia no HTML puro: <div id="root"></div>,
	// <div id="app"> </div>, <div id="__next"></div> etc.
	reRaizSPA = regexp.MustCompile(`(?is)<div[^>]*(?:id|class)\s*=\s*["'](?:root|app|__next|__nuxt|nuxt|svelte|main-app)["'][^>]*>\s*</div>`)
	// Conteúdo de <noscript>...</noscript>.
	reNoscript = regexp.MustCompile(`(?is)<noscript[^>]*>(.*?)</noscript>`)
	reScript   = regexp.MustCompile(`(?is)<script\b`)
	reTags     = regexp.MustCompile(`(?s)<[^>]*>`)
)

// conteudoExtraivel soma os caracteres dos blocos visíveis com significado
// (título sozinho não conta como página montada).
func conteudoExtraivel(pagina *blocos.Pagina) (caracteres, blocosUteis int) {
	for _, b := range pagina.Visiveis() {
		if b.Tipo == blocos.TipoTitulo {
			continue
		}
		conteudo := strings.TrimSpace(b.Conteudo)
		if conteudo == "" {
			continue
		}
		caracteres += len([]rune(conteudo))
		blocosUteis++
	}
	return caracteres, blocosUteis
}

// PrecisaJS diz se o HTML puro parece depender de JavaScript para mostrar
// o conteúdo, e por quê (motivo em pt-BR, para o aviso ao usuário).
func PrecisaJS(htmlFonte string, pagina *blocos.Pagina) (bool, string) {
	caracteres, blocosUteis := conteudoExtraivel(pagina)

	// Página rica no HTML puro: o JS pode até enfeitar, mas o conteúdo já
	// está aqui. Não acordar o navegador à toa.
	if caracteres >= 800 || blocosUteis >= 6 {
		return false, ""
	}

	// <noscript> pedindo JavaScript é a página confessando.
	for _, m := range reNoscript.FindAllStringSubmatch(htmlFonte, -1) {
		texto := strings.ToLower(reTags.ReplaceAllString(m[1], " "))
		if strings.Contains(texto, "javascript") || strings.Contains(texto, "enable js") ||
			strings.Contains(texto, "ative o js") || strings.Contains(texto, "habilite o js") {
			return true, "a página pede JavaScript habilitado (noscript)"
		}
	}

	// Raiz de SPA vazia: o conteúdo só nasce depois que o JS roda.
	if reRaizSPA.MatchString(htmlFonte) {
		return true, "raiz de aplicativo vazia no HTML (SPA que monta via JavaScript)"
	}

	// Quase nenhum conteúdo extraível, mas scripts presentes: o miolo
	// provavelmente é montado no navegador.
	scripts := len(reScript.FindAllString(htmlFonte, -1))
	if scripts >= 1 && caracteres < 200 {
		return true, "quase nenhum conteúdo no HTML puro, com scripts presentes"
	}
	if scripts >= 5 && caracteres < 500 {
		return true, "muitos scripts e pouco conteúdo no HTML puro"
	}

	return false, ""
}
