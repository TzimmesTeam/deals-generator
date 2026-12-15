package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMarketCutoff(t *testing.T) {
	dir := t.TempDir()
	write := func(name, value string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(value), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("curve.json", `{"report_date":"2022-08-31","currency":"RUB"}`)
	write("rates.json", `{"CBKEY1M":[{"from":"2022-07-25","value":0.08}]}`)
	p := Portfolio{Currencies: Weights{"RUB": 1}}
	if err := p.applyMarket(dir); err != nil {
		t.Fatal(err)
	}
	if p.Output.IngestDate != "2022-08-31" || p.FloatRate.BaseRate != (FloatRange{Min: .08, Max: .08}) {
		t.Fatal("wrong market snapshot")
	}
	write("rates.json", `{"CBKEY1M":[{"from":"2022-09-01","value":0.07}]}`)
	if err := p.applyMarket(dir); err == nil {
		t.Fatal("future rate accepted")
	}
}
