package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// preparar aponta ALVOS para um servidor https de teste, desligado se servir for nil.
func preparar(t *testing.T, servir http.HandlerFunc) (vigia, *bytes.Buffer) {
	srv := httptest.NewTLSServer(servir)
	t.Cleanup(srv.Close)
	if servir == nil {
		srv.Close()
	}
	t.Setenv("ALVOS", fmt.Sprintf(`[{"id":"a","url":"%s/segredo","contem":"mundo"}]`, srv.URL))
	stdout := new(bytes.Buffer)
	return vigia{cliente: srv.Client(), agora: time.Now, esperar: func(time.Duration) {}, stdout: stdout}, stdout
}

// O log e o arquivo são públicos: a URL não pode aparecer neles em nenhum desfecho.
func TestURLNuncaVaza(t *testing.T) {
	casos := []struct {
		nome   string
		servir http.HandlerFunc
		limite time.Duration
		quero  string
	}{
		{nome: "no ar", servir: responder(200, "olá, mundo"), quero: `a ok=true`},
		{nome: "503", servir: responder(503, ""), quero: `motivo="http 503"`},
		{nome: "texto ausente", servir: responder(200, ""), quero: `motivo="texto não encontrado"`},
		{nome: "tempo esgotado", servir: travar, limite: 20 * time.Millisecond, quero: `motivo="tempo esgotado"`},
		{nome: "conexão recusada", quero: `motivo="conexão"`},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			v, stdout := preparar(t, c.servir)
			v.cliente.Timeout = c.limite
			arquivo := filepath.Join(t.TempDir(), "status.json")

			if err := v.executar("", arquivo); err != nil {
				t.Fatalf("alvo fora do ar não é erro do programa: %v", err)
			}

			gravado, err := os.ReadFile(arquivo)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stdout.String(), c.quero) {
				t.Errorf("saída = %q, quero %q", stdout, c.quero)
			}
			publico := stdout.String() + string(gravado)
			for _, trecho := range []string{"127.0.0.1", "segredo"} {
				if strings.Contains(publico, trecho) {
					t.Errorf("%q vazou em: %s", trecho, publico)
				}
			}
		})
	}
}

func TestStatusAnterior(t *testing.T) {
	const bom = `{"versao":1,"servicos":[{"id":"a","ok":true,"dias":[{"dia":"2026-12-24","medicoes":1,"ok":1}]}]}`
	casos := []struct {
		nome     string
		anterior string
		aviso    bool
		medicoes int
	}{
		{"bom", bom, false, 2},
		{"cortado no meio", bom[:40], true, 1},
		{"vazio", "", true, 1},
		{"outro formato", "[]", true, 1},
		{"outra versão", `{"versao":2}`, true, 1},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			v, stdout := preparar(t, responder(200, "olá, mundo"))
			v.agora = func() time.Time { return instante }
			arquivo := filepath.Join(t.TempDir(), "status.json")
			if err := os.WriteFile(arquivo, []byte(c.anterior), 0o644); err != nil {
				t.Fatal(err)
			}

			if err := v.executar("", arquivo); err != nil {
				t.Fatal(err)
			}

			if got := strings.Contains(stdout.String(), "aviso:"); got != c.aviso {
				t.Errorf("avisou = %t, quero %t", got, c.aviso)
			}
			gravado, err := os.ReadFile(arquivo)
			if err != nil {
				t.Fatal(err)
			}
			var s status
			if err := json.Unmarshal(gravado, &s); err != nil {
				t.Fatal(err)
			}
			if got := s.Servicos[0].Dias[0].Medicoes; got != c.medicoes {
				t.Errorf("medições = %d, quero %d", got, c.medicoes)
			}
		})
	}
}
