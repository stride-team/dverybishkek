package app_test

import "gaus/api/internal/api"

func apiLimiter(perMin, perDay int) *api.Limiter { return api.NewLimiter(perMin, perDay) }
