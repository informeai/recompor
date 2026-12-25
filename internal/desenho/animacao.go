package desenho

// Animação como dado, executada pela engine: o plano de internal/cena
// diz o que move/cresce/aparece/some; aqui ele vira quadros — função
// pura de interpolação (plano + t → cena interpolada) e a sequência
// rasterizada, exportável como GIF. Na janela nativa, o mesmo plano é
// amostrado pelo relógio da janela; nenhum CSS/JS decide movimento.

import (
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"io"
	"math"

	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/ir"
)

// Suavizar é o easing "ease-in-out" do plano: cúbico, devagar nas
// pontas e rápido no meio — a transformação se lê como intenção, não
// como teletransporte. t fora de [0,1] é preso nas pontas.
func Suavizar(t float64) float64 {
	t = prender(t)
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

func prender(t float64) float64 {
	if t < 0 {
		return 0
	}
	if t > 1 {
		return 1
	}
	return t
}

func interpolar(de, para, e float64) float64 {
	return de + (para-de)*e
}

func interpolarFrame(de, para cena.Frame, e float64) cena.Frame {
	f := para // conteúdo/linhas/destaque são os do destino
	f.X = interpolar(de.X, para.X, e)
	f.Y = interpolar(de.Y, para.Y, e)
	f.Largura = interpolar(de.Largura, para.Largura, e)
	f.Altura = interpolar(de.Altura, para.Altura, e)
	f.Escala = interpolar(de.Escala, para.Escala, e)
	f.Opacidade = interpolar(de.Opacidade, para.Opacidade, e)
	f.Fonte = interpolar(de.Fonte, para.Fonte, e)
	return f
}

// Interpolar devolve a cena no instante t (0..1) da transformação:
// cada transição do plano é amostrada com o easing; quem não está no
// plano fica onde a cena nova o pôs; quem some desvanece uma última
// vez (e em t=1 já não está). Função pura: mesmas entradas, mesma
// cena — é o que a janela chama a cada quadro e o GIF exporta.
func Interpolar(antes, depois *cena.Cena, plano *cena.Plano, t float64) *cena.Cena {
	e := Suavizar(t)
	resultado := &cena.Cena{Largura: depois.Largura, Altura: depois.Altura}
	if antes != nil {
		// A área também anima: a janela não pula de tamanho.
		resultado.Altura = interpolar(antes.Altura, depois.Altura, e)
		resultado.Largura = interpolar(antes.Largura, depois.Largura, e)
	}
	if plano == nil || len(plano.Transicoes) == 0 {
		resultado.Frames = append(resultado.Frames, depois.Frames...)
		return resultado
	}

	transicoes := map[string]cena.Transicao{}
	for _, tr := range plano.Transicoes {
		transicoes[tr.ID] = tr
	}
	for _, frame := range depois.Frames {
		tr, tem := transicoes[frame.ID]
		if !tem {
			resultado.Frames = append(resultado.Frames, frame)
			continue
		}
		switch tr.Movimento {
		case cena.Aparecer:
			// Nasce um pouco abaixo e sobe desvanecendo para o lugar
			// — mesma coreografia do renderizador SVG.
			f := frame
			f.Y = frame.Y + 16*(1-e)
			f.Opacidade = frame.Opacidade * e
			resultado.Frames = append(resultado.Frames, f)
		default:
			if tr.De != nil && tr.Para != nil {
				resultado.Frames = append(resultado.Frames, interpolarFrame(*tr.De, *tr.Para, e))
			} else {
				resultado.Frames = append(resultado.Frames, frame)
			}
		}
	}
	// Quem sumiu: desvanece subindo um pouco; em t=1, fora da cena.
	if t < 1 {
		for _, tr := range plano.Transicoes {
			if tr.Movimento == cena.Sumir && tr.De != nil {
				f := *tr.De
				f.Y = f.Y - 10*e
				f.Opacidade = f.Opacidade * (1 - e)
				resultado.Frames = append(resultado.Frames, f)
			}
		}
	}
	return resultado
}

// Quadros rasteriza a transformação em n quadros igualmente
// espaçados (incluindo t=0 e t=1). n mínimo 2.
func Quadros(doc *ir.Documento, antes, depois *cena.Cena, plano *cena.Plano, n int, op Opcoes) []*image.RGBA {
	if n < 2 {
		n = 2
	}
	quadros := make([]*image.RGBA, 0, n)
	for i := 0; i < n; i++ {
		t := float64(i) / float64(n-1)
		quadros = append(quadros, Renderizar(doc, Interpolar(antes, depois, plano, t), op))
	}
	return quadros
}

// CodificarGIF escreve os quadros como GIF animado (paleta Plan9,
// quantização com cache por cor, sem dithering — a paleta da engine
// é pequena e chapada, a perda é mínima e fica rápido). O
// atraso por quadro sai da duração do plano; plano vazio/nil usa
// 450ms, a duração padrão da engine. Quadros de tamanhos diferentes
// são compostos sobre a maior área, fundo da engine.
func CodificarGIF(w io.Writer, quadros []*image.RGBA, plano *cena.Plano) error {
	if len(quadros) == 0 {
		return gif.EncodeAll(w, &gif.GIF{})
	}
	largura, altura := 0, 0
	for _, q := range quadros {
		b := q.Bounds()
		largura = int(math.Max(float64(largura), float64(b.Dx())))
		altura = int(math.Max(float64(altura), float64(b.Dy())))
	}
	duracaoMS := 450
	if plano != nil && plano.DuracaoMS > 0 {
		duracaoMS = plano.DuracaoMS
	}
	atraso := duracaoMS / 10 / len(quadros) // centésimos de segundo
	if atraso < 2 {
		atraso = 2
	}
	animacao := &gif.GIF{LoopCount: 0}
	cache := map[uint32]uint8{}
	for _, q := range quadros {
		composto := image.NewRGBA(image.Rect(0, 0, largura, altura))
		preencher(composto, composto.Bounds(), corFundo)
		draw.Draw(composto, q.Bounds(), q, image.Point{}, draw.Src)
		animacao.Image = append(animacao.Image, quantizarPlan9(composto, cache))
		animacao.Delay = append(animacao.Delay, atraso)
	}
	return gif.EncodeAll(w, animacao)
}

// quantizarPlan9 converte para a paleta Plan9 com cache por cor:
// os quadros da engine têm poucas cores únicas (paleta chapada +
// antialiasing), então a busca do vizinho mais próximo roda uma vez
// por cor, não por pixel — a conversão genérica da stdlib, sem
// cache, custava segundos por animação.
func quantizarPlan9(img *image.RGBA, cache map[uint32]uint8) *image.Paletted {
	b := img.Bounds()
	saida := image.NewPaletted(b, palette.Plan9)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		origem := img.PixOffset(b.Min.X, y)
		destino := saida.PixOffset(b.Min.X, y)
		for x := 0; x < b.Dx(); x++ {
			r := img.Pix[origem+4*x+0]
			g := img.Pix[origem+4*x+1]
			azul := img.Pix[origem+4*x+2]
			chave := uint32(r)<<16 | uint32(g)<<8 | uint32(azul)
			indice, ok := cache[chave]
			if !ok {
				indice = uint8(color.Palette(palette.Plan9).Index(color.RGBA{r, g, azul, 255}))
				cache[chave] = indice
			}
			saida.Pix[destino+x] = indice
		}
	}
	return saida
}
