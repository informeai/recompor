package desenho

// Fonte da engine: atlas de glifos gerado a partir da DejaVu Sans Mono
// (regular e negrito), licença livre — ver FONTE-LICENCA.txt. O atlas
// (atlas.txt: JSON com bitmaps alfa por glifo, comprimido com zlib e
// em base64) é embutido no binário e desenhado por código próprio:
// nenhum HTML/CSS/JS, nenhuma dependência externa, nenhuma fonte do
// sistema em tempo de execução — o texto sai igual em qualquer SO.
//
// Por que atlas e não basicfont: a stdlib não tem rasterizador de
// fonte vetorial (golang.org/x/image/font não é stdlib), e a
// basicfont é um bitmap 7×13 só ASCII — sem acentos do pt-BR e sem
// tamanhos. O atlas mestre é gerado a 64px e reduzido na hora de
// desenhar com amostragem bilinear, o que cobre do rótulo de 11px ao
// preço em destaque (~49px) com um único conjunto de glifos.
//
// Para regenerar o atlas (ex.: trocar a fonte ou o charset), o
// procedimento está documentado em FONTE-LICENCA.txt.

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"io"
	"math"
	"sync"
)

//go:embed atlas.txt
var atlasBase64 string

type glifo struct {
	Avanco float64 `json:"avanco"`
	X      int     `json:"x"`
	Y      int     `json:"y"`
	L      int     `json:"l"`
	A      int     `json:"a"`
	Dados  string  `json:"dados"`

	alfa []byte // Dados decodificado, preguiçosamente
}

type face struct {
	Tamanho    int               `json:"tamanho"`
	Ascendente int               `json:"ascendente"`
	Glifos     map[string]*glifo `json:"glifos"`
}

type atlas struct {
	Regular *face `json:"regular"`
	Negrito *face `json:"negrito"`
}

var (
	atlasUmaVez sync.Once
	atlasDados  *atlas
)

func carregarAtlas() *atlas {
	atlasUmaVez.Do(func() {
		comprimido, err := base64.StdEncoding.DecodeString(atlasBase64)
		if err != nil {
			panic("desenho: atlas embutido inválido: " + err.Error())
		}
		leitor, err := zlib.NewReader(bytes.NewReader(comprimido))
		if err != nil {
			panic("desenho: atlas embutido inválido: " + err.Error())
		}
		bruto, err := io.ReadAll(leitor)
		if err != nil {
			panic("desenho: atlas embutido inválido: " + err.Error())
		}
		var a atlas
		if err := json.Unmarshal(bruto, &a); err != nil {
			panic("desenho: atlas embutido inválido: " + err.Error())
		}
		for _, f := range []*face{a.Regular, a.Negrito} {
			for _, g := range f.Glifos {
				if g.Dados != "" {
					g.alfa, _ = base64.StdEncoding.DecodeString(g.Dados)
				}
			}
		}
		atlasDados = &a
	})
	return atlasDados
}

func (a *atlas) face(negrito bool) *face {
	if negrito {
		return a.Negrito
	}
	return a.Regular
}

// glifoDe devolve o glifo da runa, ou "?" quando o charset do atlas
// não a cobre — caractere fora do atlas vira interrogação visível,
// nunca some em silêncio.
func (f *face) glifoDe(r rune) *glifo {
	if g, ok := f.Glifos[string(r)]; ok {
		return g
	}
	return f.Glifos["?"]
}

// larguraTexto mede o texto no tamanho de fonte dado (px), na mesma
// métrica monoespaçada do atlas.
func larguraTexto(texto string, tamanho float64, negrito bool) float64 {
	f := carregarAtlas().face(negrito)
	escala := tamanho / float64(f.Tamanho)
	largura := 0.0
	for _, r := range texto {
		largura += f.glifoDe(r).Avanco * escala
	}
	return largura
}

// desenharTexto pinta o texto com a linha de base em (x, baseY),
// recortado por recorte (nada vaza do cartão) e com a opacidade do
// elemento multiplicando o alfa dos glifos.
func desenharTexto(img *image.RGBA, texto string, x, baseY, tamanho float64, cor color.RGBA, negrito bool, opacidade float64, recorte image.Rectangle) {
	f := carregarAtlas().face(negrito)
	escala := tamanho / float64(f.Tamanho)
	cursor := x
	for _, r := range texto {
		g := f.glifoDe(r)
		if g.L > 0 && g.A > 0 && len(g.alfa) == g.L*g.A {
			// g.Y é o topo do glifo medido da linha do ascendente;
			// relativo à linha de base, é g.Y - ascendente (negativo
			// para letras que sobem, positivo para descendentes).
			desenharGlifo(img, g, cursor+float64(g.X)*escala,
				baseY+float64(g.Y-f.Ascendente)*escala, escala, cor, opacidade, recorte)
		}
		cursor += g.Avanco * escala
	}
}

// desenharGlifo reduz o bitmap alfa do glifo (64px) para a escala
// pedida com amostragem bilinear e mistura a cor sobre o destino.
func desenharGlifo(img *image.RGBA, g *glifo, x, y, escala float64, cor color.RGBA, opacidade float64, recorte image.Rectangle) {
	larguraDestino := int(math.Ceil(float64(g.L) * escala))
	alturaDestino := int(math.Ceil(float64(g.A) * escala))
	x0, y0 := int(math.Floor(x)), int(math.Floor(y))
	for dy := 0; dy < alturaDestino; dy++ {
		py := y0 + dy
		if py < recorte.Min.Y || py >= recorte.Max.Y {
			continue
		}
		// Centro do pixel de destino no espaço do atlas.
		sy := (float64(dy)+0.5)/escala - 0.5
		for dx := 0; dx < larguraDestino; dx++ {
			px := x0 + dx
			if px < recorte.Min.X || px >= recorte.Max.X {
				continue
			}
			sx := (float64(dx)+0.5)/escala - 0.5
			alfa := amostrarBilinear(g, sx, sy) * opacidade
			if alfa <= 0.003 {
				continue
			}
			misturar(img, px, py, cor, alfa)
		}
	}
}

func amostrarBilinear(g *glifo, sx, sy float64) float64 {
	x1 := int(math.Floor(sx))
	y1 := int(math.Floor(sy))
	fx := sx - float64(x1)
	fy := sy - float64(y1)
	valor := func(x, y int) float64 {
		if x < 0 || y < 0 || x >= g.L || y >= g.A {
			return 0
		}
		return float64(g.alfa[y*g.L+x]) / 255
	}
	topo := valor(x1, y1)*(1-fx) + valor(x1+1, y1)*fx
	base := valor(x1, y1+1)*(1-fx) + valor(x1+1, y1+1)*fx
	return topo*(1-fy) + base*fy
}

// misturar compõe cor sobre o pixel existente com o alfa dado
// (0..1), respeitando os limites da imagem.
func misturar(img *image.RGBA, x, y int, cor color.RGBA, alfa float64) {
	if !image.Pt(x, y).In(img.Bounds()) {
		return
	}
	i := img.PixOffset(x, y)
	inverso := 1 - alfa
	img.Pix[i+0] = uint8(float64(cor.R)*alfa + float64(img.Pix[i+0])*inverso)
	img.Pix[i+1] = uint8(float64(cor.G)*alfa + float64(img.Pix[i+1])*inverso)
	img.Pix[i+2] = uint8(float64(cor.B)*alfa + float64(img.Pix[i+2])*inverso)
	img.Pix[i+3] = 255
}
