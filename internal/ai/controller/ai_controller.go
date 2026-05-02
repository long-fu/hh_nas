package controller

import (
	"net/http"
	"strconv"

	ai "hh_nas/internal/ai/service"

	"github.com/gin-gonic/gin"
)

// AIController handles AI analysis API endpoints
type AIController struct {
	aiSvc *ai.AIService
}

func NewAIController(aiSvc *ai.AIService) *AIController {
	return &AIController{aiSvc: aiSvc}
}

// RegisterRoutes registers AI analysis endpoints under the given group
func (c *AIController) RegisterRoutes(r *gin.RouterGroup) {
	r.POST("/files/:file_id/analyze", c.TriggerAnalysis)
	r.GET("/files/:file_id/analyze", c.GetAnalysisStatus)
}

type APIResponse struct {
	Code    int         `json:"code"`
	Message string      `json:"message"`
	Data    interface{} `json:"data,omitempty"`
}

func jsonOK(c *gin.Context, data interface{}) {
	c.JSON(http.StatusOK, APIResponse{Code: 0, Message: "ok", Data: data})
}

func jsonErr(c *gin.Context, status int, code, message string) {
	c.JSON(status, APIResponse{Code: status, Message: message, Data: map[string]string{"type": code}})
}

// TriggerAnalysis handles POST /api/files/:file_id/analyze
// Body (optional): {"types": ["image", "ocr"], "priority": 1}
func (c *AIController) TriggerAnalysis(g *gin.Context) {
	ownerRaw := g.GetHeader("X-Owner-Id")
	if ownerRaw == "" {
		jsonErr(g, http.StatusBadRequest, "missing_owner_id", "Missing X-Owner-Id header")
		return
	}
	ownerID, err := strconv.ParseUint(ownerRaw, 10, 64)
	if err != nil {
		jsonErr(g, http.StatusBadRequest, "invalid_owner_id", "X-Owner-Id must be a number")
		return
	}

	fileIDStr := g.Param("file_id")
	fileID, err := strconv.ParseUint(fileIDStr, 10, 64)
	if err != nil {
		jsonErr(g, http.StatusBadRequest, "invalid_file_id", "file_id must be a number")
		return
	}

	// Parse optional body
	var req struct {
		Types    []string `json:"types"`
		Priority int      `json:"priority"`
	}
	_ = g.ShouldBindJSON(&req)

	typeSet := ai.NewAnalysisTypeSet(req.Types)
	taskIDs, err := c.aiSvc.TriggerAnalysis(g.Request.Context(), fileID, ownerID, typeSet, req.Priority)
	if err != nil {
		jsonErr(g, http.StatusInternalServerError, "trigger_failed", err.Error())
		return
	}

	jsonOK(g, map[string]interface{}{
		"task_ids": taskIDs,
	})
}

// GetAnalysisStatus handles GET /api/files/:file_id/analyze
func (c *AIController) GetAnalysisStatus(g *gin.Context) {
	fileIDStr := g.Param("file_id")
	fileID, err := strconv.ParseUint(fileIDStr, 10, 64)
	if err != nil {
		jsonErr(g, http.StatusBadRequest, "invalid_file_id", "file_id must be a number")
		return
	}

	status, err := c.aiSvc.GetFileAnalysisStatus(g.Request.Context(), fileID)
	if err != nil {
		jsonErr(g, http.StatusInternalServerError, "status_failed", err.Error())
		return
	}
	if status == nil {
		jsonErr(g, http.StatusNotFound, "not_found", "No AI analysis found for this file")
		return
	}

	jsonOK(g, status)
}
