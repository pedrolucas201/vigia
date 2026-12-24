package main

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func responder(codigo int, corpo string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(codigo)
		fmt.Fprint(w, corpo)
	}
}

// travar segura a resposta até o cliente desistir.
func travar(_ http.ResponseWriter, r *http.Request) { <-r.Context().Done() }

func travarNoCorpo(w http.ResponseWriter, r *http.Request) {
	w.(http.Flusher).Flush() // o cabeçalho 200 chega, o corpo não
	<-r.Context().Done()
}

func TestVerificar(t *testing.T) {
	ok, fora := responder(200, "olá, mundo"), responder(503, "")
	longo := responder(200, strings.Repeat("x", 1<<20)+"mundo")
	tres := func(h http.HandlerFunc) []http.HandlerFunc { return []http.HandlerFunc{h, h, h} }

	casos := []struct {
		nome      string
		contem    string
		limite    time.Duration
		respostas []http.HandlerFunc // uma por tentativa esperada
		motivo    string
	}{
		{nome: "200", respostas: []http.HandlerFunc{ok}},
		{nome: "204", respostas: []http.HandlerFunc{responder(204, "")}},
		{nome: "304", respostas: tres(responder(304, "")), motivo: "http 304"},
		{nome: "503", respostas: tres(fora), motivo: "http 503"},
		{nome: "recupera na 2ª tentativa", respostas: []http.HandlerFunc{fora, ok}},
		{nome: "texto presente", contem: "mundo", respostas: []http.HandlerFunc{ok}},
		{nome: "texto ausente", contem: "adeus", respostas: tres(ok), motivo: "texto não encontrado"},
		{nome: "texto depois de 1 MiB", contem: "mundo", respostas: tres(longo), motivo: "texto não encontrado"},
		{nome: "tempo esgotado", limite: 20 * time.Millisecond, respostas: tres(travar), motivo: "tempo esgotado"},
		{nome: "corpo que não chega, sem texto a procurar", limite: 5 * time.Second, respostas: []http.HandlerFunc{travarNoCorpo}},
		{nome: "corpo que não chega", contem: "mundo", limite: 20 * time.Millisecond, respostas: tres(travarNoCorpo), motivo: "tempo esgotado"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			var tentativas atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				c.respostas[tentativas.Add(1)-1](w, r)
			}))
			defer srv.Close()

			// O relógio anda um passo por consulta: se a espera entrasse na latência, daria mais de um.
			const passo = 7 * time.Millisecond
			var relogio time.Time
			var esperou []time.Duration
			v := vigia{
				cliente: &http.Client{Timeout: c.limite},
				agora:   func() time.Time { relogio = relogio.Add(passo); return relogio },
				esperar: func(d time.Duration) { relogio = relogio.Add(d); esperou = append(esperou, d) },
			}

			m := v.verificar(alvo{ID: "a", URL: srv.URL, Contem: c.contem})

			if m.motivo != c.motivo {
				t.Errorf("motivo = %q, quero %q", m.motivo, c.motivo)
			}
			if m.latencia != passo {
				t.Errorf("latência = %v, quero só a da última tentativa (%v)", m.latencia, passo)
			}
			quero := []time.Duration{2 * time.Second, 4 * time.Second}[:len(c.respostas)-1]
			if !slices.Equal(esperou, quero) {
				t.Errorf("esperas = %v, quero %v", esperou, quero)
			}
		})
	}
}

func TestVerificarTodosAoMesmoTempo(t *testing.T) {
	var chegaram sync.WaitGroup
	chegaram.Add(2)
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		chegaram.Done()
		chegaram.Wait() // nenhum pedido termina antes de os dois chegarem
	}))
	defer srv.Close()

	v := vigia{
		cliente: &http.Client{Timeout: 5 * time.Second},
		agora:   time.Now,
		esperar: func(time.Duration) { t.Error("um alvo esperou o outro terminar") },
	}
	medicoes := v.verificarTodos([]alvo{{ID: "a", URL: srv.URL}, {ID: "b", URL: srv.URL}})
	if medicoes[0].id != "a" || medicoes[1].id != "b" {
		t.Errorf("medições fora da ordem da lista: %v", medicoes)
	}
}

// Os erros são montados à mão porque DNS de verdade depende da rede de quem roda o teste.
func TestResumir(t *testing.T) {
	casos := []struct {
		causa error
		quero string
	}{
		{&net.DNSError{Name: "privado.example", IsTimeout: true}, "dns"},
		{errors.New("connection refused"), "conexão"},
	}
	for _, c := range casos {
		err := &url.Error{Op: "Get", URL: "https://privado.example", Err: &net.OpError{Op: "dial", Err: c.causa}}
		if got := resumir(err); got != c.quero {
			t.Errorf("resumir(%v) = %q, quero %q", err, got, c.quero)
		}
	}
}
