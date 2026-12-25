//go:build gio

package janela

// Janela nativa com Gio: immediate mode, desenho próprio, nenhuma
// webview — a cena que aparece é a imagem rasterizada pela engine
// (internal/desenho), e a animação é o plano de internal/cena
// amostrado pelo relógio da janela via desenho.Interpolar. O único
// controle é o campo de conversa embaixo: a pessoa diz a intenção,
// a cena se transforma. Esc fecha (acessibilidade), rolagem move a
// cena quando ela é mais alta que a janela.

import (
	"image"
	"image/color"
	"time"

	gioapp "gioui.org/app"
	"gioui.org/f32"
	"gioui.org/font/gofont"
	"gioui.org/gesture"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/informeai/recompor/desktop/internal/app"
	"github.com/informeai/recompor/internal/cena"
	"github.com/informeai/recompor/internal/desenho"
	"github.com/informeai/recompor/internal/ir"
)

type animacao struct {
	doc    *ir.Documento
	antes  *cena.Cena
	depois *cena.Cena
	plano  *cena.Plano
	inicio time.Time
}

type estadoJanela struct {
	sessao   *app.Sessao
	tema     *material.Theme
	editor   widget.Editor
	status   string
	imagem   *image.RGBA
	anim     *animacao
	rolar    float32 // deslocamento vertical da cena, em px
	scroller gesture.Scroll
}

func abrir(sessao *app.Sessao) error {
	estado := &estadoJanela{sessao: sessao, tema: material.NewTheme()}
	estado.tema.Shaper = text.NewShaper(text.WithCollection(gofont.Collection()))
	estado.editor.SingleLine = true
	estado.editor.Submit = true
	if quadro, err := sessao.Quadro(); err == nil {
		estado.imagem = quadro
		estado.status = "diga o que fazer: “destaca o preço”, “esconde comentários”, “abrir original”…"
		if sessao.Aviso != "" {
			estado.status = "aviso: " + sessao.Aviso
		}
	} else {
		estado.status = err.Error()
	}

	erro := make(chan error, 1)
	go func() {
		var janela gioapp.Window
		janela.Option(
			gioapp.Title("recompor"),
			gioapp.Size(unit.Dp(840), unit.Dp(900)),
			gioapp.MinSize(unit.Dp(420), unit.Dp(480)),
		)
		erro <- estado.laco(&janela)
	}()
	gioapp.Main()
	return <-erro
}

func (e *estadoJanela) laco(janela *gioapp.Window) error {
	var ops op.Ops
	for {
		switch evento := janela.Event().(type) {
		case gioapp.DestroyEvent:
			return evento.Err
		case gioapp.FrameEvent:
			gtx := gioapp.NewContext(&ops, evento)
			e.quadro(gtx, janela)
			evento.Frame(gtx.Ops)
		}
	}
}

func (e *estadoJanela) quadro(gtx layout.Context, janela *gioapp.Window) {
	// Esc fecha o modal (acessibilidade; o modelo é a conversa).
	for {
		ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
		if !ok {
			break
		}
		if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
			janela.Perform(system.ActionClose)
		}
	}
	// Enter no campo de conversa envia a instrução.
	for {
		ev, ok := e.editor.Update(gtx)
		if !ok {
			break
		}
		if _, ok := ev.(widget.SubmitEvent); ok {
			e.instruir(e.editor.Text())
			e.editor.SetText("")
		}
	}
	// Animação em curso: amostra o plano pelo relógio.
	if e.anim != nil {
		duracao := time.Duration(e.anim.plano.DuracaoMS) * time.Millisecond
		if duracao <= 0 {
			duracao = 450 * time.Millisecond
		}
		t := float64(time.Since(e.anim.inicio)) / float64(duracao)
		if t >= 1 {
			e.imagem = desenho.Renderizar(e.anim.doc, e.anim.depois, desenho.Opcoes{})
			e.anim = nil
		} else {
			e.imagem = desenho.Renderizar(e.anim.doc,
				desenho.Interpolar(e.anim.antes, e.anim.depois, e.anim.plano, t),
				desenho.Opcoes{})
			gtx.Execute(op.InvalidateCmd{})
		}
	}

	// Fundo da janela na cor da engine.
	paint.Fill(gtx.Ops, color.NRGBA{0x0d, 0x11, 0x17, 0xff})

	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return e.desenharCena(gtx)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Inset{Top: unit.Dp(6), Bottom: unit.Dp(2), Left: unit.Dp(14), Right: unit.Dp(14)}.
				Layout(gtx, material.Body2(e.tema, e.status).Layout)
		}),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			editor := material.Editor(e.tema, &e.editor, "conversa: destaca o preço · esconde comentários · abrir original")
			editor.Color = color.NRGBA{0xe6, 0xed, 0xf3, 0xff}
			editor.HintColor = color.NRGBA{0x8b, 0x94, 0x9e, 0xff}
			return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(12), Left: unit.Dp(14), Right: unit.Dp(14)}.
				Layout(gtx, editor.Layout)
		}),
	)
}

// desenharCena apresenta a imagem da engine ajustada à largura da
// área, com rolagem vertical quando a cena é mais alta que a janela.
func (e *estadoJanela) desenharCena(gtx layout.Context) layout.Dimensions {
	area := gtx.Constraints.Max
	if e.imagem == nil {
		return layout.Dimensions{Size: area}
	}
	// Rolagem pela roda do mouse / gesto (acessibilidade de leitura;
	// a interação com o conteúdo continua sendo a conversa).
	defer clip.Rect{Max: area}.Push(gtx.Ops).Pop()
	e.rolar += float32(e.scroller.Update(gtx.Metric, gtx.Source, gtx.Now,
		gesture.Vertical, pointer.ScrollRange{},
		pointer.ScrollRange{Min: -2000, Max: 2000}))

	b := e.imagem.Bounds()
	escala := float32(area.X) / float32(b.Dx())
	alturaDesenhada := float32(b.Dy()) * escala
	maxRolar := alturaDesenhada - float32(area.Y)
	if maxRolar < 0 {
		maxRolar = 0
	}
	if e.rolar > maxRolar {
		e.rolar = maxRolar
	}
	if e.rolar < 0 {
		e.rolar = 0
	}

	defer op.Offset(image.Pt(0, -int(e.rolar))).Push(gtx.Ops).Pop()
	defer op.Affine(f32.Affine2D{}.Scale(f32.Pt(0, 0), f32.Pt(escala, escala))).Push(gtx.Ops).Pop()
	opImagem := paint.NewImageOp(e.imagem)
	opImagem.Filter = paint.FilterLinear
	opImagem.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return layout.Dimensions{Size: area}
}

func (e *estadoJanela) instruir(instrucao string) {
	if instrucao == "" {
		return
	}
	resultado, err := e.sessao.Instruir(instrucao)
	if err != nil {
		e.status = "não entendi: " + err.Error()
		return
	}
	e.status = resultado.Feito
	doc, err := e.sessao.Documento()
	if err != nil {
		e.status = err.Error()
		return
	}
	if len(resultado.Plano.Transicoes) == 0 {
		if quadro, err := e.sessao.Quadro(); err == nil {
			e.imagem = quadro
		}
		return
	}
	e.anim = &animacao{
		doc: doc, antes: resultado.Antes, depois: resultado.Depois,
		plano: resultado.Plano, inicio: time.Now(),
	}
}
