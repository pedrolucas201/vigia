package main

import (
	"io"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

var instante = time.Date(2026, 12, 24, 5, 0, 0, 0, time.UTC)

// O site depende deste texto exato. Se o teste precisar mudar, o site também precisa.
func TestContratoDoArquivo(t *testing.T) {
	const quero = `{"versao":1,"medido_em":"2026-12-24T05:00:00Z","servicos":[{"id":"portfolio","ok":true,"latencia_ms":182,"desde":"2026-12-24T05:00:00Z","dias":[{"dia":"2026-12-24","medicoes":96,"ok":95}]}]}`
	s := status{Servicos: []servico{
		{ID: "saiu-da-lista", OK: true},
		{ID: "portfolio", OK: false, Dias: []dia{{"2026-12-24", 95, 94}}},
	}}
	arquivo := filepath.Join(t.TempDir(), "status.json")

	s.registrar(instante.Add(300*time.Millisecond), []medicao{{id: "portfolio", latencia: 182 * time.Millisecond}})
	if err := s.gravar(arquivo); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(arquivo)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != quero {
		t.Errorf("arquivo gravado:\n%s\nquero:\n%s", got, quero)
	}
}

func TestGravarTrocaOArquivoDeUmaVez(t *testing.T) {
	arquivo := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(arquivo, []byte("versão antiga"), 0o644); err != nil {
		t.Fatal(err)
	}
	leitor, err := os.Open(arquivo)
	if err != nil {
		t.Fatal(err)
	}
	defer leitor.Close()

	if err := new(status).gravar(arquivo); err != nil {
		t.Fatal(err)
	}

	// Quem abriu antes da troca continua lendo a versão antiga inteira.
	if got, err := io.ReadAll(leitor); err != nil || string(got) != "versão antiga" {
		t.Errorf("leitor viu %q, erro %v", got, err)
	}
	if _, err := os.Stat(arquivo + ".tmp"); err == nil {
		t.Error("sobrou o arquivo temporário")
	}
}

// Uma pasta no lugar do arquivo simula "existe, mas não deu para ler".
func TestStatusQueNaoAbreNaoViraZero(t *testing.T) {
	if _, err := (vigia{}).lerStatus(t.TempDir()); err == nil {
		t.Error("quero erro, para não gravar por cima de um histórico que pode estar bom")
	}
}

func TestDesdeSoMudaNaTransicao(t *testing.T) {
	passos := []struct {
		motivo string
		desde  int // passo em que o estado atual começou
	}{
		{"", 0}, {"", 0}, {"http 503", 2}, {"dns", 2}, {"", 4}, {"", 4},
	}
	var s status
	for i, p := range passos {
		s.registrar(instante.Add(time.Duration(i)*time.Hour), []medicao{{id: "a", motivo: p.motivo}})
		quero := instante.Add(time.Duration(p.desde) * time.Hour)
		if got := s.Servicos[0].Desde; !got.Equal(quero) {
			t.Errorf("passo %d: desde = %v, quero %v", i, got, quero)
		}
	}
}

func TestDias(t *testing.T) {
	casos := []struct {
		nome   string
		antes  []dia
		agora  time.Time
		motivo string
		quero  []dia
	}{
		{"primeira medição", nil, instante, "", []dia{{"2026-12-24", 1, 1}}},
		{"soma sucesso", []dia{{"2026-12-24", 3, 2}}, instante, "", []dia{{"2026-12-24", 4, 3}}},
		{"soma falha", []dia{{"2026-12-24", 3, 2}}, instante, "dns", []dia{{"2026-12-24", 4, 2}}},
		{
			"o dia vira em UTC, não no fuso local",
			[]dia{{"2026-12-24", 3, 3}},
			time.Date(2026, 12, 24, 22, 0, 0, 0, time.FixedZone("Recife", -3*60*60)),
			"",
			[]dia{{"2026-12-24", 3, 3}, {"2026-12-25", 1, 1}},
		},
		{
			"buraco no histórico não segura dia vencido",
			[]dia{{"2026-11-24", 1, 1}, {"2026-11-25", 2, 2}},
			instante,
			"",
			[]dia{{"2026-11-25", 2, 2}, {"2026-12-24", 1, 1}},
		},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			s := status{Servicos: []servico{{ID: "a", Dias: c.antes}}}
			s.registrar(c.agora, []medicao{{id: "a", motivo: c.motivo}})
			if got := s.Servicos[0].Dias; !slices.Equal(got, c.quero) {
				t.Errorf("dias = %v, quero %v", got, c.quero)
			}
		})
	}
}

func TestGuardaSoOsUltimos30Dias(t *testing.T) {
	var s status
	for i := range 40 {
		s.registrar(instante.AddDate(0, 0, i-39), []medicao{{id: "a"}})
	}
	dias := s.Servicos[0].Dias
	if len(dias) != 30 || dias[0].Dia != "2026-11-25" || dias[29].Dia != "2026-12-24" {
		t.Errorf("ficaram %d dias: %v", len(dias), dias)
	}
}
