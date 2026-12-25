package app

import (
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFluxoDemoPontaAPonta(t *testing.T) {
	dir := t.TempDir()
	resumo, err := RodarDemo(OpcoesDemo{DirSaida: dir, Instrucao: "destaca o preço", Quadros: 10})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resumo, "preco em destaque") {
		t.Errorf("resumo sem o destaque: %q", resumo)
	}

	arquivoPNG, err := os.Open(filepath.Join(dir, "cena.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer arquivoPNG.Close()
	img, err := png.Decode(arquivoPNG)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != LarguraPadrao || img.Bounds().Dy() <= 0 {
		t.Errorf("PNG %v, esperado largura %d", img.Bounds(), LarguraPadrao)
	}

	arquivoGIF, err := os.Open(filepath.Join(dir, "transformacao.gif"))
	if err != nil {
		t.Fatal(err)
	}
	defer arquivoGIF.Close()
	animacao, err := gif.DecodeAll(arquivoGIF)
	if err != nil {
		t.Fatal(err)
	}
	if len(animacao.Image) != 10 {
		t.Errorf("GIF com %d quadros, esperado 10", len(animacao.Image))
	}
}

func TestInstruirEPlano(t *testing.T) {
	sessao := NovaSessao()
	sessao.AbrirHTML(HTMLExemploLoja, "https://exemplo.com/tenis-air")

	resultado, err := sessao.Instruir("destaca o preço")
	if err != nil {
		t.Fatal(err)
	}
	if len(resultado.Plano.Transicoes) == 0 {
		t.Fatal("destaque deveria gerar transições")
	}
	quadros, err := sessao.QuadrosAnimacao(resultado, 6)
	if err != nil {
		t.Fatal(err)
	}
	if len(quadros) != 6 {
		t.Errorf("quadros = %d, esperado 6", len(quadros))
	}

	// Instrução não entendida é erro, cena intacta.
	if _, err := sessao.Instruir("faz uma mágica qualquer"); err == nil {
		t.Error("instrução desconhecida deveria ser erro")
	}
}

func TestAbrirOriginalPelaConversa(t *testing.T) {
	sessao := NovaSessao()
	sessao.AbrirHTML(HTMLExemploLoja, "https://exemplo.com/tenis-air")
	var aberta string
	sessao.AbrirOriginal = func(url string) error { aberta = url; return nil }
	resultado, err := sessao.Instruir("abrir original")
	if err != nil {
		t.Fatal(err)
	}
	if aberta != "https://exemplo.com/tenis-air" {
		t.Errorf("abriu %q", aberta)
	}
	if len(resultado.Plano.Transicoes) != 0 {
		t.Error("abrir original não transforma a cena")
	}
}

func TestAbrirURLComBuscaFalsaEAvisoJS(t *testing.T) {
	sessao := NovaSessao()
	sessao.Buscar = func(url string) (string, string, error) {
		return `<html><head><title>SPA</title></head><body><div id="root"></div>` +
			`<script src="/app.js"></script><noscript>Ative o JavaScript</noscript></body></html>`, url, nil
	}
	// Sem navegador JS injetado e (nesta máquina) provavelmente sem
	// headless: ou renderiza, ou avisa — nunca finge. O que importa:
	// não quebra e a origem é honesta.
	if err := sessao.AbrirURL("https://exemplo.com/spa"); err != nil {
		t.Fatal(err)
	}
	doc, err := sessao.Documento()
	if err != nil {
		t.Fatal(err)
	}
	if doc.OrigemHTML == "estatico" && sessao.Aviso == "" {
		t.Error("página JS estática sem aviso honesto")
	}
	if err := sessao.AbrirURL("file:///etc/passwd"); err == nil {
		t.Error("file:// deveria ser recusado")
	}
}
