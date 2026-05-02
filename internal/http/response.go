package http

import (
	"hh_nas/internal/httputil"

	"github.com/gin-gonic/gin"
)

// APIResponse is re-exported from httputil for convenience
type APIResponse = httputil.APIResponse

// JSONOK is re-exported from httputil
func JSONOK(c *gin.Context, data interface{}) {
	httputil.JSONOK(c, data)
}

// JSONError is re-exported from httputil
func JSONError(c *gin.Context, status int, code string, message string) {
	httputil.JSONError(c, status, code, message)
}
