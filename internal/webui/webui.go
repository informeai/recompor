// Package webui é a camada visual do recompor: uma página única
// embutida no binário (go:embed, sem framework e sem CDN) que simula
// um app de chat de IA e abre o modal do visualizador sobre ele.
//
// A UI não tem motor próprio: ela conversa com o servidor MCP do
// próprio binário via POST /mcp, chamando as mesmas ferramentas que um
// app de chat chamaria (abrir_url, reorganizar, definir_disposicao,
// ver_original, permissao_ia). O que se vê na tela é o MCP de verdade.
package webui

import (
	_ "embed"
	"net/http"

	"github.com/informeai/recompor/internal/mcp"
)

//go:embed index.html
var pagina []byte

// Handler monta as rotas do modo --http: GET / serve a UI embutida e
// POST /mcp é o transporte HTTP do servidor MCP.
func Handler(servidor *mcp.Servidor) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/mcp", servidor.HandlerHTTP())
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", "GET")
			http.Error(w, "use GET", http.StatusMethodNotAllowed)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		// A UI muda a cada versão do binário; nada de cache velho.
		w.Header().Set("Cache-Control", "no-store")
		w.Write(pagina)
	})
	return mux
}
