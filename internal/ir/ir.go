// Package ir é a representação intermediária do recompor: o formato
// próprio em que uma página desmontada passa a existir dentro do
// produto, depois que o HTML do site foi lido e antes de qualquer
// desenho acontecer.
//
// A ideia central da engine própria: o site fornece conteúdo, não
// interface. Um preço aqui não é um retângulo com texto — é um elemento
// tipado, com contexto (valor, moeda) e ações possíveis como verbos
// (comparar, destacar, vigiar). É isso que permite o modelo sem
// mouse/clique: a conversa pede intenções sobre significados, e a
// engine de cena (internal/cena) desenha e anima a transformação.
//
// Nada é inventado: o contexto só carrega o que foi extraído da
// página. Preço sem valor parseável não ganha valor; avaliação sem
// nota não ganha nota.
package ir

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/informeai/recompor/internal/blocos"
)

// Versao identifica o formato da IR. Quem consome (chat, cena,
// renderizadores futuros) sabe exatamente o que está lendo.
const Versao = "recompor/ir@1"

// Documento é uma página na IR: metadados + elementos tipados.
type Documento struct {
	Versao     string     `json:"versao"`
	URL        string     `json:"url"`
	Titulo     string     `json:"titulo,omitempty"`
	TipoPagina string     `json:"tipo_pagina"`
	OrigemHTML string     `json:"origem_html,omitempty"`
	Elementos  []Elemento `json:"elementos"`
}

// Elemento é uma unidade de significado da página: tipo semântico,
// conteúdo, contexto (o que ele significa) e ações possíveis (verbos).
// Oculto preserva propaganda e o que o usuário escondeu — marcados,
// nunca apagados em segredo.
type Elemento struct {
	ID       string   `json:"id"`
	Tipo     string   `json:"tipo"`
	Rotulo   string   `json:"rotulo"`
	Conteudo string   `json:"conteudo"`
	URL      string   `json:"url,omitempty"`
	Oculto   bool     `json:"oculto"`
	Ordem    int      `json:"ordem"`
	Contexto Contexto `json:"contexto"`
	Acoes    []Acao   `json:"acoes"`
}

// Contexto é o significado estruturado do elemento, só com o que a
// página realmente deu. Campos ausentes significam "não extraído",
// nunca zero inventado.
type Contexto struct {
	// Preço: valor numérico e moeda, quando o texto permite parsear.
	Valor *float64 `json:"valor,omitempty"`
	Moeda string   `json:"moeda,omitempty"`
	// Avaliação: nota (0–5) e contagem de avaliações, quando houver.
	Nota       *float64 `json:"nota,omitempty"`
	Avaliacoes *int     `json:"avaliacoes,omitempty"`
	// Formulário: campos que ele pede (nome e tipo), sem valores.
	Campos []Campo `json:"campos,omitempty"`
	// Ação/link/foto: para onde aponta.
	Destino string `json:"destino,omitempty"`
}

// Campo é um campo de formulário: o que ele pede, não o que contém.
type Campo struct {
	Nome string `json:"nome"`
	Tipo string `json:"tipo"`
}

// Acao é um verbo que a conversa pode pedir sobre o elemento. Sem
// mouse e sem clique: o usuário diz a intenção, a engine transforma a
// cena. Executar/preencher continuam exigindo o usuário no comando —
// o verbo existe na IR, a execução é outra camada, com permissão.
type Acao struct {
	Verbo     string `json:"verbo"`
	Descricao string `json:"descricao"`
}

// DePagina converte a página desmontada (blocos) para a IR,
// preservando ordem e ocultos (propaganda incluída, marcada).
func DePagina(p *blocos.Pagina) *Documento {
	doc := &Documento{
		Versao:     Versao,
		URL:        p.URL,
		Titulo:     p.Titulo,
		TipoPagina: string(p.TipoPagina),
		OrigemHTML: p.OrigemHTML,
		Elementos:  make([]Elemento, 0, len(p.Blocos)),
	}
	for _, b := range p.Blocos {
		doc.Elementos = append(doc.Elementos, deBloco(b))
	}
	return doc
}

func deBloco(b blocos.Bloco) Elemento {
	e := Elemento{
		ID:       b.ID,
		Tipo:     string(b.Tipo),
		Rotulo:   b.Rotulo,
		Conteudo: b.Conteudo,
		URL:      b.URL,
		Oculto:   b.Oculto,
		Ordem:    b.Ordem,
	}
	e.Contexto = extrairContexto(b)
	e.Acoes = acoesDe(b)
	return e
}

var (
	// R$ 1.234,56 | R$ 349,90 | R$ 10.000
	reValorPreco = regexp.MustCompile(`R\$\s?(\d{1,3}(?:\.\d{3})*(?:,\d{2})?|\d+(?:,\d{2})?)`)
	// 4,8 de 5 | 4.8/5
	reNota = regexp.MustCompile(`([0-5])[.,](\d)\s*(?:/|de)\s*5`)
	// 1.240 avaliações | 320 reviews
	reContagem = regexp.MustCompile(`(?i)(\d{1,3}(?:\.\d{3})*|\d+)\s*(?:avaliaç|avaliac|reviews?)`)
)

func extrairContexto(b blocos.Bloco) Contexto {
	var c Contexto
	switch b.Tipo {
	case blocos.TipoPreco:
		if m := reValorPreco.FindStringSubmatch(b.Conteudo); m != nil {
			if valor, ok := parseValorBR(m[1]); ok {
				c.Valor = &valor
				c.Moeda = "BRL"
			}
		}
	case blocos.TipoAvaliacao:
		if m := reNota.FindStringSubmatch(b.Conteudo); m != nil {
			nota, err := strconv.ParseFloat(m[1]+"."+m[2], 64)
			if err == nil {
				c.Nota = &nota
			}
		} else if estrelas := strings.Count(b.Conteudo, "★"); estrelas > 0 {
			// Estrelas cheias são a nota que a página mostrou.
			nota := float64(estrelas)
			c.Nota = &nota
		}
		if m := reContagem.FindStringSubmatch(b.Conteudo); m != nil {
			if n, err := strconv.Atoi(strings.ReplaceAll(m[1], ".", "")); err == nil {
				c.Avaliacoes = &n
			}
		}
	case blocos.TipoFormulario:
		c.Campos = parseCampos(b.Conteudo)
		c.Destino = b.URL
	case blocos.TipoAcao, blocos.TipoLink, blocos.TipoFoto:
		c.Destino = b.URL
	}
	return c
}

// parseValorBR converte "1.234,56" em 1234.56 sem inventar centavos:
// "10.000" vira 10000, "349,90" vira 349.90.
func parseValorBR(texto string) (float64, bool) {
	normalizado := strings.ReplaceAll(texto, ".", "")
	normalizado = strings.Replace(normalizado, ",", ".", 1)
	valor, err := strconv.ParseFloat(normalizado, 64)
	return valor, err == nil
}

// parseCampos lê a descrição que o extrator gerou ("campos: nome
// (text), e-mail (email)") de volta para estrutura. Formulário sem
// campos visíveis devolve nil — nada inventado.
func parseCampos(conteudo string) []Campo {
	const prefixo = "campos: "
	if !strings.HasPrefix(conteudo, prefixo) {
		return nil
	}
	var campos []Campo
	for _, parte := range strings.Split(strings.TrimPrefix(conteudo, prefixo), ", ") {
		parte = strings.TrimSpace(parte)
		if parte == "" {
			continue
		}
		nome, tipo := parte, ""
		if abre := strings.LastIndex(parte, " ("); abre >= 0 && strings.HasSuffix(parte, ")") {
			nome = strings.TrimSpace(parte[:abre])
			tipo = strings.TrimSuffix(parte[abre+2:], ")")
		}
		campos = append(campos, Campo{Nome: nome, Tipo: tipo})
	}
	return campos
}

// acoesDe lista os verbos que fazem sentido para o tipo do elemento.
// Todo elemento pode ser destacado/ocultado/expandido pela conversa;
// os verbos específicos vêm do significado (preço compara e vigia,
// ação executa, formulário preenche).
func acoesDe(b blocos.Bloco) []Acao {
	acoes := []Acao{
		{Verbo: "destacar", Descricao: "trazer para a frente e ampliar na cena"},
		{Verbo: "ocultar", Descricao: "esconder da cena (continua registrado)"},
		{Verbo: "expandir", Descricao: "mostrar o conteúdo inteiro, sem corte"},
	}
	switch b.Tipo {
	case blocos.TipoPreco:
		acoes = append(acoes,
			Acao{Verbo: "comparar", Descricao: "comparar com o preço de outra página"},
			Acao{Verbo: "vigiar", Descricao: "avisar se o preço mudar"},
		)
	case blocos.TipoAcao:
		acoes = append(acoes, Acao{Verbo: "executar",
			Descricao: "executar “" + b.Conteudo + "”, com o usuário no comando"})
	case blocos.TipoFormulario:
		acoes = append(acoes, Acao{Verbo: "preencher",
			Descricao: "preencher os campos pela conversa, o usuário confirma"})
	case blocos.TipoLink:
		acoes = append(acoes, Acao{Verbo: "abrir",
			Descricao: "abrir o destino no visualizador"})
	case blocos.TipoFoto:
		acoes = append(acoes, Acao{Verbo: "ampliar",
			Descricao: "ampliar a foto na cena"})
	case blocos.TipoAvaliacao:
		acoes = append(acoes, Acao{Verbo: "resumir",
			Descricao: "resumir o que as avaliações dizem"})
	}
	return acoes
}

// Visiveis devolve os elementos não ocultos, na ordem da disposição.
func (d *Documento) Visiveis() []Elemento {
	var out []Elemento
	for _, e := range d.Elementos {
		if !e.Oculto {
			out = append(out, e)
		}
	}
	return out
}

// PorID encontra um elemento pelo id estável.
func (d *Documento) PorID(id string) (Elemento, bool) {
	for _, e := range d.Elementos {
		if e.ID == id {
			return e, true
		}
	}
	return Elemento{}, false
}
