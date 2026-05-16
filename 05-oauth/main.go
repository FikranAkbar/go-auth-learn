package main
// OAuth2 Authentication (menggunakan GitHub sebagai provider)
//
// Cara kerja OAuth2 (Authorization Code Flow):
// 1. User klik "Login dengan GitHub"
// 2. Server redirect user ke GitHub dengan client_id & scope
// 3. User login & setuju di GitHub
// 4. GitHub redirect balik ke callback URL dengan "authorization code"
// 5. Server tukar "authorization code" dengan "access token" (server-to-server)
// 6. Server pakai access token untuk ambil data user dari GitHub API
// 7. Server buat session/JWT untuk user
//
// SETUP GITHUB OAUTH APP:
// 1. Buka https://github.com/settings/developers → "New OAuth App"
// 2. Application name: go-auth-learn
// 3. Homepage URL: http://localhost:8005
// 4. Authorization callback URL: http://localhost:8005/auth/github/callback
// 5. Copy Client ID dan Client Secret ke variabel di bawah
//
// Jalankan dulu: go get golang.org/x/oauth2

package main

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/github"
)

// Ambil dari env variable (jangan hardcode di kode!)
// Set dengan: export GITHUB_CLIENT_ID=xxx GITHUB_CLIENT_SECRET=yyy
var githubOauthConfig = &oauth2.Config{
	ClientID:     getEnv("GITHUB_CLIENT_ID", "YOUR_GITHUB_CLIENT_ID"),
	ClientSecret: getEnv("GITHUB_CLIENT_SECRET", "YOUR_GITHUB_CLIENT_SECRET"),
	RedirectURL:  "http://localhost:8005/auth/github/callback",
	Scopes:       []string{"read:user", "user:email"}, // data yang diminta dari user
	Endpoint:     github.Endpoint,
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}

// State store: untuk mencegah CSRF attack pada OAuth flow
// Di produksi pakai Redis dengan TTL pendek
var stateStore = map[string]time.Time{}

func generateState() string {
	b := make([]byte, 16)
	rand.Read(b)
	state := base64.URLEncoding.EncodeToString(b)
	stateStore[state] = time.Now().Add(5 * time.Minute)
	return state
}

func validateState(state string) bool {
	expiry, ok := stateStore[state]
	if !ok {
		return false
	}
	delete(stateStore, state)
	return time.Now().Before(expiry)
}

// Data user dari GitHub API
type GitHubUser struct {
	ID        int    `json:"id"`
	Login     string `json:"login"`   // username GitHub
	Name      string `json:"name"`
	Email     string `json:"email"`
	AvatarURL string `json:"avatar_url"`
}

// ===== HANDLERS =====

// GET / → halaman utama dengan tombol login
func homeHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprint(w, `
<!DOCTYPE html>
<html>
<head><title>OAuth2 Demo</title></head>
<body>
  <h1>OAuth2 dengan GitHub</h1>
  <p>Klik tombol di bawah untuk login menggunakan akun GitHub kamu.</p>
  <a href="/auth/github/login">
    <button>Login dengan GitHub</button>
  </a>
</body>
</html>`)
}

// GET /auth/github/login → redirect ke GitHub
func githubLoginHandler(w http.ResponseWriter, r *http.Request) {
	// Generate state untuk proteksi CSRF
	state := generateState()

	// Buat URL redirect ke GitHub dengan parameter OAuth
	authURL := githubOauthConfig.AuthCodeURL(state, oauth2.AccessTypeOnline)

	fmt.Printf("[DEBUG] Redirect ke GitHub: %s\n\n", authURL)
	http.Redirect(w, r, authURL, http.StatusTemporaryRedirect)
}

// GET /auth/github/callback → GitHub redirect ke sini setelah user setuju
func githubCallbackHandler(w http.ResponseWriter, r *http.Request) {
	// 1. Ambil state dan code dari query parameter
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")

	// 2. Validasi state (cegah CSRF)
	if !validateState(state) {
		http.Error(w, "Invalid atau expired state parameter (kemungkinan CSRF attack)", http.StatusBadRequest)
		return
	}

	// 3. Tukar authorization code dengan access token
	//    Ini dilakukan server-to-server (aman, tidak terlihat user)
	token, err := githubOauthConfig.Exchange(context.Background(), code)
	if err != nil {
		http.Error(w, "Gagal tukar code dengan token: "+err.Error(), http.StatusInternalServerError)
		return
	}

	fmt.Printf("[DEBUG] Access token didapat: %s...\n\n", token.AccessToken[:10])

	// 4. Pakai access token untuk ambil data user dari GitHub API
	client := githubOauthConfig.Client(context.Background(), token)
	resp, err := client.Get("https://api.github.com/user")
	if err != nil {
		http.Error(w, "Gagal ambil data user dari GitHub", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	var githubUser GitHubUser
	if err := json.NewDecoder(resp.Body).Decode(&githubUser); err != nil {
		http.Error(w, "Gagal decode data user", http.StatusInternalServerError)
		return
	}

	// 5. Di sini kamu bisa:
	//    - Simpan user ke database (upsert berdasarkan githubUser.ID)
	//    - Buat JWT atau session untuk user
	//    - Redirect ke dashboard

	// Untuk demo: tampilkan data user
	w.Header().Set("Content-Type", "text/html")
	fmt.Fprintf(w, `
<!DOCTYPE html>
<html>
<head><title>Login Berhasil</title></head>
<body>
  <h1>Login Berhasil via GitHub!</h1>
  <img src="%s" width="100" style="border-radius:50%%">
  <h2>%s</h2>
  <p><strong>GitHub ID:</strong> %d</p>
  <p><strong>Username:</strong> %s</p>
  <p><strong>Email:</strong> %s</p>
  <hr>
  <p><em>Di produksi: simpan user ke DB, buat JWT/session, redirect ke dashboard</em></p>
  <a href="/">Kembali</a>
</body>
</html>`, githubUser.AvatarURL, githubUser.Name, githubUser.ID, githubUser.Login, githubUser.Email)
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/", homeHandler)
	mux.HandleFunc("/auth/github/login", githubLoginHandler)
	mux.HandleFunc("/auth/github/callback", githubCallbackHandler)

	fmt.Println("Server berjalan di http://localhost:8005")
	fmt.Println()
	fmt.Println("SETUP YANG DIBUTUHKAN:")
	fmt.Println("  1. Buka https://github.com/settings/developers → New OAuth App")
	fmt.Println("  2. Callback URL: http://localhost:8005/auth/github/callback")
	fmt.Println("  3. Set env variable:")
	fmt.Println("     export GITHUB_CLIENT_ID=your_client_id")
	fmt.Println("     export GITHUB_CLIENT_SECRET=your_client_secret")
	fmt.Println("  4. Buka http://localhost:8005 di browser")

	log.Fatal(http.ListenAndServe(":8005", mux))
}
