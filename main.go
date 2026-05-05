package main

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"static-resource-manager/internal/config"
	"static-resource-manager/internal/handler"
	"static-resource-manager/internal/middleware"
	"static-resource-manager/internal/storage"

	"github.com/gin-gonic/gin"
)

func main() {
	cfg := config.Load()

	// Ensure directories
	os.MkdirAll(cfg.UploadDir, 0755)
	os.MkdirAll(filepath.Dir(cfg.DBPath), 0755)
	os.MkdirAll(filepath.Dir(cfg.AuthDBPath), 0755)

	// Init stores
	authStore, err := storage.NewAuthStore(cfg.AuthDBPath)
	if err != nil {
		log.Fatalf("Failed to load auth store: %v", err)
	}

	// Auto-setup if ADMIN_PASSWORD is set and not already setup
	if cfg.AdminPassword != "" && !authStore.IsSetup() {
		fmt.Println("🔧 首次启动，正在设置管理员密码...")
		if err := authStore.Setup(cfg.AdminPassword); err != nil {
			log.Fatalf("Failed to setup auth: %v", err)
		}
		fmt.Println("✅ 管理员密码已设置")
	}

	// Load API keys from env
	if cfg.APIKeysEnv != "" {
		for _, k := range parseAPIKeys(cfg.APIKeysEnv) {
			cfg.APIKeys = append(cfg.APIKeys, config.APIKey{Key: k, Name: k[:8] + "..."})
		}
	}

	// Set global auth store for middleware
	config.GlobalAuthStore = authStore

	store, err := storage.NewStore(cfg.DBPath)
	if err != nil {
		log.Fatalf("Failed to load store: %v", err)
	}

	h := handler.NewHandler(store)

	gin.SetMode(gin.ReleaseMode)
	r := gin.Default()

	// CORS
	r.Use(middleware.CORSMiddleware())

	// Static file serving
	r.Static("/uploads", cfg.UploadDir)
	r.Static("/static", "./static")

	// =====================
	// Public routes
	// =====================

	// Login
	r.POST("/api/login", func(c *gin.Context) {
		var req struct {
			Password string `json:"password" binding:"required"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			c.JSON(400, gin.H{"error": "password required"})
			return
		}

		if !authStore.ValidatePassword(req.Password) {
			authStore.RecordLogin(c.ClientIP(), c.GetHeader("User-Agent"), false)
			c.JSON(401, gin.H{"error": "invalid password"})
			return
		}

		session, err := authStore.CreateSession()
		if err != nil {
			c.JSON(500, gin.H{"error": "failed to create session"})
			return
		}
		
		authStore.RecordLogin(c.ClientIP(), c.GetHeader("User-Agent"), true)
		_ = store // unused but keep for stats

		// Set cookie (7 days)
		c.SetCookie(
			"session_token",
			session.Token,
			60*60*24*7,
			"/",
			"",
			false, // secure (set true in production with HTTPS)
			true,  // httpOnly
		)

		c.JSON(200, gin.H{
			"message":  "login success",
			"token":    session.Token,
			"expires":  session.ExpiresAt,
		})
	})

	// Logout
	r.POST("/api/logout", func(c *gin.Context) {
		token, _ := c.Cookie("session_token")
		if token != "" {
			authStore.DeleteSession(token)
		}
		c.SetCookie("session_token", "", -1, "/", "", false, true)
		c.JSON(200, gin.H{"message": "logged out"})
	})

	// Check auth status
	r.GET("/api/auth/status", func(c *gin.Context) {
		token, err := c.Cookie("session_token")
		if err != nil || token == "" {
			c.JSON(200, gin.H{"authenticated": false, "needs_setup": !authStore.IsSetup()})
			return
		}

		if authStore.ValidateSession(token) {
			c.JSON(200, gin.H{
				"authenticated": true,
				"expires":       authStore.GetSessionExpiry(token),
			})
		} else {
			c.JSON(200, gin.H{"authenticated": false, "needs_setup": !authStore.IsSetup()})
		}
	})

	// =====================
	// Protected API (session or API key)
	// =====================
	api := r.Group("/api")
	api.Use(middleware.SessionOrAPIKeyAuth())
	{
		api.POST("/upload", h.Upload)
		api.GET("/resources", h.List)
		api.DELETE("/resources/:id", h.Delete)
		api.POST("/resources/:id/move", h.MoveImage)
		
		// Folder routes
		api.GET("/folders", h.ListFolders)
	}

	// =====================
	// Admin routes (session auth)
	// =====================
	admin := r.Group("/admin")
	admin.Use(middleware.SessionAuth())
	{
		// List API keys
		admin.GET("/keys", func(c *gin.Context) {
			cfg.APIKeysMutex.RLock()
			keys := make([]config.APIKey, len(cfg.APIKeys))
			copy(keys, cfg.APIKeys)
			cfg.APIKeysMutex.RUnlock()
			c.JSON(200, gin.H{"keys": keys})
		})

		// Add API key (auto-generate with name)
		admin.POST("/keys", func(c *gin.Context) {
			var req struct {
				Name string `json:"name"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(400, gin.H{"error": "invalid request"})
				return
			}
			
			// Auto-generate 32-char key
			b := make([]byte, 16)
			rand.Read(b)
			key := hex.EncodeToString(b)
			
			name := req.Name
			if name == "" {
				name = "Key-" + key[:8]
			}
			
			cfg.AddAPIKey(key, name)
			c.JSON(200, gin.H{"key": key, "name": name, "message": "API key added"})
		})

		// Remove API key
		admin.DELETE("/keys", func(c *gin.Context) {
			var req struct {
				Key string `json:"key" binding:"required"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(400, gin.H{"error": "key required"})
				return
			}
			cfg.RemoveAPIKey(req.Key)
			c.JSON(200, gin.H{"message": "API key removed"})
		})

		// Change password
		admin.POST("/password", func(c *gin.Context) {
			var req struct {
				OldPassword string `json:"old_password" binding:"required"`
				NewPassword string `json:"new_password" binding:"required"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(400, gin.H{"error": "all fields required"})
				return
			}

			if !authStore.ValidatePassword(req.OldPassword) {
				c.JSON(401, gin.H{"error": "invalid old password"})
				return
			}

			if err := authStore.Setup(req.NewPassword); err != nil {
				c.JSON(500, gin.H{"error": "failed to update password"})
				return
			}

			// Invalidate all sessions
			authStore.InvalidateAllSessions()

			c.JSON(200, gin.H{"message": "password updated, all sessions invalidated"})
		})

		// Get/Set Base URL
		admin.GET("/baseurl", func(c *gin.Context) {
			c.JSON(200, gin.H{"baseurl": cfg.BaseURL})
		})

		admin.POST("/baseurl", func(c *gin.Context) {
			var req struct {
				BaseURL string `json:"baseurl"`
			}
			if err := c.ShouldBindJSON(&req); err != nil {
				c.JSON(400, gin.H{"error": "invalid request"})
				return
			}
			cfg.BaseURL = req.BaseURL
			c.JSON(200, gin.H{"message": "baseurl updated", "baseurl": cfg.BaseURL})
		})

		// Stats dashboard
		admin.GET("/stats", func(c *gin.Context) {
			loginCount, activeSessions := authStore.GetStats()
			resources := store.List()
			
			var totalSize int64
			for _, r := range resources {
				totalSize += r.Size
			}
			
			c.JSON(200, gin.H{
				"total_images":   len(resources),
				"total_size":      totalSize,
				"login_count":     loginCount,
				"active_sessions": activeSessions,
			})
		})

		// Login history
		admin.GET("/login-history", func(c *gin.Context) {
			history := authStore.GetLoginHistory(50)
			c.JSON(200, gin.H{"history": history})
		})

		// Folder routes (admin only)
		admin.POST("/folders", h.CreateFolder)
		admin.DELETE("/folders/:id", h.DeleteFolder)
	}

	// Web UI
	r.GET("/", func(c *gin.Context) {
		c.File("./static/index.html")
	})
	r.GET("/manage", func(c *gin.Context) {
		c.File("./static/index.html")
	})

	// Check if first run
	needsSetup := !authStore.IsSetup()

	if needsSetup {
		fmt.Println("\n⚠️  首次使用，请设置管理员密码：")
		fmt.Println("   export ADMIN_PASSWORD='your-password' && ./srm\n")
	}

	fmt.Printf("🚀 Server running on http://localhost:%s\n", cfg.Port)
	fmt.Printf("📁 Upload dir: %s\n", cfg.UploadDir)
	fmt.Printf("🔑 API Keys loaded: %d\n", len(cfg.APIKeys))

	r.Run(":" + cfg.Port)
}

func parseAPIKeys(keys string) []string {
	var result []string
	var current string
	for _, c := range keys {
		if c == ',' {
			if current != "" {
				result = append(result, current)
			}
			current = ""
		} else {
			current += string(c)
		}
	}
	if current != "" {
		result = append(result, current)
	}
	return result
}