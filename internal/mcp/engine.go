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
	"strings"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/intencao"
	"github.com/informeai/recompor/internal/ir"
	"github.com/informeai/recompor/internal/original"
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

// aplicarIntencao delega ao vocabulário compartilhado
// (internal/intencao): o mesmo que o app desktop usa.
func (s *Servidor) aplicarIntencao(pagina *blocos.Pagina, preset, instrucao string) (string, error) {
	return intencao.Aplicar(pagina, &s.cena.disposicao, preset, instrucao)
}

// --- Abrir original no navegador padrão ------------------------------------

// AbrirNavegador abre uma URL no navegador padrão da máquina.
// Injetável para testes: teste nenhum abre navegador de verdade.
type AbrirNavegador func(url string) error

// comandoAbrirOriginal delega a internal/original (compartilhado com
// o app desktop); o nome fica para os testes do servidor.
func comandoAbrirOriginal(sistema, url string) (string, []string, error) {
	return original.Comando(sistema, url)
}

func abrirNavegadorPadrao(url string) error {
	return original.Abrir(url)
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
