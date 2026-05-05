package config

import (
	"os"
	"sync"
)

type APIKey struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Created string `json:"created"`
}

type Config struct {
	Port          string
	UploadDir     string
	DBPath        string
	AuthDBPath    string
	AllowedExts   []string
	MaxFileSize   int64
	APIKeys       []APIKey
	APIKeysMutex  sync.RWMutex
	AdminPassword string
	APIKeysEnv    string // raw env value
	BaseURL       string // for copying image URLs
}

var GlobalConfig *Config
var GlobalAuthStore interface {
	ValidateSession(token string) bool
}

func Load() *Config {
	uploadDir := os.Getenv("UPLOAD_DIR")
	if uploadDir == "" {
		uploadDir = "./uploads"
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "./data/resources.json"
	}

	authDBPath := os.Getenv("AUTH_DB_PATH")
	if authDBPath == "" {
		authDBPath = "./data/auth.json"
	}

	adminPassword := os.Getenv("ADMIN_PASSWORD")
	apiKeysEnv := os.Getenv("API_KEYS")

	port := os.Getenv("PORT")
	if port == "" {
		port = "10097"
	}

	cfg := &Config{
		Port:          port,
		UploadDir:     uploadDir,
		DBPath:        dbPath,
		AuthDBPath:    authDBPath,
		AllowedExts:   []string{".jpg", ".jpeg", ".png", ".gif", ".webp", ".svg", ".ico", ".bmp"},
		MaxFileSize:   10 * 1024 * 1024, // 10MB
		APIKeys:       []APIKey{},
		AdminPassword: adminPassword,
		APIKeysEnv:    apiKeysEnv,
		BaseURL:       os.Getenv("BASE_URL"),
	}

	// Load API keys from env (comma separated)
	if keys := os.Getenv("API_KEYS"); keys != "" {
		for _, k := range parseAPIKeys(keys) {
			cfg.APIKeys = append(cfg.APIKeys, APIKey{Key: k, Name: k[:8] + "...", Created: ""})
		}
	}

	GlobalConfig = cfg
	return cfg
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

func (c *Config) AddAPIKey(key, name string) {
	c.APIKeysMutex.Lock()
	defer c.APIKeysMutex.Unlock()
	c.APIKeys = append(c.APIKeys, APIKey{Key: key, Name: name})
}

func (c *Config) RemoveAPIKey(key string) {
	c.APIKeysMutex.Lock()
	defer c.APIKeysMutex.Unlock()
	for i, k := range c.APIKeys {
		if k.Key == key {
			c.APIKeys = append(c.APIKeys[:i], c.APIKeys[i+1:]...)
			return
		}
	}
}

func (c *Config) ValidateAPIKey(key string) bool {
	c.APIKeysMutex.RLock()
	defer c.APIKeysMutex.RUnlock()
	for _, k := range c.APIKeys {
		if k.Key == key {
			return true
		}
	}
	return false
}