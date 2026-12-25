package mcp

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func chamar(t *testing.T, s *Servidor, nome, argumentos string) map[string]any {
	t.Helper()
	respostas := conversar(t, s, fmt.Sprintf(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`,
		nome, argumentos))
	result := respostas[0]["result"].(map[string]any)
	texto := textoResultado(t, respostas[0])
	if result["isError"] == true {
		t.Fatalf("%s deveria funcionar, erro: %s", nome, texto)
	}
	var dados map[string]any
	if err := json.Unmarshal([]byte(texto), &dados); err != nil {
		t.Fatalf("%s não devolveu JSON: %v\n%s", nome, err, texto)
	}
	return dados
}

func chamarErro(t *testing.T, s *Servidor, nome, argumentos string) string {
	t.Helper()
	respostas := conversar(t, s, fmt.Sprintf(
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":%s}}`,
		nome, argumentos))
	result := respostas[0]["result"].(map[string]any)
	if result["isError"] != true {
		t.Fatalf("%s deveria ser erro, veio: %v", nome, result)
	}
	return textoResultado(t, respostas[0])
}

func TestFerramentaCenaIRFramesSVG(t *testing.T) {
	s := novoServidorTeste(t)
	chamar(t, s, "abrir_url", `{"url":"https://loja.exemplo.com/teclado"}`)

	dados := chamar(t, s, "cena", `{"largura":800,"incluir_svg":true}`)
	doc, ok := dados["ir"].(map[string]any)
	if !ok || doc["versao"] != "recompor/ir@1" {
		t.Fatalf("cena deveria trazer a IR versionada: %v", dados["ir"])
	}
	elementos := doc["elementos"].([]any)
	var preco map[string]any
	for _, e := range elementos {
		if e.(map[string]any)["tipo"] == "preco" {
			preco = e.(map[string]any)
		}
	}
	if preco == nil {
		t.Fatalf("IR sem elemento preco: %v", elementos)
	}
	contexto := preco["contexto"].(map[string]any)
	if contexto["valor"] != 349.90 || contexto["moeda"] != "BRL" {
		t.Errorf("contexto do preço: %v", contexto)
	}
	verbos := map[string]bool{}
	for _, a := range preco["acoes"].([]any) {
		verbos[a.(map[string]any)["verbo"].(string)] = true
	}
	if !verbos["comparar"] || !verbos["vigiar"] {
		t.Errorf("preço deveria ter verbos comparar/vigiar: %v", verbos)
	}

	cenaDados := dados["cena"].(map[string]any)
	frames := cenaDados["frames"].([]any)
	if len(frames) == 0 {
		t.Fatal("cena sem frames")
	}
	for _, f := range frames {
		frame := f.(map[string]any)
		if frame["tipo"] == "propaganda" {
			t.Error("propaganda oculta não pode ter frame")
		}
		if frame["x"].(float64)+frame["largura"].(float64) > 800.01 {
			t.Errorf("frame fora da largura alvo: %v", frame)
		}
	}
	svg, _ := dados["svg"].(string)
	if !strings.HasPrefix(svg, "<svg") || strings.Contains(svg, "<script") {
		t.Errorf("svg da cena inválido ou com script:\n%s", svg)
	}
}

func TestTransformarDestacaPrecoComAnimacao(t *testing.T) {
	s := novoServidorTeste(t)
	chamar(t, s, "abrir_url", `{"url":"https://loja.exemplo.com/teclado"}`)

	dados := chamar(t, s, "transformar", `{"instrucao":"destaca o preço"}`)
	if !strings.Contains(dados["feito"].(string), "destaque") {
		t.Errorf("feito = %v", dados["feito"])
	}
	plano := dados["plano_animacao"].(map[string]any)
	transicoes := plano["transicoes"].([]any)
	achou := false
	for _, tr := range transicoes {
		transicao := tr.(map[string]any)
		if transicao["tipo"] == "preco" {
			movimento := transicao["movimento"].(string)
			if movimento != "crescer" && movimento != "mover_e_crescer" {
				t.Errorf("preço destacado deveria crescer, movimento %q", movimento)
			}
			de := transicao["de"].(map[string]any)
			para := transicao["para"].(map[string]any)
			if para["escala"].(float64) <= de["escala"].(float64) {
				t.Errorf("escala deveria crescer: %v -> %v", de["escala"], para["escala"])
			}
			achou = true
		}
	}
	if !achou {
		t.Fatalf("plano sem transição do preço: %v", transicoes)
	}
	svg := dados["svg_animado"].(string)
	if !strings.Contains(svg, "<animate") {
		t.Errorf("svg_animado deveria ter SMIL:\n%s", svg)
	}

	// Tirar o destaque encolhe de volta; instrução desconhecida é erro
	// e não muda a cena.
	chamar(t, s, "transformar", `{"instrucao":"tira o destaque"}`)
	erro := chamarErro(t, s, "transformar", `{"instrucao":"faz uma mágica aí"}`)
	if !strings.Contains(erro, "não entendida") {
		t.Errorf("instrução desconhecida deveria ser erro honesto: %s", erro)
	}
	erro = chamarErro(t, s, "transformar", `{"instrucao":"destaca o formulário"}`)
	if !strings.Contains(erro, "não há bloco") {
		t.Errorf("destacar tipo ausente deveria ser erro honesto: %s", erro)
	}
}

func TestTransformarOcultarGeraSumir(t *testing.T) {
	s := novoServidorTeste(t)
	chamar(t, s, "abrir_url", `{"url":"https://loja.exemplo.com/teclado"}`)
	dados := chamar(t, s, "transformar", `{"instrucao":"esconde comentários","incluir_svg":false}`)
	plano := dados["plano_animacao"].(map[string]any)
	achou := false
	for _, tr := range plano["transicoes"].([]any) {
		transicao := tr.(map[string]any)
		if transicao["tipo"] == "comentario" && transicao["movimento"] == "sumir" {
			achou = true
		}
	}
	if !achou {
		t.Errorf("esconder comentários deveria gerar transição sumir: %v", plano)
	}
	if _, tem := dados["svg_animado"]; tem {
		t.Error("incluir_svg false não deveria trazer svg_animado")
	}
}

func TestAbrirOriginalComandoFalso(t *testing.T) {
	s := novoServidorTeste(t)
	var aberta string
	s.AbrirOriginal = func(url string) error { aberta = url; return nil }

	// Sem página: erro, nada abre.
	erro := chamarErro(t, s, "abrir_original", `{}`)
	if !strings.Contains(erro, "nenhuma página") || aberta != "" {
		t.Errorf("sem página deveria recusar: %s (aberta=%q)", erro, aberta)
	}

	chamar(t, s, "abrir_url", `{"url":"https://loja.exemplo.com/teclado"}`)
	dados := chamar(t, s, "abrir_original", `{}`)
	if dados["aberto_no_navegador_padrao"] != true || aberta != "https://loja.exemplo.com/teclado" {
		t.Errorf("deveria abrir a URL da página: dados=%v aberta=%q", dados, aberta)
	}

	// Permissão pausada bloqueia também abrir_original.
	chamar(t, s, "permissao_ia", `{"acao":"pausar"}`)
	aberta = ""
	erro = chamarErro(t, s, "abrir_original", `{}`)
	if !strings.Contains(erro, "pausada") || aberta != "" {
		t.Errorf("pausada deveria bloquear abrir_original: %s (aberta=%q)", erro, aberta)
	}
	chamar(t, s, "permissao_ia", `{"acao":"retomar"}`)

	// Página sem URL http/https (HTML pronto sem url) recusa.
	chamar(t, s, "abrir_url", `{"html":"<h1>Oi</h1>"}`)
	erro = chamarErro(t, s, "abrir_original", `{}`)
	if !strings.Contains(erro, "http/https") {
		t.Errorf("sem URL http/https deveria recusar: %s", erro)
	}
}

func TestComandoAbrirOriginalPorSistema(t *testing.T) {
	casos := []struct {
		sistema string
		nome    string
		args    []string
	}{
		{"linux", "xdg-open", []string{"https://exemplo.com"}},
		{"darwin", "open", []string{"https://exemplo.com"}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", "https://exemplo.com"}},
	}
	for _, caso := range casos {
		nome, args, err := comandoAbrirOriginal(caso.sistema, "https://exemplo.com")
		if err != nil || nome != caso.nome || strings.Join(args, " ") != strings.Join(caso.args, " ") {
			t.Errorf("%s: veio %q %v (%v), esperava %q %v", caso.sistema, nome, args, err, caso.nome, caso.args)
		}
	}
	if _, _, err := comandoAbrirOriginal("plan9", "https://exemplo.com"); err == nil {
		t.Error("sistema desconhecido deveria ser erro honesto")
	}
}

func TestCenaSVGRespeitaPermissaoEPagina(t *testing.T) {
	s := novoServidorTeste(t)
	if _, err := s.CenaSVG(false); err == nil {
		t.Error("sem página, CenaSVG deveria errar")
	}
	chamar(t, s, "abrir_url", `{"url":"https://loja.exemplo.com/teclado"}`)
	svg, err := s.CenaSVG(false)
	if err != nil || !strings.HasPrefix(svg, "<svg") {
		t.Errorf("CenaSVG deveria devolver SVG: err=%v", err)
	}
	chamar(t, s, "transformar", `{"instrucao":"destaca o preço"}`)
	animado, err := s.CenaSVG(true)
	if err != nil || !strings.Contains(animado, "<animate") {
		t.Errorf("CenaSVG animado deveria ter SMIL da última transformação: err=%v", err)
	}
	chamar(t, s, "permissao_ia", `{"acao":"pausar"}`)
	if _, err := s.CenaSVG(false); err == nil {
		t.Error("com permissão pausada, CenaSVG deveria errar")
	}
}
