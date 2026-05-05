package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func generateToken() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type User struct {
	ID        string `json:"id"`
	Username  string `json:"username"`
	Password  string `json:"-"`
	CreatedAt string `json:"created_at"`
}

type Session struct {
	ID        string `json:"id"`
	UserID    string `json:"user_id"`
	Token     string `json:"token"`
	ExpiresAt int64  `json:"expires_at"`
}

type LoginRecord struct {
	ID        string `json:"id"`
	Time      string `json:"time"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	Success   bool   `json:"success"`
}

type AuthStore struct {
	PasswordHash string              `json:"password_hash"`
	Users        map[string]User    `json:"users"`
	Sessions     map[string]Session `json:"sessions"`
	LoginHistory []LoginRecord       `json:"login_history"`
	Mutex        sync.RWMutex
	DBPath       string
}

func NewAuthStore(dbPath string) (*AuthStore, error) {
	s := &AuthStore{
		Users:    make(map[string]User),
		Sessions: make(map[string]Session),
		DBPath:   dbPath,
	}

	// Load existing data if file exists
	if data, err := os.ReadFile(dbPath); err == nil {
		if err := json.Unmarshal(data, s); err != nil {
			return nil, err
		}
	}

	return s, nil
}

func (s *AuthStore) Save() error {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.DBPath, data, 0644)
}

func (s *AuthStore) Setup(password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}

	s.Mutex.Lock()
	s.PasswordHash = string(hash)
	s.Users["admin"] = User{
		ID:        "admin",
		Username:  "admin",
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	s.Mutex.Unlock()

	return s.Save()
}

func (s *AuthStore) ValidatePassword(password string) bool {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return bcrypt.CompareHashAndPassword([]byte(s.PasswordHash), []byte(password)) == nil
}

func (s *AuthStore) CreateSession() (Session, error) {
	token := generateToken()
	session := Session{
		ID:        generateID(),
		UserID:    "admin",
		Token:     token,
		ExpiresAt: time.Now().Add(7 * 24 * time.Hour).Unix(), // 7 days
	}

	s.Mutex.Lock()
	s.Sessions[token] = session
	s.Mutex.Unlock()

	return session, s.Save()
}

func (s *AuthStore) RecordLogin(ip, userAgent string, success bool) {
	record := LoginRecord{
		ID:        generateID(),
		Time:      time.Now().Format(time.RFC3339),
		IP:        ip,
		UserAgent: userAgent,
		Success:   success,
	}

	s.Mutex.Lock()
	s.LoginHistory = append(s.LoginHistory, record)
	// Keep only last 100 records
	if len(s.LoginHistory) > 100 {
		s.LoginHistory = s.LoginHistory[len(s.LoginHistory)-100:]
	}
	s.Mutex.Unlock()

	s.Save()
}

func (s *AuthStore) GetLoginHistory(limit int) []LoginRecord {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	
	if limit > len(s.LoginHistory) {
		limit = len(s.LoginHistory)
	}
	
	result := make([]LoginRecord, limit)
	copy(result, s.LoginHistory[len(s.LoginHistory)-limit:])
	
	// Reverse to show most recent first
	for i, j := 0, len(result)-1; i < j; i, j = i+1, j-1 {
		result[i], result[j] = result[j], result[i]
	}
	
	return result
}

func (s *AuthStore) GetStats() (int64, int) {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	
	successCount := 0
	for _, r := range s.LoginHistory {
		if r.Success {
			successCount++
		}
	}
	
	return int64(successCount), len(s.Sessions)
}

func (s *AuthStore) ValidateSession(token string) bool {
	s.Mutex.RLock()
	session, ok := s.Sessions[token]
	s.Mutex.RUnlock()

	if !ok {
		return false
	}

	if time.Now().Unix() > session.ExpiresAt {
		s.DeleteSession(token)
		return false
	}

	return true
}

func (s *AuthStore) DeleteSession(token string) {
	s.Mutex.Lock()
	delete(s.Sessions, token)
	s.Mutex.Unlock()
	s.Save()
}

func (s *AuthStore) IsSetup() bool {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return s.PasswordHash != ""
}

func (s *AuthStore) GetSessionExpiry(token string) int64 {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	if session, ok := s.Sessions[token]; ok {
		return session.ExpiresAt
	}
	return 0
}

func (s *AuthStore) InvalidateAllSessions() {
	s.Mutex.Lock()
	s.Sessions = make(map[string]Session)
	s.Mutex.Unlock()
	s.Save()
}