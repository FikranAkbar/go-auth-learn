# OAuth2 Authentication

## Apa itu OAuth2?

OAuth2 adalah protokol **otorisasi** (bukan autentikasi) yang memungkinkan aplikasi kamu mengakses resource milik user di layanan pihak ketiga (GitHub, Google, dll) **tanpa tahu password user**. Dalam konteks login, OAuth2 digunakan untuk "Login dengan GitHub/Google/dll".

> **Penting:** OAuth2 secara teknis adalah protokol **otorisasi**. Untuk autentikasi, digunakan ekstensinya yaitu **OpenID Connect (OIDC)** yang menambahkan ID Token (JWT) ke atas OAuth2.

## Aktor dalam OAuth2

| Aktor | Contoh | Peran |
|-------|--------|-------|
| **Resource Owner** | User | Pemilik data, yang memberikan izin |
| **Client** | Aplikasi Go kita | Aplikasi yang minta akses |
| **Authorization Server** | GitHub | Server yang issue token setelah user setuju |
| **Resource Server** | GitHub API | Server yang menyimpan data user |

## Authorization Code Flow (yang diimplementasikan)

```
User          App (Client)                GitHub (Auth Server)       GitHub API
  │                │                              │                       │
  │  Klik Login    │                              │                       │
  │ ─────────────► │                              │                       │
  │                │  Redirect ke GitHub          │                       │
  │                │  ?client_id=xxx              │                       │
  │                │  &redirect_uri=callback      │                       │
  │                │  &state=random123            │                       │
  │ ◄─────────────────────────────────────────── │                       │
  │                │                              │                       │
  │  User login & setuju di GitHub               │                       │
  │ ─────────────────────────────────────────── ►│                       │
  │                │                              │                       │
  │  Redirect balik ke callback                  │                       │
  │  ?code=auth_code&state=random123             │                       │
  │ ◄─────────────────────────────────────────── │                       │
  │                │                              │                       │
  │                │  POST /login/oauth/access_token                      │
  │                │  {code, client_id, client_secret}                    │
  │                │ ─────────────────────────────►│                       │
  │                │  ◄─── {access_token: "gho..."} ─                    │
  │                │                              │                       │
  │                │  GET /user                   │                       │
  │                │  Authorization: Bearer gho.. │ ──────────────────── ►│
  │                │  ◄─── {id, login, name, email} ────────────────────  │
  │                │                              │                       │
  │  Tampilkan     │                              │                       │
  │  data user     │                              │                       │
  │ ◄─────────────-│                              │                       │
```

## Kenapa Ada Parameter `state`?

Parameter `state` adalah string acak yang dibuat sebelum redirect ke GitHub dan diverifikasi setelah callback. Ini mencegah **CSRF attack**:

```
Tanpa state:
  Attacker bisa craft URL callback dan trick user untuk mengirim request ke app kamu
  dengan authorization code milik attacker.

Dengan state:
  App cek bahwa state di callback = state yang diinisiasi app itu sendiri.
  Request dari luar yang tidak tahu state akan ditolak.
```

## Struktur Kode

```
05-oauth/
└── main.go
    ├── githubOauthConfig        → konfigurasi OAuth2 (client ID, secret, scope, endpoint)
    ├── stateStore               → simpan state sementara (TTL 5 menit)
    ├── generateState()          → buat state acak + simpan ke store
    ├── validateState()          → cek state valid & belum expired, lalu hapus
    ├── GitHubUser (struct)      → mapping response dari GitHub API
    ├── homeHandler()            → halaman utama dengan tombol login
    ├── githubLoginHandler()     → redirect ke GitHub dengan state
    └── githubCallbackHandler()  → terima code → tukar token → ambil data user
```

### Konfigurasi OAuth2

```go
var githubOauthConfig = &oauth2.Config{
    ClientID:     os.Getenv("GITHUB_CLIENT_ID"),
    ClientSecret: os.Getenv("GITHUB_CLIENT_SECRET"),
    RedirectURL:  "http://localhost:8005/auth/github/callback",
    Scopes:       []string{"read:user", "user:email"},
    Endpoint:     github.Endpoint,     // https://github.com/login/oauth/authorize
}
```

### Tukar Code dengan Token

```go
// Step ini dilakukan server-to-server (tidak terlihat user!)
token, err := githubOauthConfig.Exchange(context.Background(), code)

// Pakai token untuk akses GitHub API
client := githubOauthConfig.Client(context.Background(), token)
resp, _ := client.Get("https://api.github.com/user")
```

## Setup GitHub OAuth App

1. Buka [https://github.com/settings/developers](https://github.com/settings/developers)
2. Klik **"New OAuth App"**
3. Isi form:
   - **Application name**: `go-auth-learn`
   - **Homepage URL**: `http://localhost:8005`
   - **Authorization callback URL**: `http://localhost:8005/auth/github/callback`
4. Klik **Register application**
5. Copy **Client ID** dan generate **Client Secret**

## Cara Menjalankan

```bash
# Set credentials sebagai environment variable
export GITHUB_CLIENT_ID=your_client_id_here
export GITHUB_CLIENT_SECRET=your_client_secret_here

go run ./05-oauth/
# Server di: http://localhost:8005
```

Buka browser ke `http://localhost:8005` dan klik tombol **"Login dengan GitHub"**.

## Cara Test

Karena OAuth2 membutuhkan redirect browser, cara terbaik adalah lewat browser:

1. Buka `http://localhost:8005`
2. Klik "Login dengan GitHub"
3. Login di GitHub (jika belum) dan klik "Authorize"
4. Kamu akan diarahkan kembali ke app dan melihat data profil GitHub kamu

## Scopes yang Diminta

```go
Scopes: []string{"read:user", "user:email"}
```

| Scope | Akses |
|-------|-------|
| `read:user` | Baca data profil publik user |
| `user:email` | Baca alamat email user (termasuk private) |

> Selalu minta scope **sesedikit mungkin** sesuai kebutuhan (principle of least privilege).

## Kelebihan & Kekurangan

| Kelebihan | Kekurangan |
|-----------|------------|
| User tidak perlu buat akun baru | Bergantung pada pihak ketiga |
| Password tidak pernah masuk ke app kamu | Setup lebih kompleks |
| User percaya pada provider (GitHub/Google) | Jika provider down, login tidak bisa |
| Bisa akses resource lain (repo, dll) | Perlu registrasi OAuth App |

## Setelah Mendapat Data User (Langkah Produksi)

```
Data user dari GitHub API
  │
  ├─ Cek apakah user sudah ada di DB (berdasarkan githubUser.ID)
  │
  ├─ Jika belum ada:
  │   └─ INSERT user baru ke DB
  │
  ├─ Jika sudah ada:
  │   └─ UPDATE nama/email/avatar jika berubah
  │
  ├─ Buat JWT atau session untuk user
  │
  └─ Redirect ke dashboard
```

## Kapan Digunakan?

- Aplikasi yang ingin menawarkan "Login dengan Google/GitHub/Facebook"
- Saat kamu tidak ingin kelola password sendiri
- Developer tools yang perlu akses ke repo / resource user
- Saat trust dari provider besar (Google, GitHub) lebih mudah dari trust ke app baru

## Catatan Keamanan

- **Wajib validasi `state`** untuk mencegah CSRF attack
- Simpan `client_secret` di **environment variable**, jangan hardcode
- Pertukaran code ↔ token dilakukan **server-to-server** (bukan dari browser)
- Di produksi: gunakan HTTPS untuk callback URL
- Simpan `state` di Redis dengan TTL pendek (5 menit), bukan in-memory
