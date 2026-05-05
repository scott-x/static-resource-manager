package storage

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"time"
)

func generateID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type Resource struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Path      string    `json:"path"`
	URL       string    `json:"url"`
	Size      int64     `json:"size"`
	MIMEType  string    `json:"mime_type"`
	Ext       string    `json:"ext"`
	Folder    string    `json:"folder"`
	CreatedAt time.Time `json:"created_at"`
}

type Folder struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	CreatedAt string `json:"created_at"`
}

type Store struct {
	Resources map[string]Resource `json:"resources"`
	Folders   map[string]Folder   `json:"folders"`
	Mutex     sync.RWMutex
	DBPath    string
}

func NewStore(dbPath string) (*Store, error) {
	s := &Store{
		Resources: make(map[string]Resource),
		Folders:   make(map[string]Folder),
		DBPath:    dbPath,
	}

	// Ensure directory exists
	dir := filepath.Dir(dbPath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	// Load existing data
	if data, err := os.ReadFile(dbPath); err == nil {
		json.Unmarshal(data, &s.Resources)
	}

	return s, nil
}

func (s *Store) Save() error {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()

	data, err := json.MarshalIndent(s.Resources, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(s.DBPath, data, 0644)
}

func (s *Store) Add(r Resource) error {
	s.Mutex.Lock()
	s.Resources[r.ID] = r
	s.Mutex.Unlock()

	return s.Save()
}

func (s *Store) Get(id string) (Resource, bool) {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	r, ok := s.Resources[id]
	return r, ok
}

func (s *Store) Delete(id string) error {
	s.Mutex.Lock()
	delete(s.Resources, id)
	s.Mutex.Unlock()

	return s.Save()
}

func (s *Store) Update(r Resource) error {
	s.Mutex.Lock()
	s.Resources[r.ID] = r
	s.Mutex.Unlock()

	return s.Save()
}

func (s *Store) List() []Resource {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()

	result := make([]Resource, 0, len(s.Resources))
	for _, r := range s.Resources {
		result = append(result, r)
	}
	return result
}

func (s *Store) ListByFolder(folder string) []Resource {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()

	result := make([]Resource, 0)
	for _, r := range s.Resources {
		if r.Folder == folder {
			result = append(result, r)
		}
	}
	return result
}

func (s *Store) ListFolders() []Folder {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()

	result := make([]Folder, 0, len(s.Folders))
	for _, f := range s.Folders {
		result = append(result, f)
	}
	return result
}

func (s *Store) CreateFolder(name string) Folder {
	f := Folder{
		ID:        generateID(),
		Name:      name,
		CreatedAt: time.Now().Format(time.RFC3339),
	}
	s.Mutex.Lock()
	s.Folders[f.ID] = f
	s.Mutex.Unlock()
	s.Save()
	return f
}

func (s *Store) DeleteFolder(id string) error {
	// Move all resources in this folder to root
	s.Mutex.Lock()
	for _, r := range s.Resources {
		if r.Folder == id {
			r.Folder = ""
			s.Resources[r.ID] = r
		}
	}
	delete(s.Folders, id)
	s.Mutex.Unlock()
	return s.Save()
}