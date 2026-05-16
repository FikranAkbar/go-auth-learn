package main
// JWT Authentication (JSON Web Token)
//
// Cara kerja:
// 1. Client login → server buat JWT (signed token) → kirim ke client
// 2. JWT berisi: Header.Payload.Signature
//    - Header: algoritma signing (HS256)
//    - Payload: claims (user info, expiry, dll) — BISA DIBACA SIAPAPUN!
//    - Signature: HMAC(header+payload, secretKey) — untuk verifikasi integritas
// 3. Client simpan JWT (localStorage / cookie)
// 4. Setiap request, kirim JWT di header "Authorization: Bearer <jwt>"
// 5. Server VERIFIKASI signature → tidak perlu lookup ke DB!
//
// Kelebihan : Stateless (scalable), self-contained, cocok untuk microservice
// Kekurangan: Tidak bisa di-revoke sebelum expired (kecuali pakai blacklist),
//             payload bisa dibaca (jangan simpan data sensitif di payload!)
//
// Jalankan dulu: go get github.com/golang-jwt/jwt/v5

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Secret key untuk signing JWT (di produksi: gunakan env variable, min 256-bit)
var jwtSecret = []byte("rahasia-super-aman-ganti-ini-di-produksi")

// Custom claims — data yang disimpan di dalam JWT
type Claims struct {
	Username string `json:"username"`
	Role     string `json:"role"`
	jwt.RegisteredClaims         // standard claims: iss, sub, exp, iat, dll
}

// "Database" user
var users = map[string]struct {
	Password string
	Role     string
}{
	"alice": {"password123", "admin"},
	"bob":   {"secret456", "user"},
}

// ===== JWT HELPERS =====

// Buat JWT baru
func generateJWT(username, role string) (string, error) {
	claims := Claims{
		Username: username,
		Role:     role,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "go-auth-learn",
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)), // expired 15 menit
		},
	}

	// Buat token dengan algoritma HS256
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	// Sign dengan secret key
	return token.SignedString(jwtSecret)
}

// Verifikasi dan parse JWT
func verifyJWT(tokenString string) (*Claims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (interface{}, error) {
		// Pastikan algoritma yang dipakai sesuai ekspektasi (cegah algorithm confusion attack)
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return jwtSecret, nil
	})

	if err != nil {
		return nil, err
	}

	claims, ok := token.Claims.(*Claims)
	if !ok || !token.Valid {
		return nil, errors.New("invalid token")
	}

	return claims, nil
}

// ===== MIDDLEWARE =====

func jwtMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		authHeader := r.Header.Get("Authorization")
		if authHeader == "" {
			http.Error(w, "Authorization header required", http.StatusUnauthorized)
			return
		}

		parts := strings.SplitN(authHeader, " ", 2)
		if len(parts) != 2 || parts[0] != "Bearer" {
			http.Error(w, "Format: Bearer <jwt_token>", http.StatusBadRequest)
			return
		}

		claims, err := verifyJWT(parts[1])
		if err != nil {
			http.Error(w, "Token invalid: "+err.Error(), http.StatusUnauthorized)
			return
		}

		// Teruskan claims ke handler
		r.Header.Set("X-Username", claims.Username)
		r.Header.Set("X-Role", claims.Role)
		next(w, r)
	}
}

// Middleware untuk cek role (contoh role-based access control / RBAC)
func requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
	return jwtMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Role") != role {
			http.Error(w, "Forbidden: kamu tidak punya akses ke resource ini", http.StatusForbidden)
			return
		}
		next(w, r)
	})
}

// ===== HANDLERS =====

// POST /login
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

	user, exists := users[body.Username]
	if !exists || user.Password != body.Password {
		http.Error(w, "Invalid credentials", http.StatusUnauthorized)
		return
	}

	tokenString, err := generateJWT(body.Username, user.Role)
	if err != nil {
		http.Error(w, "Gagal membuat token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"token":      tokenString,
		"expires_in": "15 menit",
		"note":       "Decode payload di https://jwt.io untuk lihat isinya!",
	})
}

// GET /profile → semua user yang sudah login
func profileHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"username": r.Header.Get("X-Username"),
		"role":     r.Header.Get("X-Role"),
		"message":  "Data profil berhasil diambil",
	})
}

// GET /admin → hanya user dengan role "admin"
func adminHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"message": "Selamat datang Admin! Ini halaman rahasia.",
	})
}

// GET /decode → decode JWT tanpa verifikasi (untuk belajar)
func decodeHandler(w http.ResponseWriter, r *http.Request) {
	tokenString := r.URL.Query().Get("token")
	if tokenString == "" {
		http.Error(w, "Query param 'token' required", http.StatusBadRequest)
		return
	}

	// Parse TANPA verifikasi signature (untuk edukasi saja!)
	token, _, err := new(jwt.Parser).ParseUnverified(tokenString, &Claims{})
	if err != nil {
		http.Error(w, "Gagal parse token: "+err.Error(), http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"header":  token.Header,
		"claims":  token.Claims,
		"warning": "Payload JWT bisa dibaca siapapun! Jangan simpan password/data sensitif di sini.",
	})
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/login", loginHandler)
	mux.HandleFunc("/profile", jwtMiddleware(profileHandler))
	mux.HandleFunc("/admin", requireRole("admin", adminHandler))
	mux.HandleFunc("/decode", decodeHandler) // debug/edukasi

	fmt.Println("Server berjalan di http://localhost:8004")
	fmt.Println()
	fmt.Println("Cara test:")
	fmt.Println(`  1. Login sebagai alice (admin):`)
	fmt.Println(`     curl -X POST http://localhost:8004/login -H "Content-Type: application/json" -d '{"username":"alice","password":"password123"}'`)
	fmt.Println(`  2. Akses profile dengan JWT:`)
	fmt.Println(`     curl http://localhost:8004/profile -H "Authorization: Bearer JWT_TOKEN"`)
	fmt.Println(`  3. Akses admin (hanya alice yang bisa):`)
	fmt.Println(`     curl http://localhost:8004/admin -H "Authorization: Bearer JWT_TOKEN"`)
	fmt.Println(`  4. Decode JWT (lihat isinya):`)
	fmt.Println(`     curl "http://localhost:8004/decode?token=JWT_TOKEN"`)

	log.Fatal(http.ListenAndServe(":8004", mux))
}
