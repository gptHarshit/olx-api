package middleware

import (
	"log/slog"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gptHarshit/olx-api/internal/httpx"
	"golang.org/x/time/rate"
)

const (
	trustedHeader = "X-Real-IP"
)

type bucket struct {
	limiter  *rate.Limiter
	lastseen time.Time
}

type limiter struct {
	items map[string]*bucket
	limit rate.Limit
	burst int
}

func (l limiter) allow(key string) bool {
	item, ok := l.items[key]
	if !ok {
		item = &bucket{
			limiter: rate.NewLimiter(l.limit, l.burst),
		}
		l.items[key] = item
	}
	item.lastseen = time.Now()
	return item.limiter.Allow()
}

func Ratelimit(logger *slog.Logger, limit rate.Limit, burst int) func(next http.Handler) http.Handler {

	l := limiter{
		items: make(map[string]*bucket),
		limit: limit,
		burst: burst,
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userIP := clientIP(r, trustedHeader)
			if !l.allow(userIP) {
				logger.Info("rate limited", "key", userIP, "path", r.URL.Path, "request_id", RequestIDFromContext(r.Context()))
				retryAfter := "1"
				if limit > 0 && limit < 1 {
					retryAfter = strconv.Itoa(int(math.Ceil(float64(1 / limit))))
				}
				w.Header().Set("Retry-After", retryAfter)
				httpx.Error(w, "too many request", http.StatusTooManyRequests, httpx.CodeRateLimited)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func clientIP(r *http.Request, trustedHeader string) string {
	if trustedHeader != "" {
		return strings.TrimSpace(r.Header.Get(trustedHeader))
	}

	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}
