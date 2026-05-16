package cookieauth
// Cookie-Based Authentication (Session Auth)
//
// Cara kerja:
// 1. Client login → server buat session ID → simpan di server → kirim cookie ke client
// 2. Browser otomatis mengirim cookie pada setiap request berikutnya
// 3. Server cari session ID dari cookie → validasi → izinkan akses
// 4. Logout → hapus session dari server & hapus cookie di client
//
// Kelebihan : Browser handle cookie otomatis, mudah diimplementasi untuk web app
// Kekurangan: Rentan CSRF (perlu CSRF token), tidak cocok untuk API/mobile app

package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html/template"
	"log"
	"net/http"
	"sync"
	"time"
)

// Session store (di produksi pakai Redis)
type Session struct {
	Username  string
	CreatedAt time.Time
}

type SessionStore struct {
	mu       sync.RWMutex
	sessions map[string]Session
}

var store = &SessionStore{
	sessions: make(map[string]Session),
}

func generateSessionID() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *SessionStore) Create(username string) string {
	id := generateSessionID()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sessions[id] = Session{Username: username, CreatedAt: time.Now()}
	return id
}

func (s *SessionStore) Get(id string) (Session, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	sess, ok := s.sessions[id]
	return sess, ok
}

func (s *SessionStore) Delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, id)
}

// "Database" user
var users = map[string]string{
	"alice": "password123",
	"bob":   "secret456",
}

const sessionCookieName = "session_id"

// ===== HELPERS =====

func getSessionFromRequest(r *http.Request) (Session, string, bool) {
	cookie, err := r.Cookie(sessionCookieName)
	if err != nil {
		return Session{}, "", false
	}
	sess, ok := store.Get(cookie.Value)
	return sess, cookie.Value, ok
}

// ===== HANDLERS =====

// GET /login → tampilkan form HTML
// POST /login → proses login
func loginHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		// Jika sudah login, redirect ke dashboard
		if _, _, ok := getSessionFromRequest(r); ok {
			http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
			return
		}
		renderLoginForm(w, "")
		return
	}

	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}

	r.ParseForm()
	username := r.FormValue("username")
	password := r.FormValue("password")

	storedPassword, exists := users[username]
	if !exists || storedPassword != password {
		renderLoginForm(w, "Username atau password salah!")
		return
	}

	// Buat session baru
	sessionID := store.Create(username)

	// Set cookie di browser
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionID,
		Path:     "/",
		MaxAge:   86400,   // 24 jam dalam detik
		HttpOnly: true,    // Tidak bisa diakses JavaScript (cegah XSS)
		Secure:   false,   // Set true jika pakai HTTPS di produksi
		SameSite: http.SameSiteLaxMode, // Proteksi CSRF dasar
	})

	http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
}

// GET /dashboard → halaman setelah login
func dashboardHandler(w http.ResponseWriter, r *http.Request) {
	sess, _, ok := getSessionFromRequest(r)
	if !ok {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	w.Header().Set("Content-Type", "text/html")
	fmt.Fprintf(w, `
<!DOCTYPE html>
<html>
<head><title>Dashboard</title></head>
<body>
  <h1>Selamat datang, %s!</h1>
  <p>Session dibuat: %s</p>
  <p>Ini halaman yang hanya bisa diakses setelah login.</p>
  <form method="POST" action="/logout">
    <button type="submit">Logout</button>
  </form>
</body>
</html>`, sess.Username, sess.CreatedAt.Format("02 Jan 2006 15:04:05"))
}

// GET /api/me → contoh API endpoint dengan cookie auth
func meHandler(w http.ResponseWriter, r *http.Request) {
	sess, _, ok := getSessionFromRequest(r)
	if !ok {
		http.Error(w, "Unauthorized", http.StatusUnauthorized)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"username": sess.Username,
	})
}

// POST /logout → hapus session & cookie
func logoutHandler(w http.ResponseWriter, r *http.Request) {
	_, sessionID, ok := getSessionFromRequest(r)
	if ok {
		store.Delete(sessionID) // hapus dari server
	}

	// Hapus cookie di browser dengan MaxAge = -1
	http.SetCookie(w, &http.Cookie{
		Name:   sessionCookieName,
		Value:  "",
		Path:   "/",
		MaxAge: -1,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func renderLoginForm(w http.ResponseWriter, errMsg string) {
	tmpl := `
<!DOCTYPE html>
<html>
<head><title>Login</title></head>
<body>
  <h1>Login</h1>
  {{if .Error}}<p style="color:red">{{.Error}}</p>{{end}}
  <form method="POST" action="/login">
    <label>Username: <input type="text" name="username"></label><br><br>
    <label>Password: <input type="password" name="password"></label><br><br>
    <button type="submit">Login</button>
  </form>
  <p>Coba: alice / password123</p>
</body>
</html>`
	t, _ := template.New("login").Parse(tmpl)
	w.Header().Set("Content-Type", "text/html")
	t.Execute(w, map[string]string{"Error": errMsg})
}

func main() {
	mux := http.NewServeMux()

	mux.HandleFunc("/login", loginHandler)
	mux.HandleFunc("/dashboard", dashboardHandler)
	mux.HandleFunc("/api/me", meHandler)
	mux.HandleFunc("/logout", logoutHandler)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
	})

	fmt.Println("Server berjalan di http://localhost:8003")
	fmt.Println("Buka browser → http://localhost:8003/login")
	fmt.Println("Login dengan: alice / password123")

	log.Fatal(http.ListenAndServe(":8003", mux))
}
