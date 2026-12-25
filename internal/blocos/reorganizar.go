package blocos

import (
	"fmt"
	"sort"
	"strings"
)

// Preset é uma disposição pronta: quais tipos aparecem e em que ordem.
type Preset struct {
	Nome    string
	Ordem   []Tipo // tipos visíveis, na ordem de exibição
	Ocultos []Tipo // tipos escondidos neste preset
}

// Presets são as disposições prontas do MVP. Propaganda só aparece no
// preset "completo" — e mesmo assim rotulada como propaganda.
var Presets = map[string]Preset{
	"essencial": {
		Nome:    "essencial",
		Ordem:   []Tipo{TipoTitulo, TipoPreco, TipoFoto, TipoAvaliacao, TipoAcao, TipoTexto},
		Ocultos: []Tipo{TipoLink, TipoFormulario, TipoComentario, TipoPropaganda},
	},
	"compra": {
		Nome:    "compra",
		Ordem:   []Tipo{TipoPreco, TipoFoto, TipoTitulo, TipoAvaliacao, TipoAcao, TipoTexto, TipoFormulario},
		Ocultos: []Tipo{TipoLink, TipoComentario, TipoPropaganda},
	},
	"leitura": {
		Nome:    "leitura",
		Ordem:   []Tipo{TipoTitulo, TipoFoto, TipoTexto, TipoAvaliacao, TipoLink},
		Ocultos: []Tipo{TipoPreco, TipoAcao, TipoFormulario, TipoComentario, TipoPropaganda},
	},
	"completo": {
		Nome: "completo",
		Ordem: []Tipo{TipoTitulo, TipoPreco, TipoFoto, TipoAvaliacao, TipoTexto,
			TipoAcao, TipoFormulario, TipoLink, TipoComentario, TipoPropaganda},
		Ocultos: nil,
	},
}

// NomesPresets devolve os nomes dos presets em ordem estável.
func NomesPresets() []string {
	return []string{"essencial", "compra", "leitura", "completo"}
}

// AplicarPreset reorganiza os blocos da página conforme o preset:
// define Oculto e Ordem de cada bloco. Dentro do mesmo tipo, a ordem
// original da página é preservada.
func AplicarPreset(p *Pagina, nome string) error {
	preset, ok := Presets[strings.ToLower(strings.TrimSpace(nome))]
	if !ok {
		return fmt.Errorf("preset desconhecido: %q (válidos: %s)",
			nome, strings.Join(NomesPresets(), ", "))
	}
	prioridade := map[Tipo]int{}
	for i, t := range preset.Ordem {
		prioridade[t] = i
	}
	oculto := map[Tipo]bool{}
	for _, t := range preset.Ocultos {
		oculto[t] = true
	}
	for i := range p.Blocos {
		p.Blocos[i].Oculto = oculto[p.Blocos[i].Tipo]
	}
	ordenar(p, prioridade)
	return nil
}

// AplicarDisposicao aplica uma disposição salva pelo usuário: ordem de
// tipos e tipos ocultos definidos por ele para aquele tipo de página.
func AplicarDisposicao(p *Pagina, ordem []Tipo, ocultos []Tipo) {
	prioridade := map[Tipo]int{}
	for i, t := range ordem {
		prioridade[t] = i
	}
	// Tipos não citados vão para o fim, na ordem canônica.
	for _, t := range TiposValidos {
		if _, ok := prioridade[t]; !ok {
			prioridade[t] = len(prioridade)
		}
	}
	oculto := map[Tipo]bool{}
	for _, t := range ocultos {
		oculto[t] = true
	}
	for i := range p.Blocos {
		p.Blocos[i].Oculto = oculto[p.Blocos[i].Tipo]
	}
	ordenar(p, prioridade)
}

func ordenar(p *Pagina, prioridade map[Tipo]int) {
	original := make([]Bloco, len(p.Blocos))
	copy(original, p.Blocos)
	sort.SliceStable(original, func(i, j int) bool {
		pi, pj := prioridade[original[i].Tipo], prioridade[original[j].Tipo]
		if pi != pj {
			return pi < pj
		}
		return original[i].Ordem < original[j].Ordem
	})
	for i := range original {
		original[i].Ordem = i
	}
	p.Blocos = original
}

// sinonimos traduz as palavras que o usuário usa em pt-BR para tipos.
var sinonimos = map[string]Tipo{
	"titulo": TipoTitulo, "título": TipoTitulo,
	"preco": TipoPreco, "preço": TipoPreco, "salario": TipoPreco,
	"salário": TipoPreco, "valor": TipoPreco,
	"foto": TipoFoto, "fotos": TipoFoto, "imagem": TipoFoto,
	"imagens":   TipoFoto,
	"avaliacao": TipoAvaliacao, "avaliação": TipoAvaliacao,
	"avaliacoes": TipoAvaliacao, "avaliações": TipoAvaliacao,
	"nota": TipoAvaliacao, "estrelas": TipoAvaliacao,
	"texto": TipoTexto, "textos": TipoTexto, "descricao": TipoTexto,
	"descrição": TipoTexto,
	"acao":      TipoAcao, "ação": TipoAcao, "acoes": TipoAcao,
	"ações": TipoAcao, "botao": TipoAcao, "botão": TipoAcao,
	"botoes": TipoAcao, "botões": TipoAcao,
	"link": TipoLink, "links": TipoLink,
	"formulario": TipoFormulario, "formulário": TipoFormulario,
	"campos":     TipoFormulario,
	"comentario": TipoComentario, "comentário": TipoComentario,
	"comentarios": TipoComentario, "comentários": TipoComentario,
	"propaganda": TipoPropaganda, "anuncio": TipoPropaganda,
	"anúncio": TipoPropaganda, "anuncios": TipoPropaganda,
	"anúncios": TipoPropaganda, "publicidade": TipoPropaganda,
}

// AplicarInstrucao interpreta instruções simples em pt-BR e reorganiza a
// página. Exemplos entendidos:
//
//	"só o essencial"        -> preset essencial
//	"modo compra/leitura"   -> preset correspondente
//	"esconde comentários"   -> oculta o tipo citado
//	"mostra avaliações"     -> exibe o tipo citado
//	"preço primeiro"        -> move o tipo citado para o topo
//	"só preço e foto"       -> mostra apenas os tipos citados
//
// Devolve uma descrição do que foi feito, para a IA confirmar ao usuário.
// Instrução não entendida é erro — nunca fingimos que fizemos algo.
func AplicarInstrucao(p *Pagina, instrucao string) (string, error) {
	texto := strings.ToLower(strings.TrimSpace(instrucao))
	if texto == "" {
		return "", fmt.Errorf("instrução vazia")
	}

	for _, nome := range NomesPresets() {
		if strings.Contains(texto, nome) {
			if err := AplicarPreset(p, nome); err != nil {
				return "", err
			}
			return "disposição '" + nome + "' aplicada", nil
		}
	}

	citados := tiposCitados(texto)

	switch {
	case strings.Contains(texto, "primeiro") || strings.Contains(texto, "no topo") ||
		strings.Contains(texto, "em cima"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que deve vir primeiro em %q", instrucao)
		}
		prioridade := map[Tipo]int{}
		for i, t := range citados {
			prioridade[t] = i
		}
		for _, t := range TiposValidos {
			if _, ok := prioridade[t]; !ok {
				prioridade[t] = len(prioridade)
			}
		}
		for i := range p.Blocos {
			for _, t := range citados {
				if p.Blocos[i].Tipo == t {
					p.Blocos[i].Oculto = false
				}
			}
		}
		ordenar(p, prioridade)
		return nomesTipos(citados) + " primeiro", nil

	case comecaComAlgum(texto, "esconde", "oculta", "remove", "tira", "sem "):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que esconder em %q", instrucao)
		}
		definirOculto(p, citados, true)
		return nomesTipos(citados) + " ocultos", nil

	case comecaComAlgum(texto, "mostra", "exibe", "volta"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que mostrar em %q", instrucao)
		}
		definirOculto(p, citados, false)
		return nomesTipos(citados) + " visíveis", nil

	case strings.HasPrefix(texto, "só ") || strings.HasPrefix(texto, "so ") ||
		strings.HasPrefix(texto, "apenas "):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que manter em %q", instrucao)
		}
		manter := map[Tipo]bool{}
		for _, t := range citados {
			manter[t] = true
		}
		for i := range p.Blocos {
			p.Blocos[i].Oculto = !manter[p.Blocos[i].Tipo]
		}
		prioridade := map[Tipo]int{}
		for i, t := range citados {
			prioridade[t] = i
		}
		for _, t := range TiposValidos {
			if _, ok := prioridade[t]; !ok {
				prioridade[t] = len(prioridade)
			}
		}
		ordenar(p, prioridade)
		return "mostrando só " + nomesTipos(citados), nil
	}

	return "", fmt.Errorf("instrução não entendida: %q (tente 'só o essencial', "+
		"'esconde comentários', 'preço primeiro', 'mostra avaliações')", instrucao)
}

// TiposCitados devolve os tipos de bloco citados numa instrução em
// pt-BR ("destaca o preço" -> [preco]). Exportado para a camada de
// transformação da cena reusar o mesmo vocabulário do usuário.
func TiposCitados(texto string) []Tipo {
	return tiposCitados(strings.ToLower(texto))
}

func tiposCitados(texto string) []Tipo {
	var citados []Tipo
	vistos := map[Tipo]bool{}
	for _, palavra := range strings.FieldsFunc(texto, func(r rune) bool {
		return r == ' ' || r == ',' || r == ';'
	}) {
		if t, ok := sinonimos[palavra]; ok && !vistos[t] {
			vistos[t] = true
			citados = append(citados, t)
		}
	}
	return citados
}

func definirOculto(p *Pagina, tipos []Tipo, oculto bool) {
	alvo := map[Tipo]bool{}
	for _, t := range tipos {
		alvo[t] = true
	}
	for i := range p.Blocos {
		if alvo[p.Blocos[i].Tipo] {
			p.Blocos[i].Oculto = oculto
		}
	}
}

func comecaComAlgum(texto string, prefixos ...string) bool {
	for _, p := range prefixos {
		if strings.HasPrefix(texto, p) {
			return true
		}
	}
	return false
}

func nomesTipos(tipos []Tipo) string {
	nomes := make([]string, len(tipos))
	for i, t := range tipos {
		nomes[i] = string(t)
	}
	return strings.Join(nomes, ", ")
}
