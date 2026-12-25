package blocos

import (
	"strings"
	"testing"
)

const htmlLoja = `<!DOCTYPE html>
<html lang="pt-BR"><head><title>Teclado Mecânico ABNT2 — Loja Exemplo</title>
<script src="https://tracker.exemplo.com/pixel.js"></script></head>
<body>
<header><nav><a href="/">Início</a> <a href="/categorias">Categorias</a></nav></header>
<div class="banner-publicidade"><p>OFERTA IMPERDÍVEL! Assine já o plano premium!</p></div>
<main>
<h1>Teclado Mecânico ABNT2</h1>
<img src="/img/teclado.jpg" alt="Teclado mecânico preto">
<div class="avaliacao">★★★★★ 4,8 de 5 · 231 avaliações</div>
<span class="preco">R$ 349,90</span>
<p>Switches hot-swappable, keycaps PBT e conexão USB-C. Ideal para quem digita o dia todo e quer conforto sem barulho excessivo no escritório.</p>
<a class="btn-comprar" href="/carrinho/adicionar">Comprar agora</a>
<button>Adicionar ao carrinho</button>
<section class="comentarios">
<div class="comentario"><p>Comprei mês passado e o teclado é excelente, recomendo.</p></div>
<div class="comentario"><p>Entrega rápida, produto exatamente como anunciado.</p></div>
</section>
</main>
<div class="cookie-popup"><p>Usamos cookies para melhorar sua experiência.</p></div>
</body></html>`

const htmlNoticia = `<!DOCTYPE html>
<html lang="pt-BR"><head><title>Cidade inaugura novo parque — Jornal Exemplo</title></head>
<body>
<article>
<h1>Cidade inaugura novo parque no centro</h1>
<p>Publicado em 25 de dezembro de 2026, por Redação Exemplo.</p>
<img src="/img/parque.jpg" alt="Vista do novo parque">
<p>O novo parque foi inaugurado na manhã desta sexta-feira com a presença de moradores de vários bairros da cidade, que ocuparam as trilhas e áreas de lazer desde as primeiras horas do dia.</p>
<p>Segundo a prefeitura, o espaço conta com quadras, playground e uma área de preservação com espécies nativas plantadas ao longo dos últimos dois anos de obra.</p>
<p>Moradores ouvidos pela reportagem comemoraram a abertura e pediram que a manutenção do local seja permanente, com iluminação e segurança no período da noite.</p>
</article>
<aside class="publicidade"><p>Anuncie aqui!</p></aside>
</body></html>`

const htmlVaga = `<!DOCTYPE html>
<html lang="pt-BR"><head><title>Desenvolvedor Go Sênior — Vagas Exemplo</title></head>
<body>
<main>
<h1>Desenvolvedor Go Sênior (remoto)</h1>
<p>Vaga para pessoa desenvolvedora Go sênior, trabalho 100% remoto, contratação PJ.</p>
<h2>Requisitos</h2>
<ul>
<li>Experiência sólida com Go em produção</li>
<li>APIs REST e microsserviços</li>
<li>PostgreSQL e Docker</li>
</ul>
<p>Salário: R$ 12.000,00 por mês</p>
<a class="btn" href="/candidatar">Candidatar-se à vaga</a>
<form action="/candidatura" method="post">
<input type="text" name="nome" placeholder="Seu nome">
<input type="email" name="email" placeholder="Seu e-mail">
<textarea name="mensagem" placeholder="Por que você?"></textarea>
<input type="submit" value="Enviar">
</form>
</main>
</body></html>`

func tiposDe(p *Pagina) map[Tipo][]Bloco {
	m := map[Tipo][]Bloco{}
	for _, b := range p.Blocos {
		m[b.Tipo] = append(m[b.Tipo], b)
	}
	return m
}

func TestExtrairLoja(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/produto/teclado")
	if p.TipoPagina != PaginaLoja {
		t.Fatalf("tipo_pagina = %q, esperado loja", p.TipoPagina)
	}
	if p.Titulo != "Teclado Mecânico ABNT2 — Loja Exemplo" {
		t.Errorf("titulo = %q", p.Titulo)
	}
	tipos := tiposDe(p)

	if len(tipos[TipoTitulo]) != 1 || tipos[TipoTitulo][0].Conteudo != "Teclado Mecânico ABNT2" {
		t.Errorf("bloco titulo inesperado: %+v", tipos[TipoTitulo])
	}
	if len(tipos[TipoPreco]) != 1 || tipos[TipoPreco][0].Conteudo != "R$ 349,90" {
		t.Errorf("bloco preco inesperado: %+v", tipos[TipoPreco])
	}
	if len(tipos[TipoFoto]) != 1 ||
		tipos[TipoFoto][0].URL != "https://loja.exemplo.com/img/teclado.jpg" {
		t.Errorf("bloco foto inesperado: %+v", tipos[TipoFoto])
	}
	if len(tipos[TipoAvaliacao]) == 0 {
		t.Error("esperava bloco de avaliação")
	}
	acoes := tipos[TipoAcao]
	achouComprar := false
	for _, a := range acoes {
		if strings.Contains(a.Conteudo, "Comprar") {
			achouComprar = true
		}
	}
	if !achouComprar {
		t.Errorf("esperava ação de comprar, ações: %+v", acoes)
	}
	if len(tipos[TipoComentario]) != 2 {
		t.Errorf("esperava 2 comentários, veio %d: %+v", len(tipos[TipoComentario]), tipos[TipoComentario])
	}
	// Propaganda nasce oculta, mas registrada.
	if len(tipos[TipoPropaganda]) == 0 {
		t.Fatal("esperava blocos de propaganda registrados")
	}
	for _, b := range tipos[TipoPropaganda] {
		if !b.Oculto {
			t.Errorf("propaganda deveria nascer oculta: %+v", b)
		}
	}
	for _, b := range p.Visiveis() {
		if strings.Contains(b.Conteudo, "OFERTA IMPERDÍVEL") ||
			strings.Contains(b.Conteudo, "cookies") {
			t.Errorf("propaganda vazou para os visíveis: %+v", b)
		}
	}
	if p.Rastreadores < 1 {
		t.Errorf("esperava rastreadores contados, veio %d", p.Rastreadores)
	}
}

func TestExtrairNoticia(t *testing.T) {
	p := Extrair(htmlNoticia, "https://jornal.exemplo.com/parque")
	if p.TipoPagina != PaginaNoticia {
		t.Fatalf("tipo_pagina = %q, esperado noticia", p.TipoPagina)
	}
	tipos := tiposDe(p)
	if len(tipos[TipoTexto]) < 3 {
		t.Errorf("esperava vários blocos de texto, veio %d", len(tipos[TipoTexto]))
	}
	if len(tipos[TipoPreco]) != 0 {
		t.Errorf("notícia não deveria ter preço: %+v", tipos[TipoPreco])
	}
	for _, b := range tipos[TipoPropaganda] {
		if !b.Oculto {
			t.Errorf("propaganda deveria nascer oculta: %+v", b)
		}
	}
}

func TestExtrairVaga(t *testing.T) {
	p := Extrair(htmlVaga, "https://vagas.exemplo.com/go-senior")
	if p.TipoPagina != PaginaVaga {
		t.Fatalf("tipo_pagina = %q, esperado vaga", p.TipoPagina)
	}
	tipos := tiposDe(p)
	if len(tipos[TipoFormulario]) != 1 ||
		!strings.Contains(tipos[TipoFormulario][0].Conteudo, "Seu nome") {
		t.Errorf("formulário inesperado: %+v", tipos[TipoFormulario])
	}
	achouCandidatar := false
	for _, a := range tipos[TipoAcao] {
		if strings.Contains(a.Conteudo, "Candidatar") {
			achouCandidatar = true
		}
	}
	if !achouCandidatar {
		t.Errorf("esperava ação de candidatar, ações: %+v", tipos[TipoAcao])
	}
}

func TestExtrairHTMLQuebrado(t *testing.T) {
	// HTML malformado não pode quebrar o extrator.
	p := Extrair("<html><body><h1>Oi<p>texto sem fechar<div><span class=preco>R$ 10,00",
		"https://exemplo.com/")
	if len(p.Blocos) == 0 {
		t.Fatal("esperava algum bloco mesmo com HTML quebrado")
	}
}
