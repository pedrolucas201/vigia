package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

type alvo struct {
	ID     string `json:"id"`
	URL    string `json:"url"`
	Contem string `json:"contem"`
}

// lerAlvos não repassa o erro original: ele pode citar o que foi lido, e quem
// passar o JSON no lugar do nome do arquivo veria os endereços no log.
func lerAlvos(arquivo string) ([]alvo, error) {
	dados := []byte(os.Getenv("ALVOS"))
	if arquivo != "" {
		lidos, err := os.ReadFile(arquivo)
		if err != nil {
			return nil, errors.New("não consegui ler o arquivo passado em -alvos")
		}
		dados = lidos
	}
	var alvos []alvo
	if err := json.Unmarshal(dados, &alvos); err != nil {
		return nil, errors.New("a lista de alvos (ALVOS ou -alvos) está em branco ou não é um JSON válido")
	}
	return alvos, validar(alvos)
}

// validar cita só a posição do alvo, porque até o id pode trazer o endereço por engano.
func validar(alvos []alvo) error {
	if len(alvos) == 0 {
		return errors.New("a lista de alvos está vazia")
	}
	vistos := make(map[string]bool)
	for i, a := range alvos {
		u, err := url.Parse(a.URL)
		switch {
		case strings.TrimSpace(a.ID) == "":
			return fmt.Errorf("alvo %d: id vazio", i+1)
		case vistos[a.ID]:
			return fmt.Errorf("alvo %d: id repetido", i+1)
		case err != nil || u.Scheme != "https" || u.Hostname() == "":
			return fmt.Errorf("alvo %d: a url precisa ser um endereço https válido", i+1)
		case strings.Contains(a.ID, u.Hostname()):
			return fmt.Errorf("alvo %d: o id é público e não pode conter o endereço", i+1)
		}
		vistos[a.ID] = true
	}
	return nil
}
