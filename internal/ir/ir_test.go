package ir

import (
	"strings"
	"testing"

	"github.com/informeai/recompor/internal/blocos"
)

const htmlLoja = `<html><head><title>Loja — Teclado</title></head><body>
<h1>Teclado Mecânico ABNT2</h1>
<img src="/teclado.png" alt="Foto do teclado">
<div class="rating">★★★★★ 4,8 de 5 · 1.240 avaliações</div>
<span class="preco">R$ 1.349,90</span>
<a class="btn-comprar" href="/comprar">Comprar agora</a>
<form action="/assinar"><input name="email" placeholder="Seu e-mail"><input type="hidden" name="x"></form>
<div class="publicidade"><p>ASSINE JÁ 50% OFF</p></div>
</body></html>`

func elementoDoTipo(t *testing.T, doc *Documento, tipo string) Elemento {
	t.Helper()
	for _, e := range doc.Elementos {
		if e.Tipo == tipo {
			return e
		}
	}
	t.Fatalf("elemento do tipo %s não encontrado em %+v", tipo, doc.Elementos)
	return Elemento{}
}

func temVerbo(e Elemento, verbo string) bool {
	for _, a := range e.Acoes {
		if a.Verbo == verbo {
			return true
		}
	}
	return false
}

func TestConversaoLojaContextoEAcoes(t *testing.T) {
	pagina := blocos.Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	pagina.OrigemHTML = "estatico"
	doc := DePagina(pagina)

	if doc.Versao != "recompor/ir@1" {
		t.Errorf("versão da IR = %q", doc.Versao)
	}
	if doc.TipoPagina != "loja" || doc.OrigemHTML != "estatico" {
		t.Errorf("metadados: tipo=%q origem=%q", doc.TipoPagina, doc.OrigemHTML)
	}

	preco := elementoDoTipo(t, doc, "preco")
	if preco.Contexto.Valor == nil || *preco.Contexto.Valor != 1349.90 {
		t.Errorf("preço deveria ter valor 1349.90, veio %+v", preco.Contexto)
	}
	if preco.Contexto.Moeda != "BRL" {
		t.Errorf("moeda = %q", preco.Contexto.Moeda)
	}
	for _, verbo := range []string{"comparar", "vigiar", "destacar", "ocultar", "expandir"} {
		if !temVerbo(preco, verbo) {
			t.Errorf("preço deveria aceitar o verbo %q (ações: %+v)", verbo, preco.Acoes)
		}
	}

	avaliacao := elementoDoTipo(t, doc, "avaliacao")
	if avaliacao.Contexto.Nota == nil || *avaliacao.Contexto.Nota != 4.8 {
		t.Errorf("nota deveria ser 4.8, veio %+v", avaliacao.Contexto)
	}
	if avaliacao.Contexto.Avaliacoes == nil || *avaliacao.Contexto.Avaliacoes != 1240 {
		t.Errorf("contagem deveria ser 1240, veio %+v", avaliacao.Contexto)
	}

	acao := elementoDoTipo(t, doc, "acao")
	if !temVerbo(acao, "executar") {
		t.Errorf("ação deveria ter verbo executar: %+v", acao.Acoes)
	}
	if acao.Contexto.Destino != "https://loja.exemplo.com/comprar" {
		t.Errorf("destino da ação = %q", acao.Contexto.Destino)
	}

	formulario := elementoDoTipo(t, doc, "formulario")
	if !temVerbo(formulario, "preencher") {
		t.Errorf("formulário deveria ter verbo preencher")
	}
	if len(formulario.Contexto.Campos) != 1 || formulario.Contexto.Campos[0].Nome != "Seu e-mail" {
		t.Errorf("campos do formulário: %+v", formulario.Contexto.Campos)
	}

	propaganda := elementoDoTipo(t, doc, "propaganda")
	if !propaganda.Oculto {
		t.Errorf("propaganda deveria continuar oculta na IR")
	}
	for _, e := range doc.Visiveis() {
		if e.Tipo == "propaganda" {
			t.Errorf("propaganda não deveria estar entre os visíveis")
		}
	}
	if _, ok := doc.PorID(preco.ID); !ok {
		t.Errorf("PorID não achou o preço %q", preco.ID)
	}
}

func TestContextoNaoInventaValor(t *testing.T) {
	// Preço sem número parseável e avaliação sem nota: contexto vazio,
	// nunca zero fingindo ser dado.
	pagina := &blocos.Pagina{
		URL: "https://exemplo.com", TipoPagina: blocos.PaginaGenerico,
		Blocos: []blocos.Bloco{
			{ID: "b0", Tipo: blocos.TipoPreco, Conteudo: "preço sob consulta"},
			{ID: "b1", Tipo: blocos.TipoAvaliacao, Conteudo: "clientes adoram"},
			{ID: "b2", Tipo: blocos.TipoFormulario, Conteudo: "formulário sem campos visíveis"},
		},
	}
	doc := DePagina(pagina)
	if doc.Elementos[0].Contexto.Valor != nil || doc.Elementos[0].Contexto.Moeda != "" {
		t.Errorf("preço sem valor não pode ganhar valor/moeda: %+v", doc.Elementos[0].Contexto)
	}
	if doc.Elementos[1].Contexto.Nota != nil || doc.Elementos[1].Contexto.Avaliacoes != nil {
		t.Errorf("avaliação sem nota não pode ganhar nota: %+v", doc.Elementos[1].Contexto)
	}
	if len(doc.Elementos[2].Contexto.Campos) != 0 {
		t.Errorf("formulário sem campos não pode ganhar campos: %+v", doc.Elementos[2].Contexto)
	}
}

func TestNotaPorEstrelasEPrecoInteiro(t *testing.T) {
	pagina := &blocos.Pagina{Blocos: []blocos.Bloco{
		{ID: "b0", Tipo: blocos.TipoAvaliacao, Conteudo: "★★★★☆"},
		{ID: "b1", Tipo: blocos.TipoPreco, Conteudo: "R$ 10.000"},
	}}
	doc := DePagina(pagina)
	if doc.Elementos[0].Contexto.Nota == nil || *doc.Elementos[0].Contexto.Nota != 4 {
		t.Errorf("4 estrelas cheias = nota 4, veio %+v", doc.Elementos[0].Contexto)
	}
	if doc.Elementos[1].Contexto.Valor == nil || *doc.Elementos[1].Contexto.Valor != 10000 {
		t.Errorf("R$ 10.000 = 10000, veio %+v", doc.Elementos[1].Contexto)
	}
	if !strings.Contains(doc.Versao, "ir@") {
		t.Errorf("versão deveria identificar o formato: %q", doc.Versao)
	}
}
