package httputil

import (
	"github.com/gin-gonic/gin"
)

type APIResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func JSONOK(c *gin.Context, data interface{}) {
	c.JSON(200, APIResponse{Code: 0, Message: "ok", Data: data})
}

func JSONError(c *gin.Context, status int, code string, message string) {
	c.JSON(status, APIResponse{Code: status, Message: message, Data: map[string]string{"type": code}})
}
