package tokenauth
// Token Authentication (API Key / Bearer Token)
//
// Cara kerja:
// 1. Client login → server generate token acak → simpan token di server (DB/cache)
// 2. Client menyimpan token
// 3. Setiap request, client kirim header "Authorization: Bearer <token>"
// 4. Server cari token di storage → jika ada → izinkan akses
// 5. Logout → hapus token dari storage
//
// Kelebihan : Stateful (bisa di-revoke kapan saja), sederhana
// Kekurangan: Server harus menyimpan semua token (memori/DB), tidak scalable untuk microservice

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Token store: menyimpan token → info user (di produksi pakai Redis)
type TokenStore struct {
	mu     sync.RWMutex
	tokens map[string]TokenData
}

type TokenData struct {
	Username  string
	CreatedAt time.Time
	ExpiresAt time.Time
}

var store = &TokenStore{
	tokens: make(map[string]TokenData),
}

// Generate token acak 32 byte (64 karakter hex)
func generateToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// Simpan token baru
func (s *TokenStore) Save(token, username string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.tokens[token] = TokenData{
		Username:  username,
		CreatedAt: time.Now(),
		ExpiresAt: time.Now().Add(ttl),
	}
}

// Cari token, return user jika valid dan belum expired
func (s *TokenStore) Get(token string) (TokenData, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	data, exists := s.tokens[token]
	if !exists {
		return TokenData{}, false
	}
	if time.Now().After(data.ExpiresAt) {
		return TokenData{}, false // expired
	}
	return data, true
}

// Hapus token (logout)
func (s *TokenStore) Delete(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.tokens, token)
}

// "Database" user
var users = map[string]string{
	"alice": "password123",
	"bob":   "secret456",
}

// ===== HANDLERS =====

// POST /login → validate credentials → return token
func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "Invalid request body", http.StatusBadRequest)
		return
	}

	storedPassword, exists := users[body.Username]
	if !exists || storedPassword != body.Password {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	// Generate dan simpan token
	token, err := generateToken()
	if err != nil {
		http.Error(w, "Internal server error", http.StatusInternalServerError)
		return
	}
	store.Save(token, body.Username, 24*time.Hour) // token berlaku 24 jam

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"token":   token,
		"message": "Login berhasil",
	})
}

// Middleware: cek Bearer token
func tokenAuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Authorization header required", http.StatusUnauthorized)
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			http.Error(w, "Format: Bearer <token>", http.StatusBadRequest)
			return
		}

		token := parts[1]
		data, valid := store.Get(token)
		if !valid {
			http.Error(w, "Token invalid atau sudah expired", http.StatusUnauthorized)
			return
		}

		r.Header.Set("X-Username", data.Username)
		r.Header.Set("X-Token", token) // untuk logout
		next(w, r)
	}
}

// GET /profile → resource yang dilindungi
func profileHandler(w http.ResponseWriter, r *http.Request) {
	username := r.Header.Get("X-Username")
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"username": username,
		"message":  "Ini data profil kamu",
	})
}

// POST /logout → hapus token dari store
func logoutHandler(w http.ResponseWriter, r *http.Request) {
	token := r.Header.Get("X-Token")
	store.Delete(token)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Logout berhasil, token dihapus",
	})
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/login", loginHandler)
	mux.HandleFunc("/profile", tokenAuthMiddleware(profileHandler))
	mux.HandleFunc("/logout", tokenAuthMiddleware(logoutHandler))

	fmt.Println("Server berjalan di http://localhost:8002")
	fmt.Println()
	fmt.Println("Cara test:")
	fmt.Println(`  1. Login:`)
	fmt.Println(`     curl -X POST http://localhost:8002/login -H "Content-Type: application/json" -d '{"username":"alice","password":"password123"}'`)
	fmt.Println(`  2. Akses profile (ganti TOKEN dengan token dari step 1):`)
	fmt.Println(`     curl http://localhost:8002/profile -H "Authorization: Bearer TOKEN"`)
	fmt.Println(`  3. Logout:`)
	fmt.Println(`     curl -X POST http://localhost:8002/logout -H "Authorization: Bearer TOKEN"`)

	log.Fatal(http.ListenAndServe(":8002", mux))
}
