// Package estado guarda a sessão do recompositor: a página aberta, a
// permissão da IA e as disposições que o usuário salvou por tipo de página.
//
// As disposições são persistidas em um arquivo JSON local, na máquina do
// usuário. Nada sai do computador dele: essa é uma decisão de confiança
// do produto, não um detalhe de implementação.
package estado

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/informeai/recompor/internal/blocos"
)

// Disposicao é a preferência salva pelo usuário para um tipo de página.
type Disposicao struct {
	Preset  string        `json:"preset,omitempty"`
	Ordem   []blocos.Tipo `json:"ordem,omitempty"`
	Ocultos []blocos.Tipo `json:"ocultos,omitempty"`
}

// Sessao é o estado vivo de uma conversa: uma página aberta por vez.
type Sessao struct {
	mu          sync.Mutex
	Pagina      *blocos.Pagina
	PermissaoIA bool
	disposicoes map[blocos.TipoPagina]Disposicao
	arquivo     string
}

// Novo cria uma sessão e carrega as disposições salvas, se existirem.
// arquivo vazio usa o caminho padrão na pasta de configuração do usuário.
func Novo(arquivo string) (*Sessao, error) {
	if arquivo == "" {
		arquivo = CaminhoPadrao()
	}
	s := &Sessao{
		PermissaoIA: true,
		disposicoes: map[blocos.TipoPagina]Disposicao{},
		arquivo:     arquivo,
	}
	dados, err := os.ReadFile(arquivo)
	if err != nil {
		if os.IsNotExist(err) {
			return s, nil
		}
		return nil, fmt.Errorf("ler disposições salvas: %w", err)
	}
	if err := json.Unmarshal(dados, &s.disposicoes); err != nil {
		return nil, fmt.Errorf("disposições salvas ilegíveis em %s: %w", arquivo, err)
	}
	return s, nil
}

// CaminhoPadrao é onde as disposições ficam por padrão.
func CaminhoPadrao() string {
	if env := os.Getenv("RECOMPOSITOR_DISPOSICOES"); env != "" {
		return env
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "recompositor-disposicoes.json"
	}
	return filepath.Join(dir, "recompor", "disposicoes.json")
}

// Abrir registra a página aberta e já aplica a disposição salva para o
// tipo dela, se o usuário tiver uma. Devolve o nome do que foi aplicado.
func (s *Sessao) Abrir(p *blocos.Pagina) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Pagina = p
	d, ok := s.disposicoes[p.TipoPagina]
	if !ok {
		return ""
	}
	if d.Preset != "" {
		if err := blocos.AplicarPreset(p, d.Preset); err == nil {
			return "disposição salva aplicada: preset '" + d.Preset +
				"' para páginas do tipo " + string(p.TipoPagina)
		}
		return ""
	}
	blocos.AplicarDisposicao(p, d.Ordem, d.Ocultos)
	return "disposição salva aplicada para páginas do tipo " + string(p.TipoPagina)
}

// SalvarDisposicao grava a preferência do usuário para um tipo de página
// e persiste no arquivo local.
func (s *Sessao) SalvarDisposicao(tipo blocos.TipoPagina, d Disposicao) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.disposicoes[tipo] = d
	return s.persistir()
}

func (s *Sessao) persistir() error {
	dados, err := json.MarshalIndent(s.disposicoes, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.arquivo), 0o755); err != nil {
		return fmt.Errorf("criar pasta das disposições: %w", err)
	}
	// Escrita atômica simples: grava em temporário e renomeia.
	tmp := s.arquivo + ".tmp"
	if err := os.WriteFile(tmp, dados, 0o644); err != nil {
		return fmt.Errorf("gravar disposições: %w", err)
	}
	if err := os.Rename(tmp, s.arquivo); err != nil {
		return fmt.Errorf("gravar disposições: %w", err)
	}
	return nil
}

// Disposicoes devolve uma cópia das disposições salvas.
func (s *Sessao) Disposicoes() map[blocos.TipoPagina]Disposicao {
	s.mu.Lock()
	defer s.mu.Unlock()
	copia := make(map[blocos.TipoPagina]Disposicao, len(s.disposicoes))
	for k, v := range s.disposicoes {
		copia[k] = v
	}
	return copia
}

// Arquivo devolve o caminho onde as disposições são persistidas.
func (s *Sessao) Arquivo() string { return s.arquivo }
