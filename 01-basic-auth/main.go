// Basic Authentication
//
// Cara kerja:
// 1. Client mengirim request dengan header "Authorization: Basic <base64(username:password)>"
// 2. Server mendecode base64 dan memvalidasi username & password
// 3. Jika valid → akses diberikan, jika tidak → 401 Unauthorized
//
// Kelebihan : Simple, built-in di semua HTTP client
// Kekurangan: Password dikirim setiap request (harus pakai HTTPS!), tidak ada "logout"

package main

import (
	"encoding/base64"
	"fmt"
	"log"
	"net/http"
	"strings"
)

// "database" user sederhana (di produksi pakai database + hashing bcrypt!)
var users = map[string]string{
	"alice": "password123",
	"bob":   "secret456",
}

// Middleware: cek Basic Auth sebelum handler utama dijalankan
func basicAuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Ambil header Authorization
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			// Minta browser menampilkan dialog login
			w.Header().Set("WWW-Authenticate", `Basic realm="Restricted Area"`)
			http.Error(w, "Authorization required", http.StatusUnauthorized)
			return
		}

		// Format: "Basic <base64string>"
		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Basic" {
			http.Error(w, "Invalid authorization format", http.StatusBadRequest)
			return
		}

		// Decode base64 → "username:password"
		decoded, err := base64.StdEncoding.DecodeString(parts[1])
		if err != nil {
			http.Error(w, "Invalid base64 encoding", http.StatusBadRequest)
			return
		}

		credentials := strings.SplitN(string(decoded), ":", 2)
		if len(credentials) != 2 {
			http.Error(w, "Invalid credentials format", http.StatusBadRequest)
			return
		}

		username, password := credentials[0], credentials[1]

		// Validasi username & password
		storedPassword, exists := users[username]
		if !exists || storedPassword != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="Restricted Area"`)
			http.Error(w, "Invalid username or password", http.StatusUnauthorized)
			return
		}

		// Simpan username ke context request agar handler bisa pakai
		r.Header.Set("X-Username", username) // cara sederhana, produksi pakai context.WithValue
		next(w, r)
	}
}

// Handler untuk route yang dilindungi
func protectedHandler(w http.ResponseWriter, r *http.Request) {
	username := r.Header.Get("X-Username")
	fmt.Fprintf(w, "Halo, %s! Kamu berhasil login dengan Basic Auth.\n", username)
}

// Handler publik, tidak perlu auth
func publicHandler(w http.ResponseWriter, r *http.Request) {
	fmt.Fprintln(w, "Ini halaman publik, siapapun bisa akses.")
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/public", publicHandler)
	mux.HandleFunc("/protected", basicAuthMiddleware(protectedHandler))

	fmt.Println("Server berjalan di http://localhost:8001")
	fmt.Println()
	fmt.Println("Cara test:")
	fmt.Println(`  curl http://localhost:8001/public`)
	fmt.Println(`  curl -u alice:password123 http://localhost:8001/protected`)
	fmt.Println(`  curl -u alice:salah http://localhost:8001/protected`)

	log.Fatal(http.ListenAndServe(":8001", mux))
}
