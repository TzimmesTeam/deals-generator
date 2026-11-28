package gen

import (
	"github.com/TzimmesTeam/deals-generator/internal/model"
)

// Каждая порча гарантированно даёт причину отклонения в data-prep (parser.go / reader.go).
var corruptions = []func(*deal){
	func(d *deal) { d.f[model.MaturityDttm] = "2026-13-45" },
	func(d *deal) { d.f[model.CurrencyID] = "XXZ" },
	func(d *deal) { d.f[model.MaturityDttm] = fmtDate(d.dealDt.AddDate(0, 0, -1)) },
	func(d *deal) { d.f[model.InterestRate] = "" },
	func(d *deal) { d.f[model.Discriminator] = "LOAN" },
	func(d *deal) { d.f[model.CurrentPrincipalAmt] = "12,5abc" },
	func(d *deal) {
		d.f[model.RateTypeCd] = model.FLOAT
		d.f[model.BaseIndicator] = ""
	},
	func(d *deal) {
		d.f[model.Discriminator] = model.ANN
		d.f[model.RegularPaymentRulePeriodCd] = ""
	},
	func(d *deal) { d.short = true },
	func(d *deal) { d.f[model.DayConventionCd] = "ACT/999" },
	func(d *deal) { d.f[model.RegularPaymentRulePeriodCd] = "7X" },
}

func corrupt(d *deal) {
	corruptions[d.r.IntN(len(corruptions))](d)
}
