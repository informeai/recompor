// Package app é o fluxo do app desktop do recompor, independente da
// janela: abrir URL/exemplo → desmontar em blocos → IR → cena →
// instrução da conversa → plano de animação → quadros desenhados pela
// engine (internal/desenho). A janela (internal/janela) só apresenta
// a imagem e captura o campo de conversa; o modo --demo roda o mesmo
// fluxo sem janela e grava PNG/GIF.
//
// Modelo de interação: conversa é o controle. Não há botões como
// modelo — o usuário diz a intenção ("destaca o preço", "esconde
// comentários", "abrir original") e a cena se transforma animada.
// Teclas de fechar/alternar existem como acessibilidade, não como
// caminho principal.
package app

import (
	"fmt"
	"image"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/desenho"
	"github.com/informeai/recompor/internal/intencao"
	"github.com/informeai/recompor/internal/ir"
	"github.com/informeai/recompor/internal/original"
	"github.com/informeai/recompor/internal/render"
)

// LarguraPadrao da cena do modal, em px lógicos.
const LarguraPadrao = 800

// Sessao é o estado do app: página aberta, disposição visual e a
// última cena (o "antes" da próxima animação).
type Sessao struct {
	pagina     *blocos.Pagina
	disposicao cena.Disposicao
	ultima     *cena.Cena
	largura    float64

	// Aviso honesto da abertura (ex.: página JS sem navegador
	// headless disponível veio do HTML estático).
	Aviso string

	// AbrirOriginal abre a URL no navegador padrão. Injetável para
	// testes; nil usa internal/original.
	AbrirOriginal func(url string) error
	// Buscar busca o HTML de uma URL. Injetável para testes.
	Buscar func(url string) (html, urlFinal string, err error)
	// NavegadorJS renderiza páginas que dependem de JavaScript.
	// Nil tenta descobrir um navegador headless local.
	NavegadorJS *render.Navegador
}

func NovaSessao() *Sessao {
	return &Sessao{largura: LarguraPadrao}
}

// AbrirHTML desmonta um HTML já em mãos (exemplo embutido, teste).
func (s *Sessao) AbrirHTML(htmlFonte, url string) {
	s.pagina = blocos.Extrair(htmlFonte, url)
	s.pagina.OrigemHTML = "estatico"
	s.disposicao = cena.Disposicao{}
	s.ultima = nil
	s.Aviso = ""
}

// AbrirURL busca a página, desmonta em blocos e, se ela depender de
// JavaScript, tenta o navegador headless local — sem navegador, o
// resultado estático vem com aviso honesto, nunca fingindo renderizar.
func (s *Sessao) AbrirURL(url string) error {
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		return fmt.Errorf("só abro URL http/https: %q", url)
	}
	buscar := s.Buscar
	if buscar == nil {
		buscar = buscarHTTP
	}
	htmlFonte, urlFinal, err := buscar(url)
	if err != nil {
		return err
	}
	pagina := blocos.Extrair(htmlFonte, urlFinal)
	pagina.OrigemHTML = "estatico"
	s.Aviso = ""
	if precisa, motivo := render.PrecisaJS(htmlFonte, pagina); precisa {
		navegador := s.NavegadorJS
		if navegador == nil {
			if caminho, err := render.Descobrir(""); err == nil {
				navegador = render.Novo(caminho)
			}
		}
		if navegador != nil && navegador.Disponivel() {
			if dom, err := navegador.Renderizar(urlFinal); err == nil {
				pagina = blocos.Extrair(dom, urlFinal)
				pagina.OrigemHTML = "renderizado_js"
			} else {
				s.Aviso = "a página depende de JavaScript (" + motivo + ") e a renderização local falhou: " + err.Error()
			}
		} else {
			s.Aviso = "a página depende de JavaScript (" + motivo + ") e não há navegador headless local; mostrando o HTML estático"
		}
	}
	s.pagina = pagina
	s.disposicao = cena.Disposicao{}
	s.ultima = nil
	return nil
}

func buscarHTTP(url string) (string, string, error) {
	cliente := &http.Client{Timeout: 20 * time.Second}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("User-Agent", "recompor-app/0.5.0 (+https://github.com/informeai/recompor)")
	resp, err := cliente.Do(req)
	if err != nil {
		return "", "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", "", fmt.Errorf("buscar %s: HTTP %d", url, resp.StatusCode)
	}
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", "", err
	}
	return string(corpo), resp.Request.URL.String(), nil
}

// Documento devolve a IR da página aberta.
func (s *Sessao) Documento() (*ir.Documento, error) {
	if s.pagina == nil {
		return nil, fmt.Errorf("nenhuma página aberta")
	}
	return ir.DePagina(s.pagina), nil
}

// CenaAtual calcula (e lembra) a cena vigente.
func (s *Sessao) CenaAtual() (*ir.Documento, *cena.Cena, error) {
	doc, err := s.Documento()
	if err != nil {
		return nil, nil, err
	}
	atual := cena.Calcular(doc, s.disposicao, s.largura, 0)
	s.ultima = atual
	return doc, atual, nil
}

// Resultado de uma instrução da conversa: o que foi feito, o plano de
// animação antes → depois e as duas cenas para a janela animar.
type Resultado struct {
	Feito  string
	Antes  *cena.Cena
	Depois *cena.Cena
	Plano  *cena.Plano
}

// Instruir aplica uma intenção dita na conversa. "abrir original"
// (e variações) devolve o site ao navegador padrão, fora do app;
// o resto é o vocabulário compartilhado de internal/intencao.
func (s *Sessao) Instruir(instrucao string) (*Resultado, error) {
	if s.pagina == nil {
		return nil, fmt.Errorf("nenhuma página aberta")
	}
	texto := strings.ToLower(strings.TrimSpace(instrucao))
	if texto == "abrir original" || texto == "abre o original" || texto == "ver original" {
		abrir := s.AbrirOriginal
		if abrir == nil {
			abrir = original.Abrir
		}
		if err := abrir(s.pagina.URL); err != nil {
			return nil, err
		}
		_, atual, err := s.CenaAtual()
		if err != nil {
			return nil, err
		}
		return &Resultado{
			Feito:  "original aberto no navegador padrão",
			Antes:  atual,
			Depois: atual,
			Plano:  &cena.Plano{},
		}, nil
	}

	docAntes, antes, err := s.CenaAtual()
	_ = docAntes
	if err != nil {
		return nil, err
	}
	feito, err := intencao.Aplicar(s.pagina, &s.disposicao, "", instrucao)
	if err != nil {
		s.ultima = antes
		return nil, err
	}
	doc, err := s.Documento()
	if err != nil {
		return nil, err
	}
	depois := cena.Calcular(doc, s.disposicao, s.largura, 0)
	plano := cena.Planejar(antes, depois)
	s.ultima = depois
	return &Resultado{Feito: feito, Antes: antes, Depois: depois, Plano: plano}, nil
}

// Quadro desenha a cena vigente (parada) como imagem da engine.
func (s *Sessao) Quadro() (*image.RGBA, error) {
	doc, atual, err := s.CenaAtual()
	if err != nil {
		return nil, err
	}
	return desenho.Renderizar(doc, atual, desenho.Opcoes{}), nil
}

// QuadrosAnimacao rasteriza a transformação de um Resultado em n
// quadros — o que a janela apresenta em sequência e o demo grava
// como GIF.
func (s *Sessao) QuadrosAnimacao(r *Resultado, n int) ([]*image.RGBA, error) {
	doc, err := s.Documento()
	if err != nil {
		return nil, err
	}
	return desenho.Quadros(doc, r.Antes, r.Depois, r.Plano, n, desenho.Opcoes{}), nil
}
