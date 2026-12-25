// Comando recompor-app: o app desktop do recompor — o modal que
// abre sobre qualquer app, com a cena desenhada pela engine própria
// (sem HTML/CSS/JS) e a conversa como controle.
//
//	recompor-app                  janela com o exemplo de loja
//	recompor-app --url <url>      janela com a página desmontada
//	recompor-app --demo           sem janela: grava cena.png e
//	                              transformacao.gif no diretório atual
//	recompor-app --demo --url <url> --instrucao "esconde comentários"
//
// A janela nativa (Gio) entra na compilação com -tags gio; sem a tag,
// o binário roda o --demo em qualquer máquina. Ver README.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/informeai/recompor/desktop/internal/app"
	"github.com/informeai/recompor/desktop/internal/janela"
)

func main() {
	demo := flag.Bool("demo", false,
		"roda sem janela: desenha a cena em cena.png e a transformação em transformacao.gif")
	url := flag.String("url", "",
		"URL para abrir desmontada em blocos (padrão: exemplo de loja embutido)")
	instrucao := flag.String("instrucao", "destaca o preço",
		"instrução da conversa aplicada no demo")
	saida := flag.String("saida", ".",
		"diretório de saída do demo (cena.png, transformacao.gif)")
	flag.Parse()

	if *demo {
		resumo, err := app.RodarDemo(app.OpcoesDemo{
			URL: *url, Instrucao: *instrucao, DirSaida: *saida,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "recompor-app:", err)
			os.Exit(1)
		}
		fmt.Print(resumo)
		return
	}

	sessao := app.NovaSessao()
	if *url != "" {
		if err := sessao.AbrirURL(*url); err != nil {
			fmt.Fprintln(os.Stderr, "recompor-app:", err)
			os.Exit(1)
		}
	} else {
		sessao.AbrirHTML(app.HTMLExemploLoja, "https://exemplo.com/tenis-air")
	}
	if err := janela.Abrir(sessao); err != nil {
		fmt.Fprintln(os.Stderr, "recompor-app:", err)
		os.Exit(1)
	}
}
