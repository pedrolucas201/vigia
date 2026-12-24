package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"time"
)

const (
	versaoStatus  = 1
	diasGuardados = 30
)

// Os nomes do JSON são o contrato com o site que lê o arquivo.
type status struct {
	Versao   int       `json:"versao"`
	MedidoEm time.Time `json:"medido_em"`
	Servicos []servico `json:"servicos"`
}

type servico struct {
	ID         string    `json:"id"`
	OK         bool      `json:"ok"`
	LatenciaMS int64     `json:"latencia_ms"`
	Desde      time.Time `json:"desde"` // quando entrou no estado atual
	Dias       []dia     `json:"dias"`
}

type dia struct {
	Dia      string `json:"dia"`
	Medicoes int    `json:"medicoes"`
	OK       int    `json:"ok"`
}

func (v vigia) lerStatus(caminho string) (status, error) {
	dados, err := os.ReadFile(caminho)
	if errors.Is(err, fs.ErrNotExist) {
		return status{}, nil // primeira execução
	}
	if err != nil {
		// O histórico pode estar bom: parar é melhor do que gravar por cima dele.
		return status{}, err
	}
	var s status
	if err := json.Unmarshal(dados, &s); err != nil || s.Versao != versaoStatus {
		fmt.Fprintln(v.stdout, "aviso: status anterior corrompido, começando do zero")
		return status{}, nil
	}
	return s, nil
}

// registrar soma as medições ao histórico. Parte das medições, e não do arquivo
// antigo, para o alvo que saiu da lista sair daqui também.
func (s *status) registrar(agora time.Time, medicoes []medicao) {
	agora = agora.UTC().Truncate(time.Second)
	hoje := agora.Format(time.DateOnly)
	vencido := agora.AddDate(0, 0, -diasGuardados).Format(time.DateOnly)

	anteriores := make(map[string]servico)
	for _, sv := range s.Servicos {
		anteriores[sv.ID] = sv
	}
	servicos := make([]servico, 0, len(medicoes))
	for _, m := range medicoes {
		sv, existia := anteriores[m.id]
		if !existia || sv.OK != m.ok() {
			sv.Desde = agora
		}
		sv.ID = m.id
		sv.OK = m.ok()
		sv.LatenciaMS = m.latencia.Milliseconds()

		// AAAA-MM-DD em ordem alfabética já é ordem de data.
		sv.Dias = slices.DeleteFunc(sv.Dias, func(d dia) bool { return d.Dia <= vencido })
		if n := len(sv.Dias); n == 0 || sv.Dias[n-1].Dia != hoje {
			sv.Dias = append(sv.Dias, dia{Dia: hoje})
		}
		ultimo := &sv.Dias[len(sv.Dias)-1]
		ultimo.Medicoes++
		if m.ok() {
			ultimo.OK++
		}
		servicos = append(servicos, sv)
	}
	*s = status{Versao: versaoStatus, MedidoEm: agora, Servicos: servicos}
}

// gravar usa rename para quem lê ver o arquivo antigo ou o novo, nunca metade.
func (s *status) gravar(caminho string) error {
	dados, err := json.Marshal(s)
	if err != nil {
		return err
	}
	// Mesma pasta porque rename entre discos diferentes falha. O nome pode ser fixo
	// porque o concurrency do workflow não deixa duas execuções rodarem juntas.
	temporario := caminho + ".tmp"
	if err := os.WriteFile(temporario, dados, 0o644); err != nil {
		return err
	}
	return os.Rename(temporario, caminho)
}
