package handler

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"static-resource-manager/internal/config"
	"static-resource-manager/internal/storage"

	"github.com/gin-gonic/gin"
)

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type Handler struct {
	Store *storage.Store
}

func NewHandler(store *storage.Store) *Handler {
	return &Handler{Store: store}
}

func (h *Handler) Upload(c *gin.Context) {
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "no file provided"})
		return
	}

	// Validate file size
	if file.Size > config.GlobalConfig.MaxFileSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("file too large, max %dMB", config.GlobalConfig.MaxFileSize/1024/1024)})
		return
	}

	// Validate extension
	ext := strings.ToLower(filepath.Ext(file.Filename))
	allowed := false
	for _, e := range config.GlobalConfig.AllowedExts {
		if e == ext {
			allowed = true
			break
		}
	}
	if !allowed {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("file type not allowed: %s", ext)})
		return
	}

	// Generate unique filename
	id := generateID()
	filename := id + ext
	dst := filepath.Join(config.GlobalConfig.UploadDir, filename)

	// Ensure upload dir exists
	if err := os.MkdirAll(config.GlobalConfig.UploadDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create upload directory"})
		return
	}

	// Save file
	if err := c.SaveUploadedFile(file, dst); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save file"})
		return
	}

	// Get MIME type and folder
	mimeType := file.Header.Get("Content-Type")
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}

	folder := c.PostForm("folder")

	// Create resource record
	resource := storage.Resource{
		ID:        id,
		Name:      file.Filename,
		Path:      dst,
		URL:       "/uploads/" + filename,
		Size:      file.Size,
		MIMEType:  mimeType,
		Ext:       ext,
		Folder:    folder,
	}

	if err := h.Store.Add(resource); err != nil {
		os.Remove(dst)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to save record"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"id":       resource.ID,
		"name":     resource.Name,
		"url":      resource.URL,
		"size":     resource.Size,
		"mimeType": resource.MIMEType,
		"ext":      resource.Ext,
		"folder":   resource.Folder,
	})
}

func (h *Handler) List(c *gin.Context) {
	folder := c.Query("folder")
	page := 1
	limit := 50
	sortBy := c.DefaultQuery("sort", "created_at")
	sortOrder := c.DefaultQuery("order", "desc")
	
	if p := c.Query("page"); p != "" {
		if pi, err := strconv.Atoi(p); err == nil && pi > 0 {
			page = pi
		}
	}
	if l := c.Query("limit"); l != "" {
		if li, err := strconv.Atoi(l); err == nil && li > 0 && li <= 100 {
			limit = li
		}
	}
	
	var resources []storage.Resource
	if folder != "" {
		resources = h.Store.ListByFolder(folder)
	} else {
		resources = h.Store.List()
	}
	
	// Sort
	switch sortBy {
	case "name":
		sort.Slice(resources, func(i, j int) bool {
			if sortOrder == "asc" {
				return resources[i].Name < resources[j].Name
			}
			return resources[i].Name > resources[j].Name
		})
	case "size":
		sort.Slice(resources, func(i, j int) bool {
			if sortOrder == "asc" {
				return resources[i].Size < resources[j].Size
			}
			return resources[i].Size > resources[j].Size
		})
	default: // created_at
		sort.Slice(resources, func(i, j int) bool {
			if sortOrder == "asc" {
				return resources[i].CreatedAt.Before(resources[j].CreatedAt)
			}
			return resources[i].CreatedAt.After(resources[j].CreatedAt)
		})
	}
	
	total := len(resources)
	start := (page - 1) * limit
	end := start + limit
	if start > total {
		start = total
	}
	if end > total {
		end = total
	}
	
	c.JSON(http.StatusOK, gin.H{
		"resources": resources[start:end],
		"total":    total,
		"page":     page,
		"limit":    limit,
		"pages":    (total + limit - 1) / limit,
	})
}

func (h *Handler) Delete(c *gin.Context) {
	id := c.Param("id")

	resource, ok := h.Store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	// Delete file
	if err := os.Remove(resource.Path); err != nil && !os.IsNotExist(err) {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete file"})
		return
	}

	// Delete record
	if err := h.Store.Delete(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete record"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "deleted", "id": id})
}

func (h *Handler) MoveImage(c *gin.Context) {
	id := c.Param("id")
	
	var req struct {
		Folder string `json:"folder"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "invalid request"})
		return
	}

	resource, ok := h.Store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	resource.Folder = req.Folder
	h.Store.Update(resource)

	c.JSON(http.StatusOK, gin.H{"message": "moved", "id": id, "folder": req.Folder})
}

func (h *Handler) GetImage(c *gin.Context) {
	id := c.Param("id")
	resource, ok := h.Store.Get(id)
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"error": "resource not found"})
		return
	}

	c.File(resource.Path)
}

// Folder handlers
func (h *Handler) ListFolders(c *gin.Context) {
	folders := h.Store.ListFolders()
	c.JSON(http.StatusOK, gin.H{"folders": folders})
}

func (h *Handler) CreateFolder(c *gin.Context) {
	var req struct {
		Name string `json:"name" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(400, gin.H{"error": "folder name required"})
		return
	}

	folder := h.Store.CreateFolder(req.Name)
	c.JSON(http.StatusOK, folder)
}

func (h *Handler) DeleteFolder(c *gin.Context) {
	id := c.Param("id")
	if err := h.Store.DeleteFolder(id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to delete folder"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "folder deleted", "id": id})
}