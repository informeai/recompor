package webui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/informeai/recompor/internal/estado"
	"github.com/informeai/recompor/internal/mcp"
)

func novoHandlerTeste(t *testing.T) http.Handler {
	t.Helper()
	sessao, err := estado.Novo(filepath.Join(t.TempDir(), "disposicoes.json"))
	if err != nil {
		t.Fatal(err)
	}
	return Handler(mcp.Novo(sessao))
}

func TestGetRaizServeUIEmbutida(t *testing.T) {
	h := novoHandlerTeste(t)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /: HTTP %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Errorf("Content-Type = %q", ct)
	}
	corpo := rec.Body.String()
	// A UI é a página do modal e conversa com o MCP de verdade.
	for _, trecho := range []string{
		"visualizador", "fundo-modal", "/mcp",
		"abrir_url", "reorganizar", "definir_disposicao",
		"ver_original", "permissao_ia",
	} {
		if !strings.Contains(corpo, trecho) {
			t.Errorf("UI deveria conter %q", trecho)
		}
	}
	// Sem CDN: nada de script/link externo (o HTML de exemplo da loja
	// cita um script rastreador com aspas simples, como dado — não é
	// um recurso carregado pela página).
	for _, proibido := range []string{"<script src=\"http", "<link rel=\"stylesheet\" href=\"http"} {
		if strings.Contains(corpo, proibido) {
			t.Errorf("UI não deveria carregar recurso externo: %q", proibido)
		}
	}
}

func TestRotasDoModoHTTP(t *testing.T) {
	h := novoHandlerTeste(t)

	// POST /mcp responde JSON-RPC pelo mesmo handler.
	req := httptest.NewRequest(http.MethodPost, "/mcp",
		strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"result"`) {
		t.Errorf("POST /mcp: HTTP %d corpo %q", rec.Code, rec.Body.String())
	}

	// Caminho desconhecido é 404, não a UI disfarçada.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/nada", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("GET /nada: HTTP %d, esperado 404", rec.Code)
	}
}
