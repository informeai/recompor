// Comando recompor: servidor MCP (stdio) do visualizador
// recompositor. Conecte-o a um app de chat que fala MCP; ele abre
// páginas da web e as devolve desmontadas em blocos semânticos
// agrupados, na disposição que o usuário definir.
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/informeai/recompor/internal/estado"
	"github.com/informeai/recompor/internal/mcp"
)

func main() {
	arquivo := flag.String("disposicoes", "",
		"arquivo JSON das disposições salvas (padrão: pasta de configuração do usuário, "+
			"ou $RECOMPOSITOR_DISPOSICOES)")
	flag.Parse()

	sessao, err := estado.Novo(*arquivo)
	if err != nil {
		fmt.Fprintln(os.Stderr, "recompor:", err)
		os.Exit(1)
	}

	// Logs vão para stderr: stdout é o canal do protocolo MCP.
	fmt.Fprintln(os.Stderr, "recompor 0.1.0 ouvindo em stdio (disposições em",
		sessao.Arquivo()+")")

	servidor := mcp.Novo(sessao)
	if err := servidor.Servir(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "recompor:", err)
		os.Exit(1)
	}
}
