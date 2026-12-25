// Package original é o caminho de produto para "ver o site como ele
// é": fora do recompor, no navegador padrão da máquina. O recompor
// mostra a disposição da estrutura; o original continua existindo lá
// fora, a um pedido de distância. Compartilhado entre o servidor MCP
// (ferramenta abrir_original) e o app desktop (comando da conversa).
package original

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Comando é o comando do sistema para abrir uma URL no navegador
// padrão: xdg-open (Linux), open (macOS), rundll32
// url.dll,FileProtocolHandler (Windows — sem shell, sem injeção).
func Comando(sistema, url string) (string, []string, error) {
	switch sistema {
	case "linux":
		return "xdg-open", []string{url}, nil
	case "darwin":
		return "open", []string{url}, nil
	case "windows":
		return "rundll32", []string{"url.dll,FileProtocolHandler", url}, nil
	default:
		return "", nil, fmt.Errorf("sistema %q sem comando conhecido para abrir o navegador padrão", sistema)
	}
}

// Abrir abre a URL no navegador padrão. Só http/https: o recompor não
// vira lançador de esquema arbitrário da máquina do usuário.
func Abrir(url string) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("só abro URL http/https no navegador padrão: %q", url)
	}
	// Gancho de teste/smoke: RECOMPOSITOR_ABRIR_ORIGINAL aponta um
	// comando alternativo que recebe a URL como argumento. Sem a
	// variável, é o navegador padrão do sistema.
	if alternativo := os.Getenv("RECOMPOSITOR_ABRIR_ORIGINAL"); alternativo != "" {
		return exec.Command(alternativo, url).Start()
	}
	nome, args, err := Comando(runtime.GOOS, url)
	if err != nil {
		return err
	}
	return exec.Command(nome, args...).Start()
}
