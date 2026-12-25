package cena

import (
	"fmt"
	"strings"

	"github.com/informeai/recompor/internal/ir"
)

// RenderizarSVG desenha a cena como SVG gerado pela engine: XML
// montado em Go, texto escapado, nenhum script, nenhum CSS, nenhum
// DOM. É a prova da engine desenhando sem HTML/CSS/JS — o mesmo plano
// de frames que um renderizador nativo de janela consumiria depois.
//
// Com plano de animação, o SVG carrega animação declarativa SMIL
// (<animate>/<animateTransform>) gerada a partir das transições:
// elementos movem, crescem, aparecem e somem conforme o que a
// conversa pediu. Sem plano (ou plano vazio), é a cena parada.
func RenderizarSVG(doc *ir.Documento, cena *Cena, plano *Plano) string {
	porID := map[string]ir.Elemento{}
	for _, e := range doc.Elementos {
		porID[e.ID] = e
	}
	transicoes := map[string]Transicao{}
	if plano != nil {
		for _, t := range plano.Transicoes {
			transicoes[t.ID] = t
		}
	}

	var sb strings.Builder
	fmt.Fprintf(&sb, `<svg xmlns="http://www.w3.org/2000/svg" width="%s" height="%s" viewBox="0 0 %s %s" role="img">`,
		num(cena.Largura), num(cena.Altura), num(cena.Largura), num(cena.Altura))
	sb.WriteString("\n<title>" + escaparTexto(tituloCena(doc)) + "</title>")
	fmt.Fprintf(&sb, "\n<rect x=\"0\" y=\"0\" width=\"%s\" height=\"%s\" fill=\"#0d1117\"/>",
		num(cena.Largura), num(cena.Altura))

	for _, frame := range cena.Frames {
		elemento := porID[frame.ID]
		desenharElemento(&sb, elemento, frame, transicoes[frame.ID], true)
	}
	// Quem sumiu na transformação ainda aparece uma última vez,
	// desvanecendo — a animação conta o que aconteceu.
	if plano != nil {
		for _, t := range plano.Transicoes {
			if t.Movimento == Sumir && t.De != nil {
				desenharElemento(&sb, porID[t.ID], *t.De, t, false)
			}
		}
	}
	sb.WriteString("\n</svg>\n")
	return sb.String()
}

func tituloCena(doc *ir.Documento) string {
	if doc.Titulo != "" {
		return "recompor — " + doc.Titulo
	}
	return "recompor — " + doc.URL
}

// cores por tipo semântico: a identidade visual da engine, não do site.
var cores = map[string]string{
	"titulo":     "#58a6ff",
	"preco":      "#3fb950",
	"foto":       "#8b949e",
	"avaliacao":  "#d29922",
	"texto":      "#e6edf3",
	"acao":       "#bc8cff",
	"link":       "#58a6ff",
	"formulario": "#79c0ff",
	"comentario": "#c9d1d9",
	"propaganda": "#f85149",
}

func corDe(tipo string) string {
	if c, ok := cores[tipo]; ok {
		return c
	}
	return "#e6edf3"
}

func desenharElemento(sb *strings.Builder, e ir.Elemento, f Frame, t Transicao, fica bool) {
	cor := corDe(f.Tipo)
	duracao := fmt.Sprintf("%dms", t.DuracaoMS)
	temTransicao := t.Movimento != "" && t.DuracaoMS > 0

	fmt.Fprintf(sb, "\n<g data-id=\"%s\" data-tipo=\"%s\" transform=\"translate(%s %s)\" opacity=\"%s\">",
		escaparAtributo(f.ID), escaparAtributo(f.Tipo), num(f.X), num(f.Y), num(f.Opacidade))
	if temTransicao {
		animarTransformacao(sb, f, t, duracao)
		animarOpacidade(sb, t, duracao, fica)
	}

	// Cartão do elemento.
	larguraBorda := 1.0
	if f.Destaque {
		larguraBorda = 2.5
	}
	fmt.Fprintf(sb, "\n<rect x=\"0\" y=\"0\" width=\"%s\" height=\"%s\" rx=\"10\" fill=\"#161b22\" stroke=\"%s\" stroke-width=\"%s\">",
		num(f.Largura), num(f.Altura), cor, num(larguraBorda))
	if temTransicao && t.De != nil && t.Para != nil {
		animarAtributo(sb, "width", t.De.Largura, t.Para.Largura, duracao)
		animarAtributo(sb, "height", t.De.Altura, t.Para.Altura, duracao)
	}
	sb.WriteString("</rect>")

	// Rótulo do tipo: o significado, sempre visível.
	fmt.Fprintf(sb, "\n<text x=\"14\" y=\"18\" font-family=\"monospace\" font-size=\"11\" letter-spacing=\"1\" fill=\"%s\">%s</text>",
		cor, escaparTexto(strings.ToUpper(rotuloTipo(f.Tipo))))

	if f.Tipo == "foto" {
		desenharFoto(sb, e, f)
	} else {
		desenharTexto(sb, e, f, cor, t, duracao)
	}
	sb.WriteString("\n</g>")
}

func desenharFoto(sb *strings.Builder, e ir.Elemento, f Frame) {
	alturaImagem := f.Altura - f.Fonte*1.4 - 28
	if alturaImagem < 40 {
		alturaImagem = 40
	}
	// Só http/https vira imagem; qualquer outra coisa é texto. A URL
	// vai escapada como atributo — conteúdo da página nunca injeta.
	if strings.HasPrefix(e.URL, "http://") || strings.HasPrefix(e.URL, "https://") {
		fmt.Fprintf(sb, "\n<image x=\"10\" y=\"24\" width=\"%s\" height=\"%s\" href=\"%s\" preserveAspectRatio=\"xMidYMid slice\"/>",
			num(f.Largura-20), num(alturaImagem), escaparAtributo(e.URL))
	} else {
		fmt.Fprintf(sb, "\n<rect x=\"10\" y=\"24\" width=\"%s\" height=\"%s\" rx=\"8\" fill=\"#1c2330\"/>",
			num(f.Largura-20), num(alturaImagem))
		fmt.Fprintf(sb, "\n<text x=\"%s\" y=\"%s\" font-family=\"monospace\" font-size=\"28\" fill=\"#8b949e\" text-anchor=\"middle\">▦</text>",
			num(f.Largura/2), num(24+alturaImagem/2+10))
	}
	legenda := ""
	if len(f.Linhas) > 0 {
		legenda = f.Linhas[0]
	}
	fmt.Fprintf(sb, "\n<text x=\"14\" y=\"%s\" font-family=\"monospace\" font-size=\"%s\" fill=\"#c9d1d9\">%s</text>",
		num(f.Altura-10), num(f.Fonte), escaparTexto(legenda))
}

func desenharTexto(sb *strings.Builder, e ir.Elemento, f Frame, cor string, t Transicao, duracao string) {
	peso := "normal"
	if f.Tipo == "titulo" || f.Tipo == "preco" || f.Tipo == "acao" || f.Destaque {
		peso = "bold"
	}
	estilo := ""
	if f.Tipo == "comentario" {
		estilo = ` font-style="italic"`
	}
	y := 18 + f.Fonte*1.15
	for _, linha := range f.Linhas {
		fmt.Fprintf(sb, "\n<text x=\"14\" y=\"%s\" font-family=\"monospace\" font-size=\"%s\" font-weight=\"%s\"%s fill=\"%s\">",
			num(y), num(f.Fonte), peso, estilo, cor)
		if t.Movimento != "" && t.De != nil && t.Para != nil &&
			(t.Movimento == Crescer || t.Movimento == Encolher || t.Movimento == MoverCrescer) {
			animarAtributo(sb, "font-size", t.De.Fonte, t.Para.Fonte, duracao)
		}
		sb.WriteString(escaparTexto(linha) + "</text>")
		y += f.Fonte * 1.35
	}
	if len(f.Linhas) == 0 && e.Conteudo != "" {
		fmt.Fprintf(sb, "\n<text x=\"14\" y=\"%s\" font-family=\"monospace\" font-size=\"%s\" fill=\"%s\">%s</text>",
			num(y), num(f.Fonte), cor, escaparTexto(e.Conteudo))
	}
}

// --- SMIL: o plano de animação como dado, executado declarativamente -------

func animarTransformacao(sb *strings.Builder, f Frame, t Transicao, duracao string) {
	switch t.Movimento {
	case Aparecer:
		// Nasce um pouco abaixo e sobe para o lugar.
		fmt.Fprintf(sb, "\n<animateTransform attributeName=\"transform\" type=\"translate\" from=\"%s %s\" to=\"%s %s\" dur=\"%s\" fill=\"freeze\"/>",
			num(f.X), num(f.Y+16), num(f.X), num(f.Y), duracao)
	case Sumir:
		fmt.Fprintf(sb, "\n<animateTransform attributeName=\"transform\" type=\"translate\" from=\"%s %s\" to=\"%s %s\" dur=\"%s\" fill=\"freeze\"/>",
			num(f.X), num(f.Y), num(f.X), num(f.Y-10), duracao)
	default:
		if t.De != nil && t.Para != nil &&
			(t.De.X != t.Para.X || t.De.Y != t.Para.Y) {
			fmt.Fprintf(sb, "\n<animateTransform attributeName=\"transform\" type=\"translate\" from=\"%s %s\" to=\"%s %s\" dur=\"%s\" fill=\"freeze\"/>",
				num(t.De.X), num(t.De.Y), num(t.Para.X), num(t.Para.Y), duracao)
		}
	}
}

func animarOpacidade(sb *strings.Builder, t Transicao, duracao string, fica bool) {
	switch {
	case t.Movimento == Aparecer:
		fmt.Fprintf(sb, "\n<animate attributeName=\"opacity\" from=\"0\" to=\"1\" dur=\"%s\" fill=\"freeze\"/>", duracao)
	case t.Movimento == Sumir || !fica:
		fmt.Fprintf(sb, "\n<animate attributeName=\"opacity\" from=\"1\" to=\"0\" dur=\"%s\" fill=\"freeze\"/>", duracao)
	}
}

func animarAtributo(sb *strings.Builder, atributo string, de, para float64, duracao string) {
	if de == para {
		return
	}
	fmt.Fprintf(sb, "<animate attributeName=\"%s\" from=\"%s\" to=\"%s\" dur=\"%s\" fill=\"freeze\"/>",
		atributo, num(de), num(para), duracao)
}

func rotuloTipo(tipo string) string {
	rotulos := map[string]string{
		"titulo": "título", "preco": "preço", "foto": "foto",
		"avaliacao": "avaliação", "texto": "texto", "acao": "ação",
		"link": "link", "formulario": "formulário",
		"comentario": "comentário", "propaganda": "propaganda",
	}
	if r, ok := rotulos[tipo]; ok {
		return r
	}
	return tipo
}

// escaparTexto/escaparAtributo: conteúdo da página é dado, nunca
// marcação. Sem isso, um título malicioso quebraria o SVG ou
// injetaria elemento/script — a engine não executa o site.
var escapadorTexto = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;",
)
var escapadorAtributo = strings.NewReplacer(
	"&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#39;",
)

func escaparTexto(s string) string    { return escapadorTexto.Replace(s) }
func escaparAtributo(s string) string { return escapadorAtributo.Replace(s) }

// num formata número para atributo SVG sem casas inúteis.
func num(v float64) string {
	s := fmt.Sprintf("%.2f", v)
	s = strings.TrimRight(s, "0")
	s = strings.TrimRight(s, ".")
	if s == "-0" || s == "" {
		s = "0"
	}
	return s
}
