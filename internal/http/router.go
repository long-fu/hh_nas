package http

import (
	aihc "hh_nas/internal/ai/controller"
	ai "hh_nas/internal/ai/service"
	"hh_nas/internal/config"
	"hh_nas/internal/httputil"
	hhtc "hh_nas/internal/http/controller"
	"hh_nas/internal/middleware"
	"hh_nas/internal/service"

	"github.com/gin-gonic/gin"
)

func NewRouter(cfg config.Config, folderSvc *service.FolderService, aiSvc *ai.AIService, aiCtrl *aihc.AIController) *gin.Engine {
	r := gin.Default()
	r.Use(middleware.OwnerMiddleware(cfg))

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(200, httputil.APIResponse{Code: 0, Message: "ok", Data: nil})
	})

	fc := hhtc.NewFolderUploadController(folderSvc, aiSvc)
	r.POST("/api/folders/upload", fc.UploadFolder)

	// AI 分析路由
	if aiCtrl != nil {
		aiCtrl.RegisterRoutes(r.Group("/api/ai"))
	}

	return r
}

