// Package cena é a engine de cena/layout do recompor: pura, sem I/O,
// sem HTML/CSS/JS. Recebe a IR (internal/ir) + a disposição do usuário
// e calcula frames — posição, tamanho, escala e opacidade de cada
// elemento visível — com regras próprias por tipo semântico.
//
// E quando a conversa pede uma transformação ("destaca o preço",
// "esconde comentários"), a engine produz o plano de animação como
// dado: transições de → para por elemento, com duração e easing
// nomeados. A animação explica visualmente o que a IA entendeu; quem
// desenha (hoje o renderizador SVG, amanhã uma janela nativa) só
// executa o plano. Nenhum clique envolvido: intenção entra, cena se
// transforma.
package cena

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/informeai/recompor/internal/ir"
)

// Disposicao é o que o usuário definiu sobre a cena além da ordem e
// dos ocultos que já vivem nos elementos: o que está em destaque, o
// que está expandido e a densidade do layout.
type Disposicao struct {
	// DestaqueID é o elemento trazido para a frente pela conversa
	// ("destaca o preço"): maior, com escala e respiro próprios.
	DestaqueID string `json:"destaque_id,omitempty"`
	// Expandidos são os elementos mostrando o conteúdo inteiro.
	Expandidos map[string]bool `json:"-"`
	// Densidade multiplica os espaçamentos: 1 é o padrão, menor é
	// mais compacto, maior é mais arejado. Zero usa o padrão.
	Densidade float64 `json:"densidade,omitempty"`
}

// Frame é onde um elemento está na cena: geometria + como desenhá-lo
// (linhas já quebradas pela engine, tamanho de fonte). O renderizador
// não decide nada de layout — só pinta o frame.
type Frame struct {
	ID        string   `json:"id"`
	Tipo      string   `json:"tipo"`
	X         float64  `json:"x"`
	Y         float64  `json:"y"`
	Largura   float64  `json:"largura"`
	Altura    float64  `json:"altura"`
	Escala    float64  `json:"escala"`
	Opacidade float64  `json:"opacidade"`
	Fonte     float64  `json:"fonte"`
	Destaque  bool     `json:"destaque,omitempty"`
	Expandido bool     `json:"expandido,omitempty"`
	Linhas    []string `json:"linhas,omitempty"`
}

// Cena é o resultado do layout: área total e um frame por elemento
// visível, na ordem da disposição.
type Cena struct {
	Largura float64 `json:"largura"`
	Altura  float64 `json:"altura"`
	Frames  []Frame `json:"frames"`
}

// PorID encontra o frame de um elemento.
func (c *Cena) PorID(id string) (Frame, bool) {
	for _, f := range c.Frames {
		if f.ID == id {
			return f, true
		}
	}
	return Frame{}, false
}

const (
	larguraPadrao = 800
	margem        = 24
	espacoBase    = 14
)

// estilo é a regra de desenho de um tipo semântico: fonte, respiro
// interno e quantas linhas de conteúdo aparecem sem expandir.
type estilo struct {
	fonte      float64
	respiro    float64 // padding vertical interno
	maxLinhas  int     // 0 = sem corte
	proporcao  float64 // foto: altura = largura / proporção
	alturaFixa float64 // ação: faixa de altura definida
}

var estilos = map[string]estilo{
	"titulo":     {fonte: 30, respiro: 10, maxLinhas: 3},
	"preco":      {fonte: 36, respiro: 12, maxLinhas: 1},
	"foto":       {fonte: 14, respiro: 8, proporcao: 16.0 / 9.0},
	"avaliacao":  {fonte: 17, respiro: 8, maxLinhas: 2},
	"texto":      {fonte: 17, respiro: 10, maxLinhas: 6},
	"acao":       {fonte: 18, respiro: 10, alturaFixa: 54, maxLinhas: 1},
	"link":       {fonte: 16, respiro: 6, maxLinhas: 2},
	"formulario": {fonte: 16, respiro: 10, maxLinhas: 4},
	"comentario": {fonte: 16, respiro: 10, maxLinhas: 4},
	"propaganda": {fonte: 14, respiro: 8, maxLinhas: 3},
}

func estiloDe(tipo string) estilo {
	if e, ok := estilos[tipo]; ok {
		return e
	}
	return estilo{fonte: 16, respiro: 8, maxLinhas: 4}
}

// Calcular faz o layout determinístico da cena: elementos visíveis
// empilhados na ordem da disposição, largura alvo respeitada, altura
// alvo como mínimo (a cena cresce com o conteúdo, nunca corta
// elemento). Mesmo documento + mesma disposição + mesma área = mesmos
// frames, sempre.
func Calcular(doc *ir.Documento, disp Disposicao, largura, altura float64) *Cena {
	if largura <= 0 {
		largura = larguraPadrao
	}
	densidade := disp.Densidade
	if densidade <= 0 {
		densidade = 1
	}
	larguraUtil := largura - 2*margem
	if larguraUtil < 120 {
		larguraUtil = 120
	}

	cena := &Cena{Largura: largura, Frames: []Frame{}}
	y := float64(margem)
	for _, e := range doc.Visiveis() {
		frame := montarFrame(e, disp, larguraUtil)
		frame.X = margem
		frame.Y = y
		cena.Frames = append(cena.Frames, frame)
		y += frame.Altura + espacoBase*densidade
	}
	conteudo := y - espacoBase*densidade + margem
	if len(cena.Frames) == 0 {
		conteudo = 2 * margem
	}
	cena.Altura = math.Max(conteudo, altura)
	return cena
}

func montarFrame(e ir.Elemento, disp Disposicao, larguraUtil float64) Frame {
	est := estiloDe(e.Tipo)
	destaque := disp.DestaqueID != "" && disp.DestaqueID == e.ID
	expandido := disp.Expandidos[e.ID]

	escala := 1.0
	if destaque {
		// Destaque é significado visual: o elemento cresce, ganha
		// fonte maior e respiro — a cena inteira se reorganiza ao
		// redor dele, e o plano de animação mostra isso acontecendo.
		escala = 1.35
	}
	fonte := est.fonte * escala
	respiro := est.respiro * escala

	frame := Frame{
		ID: e.ID, Tipo: e.Tipo, Largura: larguraUtil,
		Escala: escala, Opacidade: 1, Fonte: fonte,
		Destaque: destaque, Expandido: expandido,
	}

	if est.proporcao > 0 {
		// Foto: proporção própria, legenda embaixo. Em destaque a
		// foto usa a largura inteira; sem destaque, no máximo 70%.
		larguraFoto := larguraUtil
		if !destaque {
			larguraFoto = larguraUtil * 0.7
		}
		frame.Largura = larguraFoto
		frame.Altura = larguraFoto/est.proporcao + fonte*1.4 + 2*respiro
		frame.Linhas = quebrar(e.Conteudo, larguraFoto-2*respiro, fonte)
		return frame
	}

	// Rótulo do tipo ocupa uma linha pequena acima do conteúdo.
	alturaRotulo := 18.0
	larguraTexto := larguraUtil - 2*respiro - 8
	maxLinhas := est.maxLinhas
	if expandido {
		maxLinhas = 0
	}
	linhas := quebrar(e.Conteudo, larguraTexto, fonte)
	if maxLinhas > 0 && len(linhas) > maxLinhas {
		linhas = linhas[:maxLinhas]
		linhas[maxLinhas-1] = truncar(linhas[maxLinhas-1])
	}
	frame.Linhas = linhas

	alturaConteudo := float64(len(linhas)) * fonte * 1.35
	if est.alturaFixa > 0 {
		frame.Altura = est.alturaFixa * escala
	} else {
		frame.Altura = alturaRotulo + alturaConteudo + 2*respiro
	}
	if frame.Altura < 40 {
		frame.Altura = 40
	}
	return frame
}

// quebrar estima a quebra de linhas do texto para a largura e fonte
// dadas. É estimativa da engine (largura média de caractere), não
// medição de fonte real — determinística e suficiente para o layout;
// o renderizador nativo futuro pode medir de verdade sem mudar a IR.
func quebrar(texto string, largura, fonte float64) []string {
	texto = strings.TrimSpace(texto)
	if texto == "" {
		return nil
	}
	// Fonte monoespaçada-ish: ~0,58em por caractere em média.
	porLinha := int(largura / (fonte * 0.58))
	if porLinha < 8 {
		porLinha = 8
	}
	var linhas []string
	atual := ""
	for _, palavra := range strings.Fields(texto) {
		// Palavra maior que a linha: corta em pedaços.
		for utf8.RuneCountInString(palavra) > porLinha {
			if atual != "" {
				linhas = append(linhas, atual)
				atual = ""
			}
			runas := []rune(palavra)
			linhas = append(linhas, string(runas[:porLinha]))
			palavra = string(runas[porLinha:])
		}
		switch {
		case atual == "":
			atual = palavra
		case utf8.RuneCountInString(atual)+1+utf8.RuneCountInString(palavra) <= porLinha:
			atual += " " + palavra
		default:
			linhas = append(linhas, atual)
			atual = palavra
		}
	}
	if atual != "" {
		linhas = append(linhas, atual)
	}
	return linhas
}

func truncar(linha string) string {
	runas := []rune(strings.TrimSpace(linha))
	if len(runas) > 4 {
		runas = runas[:len(runas)-1]
	}
	return string(runas) + "…"
}

// --- Plano de animação ------------------------------------------------------

// Movimento nomeia o que acontece com um elemento entre duas cenas.
type Movimento string

const (
	Mover        Movimento = "mover"
	Crescer      Movimento = "crescer"
	Encolher     Movimento = "encolher"
	MoverCrescer Movimento = "mover_e_crescer"
	Aparecer     Movimento = "aparecer"
	Sumir        Movimento = "sumir"
)

// Transicao é a animação de um elemento: de onde para onde, em quanto
// tempo, com qual easing. É dado gerado pela engine — nenhum CSS/JS
// decide movimento.
type Transicao struct {
	ID        string    `json:"id"`
	Tipo      string    `json:"tipo"`
	Movimento Movimento `json:"movimento"`
	De        *Frame    `json:"de,omitempty"`
	Para      *Frame    `json:"para,omitempty"`
	DuracaoMS int       `json:"duracao_ms"`
	Easing    string    `json:"easing"`
}

// Plano é a animação inteira de uma transformação pedida no chat.
type Plano struct {
	DuracaoMS  int         `json:"duracao_ms"`
	Transicoes []Transicao `json:"transicoes"`
}

const (
	duracaoPadraoMS = 450
	easingPadrao    = "ease-in-out"
	epsilon         = 0.5
)

// Planejar compara a cena anterior com a nova e produz as transições:
// quem moveu, quem cresceu/encolheu (destaque, expandir), quem
// apareceu (mostrar) e quem sumiu (ocultar). Elemento parado não
// gera transição. Antes nil = cena nasce: tudo aparece.
func Planejar(antes, depois *Cena) *Plano {
	plano := &Plano{DuracaoMS: duracaoPadraoMS, Transicoes: []Transicao{}}
	anteriores := map[string]Frame{}
	if antes != nil {
		for _, f := range antes.Frames {
			anteriores[f.ID] = f
		}
	}
	novos := map[string]bool{}
	if depois != nil {
		for _, f := range depois.Frames {
			novos[f.ID] = true
			para := f
			anterior, existia := anteriores[f.ID]
			if !existia {
				plano.Transicoes = append(plano.Transicoes, Transicao{
					ID: f.ID, Tipo: f.Tipo, Movimento: Aparecer,
					Para: &para, DuracaoMS: duracaoPadraoMS, Easing: easingPadrao,
				})
				continue
			}
			de := anterior
			moveu := math.Abs(de.X-para.X) > epsilon || math.Abs(de.Y-para.Y) > epsilon
			cresceu := para.Altura-de.Altura > epsilon || para.Escala-de.Escala > 0.01
			encolheu := de.Altura-para.Altura > epsilon || de.Escala-para.Escala > 0.01
			var movimento Movimento
			switch {
			case moveu && (cresceu || encolheu):
				movimento = MoverCrescer
			case moveu:
				movimento = Mover
			case cresceu:
				movimento = Crescer
			case encolheu:
				movimento = Encolher
			default:
				continue // parado: sem transição
			}
			plano.Transicoes = append(plano.Transicoes, Transicao{
				ID: f.ID, Tipo: f.Tipo, Movimento: movimento,
				De: &de, Para: &para,
				DuracaoMS: duracaoPadraoMS, Easing: easingPadrao,
			})
		}
	}
	if antes != nil {
		for _, f := range antes.Frames {
			if !novos[f.ID] {
				de := f
				plano.Transicoes = append(plano.Transicoes, Transicao{
					ID: f.ID, Tipo: f.Tipo, Movimento: Sumir,
					De: &de, DuracaoMS: duracaoPadraoMS, Easing: easingPadrao,
				})
			}
		}
	}
	if len(plano.Transicoes) == 0 {
		plano.DuracaoMS = 0
	}
	return plano
}
