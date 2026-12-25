package desenho

import (
	"bytes"
	"image/gif"
	"math"
	"testing"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/ir"
)

const htmlLoja = `<!DOCTYPE html><html><head><title>Loja Exemplo</title></head><body>
<h1>Tênis de corrida Air Exemplo</h1>
<img src="https://exemplo.com/tenis.jpg" alt="Tênis azul de perfil">
<p class="preco">R$ 349,90</p>
<p>4,8 de 5 — 1.240 avaliações</p>
<p>Amortecimento responsivo para treinos diários, cabedal respirável e solado de borracha durável para asfalto.</p>
<button>Comprar agora</button>
<div class="anuncio">Propaganda: compre já o curso milagroso</div>
</body></html>`

func cenaLoja(t *testing.T, disp cena.Disposicao) (*ir.Documento, *cena.Cena) {
	t.Helper()
	doc := ir.DePagina(blocos.Extrair(htmlLoja, "https://exemplo.com/tenis"))
	return doc, cena.Calcular(doc, disp, 800, 0)
}

func quase(t *testing.T, nome string, obtido, esperado, tolerancia float64) {
	t.Helper()
	if math.Abs(obtido-esperado) > tolerancia {
		t.Errorf("%s = %v, esperado %v (±%v)", nome, obtido, esperado, tolerancia)
	}
}

func TestRenderizarDimensoesECores(t *testing.T) {
	doc, c := cenaLoja(t, cena.Disposicao{})
	img := Renderizar(doc, c, Opcoes{})
	b := img.Bounds()
	if b.Dx() != 800 || b.Dy() != int(math.Ceil(c.Altura)) {
		t.Fatalf("dimensões %dx%d, cena %.0fx%.0f", b.Dx(), b.Dy(), c.Largura, c.Altura)
	}
	// Canto é fundo da engine.
	if px := img.RGBAAt(2, 2); px != corFundo {
		t.Errorf("canto = %v, esperado fundo %v", px, corFundo)
	}
	// Centro do cartão do título é o fundo do cartão.
	titulo, ok := c.PorID(doc.Elementos[0].ID)
	if !ok {
		t.Fatal("sem frame do título")
	}
	cx, cy := int(titulo.X+titulo.Largura-30), int(titulo.Y+titulo.Altura-8)
	if px := img.RGBAAt(cx, cy); px != corCartao {
		t.Errorf("interior do cartão = %v, esperado %v", px, corCartao)
	}
	// Borda do preço é verde (cor do significado), no meio da lateral.
	var preco cena.Frame
	for _, f := range c.Frames {
		if f.Tipo == "preco" {
			preco = f
		}
	}
	if preco.ID == "" {
		t.Fatal("sem frame de preço")
	}
	px := img.RGBAAt(int(preco.X), int(preco.Y+preco.Altura/2))
	if px != corDe("preco") {
		t.Errorf("borda do preço = %v, esperado %v", px, corDe("preco"))
	}
	// Escala 2 dobra as dimensões (retina).
	img2 := Renderizar(doc, c, Opcoes{Escala: 2})
	if img2.Bounds().Dx() != 1600 {
		t.Errorf("escala 2: largura %d, esperado 1600", img2.Bounds().Dx())
	}
}

func TestRenderizarTextoNaoVaza(t *testing.T) {
	// Linha absurdamente longa num cartão estreito: o recorte segura
	// e nada é pintado fora do cartão (fundo intacto ao redor).
	doc := &ir.Documento{Elementos: []ir.Elemento{{
		ID: "b1", Tipo: "texto", Rotulo: "texto",
		Conteudo: "palavra muito longa sem quebra que tentaria vazar do cartão estreito da cena",
	}}}
	c := &cena.Cena{Largura: 300, Altura: 200, Frames: []cena.Frame{{
		ID: "b1", Tipo: "texto", X: 24, Y: 24, Largura: 252, Altura: 90,
		Escala: 1, Opacidade: 1, Fonte: 17,
		Linhas: []string{"palavra muito longa sem quebra que tentaria vazar do cartão estreito da cena"},
	}}}
	img := Renderizar(doc, c, Opcoes{})
	// Fora do cartão (direita e abaixo) continua fundo puro.
	for _, p := range [][2]int{{290, 60}, {285, 100}, {60, 150}, {10, 60}} {
		if px := img.RGBAAt(p[0], p[1]); px != corFundo {
			t.Errorf("pixel fora do cartão %v = %v, esperado fundo", p, px)
		}
	}
	// E há tinta de texto dentro do cartão.
	tinta := 0
	for y := 40; y < 110; y++ {
		for x := 30; x < 270; x++ {
			if img.RGBAAt(x, y) == corDe("texto") {
				tinta++
			}
		}
	}
	if tinta == 0 {
		t.Error("nenhum pixel de texto dentro do cartão")
	}
}

func TestFonteAcentosEMedida(t *testing.T) {
	// pt-BR completo no atlas, monoespaçado: mesma largura por runa.
	a := larguraTexto("avaliação", 17, false)
	b := larguraTexto("avaliacao", 17, false)
	quase(t, "largura com acento", a, b, 0.01)
	if larguraTexto("preço", 36, true) <= larguraTexto("preço", 17, true) {
		t.Error("fonte maior deveria medir mais larga")
	}
	// Fora do charset vira "?" com a mesma medida, não some.
	quase(t, "fora do charset", larguraTexto("🚀", 17, false), larguraTexto("?", 17, false), 0.01)
}

func TestInterpolarPontasEMeio(t *testing.T) {
	doc, antes := cenaLoja(t, cena.Disposicao{})
	var precoID string
	for _, e := range doc.Elementos {
		if e.Tipo == "preco" {
			precoID = e.ID
		}
	}
	_, depois := cenaLoja(t, cena.Disposicao{DestaqueID: precoID})
	plano := cena.Planejar(antes, depois)
	if len(plano.Transicoes) == 0 {
		t.Fatal("plano vazio para destaque do preço")
	}

	// t=0 é a cena anterior; t=1 é a nova.
	inicio, _ := Interpolar(antes, depois, plano, 0).PorID(precoID)
	antesPreco, _ := antes.PorID(precoID)
	quase(t, "t=0 fonte", inicio.Fonte, antesPreco.Fonte, 0.01)
	quase(t, "t=0 altura", inicio.Altura, antesPreco.Altura, 0.01)

	fim, _ := Interpolar(antes, depois, plano, 1).PorID(precoID)
	depoisPreco, _ := depois.PorID(precoID)
	quase(t, "t=1 fonte", fim.Fonte, depoisPreco.Fonte, 0.01)
	quase(t, "t=1 altura", fim.Altura, depoisPreco.Altura, 0.01)

	// Meio do caminho com easing: entre os dois, sem passar do alvo.
	meio, _ := Interpolar(antes, depois, plano, 0.5).PorID(precoID)
	if meio.Fonte <= antesPreco.Fonte || meio.Fonte >= depoisPreco.Fonte {
		t.Errorf("t=0.5 fonte %v fora do intervalo (%v, %v)", meio.Fonte, antesPreco.Fonte, depoisPreco.Fonte)
	}
	// Easing preso nas pontas e monotônico.
	if Suavizar(-1) != 0 || Suavizar(2) != 1 || Suavizar(0.25) >= Suavizar(0.5) {
		t.Error("easing fora do esperado")
	}
	if Suavizar(0.25) >= 0.25 {
		t.Error("ease-in-out deveria começar devagar")
	}
}

func TestInterpolarAparecerESumir(t *testing.T) {
	doc, antes := cenaLoja(t, cena.Disposicao{})
	// Oculta o texto: ele some; cena nova sem ele.
	pagina := blocos.Extrair(htmlLoja, "https://exemplo.com/tenis")
	for i := range pagina.Blocos {
		if pagina.Blocos[i].Tipo == blocos.TipoTexto {
			pagina.Blocos[i].Oculto = true
		}
	}
	docDepois := ir.DePagina(pagina)
	depois := cena.Calcular(docDepois, cena.Disposicao{}, 800, 0)
	plano := cena.Planejar(antes, depois)

	var textoID string
	for _, e := range doc.Elementos {
		if e.Tipo == "texto" {
			textoID = e.ID
		}
	}
	meio := Interpolar(antes, depois, plano, 0.5)
	f, ok := meio.PorID(textoID)
	if !ok {
		t.Fatal("quem some deveria desvanecer no meio da animação")
	}
	if f.Opacidade <= 0 || f.Opacidade >= 1 {
		t.Errorf("opacidade no meio = %v, esperado entre 0 e 1", f.Opacidade)
	}
	if _, ok := Interpolar(antes, depois, plano, 1).PorID(textoID); ok {
		t.Error("em t=1 quem sumiu não está mais na cena")
	}

	// Aparecer é o caminho inverso: nasce transparente e abaixo.
	planoVolta := cena.Planejar(depois, antes)
	nascendo, ok := Interpolar(depois, antes, planoVolta, 0).PorID(textoID)
	if !ok {
		t.Fatal("quem aparece deveria estar na cena desde t=0")
	}
	quase(t, "aparecer t=0 opacidade", nascendo.Opacidade, 0, 0.01)
	alvo, _ := antes.PorID(textoID)
	if nascendo.Y <= alvo.Y {
		t.Error("quem aparece nasce um pouco abaixo do lugar")
	}
}

func TestQuadrosEGIF(t *testing.T) {
	doc, antes := cenaLoja(t, cena.Disposicao{})
	var precoID string
	for _, e := range doc.Elementos {
		if e.Tipo == "preco" {
			precoID = e.ID
		}
	}
	_, depois := cenaLoja(t, cena.Disposicao{DestaqueID: precoID})
	plano := cena.Planejar(antes, depois)

	quadros := Quadros(doc, antes, depois, plano, 12, Opcoes{})
	if len(quadros) != 12 {
		t.Fatalf("quadros = %d, esperado 12", len(quadros))
	}
	var buf bytes.Buffer
	if err := CodificarGIF(&buf, quadros, plano); err != nil {
		t.Fatal(err)
	}
	animacao, err := gif.DecodeAll(&buf)
	if err != nil {
		t.Fatal(err)
	}
	if len(animacao.Image) != 12 {
		t.Errorf("GIF com %d quadros, esperado 12", len(animacao.Image))
	}
	if animacao.Image[0].Bounds().Dx() != 800 {
		t.Errorf("GIF largura %d, esperado 800", animacao.Image[0].Bounds().Dx())
	}
}
