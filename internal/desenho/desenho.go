// Package desenho é o renderizador de janela da engine do recompor:
// consome os frames de internal/cena e rasteriza a cena com desenho
// próprio em Go puro (image/draw + atlas de glifos embutido), sem
// HTML/CSS/JS, sem DOM e sem dependência externa.
//
// É o mesmo plano de frames que o renderizador SVG executa — a
// diferença é o alvo: aqui sai pixel (image.RGBA), pronto para uma
// janela nativa apresentar, um PNG salvar ou um GIF animar. A janela
// (desktop/) só apresenta a imagem e captura a conversa; quem desenha
// é a engine, igual em qualquer sistema operacional.
package desenho

import (
	"image"
	"image/color"
	"math"
	"strings"

	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/ir"
)

// Paleta da engine — a mesma identidade do renderizador SVG: fundo
// escuro, cartão um tom acima, cor por significado semântico. A cor
// é do tipo do elemento, nunca do site de origem.
var (
	corFundo   = color.RGBA{0x0d, 0x11, 0x17, 255}
	corCartao  = color.RGBA{0x16, 0x1b, 0x22, 255}
	corAcao    = color.RGBA{0x2a, 0x1f, 0x3d, 255} // faixa da ação, roxo escuro
	corFoto    = color.RGBA{0x1c, 0x23, 0x30, 255} // placeholder da foto
	corLegenda = color.RGBA{0xc9, 0xd1, 0xd9, 255}
)

var coresTipo = map[string]color.RGBA{
	"titulo":     {0x58, 0xa6, 0xff, 255},
	"preco":      {0x3f, 0xb9, 0x50, 255},
	"foto":       {0x8b, 0x94, 0x9e, 255},
	"avaliacao":  {0xd2, 0x99, 0x22, 255},
	"texto":      {0xe6, 0xed, 0xf3, 255},
	"acao":       {0xbc, 0x8c, 0xff, 255},
	"link":       {0x58, 0xa6, 0xff, 255},
	"formulario": {0x79, 0xc0, 0xff, 255},
	"comentario": {0xc9, 0xd1, 0xd9, 255},
	"propaganda": {0xf8, 0x51, 0x49, 255},
}

func corDe(tipo string) color.RGBA {
	if c, ok := coresTipo[tipo]; ok {
		return c
	}
	return coresTipo["texto"]
}

var rotulos = map[string]string{
	"titulo": "TÍTULO", "preco": "PREÇO", "foto": "FOTO",
	"avaliacao": "AVALIAÇÃO", "texto": "TEXTO", "acao": "AÇÃO",
	"link": "LINK", "formulario": "FORMULÁRIO",
	"comentario": "COMENTÁRIO", "propaganda": "PROPAGANDA",
}

func rotuloDe(tipo string) string {
	if r, ok := rotulos[tipo]; ok {
		return r
	}
	return strings.ToUpper(tipo)
}

// Opcoes ajusta a rasterização. Escala multiplica a cena (ex.: 2 para
// telas retina); zero ou negativo usa 1.
type Opcoes struct {
	Escala float64
}

func (o Opcoes) escala() float64 {
	if o.Escala <= 0 {
		return 1
	}
	return o.Escala
}

// Renderizar rasteriza a cena inteira: fundo, um cartão por frame na
// ordem da cena (quem aparece/some por cima, na ordem dos frames),
// rótulo do significado, linhas já quebradas pela engine recortadas
// no cartão. Determinístico: mesma cena, mesmos pixels.
func Renderizar(doc *ir.Documento, c *cena.Cena, op Opcoes) *image.RGBA {
	escala := op.escala()
	largura := int(math.Ceil(c.Largura * escala))
	altura := int(math.Ceil(c.Altura * escala))
	if largura < 1 {
		largura = 1
	}
	if altura < 1 {
		altura = 1
	}
	img := image.NewRGBA(image.Rect(0, 0, largura, altura))
	preencher(img, img.Bounds(), corFundo)

	porID := map[string]ir.Elemento{}
	if doc != nil {
		for _, e := range doc.Elementos {
			porID[e.ID] = e
		}
	}
	for _, frame := range c.Frames {
		desenharFrame(img, porID[frame.ID], frame, escala)
	}
	return img
}

func preencher(img *image.RGBA, area image.Rectangle, cor color.RGBA) {
	area = area.Intersect(img.Bounds())
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			i := img.PixOffset(x, y)
			img.Pix[i+0], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = cor.R, cor.G, cor.B, 255
		}
	}
}

// desenharFrame pinta um elemento: cartão arredondado com borda na
// cor do significado (mais grossa em destaque), rótulo, e o conteúdo
// conforme o tipo — foto vira placeholder com legenda nesta rodada
// (baixar a imagem real é passo futuro, com cache); ação é faixa;
// o resto é texto nas linhas da cena.
func desenharFrame(img *image.RGBA, e ir.Elemento, f cena.Frame, escala float64) {
	opacidade := f.Opacidade
	if opacidade <= 0 {
		return
	}
	if opacidade > 1 {
		opacidade = 1
	}
	x := f.X * escala
	y := f.Y * escala
	largura := f.Largura * escala
	altura := f.Altura * escala
	cor := corDe(f.Tipo)

	fundo := corCartao
	if f.Tipo == "acao" {
		fundo = corAcao
	}
	borda := 1.0 * escala
	if f.Destaque {
		borda = 2.5 * escala
	}
	raio := 10 * escala
	cartaoArredondado(img, x, y, largura, altura, raio, borda, fundo, cor, opacidade)

	// Recorte interno: texto nenhum vaza do cartão.
	recorte := image.Rect(
		int(math.Ceil(x+4*escala)), int(math.Ceil(y+3*escala)),
		int(math.Floor(x+largura-4*escala)), int(math.Floor(y+altura-3*escala)),
	).Intersect(img.Bounds())

	// Rótulo do significado, sempre visível.
	desenharTexto(img, rotuloDe(f.Tipo), x+14*escala, y+18*escala, 11*escala, cor, false, opacidade, recorte)

	if f.Tipo == "foto" {
		desenharFoto(img, e, f, x, y, largura, altura, escala, opacidade, recorte)
		return
	}
	desenharLinhas(img, e, f, x, y, largura, escala, cor, opacidade, recorte)
}

func desenharFoto(img *image.RGBA, e ir.Elemento, f cena.Frame, x, y, largura, altura, escala, opacidade float64, recorte image.Rectangle) {
	fonte := f.Fonte * escala
	alturaImagem := altura - fonte*1.4 - 28*escala
	if alturaImagem < 40*escala {
		alturaImagem = 40 * escala
	}
	// Placeholder: nesta rodada a engine não baixa a imagem do site
	// (rede/cache é passo futuro); o espaço e a legenda já são os da
	// cena, então a foto real entra depois sem mudar o layout.
	cartaoArredondado(img, x+10*escala, y+24*escala, largura-20*escala, alturaImagem,
		8*escala, 0, corFoto, corFoto, opacidade)
	simbolo := "▦"
	tamanhoSimbolo := 28 * escala
	desenharTexto(img, simbolo,
		x+largura/2-larguraTexto(simbolo, tamanhoSimbolo, false)/2,
		y+24*escala+alturaImagem/2+10*escala,
		tamanhoSimbolo, corDe("foto"), false, opacidade, recorte)
	legenda := ""
	if len(f.Linhas) > 0 {
		legenda = f.Linhas[0]
	}
	if legenda != "" {
		desenharTexto(img, legenda, x+14*escala, y+altura-10*escala, fonte, corLegenda, false, opacidade, recorte)
	}
}

func desenharLinhas(img *image.RGBA, e ir.Elemento, f cena.Frame, x, y, largura, escala float64, cor color.RGBA, opacidade float64, recorte image.Rectangle) {
	negrito := f.Tipo == "titulo" || f.Tipo == "preco" || f.Tipo == "acao" || f.Destaque
	linhas := f.Linhas
	if len(linhas) == 0 && e.Conteudo != "" {
		linhas = []string{e.Conteudo}
	}
	fonte := f.Fonte * escala
	disponivel := largura - 28*escala
	baseY := y + 18*escala + fonte*1.15
	for _, linha := range linhas {
		// A quebra de linhas da cena estima 0,58em/caractere; a fonte
		// real é um pouco mais larga. Se a linha não couber, encolhe
		// só ela — recorte é a rede de segurança, não o plano.
		tamanho := fonte
		if w := larguraTexto(linha, tamanho, negrito); w > disponivel && w > 0 {
			tamanho = tamanho * disponivel / w
		}
		inicioX := x + 14*escala
		if f.Tipo == "acao" {
			// Ação é faixa: o verbo fica no centro, como um convite —
			// mas quem executa é a conversa, não um clique.
			inicioX = x + (largura-larguraTexto(linha, tamanho, negrito))/2
		}
		desenharTexto(img, linha, inicioX, baseY, tamanho, cor, negrito, opacidade, recorte)
		baseY += fonte * 1.35
	}
}

// cartaoArredondado preenche o retângulo arredondado e pinta a borda
// (largura em px; 0 = sem borda), misturando com o destino pela
// opacidade — é assim que aparecer/sumir desvanece sobre o fundo.
func cartaoArredondado(img *image.RGBA, x, y, largura, altura, raio, borda float64, fundo, corBorda color.RGBA, opacidade float64) {
	if raio > largura/2 {
		raio = largura / 2
	}
	if raio > altura/2 {
		raio = altura / 2
	}
	x0 := int(math.Floor(x))
	y0 := int(math.Floor(y))
	x1 := int(math.Ceil(x + largura))
	y1 := int(math.Ceil(y + altura))
	for py := y0; py < y1; py++ {
		for px := x0; px < x1; px++ {
			cx, cy := float64(px)+0.5, float64(py)+0.5
			if !dentroArredondado(cx, cy, x, y, largura, altura, raio) {
				continue
			}
			cor := fundo
			if borda > 0 && !dentroArredondado(cx, cy, x+borda, y+borda, largura-2*borda, altura-2*borda, math.Max(raio-borda, 0)) {
				cor = corBorda
			}
			misturar(img, px, py, cor, opacidade)
		}
	}
}

// dentroArredondado diz se o ponto está no retângulo de cantos
// arredondados (teste por distância ao retângulo interno dos cantos).
func dentroArredondado(px, py, x, y, largura, altura, raio float64) bool {
	if px < x || py < y || px >= x+largura || py >= y+altura {
		return false
	}
	if raio <= 0 {
		return true
	}
	// Centro do canto mais próximo.
	cx := math.Min(math.Max(px, x+raio), x+largura-raio)
	cy := math.Min(math.Max(py, y+raio), y+altura-raio)
	dx, dy := px-cx, py-cy
	return dx*dx+dy*dy <= raio*raio
}
