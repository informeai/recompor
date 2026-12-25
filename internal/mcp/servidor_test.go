package mcp

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/informeai/recompor/internal/estado"
)

const htmlLojaTeste = `<html><head><title>Loja Exemplo</title></head><body>
<h1>Teclado Mecânico</h1>
<img src="/teclado.jpg" alt="Teclado">
<span class="preco">R$ 349,90</span>
<a class="btn-comprar" href="/comprar">Comprar agora</a>
<div class="publicidade"><p>Assine já!</p></div>
<div class="comentarios"><div class="comentario"><p>Muito bom, recomendo demais.</p></div></div>
</body></html>`

func novoServidorTeste(t *testing.T) *Servidor {
	t.Helper()
	sessao, err := estado.Novo(filepath.Join(t.TempDir(), "disposicoes.json"))
	if err != nil {
		t.Fatal(err)
	}
	s := Novo(sessao)
	s.Buscar = func(url string) (string, string, error) {
		return htmlLojaTeste, url, nil
	}
	return s
}

// conversar envia linhas JSON-RPC e devolve as respostas decodificadas.
func conversar(t *testing.T, s *Servidor, linhas ...string) []map[string]any {
	t.Helper()
	var saida bytes.Buffer
	entrada := strings.NewReader(strings.Join(linhas, "\n") + "\n")
	if err := s.Servir(entrada, &saida); err != nil {
		t.Fatal(err)
	}
	var respostas []map[string]any
	for _, linha := range strings.Split(strings.TrimSpace(saida.String()), "\n") {
		if linha == "" {
			continue
		}
		var r map[string]any
		if err := json.Unmarshal([]byte(linha), &r); err != nil {
			t.Fatalf("resposta não é JSON: %q", linha)
		}
		respostas = append(respostas, r)
	}
	return respostas
}

func textoResultado(t *testing.T, resposta map[string]any) string {
	t.Helper()
	result, ok := resposta["result"].(map[string]any)
	if !ok {
		t.Fatalf("resposta sem result: %v", resposta)
	}
	content, ok := result["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("result sem content: %v", result)
	}
	primeiro, _ := content[0].(map[string]any)
	texto, _ := primeiro["text"].(string)
	return texto
}

func TestProtocoloInitializeToolsListPing(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"teste","version":"0"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"ping"}`,
	)
	// A notificação não gera resposta: 3 respostas para 4 linhas.
	if len(respostas) != 3 {
		t.Fatalf("esperava 3 respostas, veio %d: %v", len(respostas), respostas)
	}

	init := respostas[0]["result"].(map[string]any)
	if init["protocolVersion"] != VersaoProtocolo {
		t.Errorf("protocolVersion = %v", init["protocolVersion"])
	}
	info := init["serverInfo"].(map[string]any)
	if info["name"] != "recompor" {
		t.Errorf("serverInfo.name = %v", info["name"])
	}

	tools := respostas[1]["result"].(map[string]any)["tools"].([]any)
	nomes := map[string]bool{}
	for _, ferramenta := range tools {
		nomes[ferramenta.(map[string]any)["name"].(string)] = true
	}
	for _, esperada := range []string{
		"abrir_url", "listar_blocos", "reorganizar",
		"definir_disposicao", "ver_original", "permissao_ia",
	} {
		if !nomes[esperada] {
			t.Errorf("ferramenta %s ausente em tools/list", esperada)
		}
	}
}

func TestToolsCallAbrirEReorganizar(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/teclado"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"reorganizar","arguments":{"instrucao":"esconde comentários"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"listar_blocos","arguments":{"incluir_ocultos":true}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"ver_original","arguments":{}}}`,
	)

	abertura := textoResultado(t, respostas[0])
	for _, trecho := range []string{`"tipo_pagina": "loja"`, "R$ 349,90", "Teclado Mecânico"} {
		if !strings.Contains(abertura, trecho) {
			t.Errorf("abrir_url deveria conter %q:\n%s", trecho, abertura)
		}
	}
	if strings.Contains(abertura, "Assine já") {
		t.Errorf("propaganda não deveria aparecer nos blocos visíveis:\n%s", abertura)
	}

	reorg := textoResultado(t, respostas[1])
	if !strings.Contains(reorg, "ocultos") {
		t.Errorf("reorganizar deveria confirmar o que fez:\n%s", reorg)
	}

	// Com incluir_ocultos, a propaganda aparece — transparência.
	lista := textoResultado(t, respostas[2])
	if !strings.Contains(lista, "Assine já") || !strings.Contains(lista, `"oculto": true`) {
		t.Errorf("listar_blocos com ocultos deveria mostrar a propaganda marcada:\n%s", lista)
	}

	original := textoResultado(t, respostas[3])
	if !strings.Contains(original, "html_original") ||
		!strings.Contains(original, "Teclado Mecânico") {
		t.Errorf("ver_original deveria devolver o HTML:\n%s", original)
	}
}

func TestDefinirDisposicaoPersisteEAplicaNaProximaPagina(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/teclado"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"definir_disposicao","arguments":{"tipo_pagina":"loja","preset":"compra"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/outro-produto"}}}`,
	)
	salvo := textoResultado(t, respostas[1])
	if !strings.Contains(salvo, `"salvo": true`) {
		t.Errorf("definir_disposicao deveria confirmar o salvamento:\n%s", salvo)
	}
	reabertura := textoResultado(t, respostas[2])
	if !strings.Contains(reabertura, "disposição salva aplicada") {
		t.Errorf("a próxima loja deveria abrir já na disposição salva:\n%s", reabertura)
	}

	// E persiste de verdade: nova sessão lendo o mesmo arquivo enxerga.
	outra, err := estado.Novo(s.Sessao.Arquivo())
	if err != nil {
		t.Fatal(err)
	}
	if outra.Disposicoes()["loja"].Preset != "compra" {
		t.Errorf("disposição não persistiu: %+v", outra.Disposicoes())
	}
}

func TestPermissaoIAPausadaBloqueiaConteudo(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"permissao_ia","arguments":{"acao":"pausar"}}}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/teclado"}}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"permissao_ia","arguments":{"acao":"retomar"}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"abrir_url","arguments":{"url":"https://loja.exemplo.com/teclado"}}}`,
	)
	bloqueio := respostas[1]["result"].(map[string]any)
	if bloqueio["isError"] != true {
		t.Errorf("com permissão pausada, abrir_url deveria ser erro: %v", bloqueio)
	}
	if !strings.Contains(textoResultado(t, respostas[1]), "pausada") {
		t.Errorf("o erro deveria explicar a pausa:\n%s", textoResultado(t, respostas[1]))
	}
	if !strings.Contains(textoResultado(t, respostas[3]), "R$ 349,90") {
		t.Error("depois de retomar, abrir_url deveria funcionar")
	}
}

func TestMetodoDesconhecidoEErros(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"metodo/inexistente"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"ferramenta_inexistente","arguments":{}}}`,
		`isto não é json`,
	)
	if respostas[0]["error"] == nil {
		t.Errorf("método desconhecido deveria dar erro JSON-RPC: %v", respostas[0])
	}
	ferramenta := respostas[1]["result"].(map[string]any)
	if ferramenta["isError"] != true {
		t.Errorf("ferramenta desconhecida deveria ser isError: %v", ferramenta)
	}
	if respostas[2]["error"] == nil {
		t.Errorf("JSON inválido deveria dar erro de parse: %v", respostas[2])
	}
}

func TestListarSemPaginaAberta(t *testing.T) {
	s := novoServidorTeste(t)
	respostas := conversar(t, s,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"listar_blocos","arguments":{}}}`,
	)
	result := respostas[0]["result"].(map[string]any)
	if result["isError"] != true {
		t.Errorf("listar sem abrir deveria ser erro: %v", result)
	}
}
