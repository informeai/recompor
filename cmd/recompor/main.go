// Comando recompor: servidor MCP do visualizador recompositor.
// Conecte-o a um app de chat que fala MCP; ele abre páginas da web e as
// devolve desmontadas em blocos semânticos agrupados, na disposição que
// o usuário definir.
//
// Dois modos, mesmo núcleo:
//   - sem flags: MCP sobre stdio, para apps de chat conectarem;
//   - --http :8080: camada visual embutida em http://localhost:8080
//     (o modal sobre um chat simulado) + MCP em POST /mcp.
package main

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/informeai/recompor/internal/estado"
	"github.com/informeai/recompor/internal/mcp"
	"github.com/informeai/recompor/internal/webui"
)

func main() {
	arquivo := flag.String("disposicoes", "",
		"arquivo JSON das disposições salvas (padrão: pasta de configuração do usuário, "+
			"ou $RECOMPOSITOR_DISPOSICOES)")
	enderecoHTTP := flag.String("http", "",
		"endereço da camada visual, ex.: :8080 (sem a flag, roda MCP em stdio)")
	navegador := flag.String("navegador", "",
		"caminho do navegador headless (Chrome/Chromium/Edge/Brave) para "+
			"renderizar páginas que dependem de JavaScript (padrão: "+
			"$RECOMPOSITOR_NAVEGADOR ou descoberta automática; sem navegador, "+
			"páginas JS vêm do HTML estático, com aviso)")
	flag.Parse()

	sessao, err := estado.Novo(*arquivo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "recompor:", err)
		os.Exit(1)
	}
	servidor := mcp.Novo(sessao)
	if *navegador != "" {
		if err := servidor.ConfigurarNavegador(*navegador); err != nil {
			fmt.Fprintln(os.Stderr, "recompor:", err)
			os.Exit(1)
		}
	}

	if *enderecoHTTP != "" {
		servidorHTTP := &http.Server{
			Addr:              *enderecoHTTP,
			Handler:           webui.Handler(servidor),
			ReadHeaderTimeout: 10 * time.Second,
		}
		fmt.Fprintln(os.Stderr, "recompor 0.4.0 camada visual em http://localhost"+
			*enderecoHTTP+" (MCP em POST /mcp; disposições em "+sessao.Arquivo()+")")
		if err := servidorHTTP.ListenAndServe(); err != nil {
			fmt.Fprintln(os.Stderr, "recompor:", err)
			os.Exit(1)
		}
		return
	}

	// Logs vão para stderr: stdout é o canal do protocolo MCP.
	fmt.Fprintln(os.Stderr, "recompor 0.4.0 ouvindo em stdio (disposições em",
		sessao.Arquivo()+")")
	if err := servidor.Servir(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "recompor:", err)
		os.Exit(1)
	}
}
