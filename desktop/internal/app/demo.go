package app

// Modo demo: o fluxo inteiro do app sem janela — abre o exemplo de
// loja (ou uma URL), desenha a cena em PNG, aplica a instrução da
// conversa e grava a transformação como GIF animado. É a prova da
// engine desenhando em qualquer máquina, com ou sem display, e o
// caminho de teste ponta a ponta do app desktop.

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"

	"github.com/informeai/recompor/internal/desenho"
)

// HTMLExemploLoja é a página de exemplo do demo: uma loja desmontável
// com título, foto, preço, avaliação, texto, ação e propaganda
// (que nasce oculta, como em qualquer abertura).
const HTMLExemploLoja = `<!DOCTYPE html>
<html lang="pt-BR"><head><title>Loja Exemplo — Tênis Air</title></head>
<body>
<header><nav>Início · Ofertas · Minha conta · Carrinho</nav></header>
<h1>Tênis de corrida Air Exemplo</h1>
<img src="https://exemplo.com/tenis-azul.jpg" alt="Tênis azul de perfil, solado branco">
<p class="preco">R$ 349,90</p>
<p>4,8 de 5 — 1.240 avaliações de quem corre</p>
<p>Amortecimento responsivo para treinos diários, cabedal respirável
e solado de borracha durável para asfalto. Indicado para rodagens
leves e provas de até meia maratona, com drop de 8 mm.</p>
<button>Comprar agora</button>
<div class="anuncio">Propaganda: curso milagroso de renda extra, clique já</div>
<section class="comentarios"><p>Comentário: chegou rápido e serviu perfeito.</p></section>
</body></html>`

// OpcoesDemo do modo --demo.
type OpcoesDemo struct {
	URL       string // vazio = exemplo de loja embutido
	Instrucao string // padrão: "destaca o preço"
	DirSaida  string // onde gravar cena.png e transformacao.gif
	Quadros   int    // quadros do GIF; padrão 18
}

// RodarDemo executa o fluxo e grava cena.png (antes) e
// transformacao.gif (a instrução animada) em DirSaida, devolvendo um
// resumo humano do que aconteceu.
func RodarDemo(op OpcoesDemo) (string, error) {
	if op.Instrucao == "" {
		op.Instrucao = "destaca o preço"
	}
	if op.DirSaida == "" {
		op.DirSaida = "."
	}
	if op.Quadros <= 0 {
		op.Quadros = 18
	}
	if err := os.MkdirAll(op.DirSaida, 0o755); err != nil {
		return "", err
	}

	sessao := NovaSessao()
	origem := "exemplo de loja embutido"
	if op.URL != "" {
		if err := sessao.AbrirURL(op.URL); err != nil {
			return "", err
		}
		origem = op.URL
	} else {
		sessao.AbrirHTML(HTMLExemploLoja, "https://exemplo.com/tenis-air")
	}

	quadro, err := sessao.Quadro()
	if err != nil {
		return "", err
	}
	caminhoPNG := filepath.Join(op.DirSaida, "cena.png")
	arquivoPNG, err := os.Create(caminhoPNG)
	if err != nil {
		return "", err
	}
	if err := png.Encode(arquivoPNG, quadro); err != nil {
		arquivoPNG.Close()
		return "", err
	}
	if err := arquivoPNG.Close(); err != nil {
		return "", err
	}

	resultado, err := sessao.Instruir(op.Instrucao)
	if err != nil {
		return "", fmt.Errorf("instrução %q: %w", op.Instrucao, err)
	}
	quadros, err := sessao.QuadrosAnimacao(resultado, op.Quadros)
	if err != nil {
		return "", err
	}
	caminhoGIF := filepath.Join(op.DirSaida, "transformacao.gif")
	arquivoGIF, err := os.Create(caminhoGIF)
	if err != nil {
		return "", err
	}
	if err := desenho.CodificarGIF(arquivoGIF, quadros, resultado.Plano); err != nil {
		arquivoGIF.Close()
		return "", err
	}
	if err := arquivoGIF.Close(); err != nil {
		return "", err
	}

	resumo := fmt.Sprintf("demo do recompor (%s)\n", origem)
	if sessao.Aviso != "" {
		resumo += "aviso: " + sessao.Aviso + "\n"
	}
	resumo += fmt.Sprintf("cena desenhada pela engine: %s (%dx%d)\n",
		caminhoPNG, quadro.Bounds().Dx(), quadro.Bounds().Dy())
	resumo += fmt.Sprintf("instrução %q → %s; %d transições no plano\n",
		op.Instrucao, resultado.Feito, len(resultado.Plano.Transicoes))
	resumo += fmt.Sprintf("animação: %s (%d quadros)\n", caminhoGIF, len(quadros))
	return resumo, nil
}
