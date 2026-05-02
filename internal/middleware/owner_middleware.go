package middleware

import (
	"net/http"
	"strconv"

	"hh_nas/internal/config"
	apihttp "hh_nas/internal/httputil"

	"github.com/gin-gonic/gin"
)

const ContextOwnerIDKey = "owner_id"

// OwnerMiddleware extracts user identity from `X-Owner-Id` header (dev-friendly).
// If the header is missing, it falls back to Config.DefaultOwnerID.
func OwnerMiddleware(cfg config.Config) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("X-Owner-Id")
		if raw == "" {
			if cfg.DefaultOwnerID == 0 {
				apihttp.JSONError(c, http.StatusBadRequest, "missing_owner_id", "Missing X-Owner-Id header")
				c.Abort()
				return
			}
			c.Set(ContextOwnerIDKey, cfg.DefaultOwnerID)
			return
		}

		v, err := strconv.ParseUint(raw, 10, 64)
		if err != nil {
			apihttp.JSONError(c, http.StatusBadRequest, "invalid_owner_id", "X-Owner-Id must be a number")
			c.Abort()
			return
		}

		c.Set(ContextOwnerIDKey, v)
	}
}

