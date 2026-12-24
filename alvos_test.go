package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLerAlvos(t *testing.T) {
	const (
		invalida = "a lista de alvos (ALVOS ou -alvos) está em branco ou não é um JSON válido"
		semHTTPS = "alvo 1: a url precisa ser um endereço https válido"
	)
	casos := []struct {
		nome  string
		alvos string
		erro  string
	}{
		{"válida", `[{"id":"a","url":"https://privado.example"},{"id":"b","url":"https://privado.example/b","contem":"x"}]`, ""},
		{"variável não definida", ``, invalida},
		{"não é JSON", `https://privado.example`, invalida},
		{"campo com tipo errado", `[{"id":"a","url":["https://privado.example"]}]`, invalida},
		{"lista vazia", `[]`, "a lista de alvos está vazia"},
		{"id vazio", `[{"id":" ","url":"https://privado.example"}]`, "alvo 1: id vazio"},
		{"id repetido", `[{"id":"a","url":"https://privado.example"},{"id":"a","url":"https://privado.example/b"}]`, "alvo 2: id repetido"},
		{"http sem s", `[{"id":"a","url":"http://privado.example"}]`, semHTTPS},
		{"url malformada", `[{"id":"a","url":"https://privado.example/%zz"}]`, semHTTPS},
		{"url sem servidor", `[{"id":"a","url":"https://"}]`, semHTTPS},
		{"endereço no id", `[{"id":"privado.example","url":"https://privado.example"}]`, "alvo 1: o id é público e não pode conter o endereço"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			t.Setenv("ALVOS", c.alvos)
			_, err := lerAlvos("")
			if got := textoDoErro(err); got != c.erro {
				t.Errorf("erro = %q, quero %q", got, c.erro)
			}
			if strings.Contains(textoDoErro(err), "privado") {
				t.Errorf("o endereço vazou: %v", err)
			}
		})
	}
}

func TestLerAlvosDeArquivo(t *testing.T) {
	const lista = `[{"id":"do-arquivo","url":"https://privado.example"}]`
	t.Setenv("ALVOS", `[{"id":"da-variavel","url":"https://privado.example"}]`)
	arquivo := filepath.Join(t.TempDir(), "alvos.json")
	if err := os.WriteFile(arquivo, []byte(lista), 0o644); err != nil {
		t.Fatal(err)
	}

	alvos, err := lerAlvos(arquivo)
	if err != nil || len(alvos) != 1 || alvos[0].ID != "do-arquivo" {
		t.Errorf("alvos = %v, erro = %v; -alvos tem de valer mais que ALVOS", alvos, err)
	}

	// Engano fácil de cometer: passar o conteúdo no lugar do nome do arquivo.
	if _, err := lerAlvos(lista); err == nil || strings.Contains(err.Error(), "privado") {
		t.Errorf("erro = %v, quero um erro sem o endereço", err)
	}
}

func textoDoErro(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
