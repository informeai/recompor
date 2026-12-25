package mcp

import (
	"errors"
	"strings"
	"testing"
)

// renderizadorFalso registra as chamadas e devolve um DOM conhecido —
// nenhum navegador real envolvido.
type renderizadorFalso struct {
	disponivel bool
	dom        string
	erro       error
	chamadas   []string
}

func (r *renderizadorFalso) Disponivel() bool { return r.disponivel }

func (r *renderizadorFalso) Renderizar(url string) (string, error) {
	r.chamadas = append(r.chamadas, url)
	return r.dom, r.erro
}

const htmlSPA = `<html><head><title>App da Loja</title>
<script src="/bundle.js"></script></head>
<body><div id="root"></div>
<noscript>Ative o JavaScript para ver a loja.</noscript></body></html>`

const domRenderizado = `<html><head><title>App da Loja</title></head><body>
<div id="root"><h1>Teclado Mecânico</h1>
<span class="preco">R$ 349,90</span>
<a class="btn-comprar" href="/comprar">Comprar agora</a></div>
</body></html>`

func servidorComSPA(t *testing.T, r *renderizadorFalso) *Servidor {
	t.Helper()
	s := novoServidorTeste(t)
	s.Buscar = func(url string) (string, string, error) { return htmlSPA, url, nil }
	s.Renderizador = r
	return s
}

func abrir(t *testing.T, s *Servidor, argumentos string) string {
	t.Helper()
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"abrir_url","arguments":`+argumentos+`}}`)
	return textoResultado(t, respostas[0])
}

func TestAbrirURLAutomaticoRenderizaSPA(t *testing.T) {
	falso := &renderizadorFalso{disponivel: true, dom: domRenderizado}
	s := servidorComSPA(t, falso)

	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/app"}`)
	if len(falso.chamadas) != 1 {
		t.Fatalf("esperava 1 renderização, veio %d", len(falso.chamadas))
	}
	for _, trecho := range []string{
		`"origem_html": "renderizado_js"`, "R$ 349,90", "Teclado Mecânico",
	} {
		if !strings.Contains(abertura, trecho) {
			t.Errorf("abertura deveria conter %q:\n%s", trecho, abertura)
		}
	}
	if strings.Contains(abertura, `"aviso"`) {
		t.Errorf("renderização bem-sucedida não deveria trazer aviso:\n%s", abertura)
	}
}

func TestAbrirURLAutomaticoNaoRenderizaPaginaRica(t *testing.T) {
	falso := &renderizadorFalso{disponivel: true, dom: domRenderizado}
	s := novoServidorTeste(t) // Buscar devolve a loja estática completa
	s.Renderizador = falso

	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/teclado"}`)
	if len(falso.chamadas) != 0 {
		t.Errorf("página rica não deveria acordar o navegador; chamadas=%v", falso.chamadas)
	}
	if !strings.Contains(abertura, `"origem_html": "estatico"`) {
		t.Errorf("origem deveria ser estatico:\n%s", abertura)
	}
}

func TestAbrirURLSemNavegadorAvisaHonesto(t *testing.T) {
	falso := &renderizadorFalso{disponivel: false}
	s := servidorComSPA(t, falso)

	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/app"}`)
	if len(falso.chamadas) != 0 {
		t.Errorf("indisponível não deveria ser chamado; chamadas=%v", falso.chamadas)
	}
	for _, trecho := range []string{
		`"origem_html": "estatico"`, `"aviso"`,
		"nenhum navegador headless", "pode estar incompleto",
		"RECOMPOSITOR_NAVEGADOR",
	} {
		if !strings.Contains(abertura, trecho) {
			t.Errorf("abertura deveria conter %q:\n%s", trecho, abertura)
		}
	}
	if strings.Contains(abertura, "R$ 349,90") {
		t.Errorf("não pode fingir conteúdo renderizado:\n%s", abertura)
	}
}

func TestAbrirURLForcarEDesligar(t *testing.T) {
	// Forçar renderiza mesmo página rica.
	falso := &renderizadorFalso{disponivel: true, dom: domRenderizado}
	s := novoServidorTeste(t)
	s.Renderizador = falso
	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/teclado","renderizar_js":true}`)
	if len(falso.chamadas) != 1 ||
		!strings.Contains(abertura, `"origem_html": "renderizado_js"`) {
		t.Errorf("forçar deveria renderizar:\n%s", abertura)
	}

	// Desligar não renderiza nem SPA — e não avisa (foi escolha do usuário).
	falso2 := &renderizadorFalso{disponivel: true, dom: domRenderizado}
	s2 := servidorComSPA(t, falso2)
	abertura = abrir(t, s2, `{"url":"https://loja.exemplo.com/app","renderizar_js":false}`)
	if len(falso2.chamadas) != 0 {
		t.Errorf("desligado não deveria renderizar; chamadas=%v", falso2.chamadas)
	}
	if !strings.Contains(abertura, `"origem_html": "estatico"`) ||
		strings.Contains(abertura, `"aviso"`) {
		t.Errorf("desligado deveria vir estático e sem aviso:\n%s", abertura)
	}
}

func TestAbrirURLFalhaDeRenderizacaoAvisaEMantemEstatico(t *testing.T) {
	falso := &renderizadorFalso{disponivel: true, erro: errors.New("tempo esgotado (20s)")}
	s := servidorComSPA(t, falso)

	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/app"}`)
	for _, trecho := range []string{
		`"origem_html": "estatico"`, "renderização com o navegador headless falhou",
		"tempo esgotado",
	} {
		if !strings.Contains(abertura, trecho) {
			t.Errorf("abertura deveria conter %q:\n%s", trecho, abertura)
		}
	}
}

func TestAbrirHTMLProntoNaoRenderizaEAvisa(t *testing.T) {
	falso := &renderizadorFalso{disponivel: true, dom: domRenderizado}
	s := novoServidorTeste(t)
	s.Renderizador = falso

	abertura := abrir(t, s, `{"url":"https://loja.exemplo.com/app","html":`+
		`"<html><body><div id=\"root\"></div><script src=\"/b.js\"></script></body></html>"}`)
	if len(falso.chamadas) != 0 {
		t.Errorf("HTML pronto não tem URL para renderizar; chamadas=%v", falso.chamadas)
	}
	if !strings.Contains(abertura, `"aviso"`) ||
		!strings.Contains(abertura, "abra pela URL para renderizar") {
		t.Errorf("deveria avisar que o HTML pode estar incompleto:\n%s", abertura)
	}
}
