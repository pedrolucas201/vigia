package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

// limiteCorpo impede que uma resposta sem fim ocupe a memória toda.
const limiteCorpo = 1 << 20 // 1 MiB

// Duas esperas dão três tentativas: soluço de rede passa em segundos, queda de verdade não.
var esperas = []time.Duration{2 * time.Second, 4 * time.Second}

type medicao struct {
	id       string
	latencia time.Duration
	// motivo fica vazio quando o alvo está no ar. É string, e não error, para o
	// erro do net/http, que carrega a URL, não ter como subir junto.
	motivo string
}

func (m medicao) ok() bool { return m.motivo == "" }

func (v vigia) verificarTodos(alvos []alvo) []medicao {
	medicoes := make([]medicao, len(alvos))
	var wg sync.WaitGroup
	for i, a := range alvos {
		// Cada goroutine escreve só na própria posição, então não precisa de mutex.
		wg.Go(func() { medicoes[i] = v.verificar(a) })
	}
	wg.Wait()
	return medicoes
}

// verificar devolve a última tentativa: é ela que decide se o alvo está fora.
func (v vigia) verificar(a alvo) medicao {
	m := v.tentar(a)
	for _, espera := range esperas {
		if m.ok() {
			break
		}
		v.esperar(espera)
		m = v.tentar(a)
	}
	return m
}

func (v vigia) tentar(a alvo) medicao {
	m := medicao{id: a.ID}
	inicio := v.agora()
	resp, err := v.cliente.Get(a.URL)
	m.latencia = v.agora().Sub(inicio) // sem o corpo, para não medir o tamanho da página
	if err != nil {
		m.motivo = resumir(err)
		return m
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		m.motivo = fmt.Sprintf("http %d", resp.StatusCode)
		return m
	}
	if a.Contem == "" {
		return m
	}
	corpo, err := io.ReadAll(io.LimitReader(resp.Body, limiteCorpo))
	if err != nil {
		m.motivo = resumir(err)
	} else if !bytes.Contains(corpo, []byte(a.Contem)) {
		m.motivo = "texto não encontrado"
	}
	return m
}

// resumir troca o erro por um motivo fixo. O texto original não pode sair daqui
// porque o net/http escreve a URL dentro dele.
func resumir(err error) string {
	var dns *net.DNSError
	var rede net.Error
	switch {
	case errors.As(err, &dns):
		return "dns"
	case errors.As(err, &rede) && rede.Timeout():
		return "tempo esgotado"
	default:
		return "conexão"
	}
}
