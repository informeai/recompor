package mcp

import (
	"io"
	"net/http"
)

// HandlerHTTP expõe o mesmo núcleo JSON-RPC do transporte stdio em
// HTTP: POST com uma mensagem JSON-RPC 2.0 no corpo, resposta JSON no
// corpo. É o transporte que a camada visual embutida consome (e que
// qualquer cliente MCP via HTTP pode usar). Notificações (sem id)
// recebem 204 sem corpo, como manda o protocolo.
//
// CORS é liberado porque o uso previsto é local (a UI servida pelo
// próprio binário, ou uma página de desenvolvimento na máquina do
// usuário). O servidor continua rodando local; expor esta porta para a
// rede é decisão de quem roda.
func (s *Servidor) HandlerHTTP() http.Handler {
	return http.HandlerFunc(s.servirHTTP)
}

func (s *Servidor) servirHTTP(w http.ResponseWriter, r *http.Request) {
	cabecalhosCORS(w)
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST, OPTIONS")
		http.Error(w, "use POST com uma mensagem JSON-RPC 2.0", http.StatusMethodNotAllowed)
		return
	}
	// Mesmo teto do transporte stdio: 16 MiB por mensagem.
	corpo, err := io.ReadAll(io.LimitReader(r.Body, 16<<20))
	if err != nil {
		http.Error(w, "ler corpo da requisição: "+err.Error(), http.StatusBadRequest)
		return
	}
	respostaJSON, responder := s.tratarMensagem(corpo)
	if !responder {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Write(respostaJSON)
}

func cabecalhosCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}
