# JWT Authentication (JSON Web Token)

## Apa itu JWT?

JWT adalah token **self-contained** yang menyimpan informasi (claims) di dalam token itu sendiri, ditandatangani secara kriptografis sehingga server bisa memverifikasi keasliannya **tanpa perlu lookup ke database**.

## Struktur JWT

JWT terdiri dari 3 bagian yang dipisahkan titik: `Header.Payload.Signature`

```
eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJ1c2VybmFtZSI6ImFsaWNlIiwicm9sZSI6ImFkbWluIiwiZXhwIjoxNjE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c
│─────────────────────────────────────│─────────────────────────────────────────────────│──────────────────────────────────────────────────│
         Header (base64)                           Payload (base64)                               Signature
```

### Header
```json
{
  "alg": "HS256",   // algoritma signing
  "typ": "JWT"
}
```

### Payload (Claims)
```json
{
  "username": "alice",
  "role": "admin",
  "iss": "go-auth-learn",
  "sub": "alice",
  "iat": 1616239022,    // issued at
  "exp": 1616239922     // expired at
}
```

> ⚠️ Payload bisa dibaca siapapun (hanya base64, bukan enkripsi). **Jangan simpan password atau data sensitif di payload!**

### Signature
```
HMAC-SHA256(
  base64(header) + "." + base64(payload),
  secretKey
)
```

Signature membuktikan bahwa token **tidak dimodifikasi**. Jika payload diubah, signature tidak cocok → token ditolak.

## Cara Kerja

```
Client                                     Server
  │                                           │
  │  POST /login {username, password}    ───► │  1. Validasi credentials
  │  ◄─── 200 OK {token: "eyJ..."}   ───    │  2. Buat JWT + sign dengan secret
  │                                           │  (tidak simpan token di server!)
  │                                           │
  │  GET /profile                             │
  │  Authorization: Bearer eyJ...       ───► │  3. Parse JWT
  │                                           │  4. Verifikasi signature
  │  ◄─── 200 OK {data}               ───   │  5. Cek expiry (exp claim)
  │                                           │  6. Baca claims → tidak perlu DB!
```

## Flow Diagram

```
Login
  │
  └─ Credentials benar
        │
        ├─ Buat Claims {username, role, iss, exp, iat}
        ├─ Buat JWT: jwt.NewWithClaims(HS256, claims)
        ├─ Sign: token.SignedString(secretKey)
        └─ Return JWT ke client (simpan di localStorage / cookie)

Request dengan JWT
  │
  ├─ Tidak ada header → 401
  ├─ Format bukan "Bearer xxx" → 400
  ├─ Signature tidak valid → 401 (token dipalsukan!)
  ├─ Token expired → 401
  └─ Valid → baca claims, lanjut ke handler (tanpa query DB!)
```

## Struktur Kode

```
04-jwt-auth/
└── main.go
    ├── Claims (struct)          → custom claims + jwt.RegisteredClaims
    ├── generateJWT()            → buat & sign JWT baru
    ├── verifyJWT()              → parse & verifikasi JWT
    ├── jwtMiddleware()          → cek token dari header Authorization
    ├── requireRole()            → RBAC: wrap jwtMiddleware + cek role
    ├── loginHandler()           → POST /login
    ├── profileHandler()         → GET /profile (semua user yang login)
    ├── adminHandler()           → GET /admin (hanya role "admin")
    └── decodeHandler()          → GET /decode (debug: lihat isi JWT)
```

### Custom Claims

```go
type Claims struct {
    Username string `json:"username"`
    Role     string `json:"role"`
    jwt.RegisteredClaims         // iss, sub, exp, iat, dll
}
```

### Generate JWT

```go
func generateJWT(username, role string) (string, error) {
    claims := Claims{
        Username: username,
        Role:     role,
        RegisteredClaims: jwt.RegisteredClaims{
            ExpiresAt: jwt.NewNumericDate(time.Now().Add(15 * time.Minute)),
        },
    }
    token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
    return token.SignedString(jwtSecret)
}
```

### Verifikasi JWT

```go
func verifyJWT(tokenString string) (*Claims, error) {
    token, err := jwt.ParseWithClaims(tokenString, &Claims{},
        func(token *jwt.Token) (interface{}, error) {
            // Penting: validasi algoritma untuk cegah "alg:none" attack
            if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
                return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
            }
            return jwtSecret, nil
        },
    )
    // ...
}
```

### Role-Based Access Control (RBAC)

```go
// Middleware berlapis: JWT check → role check
func requireRole(role string, next http.HandlerFunc) http.HandlerFunc {
    return jwtMiddleware(func(w http.ResponseWriter, r *http.Request) {
        if r.Header.Get("X-Role") != role {
            http.Error(w, "Forbidden", http.StatusForbidden)
            return
        }
        next(w, r)
    })
}

// Pemakaian:
mux.HandleFunc("/admin", requireRole("admin", adminHandler))
```

## Cara Menjalankan

```bash
go run ./04-jwt-auth/
# Server di: http://localhost:8004
```

## Cara Test

```bash
# 1. Login sebagai alice (admin)
curl -X POST http://localhost:8004/login \
  -H "Content-Type: application/json" \
  -d '{"username":"alice","password":"password123"}'

# Simpan token:
TOKEN="eyJ..."

# 2. Akses profile
curl http://localhost:8004/profile \
  -H "Authorization: Bearer $TOKEN"

# 3. Akses halaman admin (alice bisa, bob tidak)
curl http://localhost:8004/admin \
  -H "Authorization: Bearer $TOKEN"

# 4. Decode isi JWT (lihat payload-nya)
curl "http://localhost:8004/decode?token=$TOKEN"

# 5. Login sebagai bob (role: user) → tidak bisa akses /admin
TOKEN_BOB=$(curl -s -X POST http://localhost:8004/login \
  -H "Content-Type: application/json" \
  -d '{"username":"bob","password":"secret456"}' | grep -o '"token":"[^"]*"' | cut -d'"' -f4)

curl http://localhost:8004/admin \
  -H "Authorization: Bearer $TOKEN_BOB"
# → 403 Forbidden
```

## Kelebihan & Kekurangan

| Kelebihan | Kekurangan |
|-----------|------------|
| **Stateless** — tidak perlu storage | Tidak bisa di-revoke sebelum expired |
| Scalable — cocok untuk microservice | Payload bisa dibaca siapapun |
| Self-contained — info user ada di token | Secret key harus dijaga ketat |
| Verifikasi cepat — tidak perlu query DB | Token besar (lebih besar dari session ID) |

## JWT vs Token Auth vs Cookie Auth

| | JWT | Token Auth | Cookie Auth |
|---|---|---|---|
| Penyimpanan server | Tidak perlu | Wajib (store) | Wajib (store) |
| Revoke token | Sulit | Mudah (hapus dari store) | Mudah (hapus session) |
| Scalability | Sangat baik | Perlu shared storage | Perlu shared storage |
| Payload info | Ada di token | Tidak ada | Tidak ada |
| Cocok untuk | API, microservice | API dengan revoke | Web app dengan browser |

## Kapan Digunakan?

- REST API yang diakses mobile / frontend
- Microservice architecture
- Saat server tidak ingin menyimpan state (stateless)
- Single Sign-On (SSO) antar service

## Catatan Keamanan

- **Jangan simpan data sensitif** (password, kartu kredit) di payload
- Gunakan secret key minimal **256-bit** dan simpan di env variable
- Set expiry token **sesingkat mungkin** (15 menit - 1 jam untuk access token)
- Selalu validasi algoritma signing untuk mencegah **"alg:none" attack**
- Pertimbangkan **Refresh Token** untuk user experience yang baik tanpa mengorbankan keamanan
- Simpan JWT di **HttpOnly cookie**, bukan localStorage (rentan XSS)
