package desenho

import (
	"testing"

	"github.com/informeai/recompor/internal/cena"
)

func BenchmarkRenderizar(b *testing.B) {
	doc, c := cenaLoja(&testing.T{}, cena.Disposicao{})
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Renderizar(doc, c, Opcoes{})
	}
}
