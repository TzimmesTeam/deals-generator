package gen

import (
	"math"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/TzimmesTeam/deals-generator/internal/config"
)

type weighted struct {
	cum []float64
}

func newWeighted(weights []float64) weighted {
	cum := make([]float64, len(weights))
	total := 0.0
	for i, weight := range weights {
		total += weight
		cum[i] = total
	}
	return weighted{cum: cum}
}

func (w weighted) pick(r *rand.Rand) int {
	x := r.Float64() * w.cum[len(w.cum)-1]
	return sort.Search(len(w.cum), func(i int) bool { return w.cum[i] > x })
}

// sampler выбирает ключ по весам; ключи отсортированы, чтобы порядок map не ломал воспроизводимость по seed.
type sampler struct {
	keys []string
	w    weighted
}

func newSampler(weights config.Weights) *sampler {
	if len(weights) == 0 {
		return nil
	}
	keys := weights.Keys()
	values := make([]float64, len(keys))
	for i, key := range keys {
		values[i] = weights[key]
	}
	return &sampler{keys: keys, w: newWeighted(values)}
}

func (s *sampler) pick(r *rand.Rand) string {
	return s.keys[s.w.pick(r)]
}

func uniform(r *rand.Rand, rng config.FloatRange) float64 {
	return rng.Min + r.Float64()*(rng.Max-rng.Min)
}

func intBetween(r *rand.Rand, rng config.IntRange) int {
	return rng.Min + r.IntN(rng.Max-rng.Min+1)
}

func logUniform(r *rand.Rand, rng config.FloatRange) float64 {
	lo, hi := math.Log(rng.Min), math.Log(rng.Max)
	return math.Exp(lo + r.Float64()*(hi-lo))
}

func chance(r *rand.Rand, share float64) bool {
	return share > 0 && r.Float64() < share
}

func daysBetween(from, to time.Time) int {
	return int(to.Sub(from).Hours() / 24)
}

// distinctDays возвращает до n различных отсортированных смещений из [lo, hi).
func distinctDays(r *rand.Rand, lo, hi, n int) []int {
	span := hi - lo
	if span <= 0 {
		return nil
	}
	n = min(n, span)
	seen := make(map[int]struct{}, n)
	result := make([]int, 0, n)
	for len(result) < n {
		day := lo + r.IntN(span)
		if _, ok := seen[day]; ok {
			continue
		}
		seen[day] = struct{}{}
		result = append(result, day)
	}
	slices.Sort(result)
	return result
}

func fmtDate(t time.Time) string {
	return t.Format("02.01.2006")
}

func isoDate(t time.Time) string {
	return t.Format(config.DateLayout)
}

func fmtRate(v float64) string {
	return strconv.FormatFloat(math.Round(v*1e6)/1e6, 'f', -1, 64)
}

func fmtAmount(v float64) string {
	return strconv.FormatFloat(v, 'f', 2, 64)
}

func fmtCents(cents int64) string {
	return strconv.FormatFloat(float64(cents)/100, 'f', 2, 64)
}
