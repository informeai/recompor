// Package janela é a camada de janela do app desktop: apresenta a
// imagem que a engine desenha (internal/desenho) e captura o campo
// de conversa. Nada de layout de página acontece aqui — a janela é
// uma moldura fina sobre a cena; quem decide posição, tamanho e
// animação é a engine.
//
// A implementação de janela usa Gio (immediate mode, desenho
// próprio, sem webview/HTML) atrás da build tag "gio": o binário
// padrão compila e roda o --demo em qualquer máquina, e a janela
// entra com `go build -tags gio` onde houver as bibliotecas gráficas
// do sistema (ver README, seção do app desktop).
package janela

import "github.com/informeai/recompor/desktop/internal/app"

// AtalhoGlobal é o destino do modal que abre sobre qualquer app:
// registrar uma combinação de teclas do sistema que mostra/esconde a
// janela. Ainda NÃO implementado — o Gio não expõe atalho global nem
// bandeja; isso pede integração por SO (X11/Wayland no Linux,
// RegisterHotKey no Windows, Carbon no macOS) e fica como próximo
// passo documentado, não como promessa escondida no código.
type AtalhoGlobal interface {
	Registrar(combinacao string, acao func()) error
}

// Bandeja é o ícone residente na bandeja do sistema, par do atalho
// global. Também não implementado nesta fundação, pelo mesmo motivo.
type Bandeja interface {
	Mostrar(titulo string, acao func()) error
	Esconder() error
}

// Abrir mostra a janela modal do recompor sobre a sessão dada e
// bloqueia até ela fechar. Sem a build tag "gio", devolve erro
// explicando como compilar a janela — o --demo não precisa dela.
func Abrir(sessao *app.Sessao) error {
	return abrir(sessao)
}
