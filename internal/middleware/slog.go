package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

func SlogWithRequest(base *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		rid, _ := c.Get("request_id")
		s, _ := rid.(string)
		lg := base.With(slog.String("request_id", s))
		c.Set("logger", lg)
		c.Next()
	}
}
