package controller

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	ai "hh_nas/internal/ai/service"
	apihttp "hh_nas/internal/httputil"
	"hh_nas/internal/middleware"
	"hh_nas/internal/service"

	"github.com/gin-gonic/gin"
)

type FolderUploadController struct {
	folderSvc *service.FolderService
	aiSvc     *ai.AIService
}

func NewFolderUploadController(folderSvc *service.FolderService, aiSvc *ai.AIService) *FolderUploadController {
	return &FolderUploadController{folderSvc: folderSvc, aiSvc: aiSvc}
}

func (ctl *FolderUploadController) UploadFolder(c *gin.Context) {
	ownerRaw, ok := c.Get(middleware.ContextOwnerIDKey)
	if !ok {
		apihttp.JSONError(c, http.StatusBadRequest, "missing_owner_id", "Missing X-Owner-Id / default owner id")
		return
	}
	ownerID, ok := ownerRaw.(uint64)
	if !ok {
		apihttp.JSONError(c, http.StatusBadRequest, "invalid_owner_id", "Owner ID must be uint64")
		return
	}

	parentStr := c.PostForm("parent_id")
	var parentID uint64
	if parentStr != "" {
		v, err := strconv.ParseUint(parentStr, 10, 64)
		if err != nil {
			apihttp.JSONError(c, http.StatusBadRequest, "invalid_parent_id", "parent_id must be a number")
			return
		}
		parentID = v
	}

	dirsStr := c.PostForm("directories")
	var directories []string
	if dirsStr != "" {
		if err := json.Unmarshal([]byte(dirsStr), &directories); err != nil {
			apihttp.JSONError(c, http.StatusBadRequest, "invalid_directories", fmt.Sprintf("directories must be JSON array of strings: %v", err))
			return
		}
	}

	form, err := c.MultipartForm()
	if err != nil {
		apihttp.JSONError(c, http.StatusBadRequest, "invalid_multipart", fmt.Sprintf("Invalid multipart form: %v", err))
		return
	}

	fileHeaders := form.File["files"]
	if len(fileHeaders) == 0 {
		// Some clients may use `file` as the field name.
		fileHeaders = form.File["file"]
	}

	resp, svcErr := ctl.folderSvc.UploadFolder(c.Request.Context(), ownerID, parentID, fileHeaders, directories)
	if svcErr != nil {
		// Try to get HTTP status from error if it implements Status() interface
		if he, ok := svcErr.(interface{ StatusCode() int }); ok {
			apihttp.JSONError(c, he.StatusCode(), "upload_failed", svcErr.Error())
		} else {
			apihttp.JSONError(c, http.StatusInternalServerError, "upload_failed", svcErr.Error())
		}
		return
	}

	apihttp.JSONOK(c, resp)

	// Trigger AI analysis for uploaded files (async, non-blocking)
	if ctl.aiSvc != nil && len(resp.FileIDs) > 0 {
		go func() {
			ctx := context.Background()
			for _, fileID := range resp.FileIDs {
				_, _ = ctl.aiSvc.TriggerAnalysis(ctx, fileID, ownerID, nil, 0)
			}
		}()
	}
}

