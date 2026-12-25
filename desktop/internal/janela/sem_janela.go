//go:build !gio

package janela

import (
	"errors"

	"github.com/informeai/recompor/desktop/internal/app"
)

// Sem a tag "gio" este binário não tem janela: é o modo que compila
// em qualquer lugar (inclusive CI sem display) e roda o --demo. A
// janela nativa entra com `go build -tags gio ./cmd/recompor-app`,
// nas máquinas com as bibliotecas gráficas do sistema instaladas.
func abrir(sessao *app.Sessao) error {
	return errors.New("janela não compilada neste binário: use --demo, ou compile com -tags gio (ver README, app desktop)")
}
