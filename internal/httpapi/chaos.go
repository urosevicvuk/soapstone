package httpapi

import (
	"math/rand/v2"
	"net/http"
	"time"
)

// Chaos su kvarovi koji se ubacuju namerno, da bi se na vežbi videlo kako
// ih nadgledanje otkriva. Podrazumevano su isključeni. Deluju samo na
// /api/* rute, nikad na /healthz, /readyz, /metrics i /version: inače bi
// Kubernetes restartovao podove, a Prometheus ne bi mogao da vidi kvar.
type Chaos struct {
	ErrorRate float64       // udeo zahteva koji vraćaju 500, od 0 do 1
	Latency   time.Duration // koliko svaki zahtev dodatno čeka
}

// chaos obmotava handler jedne /api rute. Ruta je tada već izabrana
// (r.Pattern), pa se i namerne greške u logu i metrikama vide pod pravom
// rutom.
func (s *Server) chaos(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if d := s.chaosCfg.Latency; d > 0 {
			select {
			case <-time.After(d):
			case <-r.Context().Done(): // klijent je odustao
				return
			}
		}
		if rate := s.chaosCfg.ErrorRate; rate > 0 && rand.Float64() < rate {
			s.writeError(w, http.StatusInternalServerError, "chaos: injected error")
			return
		}
		next(w, r)
	})
}
