package middleware

import (
	"net/http"
	"strings"

	"static-resource-manager/internal/config"

	"github.com/gin-gonic/gin"
)

// SessionOrAPIKeyAuth checks for valid session or API key
func SessionOrAPIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if auth == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing authorization"})
			c.Abort()
			return
		}

		// Check session token (header with "Session " prefix)
		if strings.HasPrefix(auth, "Session ") {
			token := strings.TrimPrefix(auth, "Session ")
			if config.GlobalAuthStore != nil && config.GlobalAuthStore.ValidateSession(token) {
				c.Set("user_id", "admin")
				c.Set("auth_type", "session")
				c.Next()
				return
			}
		}

		// Check API key (Bearer or raw)
		key := auth
		if strings.HasPrefix(auth, "Bearer ") {
			key = strings.TrimPrefix(auth, "Bearer ")
		}

		if config.GlobalConfig.ValidateAPIKey(key) {
			c.Set("api_key", key)
			c.Set("auth_type", "api_key")
			c.Next()
			return
		}

		c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization"})
		c.Abort()
	}
}

// SessionAuth checks for valid session token only
func SessionAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		// Check cookie first
		token, err := c.Cookie("session_token")
		if err == nil && token != "" && config.GlobalAuthStore != nil && config.GlobalAuthStore.ValidateSession(token) {
			c.Set("user_id", "admin")
			c.Next()
			return
		}

		// Check header
		auth := c.GetHeader("Authorization")
		if strings.HasPrefix(auth, "Session ") {
			token = strings.TrimPrefix(auth, "Session ")
			if config.GlobalAuthStore != nil && config.GlobalAuthStore.ValidateSession(token) {
				c.Set("user_id", "admin")
				c.Next()
				return
			}
		}

		c.JSON(http.StatusUnauthorized, gin.H{"error": "unauthorized"})
		c.Abort()
	}
}

// APIKeyAuth checks for valid API key
func APIKeyAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		auth := c.GetHeader("Authorization")
		if auth == "" {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "missing API key"})
			c.Abort()
			return
		}

		// Support "Bearer <key>" or just "<key>"
		key := auth
		if strings.HasPrefix(auth, "Bearer ") {
			key = strings.TrimPrefix(auth, "Bearer ")
		}

		if !config.GlobalConfig.ValidateAPIKey(key) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "invalid API key"})
			c.Abort()
			return
		}

		c.Set("api_key", key)
		c.Next()
	}
}

// CORSMiddleware handles CORS
func CORSMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "GET, POST, DELETE, OPTIONS")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}