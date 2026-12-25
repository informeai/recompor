// Package intencao interpreta o que a conversa pede sobre a página
// desmontada — preset ou instrução em pt-BR ("destaca o preço",
// "esconde comentários", "preço primeiro") — e aplica sobre os blocos
// + a disposição visual da cena. É o vocabulário compartilhado entre
// o servidor MCP e o app desktop: a mesma intenção, o mesmo efeito,
// em qualquer superfície. Sem mouse e sem clique: intenção entra,
// cena se transforma; não entendida é erro, nunca fingimento.
package intencao

import (
	"fmt"
	"strings"

	"github.com/informeai/recompor/internal/blocos"
	"github.com/informeai/recompor/internal/cena"
)

// Aplicar executa um preset ou uma instrução sobre a página e a
// disposição visual (destaque/expandidos), devolvendo o que foi feito
// em linguagem humana. Em erro, nada é aplicado pela metade nas
// intenções de destaque/expansão; reorganizações delegam ao parser
// de internal/blocos.
func Aplicar(pagina *blocos.Pagina, disposicao *cena.Disposicao, preset, instrucao string) (string, error) {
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
		disposicao.DestaqueID = ""
		return "destaque removido", nil

	case contemAlgum(texto, "destaca", "destacar", "destaque", "enfatiza"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que destacar em %q", instrucao)
		}
		// Destaca o primeiro elemento do tipo citado; se estava
		// oculto, mostrar faz parte de destacar.
		for i := range pagina.Blocos {
			if pagina.Blocos[i].Tipo == citados[0] {
				pagina.Blocos[i].Oculto = false
				disposicao.DestaqueID = pagina.Blocos[i].ID
				return string(citados[0]) + " em destaque", nil
			}
		}
		return "", fmt.Errorf("não há bloco do tipo %s nesta página para destacar", citados[0])

	case contemAlgum(texto, "expande", "expandir", "inteiro", "completo o", "abre o texto"):
		if len(citados) == 0 {
			return "", fmt.Errorf("não entendi o que expandir em %q", instrucao)
		}
		if disposicao.Expandidos == nil {
			disposicao.Expandidos = map[string]bool{}
		}
		n := 0
		for _, b := range pagina.Blocos {
			if b.Tipo == citados[0] && !b.Oculto {
				disposicao.Expandidos[b.ID] = true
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
				delete(disposicao.Expandidos, b.ID)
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
