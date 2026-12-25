package blocos

import "testing"

func visiveisPorTipo(p *Pagina) map[Tipo]int {
	m := map[Tipo]int{}
	for _, b := range p.Visiveis() {
		m[b.Tipo]++
	}
	return m
}

func TestPresetEssencial(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if err := AplicarPreset(p, "essencial"); err != nil {
		t.Fatal(err)
	}
	vis := visiveisPorTipo(p)
	for _, proibido := range []Tipo{TipoComentario, TipoPropaganda, TipoLink, TipoFormulario} {
		if vis[proibido] != 0 {
			t.Errorf("preset essencial não deveria mostrar %s", proibido)
		}
	}
	for _, esperado := range []Tipo{TipoTitulo, TipoPreco, TipoFoto, TipoAvaliacao, TipoAcao} {
		if vis[esperado] == 0 {
			t.Errorf("preset essencial deveria mostrar %s", esperado)
		}
	}
	// Título primeiro no essencial.
	if p.Visiveis()[0].Tipo != TipoTitulo {
		t.Errorf("primeiro bloco visível = %s, esperado titulo", p.Visiveis()[0].Tipo)
	}
}

func TestPresetCompraPrecoPrimeiro(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if err := AplicarPreset(p, "compra"); err != nil {
		t.Fatal(err)
	}
	if p.Visiveis()[0].Tipo != TipoPreco {
		t.Errorf("preset compra: primeiro = %s, esperado preco", p.Visiveis()[0].Tipo)
	}
}

func TestPresetCompletoMostraPropagandaRotulada(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if err := AplicarPreset(p, "completo"); err != nil {
		t.Fatal(err)
	}
	if visiveisPorTipo(p)[TipoPropaganda] == 0 {
		t.Error("preset completo deveria mostrar a propaganda (rotulada)")
	}
}

func TestPresetInvalido(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if err := AplicarPreset(p, "banana"); err == nil {
		t.Error("preset inválido deveria dar erro")
	}
}

func TestInstrucaoEscondeComentarios(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	feito, err := AplicarInstrucao(p, "esconde comentários")
	if err != nil {
		t.Fatal(err)
	}
	if feito == "" {
		t.Error("esperava descrição do que foi feito")
	}
	if visiveisPorTipo(p)[TipoComentario] != 0 {
		t.Error("comentários deveriam estar ocultos")
	}
}

func TestInstrucaoPrecoPrimeiro(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if _, err := AplicarInstrucao(p, "preço primeiro"); err != nil {
		t.Fatal(err)
	}
	if p.Visiveis()[0].Tipo != TipoPreco {
		t.Errorf("primeiro bloco = %s, esperado preco", p.Visiveis()[0].Tipo)
	}
}

func TestInstrucaoSalarioPrimeiroNaVaga(t *testing.T) {
	p := Extrair(htmlVaga, "https://vagas.exemplo.com/go")
	if _, err := AplicarInstrucao(p, "salário primeiro"); err != nil {
		t.Fatal(err)
	}
	// Salário é classificado como preço.
	primeiro := p.Visiveis()[0]
	if primeiro.Tipo != TipoPreco {
		t.Errorf("primeiro bloco = %s (%q), esperado preco", primeiro.Tipo, primeiro.Conteudo)
	}
}

func TestInstrucaoSoEssencial(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if _, err := AplicarInstrucao(p, "só o essencial"); err != nil {
		t.Fatal(err)
	}
	if visiveisPorTipo(p)[TipoComentario] != 0 {
		t.Error("'só o essencial' deveria esconder comentários")
	}
}

func TestInstrucaoMostraAvaliacoes(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if err := AplicarPreset(p, "leitura"); err != nil {
		t.Fatal(err)
	}
	if _, err := AplicarInstrucao(p, "esconde avaliações"); err != nil {
		t.Fatal(err)
	}
	if visiveisPorTipo(p)[TipoAvaliacao] != 0 {
		t.Fatal("avaliações deveriam estar ocultas")
	}
	if _, err := AplicarInstrucao(p, "mostra avaliações"); err != nil {
		t.Fatal(err)
	}
	if visiveisPorTipo(p)[TipoAvaliacao] == 0 {
		t.Error("avaliações deveriam voltar a aparecer")
	}
}

func TestInstrucaoNaoEntendida(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	if _, err := AplicarInstrucao(p, "faz uma mágica aí"); err == nil {
		t.Error("instrução não entendida deveria dar erro, não fingir sucesso")
	}
}

func TestAplicarDisposicaoSalva(t *testing.T) {
	p := Extrair(htmlLoja, "https://loja.exemplo.com/teclado")
	AplicarDisposicao(p,
		[]Tipo{TipoFoto, TipoPreco, TipoTitulo},
		[]Tipo{TipoComentario, TipoPropaganda, TipoLink})
	if p.Visiveis()[0].Tipo != TipoFoto {
		t.Errorf("primeiro bloco = %s, esperado foto", p.Visiveis()[0].Tipo)
	}
	vis := visiveisPorTipo(p)
	if vis[TipoComentario] != 0 || vis[TipoPropaganda] != 0 {
		t.Error("disposição salva deveria esconder comentários e propaganda")
	}
}
