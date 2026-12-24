// Vigia mede se uma lista de sites está no ar e guarda o histórico em um JSON
// público. A lista é segredo e o log do GitHub Actions é público, então nada do
// que o programa imprime ou grava pode conter a URL de um alvo.
package main

import (
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"time"
)

// vigia reúne o que os testes precisam trocar: rede, relógio, espera e saída padrão.
type vigia struct {
	cliente *http.Client
	agora   func() time.Time
	esperar func(time.Duration)
	stdout  io.Writer
}

func main() {
	arquivoAlvos := flag.String("alvos", "", "arquivo JSON com os alvos (sem ele, vale a variável de ambiente ALVOS)")
	arquivoStatus := flag.String("saida", "status.json", "arquivo de status, lido e depois regravado")
	flag.Parse()

	// O net/http às vezes loga sozinho um pedaço da resposta do servidor, e esse
	// texto pode citar o endereço.
	log.SetOutput(io.Discard)

	v := vigia{
		cliente: &http.Client{Timeout: 10 * time.Second}, // vale por tentativa e inclui a leitura do corpo
		agora:   time.Now,
		esperar: time.Sleep,
		stdout:  os.Stdout,
	}
	if err := v.executar(*arquivoAlvos, *arquivoStatus); err != nil {
		fmt.Fprintln(os.Stderr, "vigia:", err)
		os.Exit(1)
	}
}

// executar só devolve erro do próprio programa: alvo fora do ar é dado, não falha.
func (v vigia) executar(arquivoAlvos, arquivoStatus string) error {
	alvos, err := lerAlvos(arquivoAlvos)
	if err != nil {
		return err
	}
	medicoes := v.verificarTodos(alvos)
	for _, m := range medicoes {
		fmt.Fprintf(v.stdout, "%s ok=%t latencia_ms=%d motivo=%q\n", m.id, m.ok(), m.latencia.Milliseconds(), m.motivo)
	}

	s, err := v.lerStatus(arquivoStatus)
	if err != nil {
		return err
	}
	s.registrar(v.agora(), medicoes)
	return s.gravar(arquivoStatus)
}
