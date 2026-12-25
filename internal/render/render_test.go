package render

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/informeai/recompor/internal/blocos"
)

// navegadorFalso escreve um script executável que registra os argumentos
// recebidos (um por linha, separados por "---" entre chamadas) e se
// comporta conforme o corpo dado. Sem depender de navegador real.
func navegadorFalso(t *testing.T, corpo string) (caminho, registro string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("navegador falso em shell script; teste roda em unix")
	}
	dir := t.TempDir()
	registro = filepath.Join(dir, "args.txt")
	caminho = filepath.Join(dir, "navegador-falso")
	script := "#!/bin/sh\n" +
		"printf '%s\\n' \"$@\" >> " + registro + "\n" +
		"echo '---' >> " + registro + "\n" +
		corpo + "\n"
	if err := os.WriteFile(caminho, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return caminho, registro
}

func lerRegistro(t *testing.T, registro string) string {
	t.Helper()
	dados, err := os.ReadFile(registro)
	if err != nil {
		t.Fatal(err)
	}
	return string(dados)
}

func TestDescobrirExplicitoEAmbiente(t *testing.T) {
	falso, _ := navegadorFalso(t, "echo '<html></html>'")

	achado, err := Descobrir(falso)
	if err != nil || achado != falso {
		t.Errorf("explícito: achado=%q err=%v", achado, err)
	}

	t.Setenv(EnvNavegador, falso)
	achado, err = Descobrir("")
	if err != nil || achado != falso {
		t.Errorf("ambiente: achado=%q err=%v", achado, err)
	}

	// Explícito inválido é erro, não troca silenciosa por outro.
	if _, err := Descobrir(filepath.Join(t.TempDir(), "nao-existe")); err == nil {
		t.Error("explícito inexistente deveria dar erro")
	}
	t.Setenv(EnvNavegador, filepath.Join(t.TempDir(), "nao-existe"))
	if _, err := Descobrir(""); err == nil {
		t.Error("ambiente inexistente deveria dar erro")
	}
}

func TestDescobrirNoPathECaminhosConhecidos(t *testing.T) {
	t.Setenv(EnvNavegador, "")
	dir := t.TempDir()
	falso := filepath.Join(dir, "chromium")
	if err := os.WriteFile(falso, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	achado, err := Descobrir("")
	if err != nil || achado != falso {
		t.Errorf("PATH: achado=%q err=%v", achado, err)
	}

	// PATH vazio, mas caminho conhecido injetado existe.
	t.Setenv("PATH", t.TempDir())
	original := caminhosConhecidos
	caminhosConhecidos = func() []string { return []string{falso} }
	defer func() { caminhosConhecidos = original }()
	achado, err = Descobrir("")
	if err != nil || achado != falso {
		t.Errorf("caminhos conhecidos: achado=%q err=%v", achado, err)
	}

	// Nada em lugar nenhum: ausência não é erro.
	caminhosConhecidos = func() []string { return []string{filepath.Join(dir, "sumiu")} }
	achado, err = Descobrir("")
	if err != nil || achado != "" {
		t.Errorf("ausente: achado=%q err=%v", achado, err)
	}
}

func TestRenderizarSucesso(t *testing.T) {
	falso, registro := navegadorFalso(t,
		"echo '<html><body><h1>Montado via JS</h1></body></html>'")
	n := Novo(falso)
	if !n.Disponivel() {
		t.Fatal("navegador falso deveria estar disponível")
	}
	dom, err := n.Renderizar("https://exemplo.com/app")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dom, "Montado via JS") {
		t.Errorf("DOM inesperado: %q", dom)
	}
	args := lerRegistro(t, registro)
	for _, esperado := range []string{
		"--headless=new", "--disable-gpu", "--dump-dom",
		"--user-data-dir=", "--virtual-time-budget=", "--user-agent=recompor/",
		"https://exemplo.com/app",
	} {
		if !strings.Contains(args, esperado) {
			t.Errorf("argumento %q não foi passado; registro:\n%s", esperado, args)
		}
	}
	// Perfil temporário é removido depois.
	for _, linha := range strings.Split(args, "\n") {
		if strings.HasPrefix(linha, "--user-data-dir=") {
			perfil := strings.TrimPrefix(linha, "--user-data-dir=")
			if _, err := os.Stat(perfil); !os.IsNotExist(err) {
				t.Errorf("perfil temporário %q não foi removido", perfil)
			}
		}
	}
}

func TestRenderizarFallbackHeadlessAntigo(t *testing.T) {
	// Falha com --headless=new, funciona com --headless.
	falso, registro := navegadorFalso(t, `
for a in "$@"; do
  if [ "$a" = "--headless=new" ]; then echo "unknown flag" >&2; exit 1; fi
done
echo '<html><body>via headless antigo</body></html>'`)
	dom, err := Novo(falso).Renderizar("https://exemplo.com/")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(dom, "via headless antigo") {
		t.Errorf("DOM inesperado: %q", dom)
	}
	if chamadas := strings.Count(lerRegistro(t, registro), "---"); chamadas != 2 {
		t.Errorf("esperava 2 chamadas (novo + antigo), veio %d", chamadas)
	}
}

func TestRenderizarFalhaETimeout(t *testing.T) {
	falso, _ := navegadorFalso(t, "echo 'quebrou' >&2; exit 3")
	if _, err := Novo(falso).Renderizar("https://exemplo.com/"); err == nil ||
		!strings.Contains(err.Error(), "quebrou") {
		t.Errorf("falha deveria propagar o erro do navegador: %v", err)
	}

	lento, registro := navegadorFalso(t, "sleep 5; echo '<html></html>'")
	n := Novo(lento)
	n.Timeout = 300 * time.Millisecond
	inicio := time.Now()
	_, err := n.Renderizar("https://exemplo.com/")
	if err == nil || !strings.Contains(err.Error(), "tempo esgotado") {
		t.Errorf("timeout esperado: %v", err)
	}
	if time.Since(inicio) > 3*time.Second {
		t.Error("timeout demorou demais (retentou?)")
	}
	if chamadas := strings.Count(lerRegistro(t, registro), "---"); chamadas != 1 {
		t.Errorf("timeout não deveria retentar; chamadas=%d", chamadas)
	}
}

func TestRenderizarRecusaNaoHTTP(t *testing.T) {
	falso, registro := navegadorFalso(t, "echo '<html></html>'")
	for _, url := range []string{"file:///etc/passwd", "ftp://x", "javascript:alert(1)"} {
		if _, err := Novo(falso).Renderizar(url); err == nil {
			t.Errorf("%q deveria ser recusada", url)
		}
	}
	if _, err := os.Stat(registro); !os.IsNotExist(err) {
		t.Error("navegador não deveria ter sido executado")
	}
	if Novo("").Disponivel() {
		t.Error("caminho vazio não pode estar disponível")
	}
}

// paragrafosRicos gera texto de notícia de verdade (distinto, para a
// extração não deduplicar) acima do limiar de página rica.
func paragrafosRicos() string {
	var b strings.Builder
	for i := 0; i < 6; i++ {
		b.WriteString("<p>Parágrafo ")
		b.WriteString(string(rune('a' + i)))
		b.WriteString(" com conteúdo de verdade sobre o assunto da cidade, " +
			"com detalhes suficientes para o leitor entender o que aconteceu " +
			"e por que isso importa para quem mora no bairro.</p>")
	}
	return b.String()
}

func TestPrecisaJS(t *testing.T) {
	casos := []struct {
		nome string
		html string
		quer bool
	}{
		{
			"SPA vazia",
			`<html><head><title>App</title><script src="/bundle.js"></script></head>
			 <body><div id="root"></div></body></html>`,
			true,
		},
		{
			"noscript pedindo JS",
			`<html><body><noscript>Você precisa habilitar o JavaScript para usar este site.</noscript>
			 <script src="/app.js"></script></body></html>`,
			true,
		},
		{
			"página rica não renderiza à toa",
			`<html><head><title>Notícia</title><script src="/ads.js"></script></head><body>
			 <h1>Manchete importante da cidade</h1>` +
				paragrafosRicos() +
				`</body></html>`,
			false,
		},
		{
			"página simples sem script",
			`<html><body><h1>Olá</h1><p>Página estática curta.</p></body></html>`,
			false,
		},
		{
			"muitos scripts e pouco texto",
			`<html><head>` + strings.Repeat(`<script src="/x.js"></script>`, 6) +
				`</head><body><p>Carregando…</p></body></html>`,
			true,
		},
	}
	for _, c := range casos {
		pagina := blocos.Extrair(c.html, "https://exemplo.com/")
		precisa, motivo := PrecisaJS(c.html, pagina)
		if precisa != c.quer {
			t.Errorf("%s: precisa=%v (motivo %q), esperado %v", c.nome, precisa, motivo, c.quer)
		}
		if precisa && motivo == "" {
			t.Errorf("%s: motivo vazio", c.nome)
		}
	}
}
