package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// applyMarket pins generated floating loans to the same snapshot as the CF worker.
func (p *Portfolio) applyMarket(dir string) error {
	var curve struct {
		Date     string `json:"report_date"`
		Currency string `json:"currency"`
	}
	var series map[string][]struct {
		From  string   `json:"from"`
		Value *float64 `json:"value"`
	}
	for name, dst := range map[string]any{"curve.json": &curve, "rates.json": &series} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, dst); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	asOf, err := time.Parse(DateLayout, curve.Date)
	if err != nil {
		return err
	}
	if (!p.ReportDate.IsZero() && !p.ReportDate.Equal(asOf)) || len(p.Currencies) != 1 || p.Currencies[curve.Currency] <= 0 {
		return fmt.Errorf("portfolio and market date or currency differ")
	}
	fixes := series["CBKEY1M"]
	if len(fixes) == 0 {
		return fmt.Errorf("missing CBKEY1M")
	}
	var prev time.Time
	for _, f := range fixes {
		day, err := time.Parse(DateLayout, f.From)
		if err != nil || !day.After(prev) || day.After(asOf) || f.Value == nil {
			return fmt.Errorf("invalid CBKEY1M fixing %q", f.From)
		}
		prev = day
	}
	rate := *fixes[len(fixes)-1].Value
	p.ReportDate.Time = asOf
	if p.Output.IngestDate == "" {
		p.Output.IngestDate = curve.Date
	}
	p.FloatRate.BaseRate = FloatRange{Min: rate, Max: rate}
	return nil
}
