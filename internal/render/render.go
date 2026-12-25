// Package render executa o JavaScript de uma página usando um navegador
// headless já instalado na máquina do usuário (Chrome, Chromium, Edge ou
// Brave), via linha de comando --headless --dump-dom, e devolve o DOM já
// executado para a extração de blocos.
//
// Zero dependências e nenhum download: se não houver navegador na máquina,
// a renderização simplesmente não acontece e quem chamou avisa o usuário —
// nunca fingimos que renderizamos. O navegador roda local, com perfil
// temporário limpo (removido depois): sem cookies, sem login, sem tocar no
// perfil real do usuário. Páginas autenticadas continuam fora do escopo.
package render

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// EnvNavegador é a variável de ambiente que aponta o binário do navegador,
// no mesmo padrão RECOMPOSITOR_* já usado pelo projeto
// (RECOMPOSITOR_DISPOSICOES).
const EnvNavegador = "RECOMPOSITOR_NAVEGADOR"

// TimeoutPadrao é o teto de uma renderização, incluindo a partida do
// navegador. EsperaPadrao é o tempo virtual dado à página para assentar
// (--virtual-time-budget) antes de capturar o DOM.
const (
	TimeoutPadrao = 20 * time.Second
	EsperaPadrao  = 5 * time.Second
)

// limiteDOM corta DOMs gigantes: página maior que isso é truncada, não
// trava o chat.
const limiteDOM = 8 << 20

// nomesNoPath são os nomes procurados no PATH, em ordem de preferência.
var nomesNoPath = []string{
	"google-chrome", "google-chrome-stable", "chromium", "chromium-browser",
	"microsoft-edge", "microsoft-edge-stable", "brave", "brave-browser",
	"chrome",
}

// caminhosConhecidos devolve os caminhos padrão de instalação por sistema
// operacional. Variável (não função fixa) para os testes injetarem caminhos
// falsos sem depender da máquina.
var caminhosConhecidos = func() []string {
	switch runtime.GOOS {
	case "darwin":
		return []string{
			"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
			"/Applications/Chromium.app/Contents/MacOS/Chromium",
			"/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
			"/Applications/Brave Browser.app/Contents/MacOS/Brave Browser",
		}
	case "windows":
		var caminhos []string
		for _, base := range []string{
			os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"),
			os.Getenv("LocalAppData"),
		} {
			if base == "" {
				continue
			}
			caminhos = append(caminhos,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(base, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"),
				filepath.Join(base, "Chromium", "Application", "chrome.exe"),
			)
		}
		return caminhos
	default: // linux e afins
		return []string{
			"/usr/bin/google-chrome", "/usr/bin/google-chrome-stable",
			"/usr/bin/chromium", "/usr/bin/chromium-browser",
			"/usr/bin/microsoft-edge", "/usr/bin/brave", "/usr/bin/brave-browser",
			"/snap/bin/chromium", "/opt/google/chrome/chrome",
		}
	}
}

// executavel diz se o caminho existe e pode ser executado. No Windows a
// permissão de execução não aparece no modo do arquivo; basta existir.
func executavel(caminho string) bool {
	info, err := os.Stat(caminho)
	if err != nil || info.IsDir() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode()&0o111 != 0
}

// resolverCaminho aceita caminho com separador (confere direto) ou nome
// solto (procura no PATH).
func resolverCaminho(candidato string) (string, bool) {
	if strings.ContainsRune(candidato, os.PathSeparator) {
		if executavel(candidato) {
			return candidato, true
		}
		return "", false
	}
	if achado, err := exec.LookPath(candidato); err == nil {
		return achado, true
	}
	return "", false
}

// Descobrir acha o binário do navegador headless, nesta ordem:
//  1. caminho explícito (flag --navegador) — se informado e inválido, é
//     erro: o usuário apontou, a gente não troca por outro em silêncio;
//  2. variável de ambiente RECOMPOSITOR_NAVEGADOR — idem;
//  3. nomes conhecidos no PATH;
//  4. caminhos padrão de instalação do sistema.
//
// Sem navegador, devolve ("", nil): ausência não é erro, é limitação a
// ser avisada a quem pediu a página.
func Descobrir(explicito string) (string, error) {
	if explicito = strings.TrimSpace(explicito); explicito != "" {
		if caminho, ok := resolverCaminho(explicito); ok {
			return caminho, nil
		}
		return "", fmt.Errorf("navegador apontado em --navegador não encontrado ou não executável: %q", explicito)
	}
	if env := strings.TrimSpace(os.Getenv(EnvNavegador)); env != "" {
		if caminho, ok := resolverCaminho(env); ok {
			return caminho, nil
		}
		return "", fmt.Errorf("navegador apontado em %s não encontrado ou não executável: %q", EnvNavegador, env)
	}
	for _, nome := range nomesNoPath {
		if caminho, err := exec.LookPath(nome); err == nil {
			return caminho, nil
		}
	}
	for _, caminho := range caminhosConhecidos() {
		if executavel(caminho) {
			return caminho, nil
		}
	}
	return "", nil
}

// Navegador renderiza páginas com um binário headless descoberto.
type Navegador struct {
	Caminho string        // binário do navegador; vazio = indisponível
	Timeout time.Duration // teto total; zero usa TimeoutPadrao
	Espera  time.Duration // tempo virtual da página; zero usa EsperaPadrao
}

// Novo cria o renderizador a partir de um caminho já descoberto
// (ver Descobrir). Caminho vazio é válido: Disponivel devolve false.
func Novo(caminho string) *Navegador {
	return &Navegador{Caminho: caminho}
}

// Disponivel diz se há um navegador utilizável.
func (n *Navegador) Disponivel() bool {
	return n != nil && n.Caminho != "" && executavel(n.Caminho)
}

func (n *Navegador) timeout() time.Duration {
	if n.Timeout > 0 {
		return n.Timeout
	}
	return TimeoutPadrao
}

func (n *Navegador) espera() time.Duration {
	if n.Espera > 0 {
		return n.Espera
	}
	return EsperaPadrao
}

// bufferLimitado acumula até limite bytes e descarta o resto, sem erro:
// DOM gigante é truncado, não derruba a renderização.
type bufferLimitado struct {
	bytes.Buffer
	limite int
}

func (b *bufferLimitado) Write(p []byte) (int, error) {
	if falta := b.limite - b.Len(); falta > 0 {
		if len(p) > falta {
			b.Buffer.Write(p[:falta])
		} else {
			b.Buffer.Write(p)
		}
	}
	return len(p), nil
}

// Renderizar abre a URL no navegador headless, espera a página assentar e
// devolve o DOM já executado. Só http/https. Tenta --headless=new e, se o
// navegador recusar/falhar, tenta uma vez o --headless antigo (timeout não
// retenta: esperar de novo só dobraria a espera do usuário).
func (n *Navegador) Renderizar(url string) (string, error) {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return "", fmt.Errorf("renderizar só aceita http:// ou https://: %q", url)
	}
	if !n.Disponivel() {
		return "", fmt.Errorf("nenhum navegador headless disponível")
	}

	perfil, err := os.MkdirTemp("", "recompor-perfil-*")
	if err != nil {
		return "", fmt.Errorf("criar perfil temporário: %w", err)
	}
	defer os.RemoveAll(perfil)

	dom, err := n.executar(url, perfil, "--headless=new")
	if err == nil {
		return dom, nil
	}
	if strings.Contains(err.Error(), "tempo esgotado") {
		return "", err
	}
	domAntigo, errAntigo := n.executar(url, perfil, "--headless")
	if errAntigo != nil {
		return "", fmt.Errorf("renderização falhou (%v); com --headless antigo também: %w", err, errAntigo)
	}
	return domAntigo, nil
}

func (n *Navegador) executar(url, perfil, modoHeadless string) (string, error) {
	ctx, cancelar := context.WithTimeout(context.Background(), n.timeout())
	defer cancelar()

	args := []string{
		modoHeadless,
		"--disable-gpu",
		"--disable-dev-shm-usage",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--mute-audio",
		"--user-data-dir=" + perfil,
		"--user-agent=recompor/0.3 (+https://github.com/informeai/recompor)",
		fmt.Sprintf("--virtual-time-budget=%d", n.espera().Milliseconds()),
		"--dump-dom",
		url,
	}
	cmd := exec.CommandContext(ctx, n.Caminho, args...)
	saida := &bufferLimitado{limite: limiteDOM}
	var erros bytes.Buffer
	cmd.Stdout = saida
	cmd.Stderr = &erros
	// Se o timeout matar o navegador mas um filho dele segurar o pipe,
	// não esperamos o filho: 1s de tolerância e o Run devolve.
	cmd.WaitDelay = time.Second
	if err := cmd.Run(); err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("tempo esgotado (%s) renderizando a página", n.timeout())
		}
		detalhe := strings.TrimSpace(erros.String())
		if len(detalhe) > 300 {
			detalhe = detalhe[:300] + "…"
		}
		if detalhe != "" {
			return "", fmt.Errorf("navegador saiu com erro: %v (%s)", err, detalhe)
		}
		return "", fmt.Errorf("navegador saiu com erro: %w", err)
	}
	dom := saida.String()
	if strings.TrimSpace(dom) == "" {
		return "", fmt.Errorf("navegador devolveu DOM vazio")
	}
	return dom, nil
}
