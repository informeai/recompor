package mcp

// A engine própria dentro do servidor MCP: IR (internal/ir), cena e
// plano de animação (internal/cena) e o abrir_original que devolve o
// site ao navegador padrão da máquina.
//
// Modelo de interação sem mouse/clique: a conversa pede intenções
// sobre significados ("destaca o preço", "esconde comentários") e a
// ferramenta transformar responde com a cena nova + o plano de
// animação da mudança — a transformação visual explica o que a IA
// entendeu, e o usuário corrige falando, não caçando botão.

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/ir"
)

// estadoCena é o que a sessão guarda sobre a cena atual: disposição
// visual (destaque, expandidos) e a última cena calculada, que é o
// "antes" do próximo plano de animação.
type estadoCena struct {
	disposicao  cena.Disposicao
	ultima      *cena.Cena
	ultimoPlano *cena.Plano
	largura     float64
	altura      float64
}

func (s *Servidor) documentoAtual() (*ir.Documento, map[string]any) {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return nil, erro
	}
	return ir.DePagina(pagina), nil
}

// calcularCena monta a cena atual a partir da IR + disposição visual,
// lembrando a área pedida para as próximas transformações usarem a
// mesma (animação comparável exige mesma largura).
func (s *Servidor) calcularCena(doc *ir.Documento, largura, altura float64) *cena.Cena {
	if largura > 0 {
		s.cena.largura = largura
	}
	if altura > 0 {
		s.cena.altura = altura
	}
	atual := cena.Calcular(doc, s.cena.disposicao, s.cena.largura, s.cena.altura)
	s.cena.ultima = atual
	return atual
}

// ferramentaCena devolve IR + frames + SVG da cena atual: a página
// como significado estruturado e como desenho da engine, sem
// HTML/CSS/JS no meio.
func (s *Servidor) ferramentaCena(largura, altura float64, incluirSVG bool) map[string]any {
	doc, erro := s.documentoAtual()
	if erro != nil {
		return erro
	}
	atual := s.calcularCena(doc, largura, altura)
	resultado := map[string]any{
		"ir":   doc,
		"cena": atual,
	}
	if incluirSVG {
		resultado["svg"] = cena.RenderizarSVG(doc, atual, nil)
	}
	return resultadoFerramenta(resultado)
}

// transformar aplica uma intenção do chat sobre a cena e devolve o
// plano de animação antes → depois, a cena nova e o SVG animado
// (SMIL gerado pela engine a partir do plano).
//
// Intenções além das de reorganizar: "destaca o preço", "tira o
// destaque", "expande o texto", "recolhe os comentários". As demais
// ("esconde comentários", "preço primeiro", presets) reaproveitam o
// parser existente. Não entendida = erro, nunca fingimento.
func (s *Servidor) transformar(preset, instrucao string, largura float64, incluirSVG bool) map[string]any {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return erro
	}
	docAntes := ir.DePagina(pagina)
	antes := s.calcularCena(docAntes, largura, 0)

	feito, err := s.aplicarIntencao(pagina, preset, instrucao)
	if err != nil {
		// Intenção recusada não muda a cena: o "antes" continua sendo
		// a cena vigente para a próxima transformação.
		s.cena.ultima = antes
		return erroFerramenta("%v", err)
	}

	doc := ir.DePagina(pagina)
	depois := cena.Calcular(doc, s.cena.disposicao, s.cena.largura, s.cena.altura)
	plano := cena.Planejar(antes, depois)
	s.cena.ultima = depois
	s.cena.ultimoPlano = plano

	resultado := map[string]any{
		"feito":           feito,
		"plano_animacao":  plano,
		"cena":            depois,
		"blocos_visiveis": pagina.Visiveis(),
		"blocos_ocultos":  len(pagina.Blocos) - len(pagina.Visiveis()),
	}
	if incluirSVG {
		resultado["svg_animado"] = cena.RenderizarSVG(doc, depois, plano)
	}
	return resultadoFerramenta(resultado)
}

func (s *Servidor) aplicarIntencao(pagina *blocos.Pagina, preset, instrucao string) (string, error) {
	if preset != "" {
		if err := blocos.AplicarPreset(pagina, preset); err != nil {
			return "", err
		}
		return "disposição '" + strings.ToLower(preset) + "' aplicada", nil
	}
	texto := strings.ToLower(strings.TrimSpace(instrucao))
	if texto == "" {
		return "", fmt.Errorf("informe 'preset' ou 'instrucao'")
	}
	citados := blocos.TiposCitados(texto)

	switch {
	case contemAlgum(texto, "tira o destaque", "sem destaque", "remove o destaque"):
		s.cena.disposicao.DestaqueID = ""
		return "destaque removido", nil

	case contemAlgum(texto, "destaca", "destacar", "destaque", "enfatiza"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que destacar em %q", instrucao)
		}
		// Destaca o primeiro elemento visível do tipo citado; se
		// estava oculto, mostrar faz parte de destacar.
		for i := range pagina.Blocos {
			if pagina.Blocos[i].Tipo == citados[0] {
				pagina.Blocos[i].Oculto = false
				s.cena.disposicao.DestaqueID = pagina.Blocos[i].ID
				return string(citados[0]) + " em destaque", nil
			}
		}
		return "", fmt.Errorf("não há bloco do tipo %s nesta página para destacar", citados[0])

	case contemAlgum(texto, "expande", "expandir", "inteiro", "completo o", "abre o texto"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que expandir em %q", instrucao)
		}
		if s.cena.disposicao.Expandidos == nil {
			s.cena.disposicao.Expandidos = map[string]bool{}
		}
		n := 0
		for _, b := range pagina.Blocos {
			if b.Tipo == citados[0] && !b.Oculto {
				s.cena.disposicao.Expandidos[b.ID] = true
				n++
			}
		}
		if n == 0 {
			return "", fmt.Errorf("não há bloco visível do tipo %s para expandir", citados[0])
		}
		return string(citados[0]) + " expandido", nil

	case contemAlgum(texto, "recolhe", "recolher", "resume o", "encurta"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que recolher em %q", instrucao)
		}
		for _, b := range pagina.Blocos {
			if b.Tipo == citados[0] {
				delete(s.cena.disposicao.Expandidos, b.ID)
			}
		}
		return string(citados[0]) + " recolhido", nil
	}

	// O resto é o vocabulário que reorganizar já entende: presets,
	// esconder/mostrar, primeiro, só X e Y.
	return blocos.AplicarInstrucao(pagina, instrucao)
}

func contemAlgum(texto string, trechos ...string) bool {
	for _, trecho := range trechos {
		if strings.Contains(texto, trecho) {
			return true
		}
	}
	return false
}

// --- Abrir original no navegador padrão ------------------------------------

// AbrirNavegador abre uma URL no navegador padrão da máquina.
// Injetável para testes: teste nenhum abre navegador de verdade.
type AbrirNavegador func(url string) error

// comandoAbrirOriginal é o comando do sistema para abrir uma URL no
// navegador padrão: xdg-open (Linux), open (macOS), rundll32
// url.dll,FileProtocolHandler (Windows — sem shell, sem injeção).
func comandoAbrirOriginal(sistema, url string) (string, []string, error) {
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

func abrirNavegadorPadrao(url string) error {
	// Gancho de teste/smoke: RECOMPOSITOR_ABRIR_ORIGINAL aponta um
	// comando alternativo que recebe a URL como argumento. Sem a
	// variável, é o navegador padrão do sistema.
	if alternativo := os.Getenv("RECOMPOSITOR_ABRIR_ORIGINAL"); alternativo != "" {
		return exec.Command(alternativo, url).Start()
	}
	nome, args, err := comandoAbrirOriginal(runtime.GOOS, url)
	if err != nil {
		return err
	}
	return exec.Command(nome, args...).Start()
}

// abrirOriginal é o caminho de produto para "ver o site como ele é":
// fora do recompor, no navegador padrão da máquina. O recompor mostra
// a disposição da estrutura; o original continua existindo lá fora, a
// um pedido de distância. ver_original (HTML) continua para inspeção.
func (s *Servidor) abrirOriginal() map[string]any {
	pagina, erro := s.paginaAberta()
	if erro != nil {
		return erro
	}
	url := pagina.URL
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return erroFerramenta("a página aberta não tem URL http/https para abrir no navegador: %q", url)
	}
	abrir := s.AbrirOriginal
	if abrir == nil {
		abrir = abrirNavegadorPadrao
	}
	if err := abrir(url); err != nil {
		return erroFerramenta("abrir no navegador padrão: %v", err)
	}
	return resultadoFerramenta(map[string]any{
		"aberto_no_navegador_padrao": true,
		"url":                        url,
	})
}

// CenaSVG devolve o SVG da cena atual desenhado pela engine, para a
// camada visual exibir (GET /cena.svg). Com animado, inclui o plano
// da última transformação como SMIL. Respeita a permissão pausada e
// a ausência de página com erro honesto.
func (s *Servidor) CenaSVG(animado bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.Sessao.PermissaoIA {
		return "", fmt.Errorf("permissão da IA pausada pelo usuário")
	}
	if s.Sessao.Pagina == nil {
		return "", fmt.Errorf("nenhuma página aberta: use abrir_url primeiro")
	}
	doc := ir.DePagina(s.Sessao.Pagina)
	atual := s.calcularCena(doc, 0, 0)
	var plano *cena.Plano
	if animado {
		plano = s.cena.ultimoPlano
	}
	return cena.RenderizarSVG(doc, atual, plano), nil
}
