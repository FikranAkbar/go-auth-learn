# Token Authentication

## Apa itu Token Auth?

Token Authentication (atau API Key Auth) adalah metode di mana server men-generate token acak setelah user login, menyimpannya di server, lalu client menggunakan token tersebut untuk autentikasi pada request berikutnya.

Berbeda dengan Basic Auth yang mengirim password setiap request, Token Auth hanya mengirim **token** yang tidak mengandung informasi sensitif apapun.

## Cara Kerja

```
Client                                     Server
  │                                           │
  │  POST /login {username, password}    ───► │  1. Validasi credentials
  │  ◄─── 200 OK {token: "abc123..."}  ───   │  2. Generate token acak
  │                                           │  3. Simpan token di store
  │                                           │
  │  GET /profile                             │
  │  Authorization: Bearer abc123...    ───► │  4. Cari token di store
  │  ◄─── 200 OK {data user}          ───   │  5. Validasi expiry
  │                                           │
  │  POST /logout                             │
  │  Authorization: Bearer abc123...    ───► │  6. Hapus token dari store
  │  ◄─── 200 OK                      ───   │
```

## Flow Diagram

```
Login
  │
  ├─ Credentials salah → 401 Unauthorized
  │
  └─ Credentials benar
        │
        ├─ Generate token (crypto/rand → 32 bytes → hex string)
        ├─ Simpan di TokenStore: token → {username, createdAt, expiresAt}
        └─ Return token ke client

Request dengan Token
  │
  ├─ Tidak ada header → 401
  ├─ Format salah → 400
  ├─ Token tidak ada di store → 401
  ├─ Token expired → 401
  └─ Valid → lanjut ke handler

Logout
  │
  └─ Hapus token dari store → token langsung tidak bisa dipakai lagi
```

## Struktur Kode

```
02-token-auth/
└── main.go
    ├── TokenStore (struct)         → in-memory store (pakai Redis di produksi)
    │   ├── Save()                  → simpan token baru
    │   ├── Get()                   → ambil & validasi token + expiry
    │   └── Delete()                → hapus token (logout)
    ├── generateToken()             → crypto/rand → hex string
    ├── tokenAuthMiddleware()       → cek Bearer token dari header
    ├── loginHandler()              → POST /login
    ├── profileHandler()            → GET /profile (protected)
    └── logoutHandler()             → POST /logout (protected)
```

### Token Store

```go
type TokenStore struct {
    mu     sync.RWMutex          // thread-safe concurrent access
    tokens map[string]TokenData
}

type TokenData struct {
    Username  string
    CreatedAt time.Time
    ExpiresAt time.Time          // token otomatis expired
}
```

### Generate Token

```go
func generateToken() (string, error) {
    bytes := make([]byte, 32)
    rand.Read(bytes)              // crypto/rand, bukan math/rand!
    return hex.EncodeToString(bytes), nil
    // contoh hasil: "a3f8b2c1d4e5f6a7b8c9d0e1f2a3b4c5..."
}
```

## Cara Menjalankan

```bash
go run ./02-token-auth/
# Server di: http://localhost:8002
```

## Cara Test

```bash
# 1. Login → dapatkan token
curl -X POST http://localhost:8002/login \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"password123"}'

# Response:
# {"token":"a3f8b2...","message":"Login berhasil"}

# 2. Akses profile dengan token
curl http://localhost:8002/profile \
  -H "Authorization: Bearer a3f8b2..."

# 3. Logout → token dihapus dari server
curl -X POST http://localhost:8002/logout \
  -H "Authorization: Bearer a3f8b2..."

# 4. Coba pakai token lagi setelah logout → 401
curl http://localhost:8002/profile \
  -H "Authorization: Bearer a3f8b2..."
```

## Kelebihan & Kekurangan

| Kelebihan | Kekurangan |
|-----------|------------|
| Token bisa di-**revoke** kapan saja | Server harus **menyimpan** semua token |
| Password tidak dikirim setiap request | Butuh storage (Redis/DB) untuk produksi |
| Mudah di-implement | Tidak scalable untuk microservice tanpa shared storage |
| Logout benar-benar efektif | Perlu cleanup token yang expired |

## Perbandingan dengan JWT

| | Token Auth | JWT |
|---|---|---|
| Storage | Disimpan di server | Tidak perlu storage di server |
| Revoke | Bisa (hapus dari store) | Sulit (harus pakai blacklist) |
| Scalability | Perlu shared storage | Stateless, mudah scale |
| Payload | Tidak ada info di token | Info user ada di token |

## Kapan Digunakan?

- API Key untuk developer / third-party
- Aplikasi yang butuh kemampuan revoke token
- Sistem sederhana dengan single server
- Saat keamanan revoke lebih penting dari scalability

## Catatan Keamanan

- Gunakan `crypto/rand`, **bukan** `math/rand` untuk generate token
- Token minimal 32 bytes (256-bit) untuk keamanan
- Simpan token di Redis dengan TTL, bukan in-memory untuk produksi
- Implementasikan cleanup periodic untuk token expired
