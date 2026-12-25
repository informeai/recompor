package mcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// postMCP envia uma mensagem JSON-RPC ao transporte HTTP e devolve a
// resposta HTTP crua.
func postMCP(t *testing.T, s *Servidor, corpo string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(corpo))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	s.HandlerHTTP().ServeHTTP(rec, req)
	return rec
}

func decodificarResposta(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var r map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("resposta não é JSON (%s): %v", rec.Body.String(), err)
	}
	return r
}

func TestHTTPInitializeToolsListPing(t *testing.T) {
	s := novoServidorTeste(t)

	rec := postMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("initialize: HTTP %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Errorf("Content-Type = %q", ct)
	}
	init := decodificarResposta(t, rec)["result"].(map[string]any)
	if init["serverInfo"].(map[string]any)["name"] != "recompor" {
		t.Errorf("serverInfo inesperado: %v", init["serverInfo"])
	}

	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)
	tools := decodificarResposta(t, rec)["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 6 {
		t.Errorf("tools/list deveria ter 6 ferramentas, veio %d", len(tools))
	}

	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":3,"method":"ping"}`)
	if decodificarResposta(t, rec)["result"] == nil {
		t.Error("ping deveria devolver result")
	}
}

func TestHTTPToolsCallFluxoDaUI(t *testing.T) {
	s := novoServidorTeste(t)
	// O mesmo fluxo que a camada visual faz: abrir, listar com ocultos,
	// reorganizar, ver original, permissão.
	rec := postMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/teclado"}}}`)
	abertura := textoResultado(t, decodificarResposta(t, rec))
	if !strings.Contains(abertura, "R$ 349,90") {
		t.Errorf("abrir_url via HTTP deveria trazer o preço:\n%s", abertura)
	}

	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"reorganizar","arguments":{"preset":"essencial"}}}`)
	if !strings.Contains(textoResultado(t, decodificarResposta(t, rec)), "essencial") {
		t.Error("reorganizar via HTTP deveria confirmar o preset")
	}

	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"permissao_ia","arguments":{"acao":"pausar"}}}`)
	if !strings.Contains(textoResultado(t, decodificarResposta(t, rec)), "pausada") {
		t.Error("permissao_ia via HTTP deveria pausar")
	}
	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/x"}}}`)
	bloqueio := decodificarResposta(t, rec)["result"].(map[string]any)
	if bloqueio["isError"] != true {
		t.Errorf("pausada, abrir_url via HTTP deveria ser erro: %v", bloqueio)
	}
}

func TestHTTPNotificacaoSemCorpoDeResposta(t *testing.T) {
	s := novoServidorTeste(t)
	rec := postMCP(t, s, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	if rec.Code != http.StatusNoContent {
		t.Errorf("notificação: HTTP %d, esperado 204", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("notificação não deveria ter corpo, veio %q", rec.Body.String())
	}
}

func TestHTTPCORSEMetodos(t *testing.T) {
	s := novoServidorTeste(t)

	// Preflight.
	req := httptest.NewRequest(http.MethodOptions, "/mcp", nil)
	req.Header.Set("Origin", "http://localhost:9999")
	req.Header.Set("Access-Control-Request-Method", "POST")
	rec := httptest.NewRecorder()
	s.HandlerHTTP().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Errorf("OPTIONS: HTTP %d, esperado 204", rec.Code)
	}
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Errorf("CORS allow-origin = %q", rec.Header().Get("Access-Control-Allow-Origin"))
	}
	if !strings.Contains(rec.Header().Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("CORS allow-methods = %q", rec.Header().Get("Access-Control-Allow-Methods"))
	}

	// POST também carrega CORS (uso local a partir de outra origem).
	rec = postMCP(t, s, `{"jsonrpc":"2.0","id":1,"method":"ping"}`)
	if rec.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("POST deveria carregar Access-Control-Allow-Origin")
	}

	// GET não é transporte: 405 honesto.
	req = httptest.NewRequest(http.MethodGet, "/mcp", nil)
	rec = httptest.NewRecorder()
	s.HandlerHTTP().ServeHTTP(rec, req)
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /mcp: HTTP %d, esperado 405", rec.Code)
	}
}

func TestHTTPJSONInvalido(t *testing.T) {
	s := novoServidorTeste(t)
	rec := postMCP(t, s, `isto não é json`)
	resposta := decodificarResposta(t, rec)
	erro, ok := resposta["error"].(map[string]any)
	if !ok || erro["code"].(float64) != -32700 {
		t.Errorf("JSON inválido deveria dar erro -32700: %v", resposta)
	}
}
