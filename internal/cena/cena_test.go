package cena

import (
	"encoding/xml"
	"strings"
	"testing"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/ir"
)

func documentoLoja() *ir.Documento {
	pagina := blocos.Extrair(`<html><head><title>Loja — Teclado</title></head><body>
<h1>Teclado Mecânico ABNT2 Switch Azul</h1>
<img src="https://loja.exemplo.com/teclado.png" alt="Foto do teclado">
<span class="preco">R$ 349,90</span>
<p>Switches azuis com clique audível, keycaps PBT double-shot e cabo USB-C
destacável. Ideal para quem digita o dia todo e quer o layout ABNT2 de
verdade, com ç no lugar certo e garantia de dois anos.</p>
<a class="btn-comprar" href="/comprar">Comprar agora</a>
<div class="comentarios"><div class="comentario"><p>Comprei e recomendo demais, chegou rápido.</p></div></div>
<div class="publicidade"><p>ASSINE JÁ 50% OFF</p></div>
</body></html>`, "https://loja.exemplo.com/teclado")
	return ir.DePagina(pagina)
}

func frameDoTipo(t *testing.T, c *Cena, tipo string) Frame {
	t.Helper()
	for _, f := range c.Frames {
		if f.Tipo == tipo {
			return f
		}
	}
	t.Fatalf("frame do tipo %s não encontrado", tipo)
	return Frame{}
}

func TestLayoutDeterministicoDentroDaArea(t *testing.T) {
	doc := documentoLoja()
	a := Calcular(doc, Disposicao{}, 800, 0)
	b := Calcular(doc, Disposicao{}, 800, 0)
	if len(a.Frames) != len(b.Frames) || a.Altura != b.Altura {
		t.Fatalf("layout não determinístico: %+v vs %+v", a, b)
	}
	for i := range a.Frames {
		if a.Frames[i].ID != b.Frames[i].ID || a.Frames[i].Y != b.Frames[i].Y ||
			a.Frames[i].Altura != b.Frames[i].Altura {
			t.Fatalf("frame %d difere entre cálculos", i)
		}
	}
	for _, f := range a.Frames {
		if f.X < 0 || f.Y < 0 || f.X+f.Largura > a.Largura+0.01 || f.Y+f.Altura > a.Altura+0.01 {
			t.Errorf("frame %s (%s) fora da área: %+v cena %vx%v", f.ID, f.Tipo, f, a.Largura, a.Altura)
		}
		if f.Tipo == "propaganda" {
			t.Errorf("propaganda oculta não pode ganhar frame")
		}
	}
	// Empilhados sem sobreposição, na ordem da disposição.
	for i := 1; i < len(a.Frames); i++ {
		if a.Frames[i].Y < a.Frames[i-1].Y+a.Frames[i-1].Altura {
			t.Errorf("frames %d e %d se sobrepõem", i-1, i)
		}
	}
	// Altura alvo é mínimo, nunca corte.
	alta := Calcular(doc, Disposicao{}, 800, 2000)
	if alta.Altura != 2000 {
		t.Errorf("altura alvo deveria ser respeitada como mínimo: %v", alta.Altura)
	}
}

func TestDestaqueMaiorEExpandido(t *testing.T) {
	doc := documentoLoja()
	base := Calcular(doc, Disposicao{}, 800, 0)
	precoBase := frameDoTipo(t, base, "preco")
	textoBase := frameDoTipo(t, base, "texto")

	destaque := Calcular(doc, Disposicao{DestaqueID: precoBase.ID}, 800, 0)
	precoDestaque := frameDoTipo(t, destaque, "preco")
	if precoDestaque.Altura <= precoBase.Altura || precoDestaque.Fonte <= precoBase.Fonte ||
		precoDestaque.Escala <= 1 || !precoDestaque.Destaque {
		t.Errorf("destaque deveria crescer: base %+v destaque %+v", precoBase, precoDestaque)
	}

	expandido := Calcular(doc, Disposicao{Expandidos: map[string]bool{textoBase.ID: true}}, 800, 0)
	textoExpandido := frameDoTipo(t, expandido, "texto")
	if len(textoExpandido.Linhas) < len(textoBase.Linhas) {
		t.Errorf("expandido deveria ter pelo menos as linhas da base: %d vs %d",
			len(textoExpandido.Linhas), len(textoBase.Linhas))
	}
}

func TestPlanoAnimacaoMovimentos(t *testing.T) {
	doc := documentoLoja()
	antes := Calcular(doc, Disposicao{}, 800, 0)
	preco := frameDoTipo(t, antes, "preco")

	// Destacar o preço: ele cresce; quem está abaixo move.
	depois := Calcular(doc, Disposicao{DestaqueID: preco.ID}, 800, 0)
	plano := Planejar(antes, depois)
	var transicaoPreco *Transicao
	for i, tr := range plano.Transicoes {
		if tr.ID == preco.ID {
			transicaoPreco = &plano.Transicoes[i]
		}
		if tr.DuracaoMS <= 0 || tr.Easing == "" {
			t.Errorf("transição sem duração/easing: %+v", tr)
		}
	}
	if transicaoPreco == nil {
		t.Fatalf("destacar o preço deveria gerar transição para ele: %+v", plano)
	}
	if transicaoPreco.Movimento != Crescer && transicaoPreco.Movimento != MoverCrescer {
		t.Errorf("preço destacado deveria crescer, movimento %q", transicaoPreco.Movimento)
	}
	if transicaoPreco.De == nil || transicaoPreco.Para == nil ||
		transicaoPreco.Para.Escala <= transicaoPreco.De.Escala {
		t.Errorf("transição deveria mostrar escala crescendo: %+v", transicaoPreco)
	}

	// Ocultar comentários: sumir. Mostrar de volta: aparecer.
	semComentario := documentoLoja()
	for i := range semComentario.Elementos {
		if semComentario.Elementos[i].Tipo == "comentario" {
			semComentario.Elementos[i].Oculto = true
		}
	}
	ocultando := Planejar(antes, Calcular(semComentario, Disposicao{}, 800, 0))
	achouSumir := false
	for _, tr := range ocultando.Transicoes {
		if tr.Tipo == "comentario" && tr.Movimento == Sumir && tr.De != nil {
			achouSumir = true
		}
	}
	if !achouSumir {
		t.Errorf("ocultar comentário deveria gerar 'sumir': %+v", ocultando.Transicoes)
	}
	mostrando := Planejar(Calcular(semComentario, Disposicao{}, 800, 0), antes)
	achouAparecer := false
	for _, tr := range mostrando.Transicoes {
		if tr.Tipo == "comentario" && tr.Movimento == Aparecer && tr.Para != nil {
			achouAparecer = true
		}
	}
	if !achouAparecer {
		t.Errorf("mostrar comentário deveria gerar 'aparecer': %+v", mostrando.Transicoes)
	}

	// Cena igual: plano vazio. Cena nascendo: tudo aparece.
	if plano := Planejar(antes, antes); len(plano.Transicoes) != 0 || plano.DuracaoMS != 0 {
		t.Errorf("cena igual deveria ter plano vazio: %+v", plano)
	}
	nascendo := Planejar(nil, antes)
	if len(nascendo.Transicoes) != len(antes.Frames) {
		t.Errorf("cena nascendo: %d transições para %d frames", len(nascendo.Transicoes), len(antes.Frames))
	}
}

func TestSVGEscapadoSemScript(t *testing.T) {
	pagina := &blocos.Pagina{
		URL: "https://exemplo.com", Titulo: `<script>alert(1)</script>`,
		TipoPagina: blocos.PaginaGenerico,
		Blocos: []blocos.Bloco{
			{ID: "b0", Tipo: blocos.TipoTitulo, Conteudo: `"><script>alert("x")</script> & cia`},
			{ID: "b1", Tipo: blocos.TipoFoto, Conteudo: "foto", URL: `javascript:alert(1)`},
			{ID: "b2", Tipo: blocos.TipoTexto, Conteudo: "texto <b>negrito</b> & tal"},
		},
	}
	doc := ir.DePagina(pagina)
	svg := RenderizarSVG(doc, Calcular(doc, Disposicao{}, 800, 0), nil)

	if strings.Contains(svg, "<script") {
		t.Errorf("SVG não pode conter script:\n%s", svg)
	}
	if strings.Contains(svg, "javascript:") {
		t.Errorf("foto com esquema javascript: não pode virar imagem:\n%s", svg)
	}
	if !strings.Contains(svg, "&lt;script&gt;") || !strings.Contains(svg, "&amp;") {
		t.Errorf("conteúdo malicioso deveria estar escapado:\n%s", svg)
	}
	// XML bem formado.
	decodificador := xml.NewDecoder(strings.NewReader(svg))
	for {
		_, err := decodificador.Token()
		if err != nil {
			if err.Error() == "EOF" {
				break
			}
			t.Fatalf("SVG não é XML válido: %v\n%s", err, svg)
		}
	}
}

func TestSVGAnimadoTemSMIL(t *testing.T) {
	doc := documentoLoja()
	antes := Calcular(doc, Disposicao{}, 800, 0)
	preco := frameDoTipo(t, antes, "preco")
	depois := Calcular(doc, Disposicao{DestaqueID: preco.ID}, 800, 0)
	plano := Planejar(antes, depois)

	animado := RenderizarSVG(doc, depois, plano)
	if !strings.Contains(animado, "<animate") {
		t.Errorf("SVG com plano deveria ter animação SMIL:\n%s", animado)
	}
	if !strings.Contains(animado, `attributeName="transform"`) &&
		!strings.Contains(animado, `attributeName="height"`) {
		t.Errorf("animação deveria mover/crescer elementos:\n%s", animado)
	}
	parado := RenderizarSVG(doc, depois, nil)
	if strings.Contains(parado, "<animate") {
		t.Errorf("SVG sem plano não deveria animar")
	}
	// Rótulo do significado sempre visível.
	if !strings.Contains(animado, "PREÇO") {
		t.Errorf("rótulo do tipo deveria aparecer na cena")
	}
}
