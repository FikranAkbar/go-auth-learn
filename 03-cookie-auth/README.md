# Cookie-Based Authentication (Session Auth)

## Apa itu Cookie-Based Auth?

Cookie-Based Auth (atau Session Auth) adalah metode autentikasi yang umum dipakai pada aplikasi web. Setelah login, server membuat **Session ID** yang disimpan di server, lalu dikirim ke browser melalui **cookie**. Browser akan otomatis menyertakan cookie tersebut pada setiap request berikutnya.

## Cara Kerja

```
Browser                                    Server
  │                                           │
  │  POST /login {username, password}    ───► │  1. Validasi credentials
  │                                           │  2. Buat Session ID acak
  │  ◄─── 302 Redirect + Set-Cookie ───      │  3. Simpan session di store
  │       session_id=abc123; HttpOnly         │
  │                                           │
  │  GET /dashboard                           │
  │  Cookie: session_id=abc123          ───► │  4. Baca cookie
  │  ◄─── 200 OK (halaman dashboard)  ───   │  5. Cari session di store
  │                                           │  6. Izinkan akses
  │                                           │
  │  POST /logout                             │
  │  Cookie: session_id=abc123          ───► │  7. Hapus session dari store
  │  ◄─── 302 Redirect + Set-Cookie ───      │  8. Hapus cookie (MaxAge=-1)
  │       session_id=; MaxAge=-1              │
```

## Anatomi Cookie

```go
http.SetCookie(w, &http.Cookie{
    Name:     "session_id",
    Value:    sessionID,
    Path:     "/",
    MaxAge:   86400,                   // expired dalam 24 jam
    HttpOnly: true,                    // ⚠️ tidak bisa diakses JavaScript → cegah XSS
    Secure:   true,                    // ⚠️ hanya dikirim via HTTPS (set di produksi)
    SameSite: http.SameSiteLaxMode,    // proteksi CSRF dasar
})
```

### Penjelasan atribut penting:

| Atribut | Nilai | Fungsi |
|---------|-------|--------|
| `HttpOnly` | `true` | Cookie tidak bisa dibaca oleh JavaScript → cegah XSS |
| `Secure` | `true` | Cookie hanya dikirim via HTTPS → cegah sniffing |
| `SameSite` | `Lax` / `Strict` | Batasi pengiriman cookie lintas situs → cegah CSRF |
| `MaxAge` | detik | Expired otomatis; `-1` = hapus cookie sekarang |

## Flow Diagram

```
/login (POST)
  │
  ├─ Credentials salah → tampilkan form + pesan error
  │
  └─ Credentials benar
        │
        ├─ Generate Session ID (crypto/rand → hex)
        ├─ Simpan ke SessionStore: {username, createdAt}
        ├─ Set-Cookie: session_id=<ID>; HttpOnly; SameSite=Lax
        └─ Redirect ke /dashboard

/dashboard (GET)
  │
  ├─ Tidak ada cookie → redirect ke /login
  ├─ Session ID tidak ada di store → redirect ke /login
  └─ Valid → tampilkan halaman dashboard

/logout (POST)
  │
  ├─ Hapus session dari store (server-side)
  ├─ Set-Cookie: session_id=; MaxAge=-1 (hapus dari browser)
  └─ Redirect ke /login
```

## Struktur Kode

```
03-cookie-auth/
└── main.go
    ├── Session (struct)              → data session: username, createdAt
    ├── SessionStore (struct)         → in-memory store dengan mutex
    │   ├── Create()                  → buat session baru, return ID
    │   ├── Get()                     → ambil session by ID
    │   └── Delete()                  → hapus session (logout)
    ├── getSessionFromRequest()       → helper: baca cookie → ambil session
    ├── loginHandler()                → GET tampilkan form, POST proses login
    ├── dashboardHandler()            → halaman protected, cek session dulu
    ├── meHandler()                   → /api/me contoh API endpoint
    ├── logoutHandler()               → hapus session + cookie
    └── renderLoginForm()             → render HTML form dengan html/template
```

## Cara Menjalankan

```bash
go run ./03-cookie-auth/
# Server di: http://localhost:8003
```

Buka browser dan kunjungi `http://localhost:8003/login`

> Gunakan browser karena cookie dikelola otomatis oleh browser. Untuk curl, perlu flag `-c` dan `-b` untuk cookie jar.

## Cara Test

**Via Browser (direkomendasikan):**
1. Buka `http://localhost:8003/login`
2. Login dengan `alice` / `password123`
3. Perhatikan redirect ke `/dashboard`
4. Coba akses langsung `/dashboard` — berhasil karena cookie ada
5. Klik Logout
6. Coba akses `/dashboard` lagi — redirect ke login

**Via curl:**
```bash
# Login → simpan cookie ke file
curl -X POST http://localhost:8003/login \
  -H "Content-Type: application/x-www-form-urlencoded" \
  -d "username=alice&password=password123" \
  -c /tmp/cookies.txt \
  -L  # ikuti redirect

# Akses API dengan cookie yang tersimpan
curl http://localhost:8003/api/me \
  -b /tmp/cookies.txt

# Logout
curl -X POST http://localhost:8003/logout \
  -b /tmp/cookies.txt \
  -c /tmp/cookies.txt \
  -L
```

## Kelebihan & Kekurangan

| Kelebihan | Kekurangan |
|-----------|------------|
| Browser handle cookie otomatis | Rentan **CSRF** (perlu CSRF token) |
| Mudah diimplementasi untuk web app | Tidak cocok untuk API / mobile app |
| Session bisa di-revoke kapan saja | Server harus menyimpan semua session |
| User familiar dengan flow login/logout | Butuh shared storage untuk multi-server |

## Serangan yang Perlu Diwaspadai

### XSS (Cross-Site Scripting)
Dicegah dengan `HttpOnly: true` → JavaScript tidak bisa baca cookie

### CSRF (Cross-Site Request Forgery)
Dicegah dengan `SameSite: Lax/Strict` + CSRF token pada form penting

### Session Fixation
Selalu **buat session ID baru** setelah login berhasil (jangan reuse ID lama)

### Session Hijacking
Dicegah dengan `Secure: true` (HTTPS only) + session expiry yang pendek

## Kapan Digunakan?

- Web application traditional (server-side rendered)
- Aplikasi yang butuh "ingat saya" (remember me)
- Saat kemampuan revoke session langsung sangat penting
- Aplikasi yang target user-nya adalah browser (bukan mobile/API)
