# Basic Authentication

## Apa itu Basic Auth?

Basic Authentication adalah metode autentikasi HTTP paling sederhana. Client mengirimkan username dan password yang di-encode dengan Base64 pada setiap request melalui header `Authorization`.

## Cara Kerja

```
Client                                Server
  │                                      │
  │  GET /protected                      │
  │  Authorization: Basic <base64>  ───► │  1. Decode base64
  │                                      │  2. Cek username & password
  │  ◄─── 200 OK / 401 Unauthorized ─── │  3. Izinkan atau tolak
  │                                      │
```

**Format header:**
```
Authorization: Basic <base64(username:password)>
```

Contoh: `alice:password123` → di-encode menjadi `YWxpY2U6cGFzc3dvcmQxMjM=`
```
Authorization: Basic YWxpY2U6cGFzc3dvcmQxMjM=
```

> ⚠️ Base64 **bukan enkripsi** — siapapun bisa decode-nya. Selalu gunakan **HTTPS** di produksi!

## Flow Diagram

```
1. Client kirim request tanpa header Authorization
        │
        ▼
2. Server balas: 401 + header WWW-Authenticate: Basic realm="..."
        │
        ▼
3. Browser tampilkan dialog login (atau client set header manual)
        │
        ▼
4. Client kirim ulang request + Authorization: Basic <base64>
        │
        ▼
5. Server decode → validasi → 200 OK / 401 Unauthorized
```

## Struktur Kode

```
01-basic-auth/
└── main.go
    ├── users (map)              → "database" user (dev only)
    ├── basicAuthMiddleware()    → decode & validasi header Authorization
    ├── protectedHandler()       → resource yang dilindungi
    └── publicHandler()          → resource publik
```

### Middleware Pattern

```go
func basicAuthMiddleware(next http.HandlerFunc) http.HandlerFunc {
    return func(w http.ResponseWriter, r *http.Request) {
        // 1. Ambil header
        authHeader := r.Header.Get("Authorization")

        // 2. Decode base64
        decoded, _ := base64.StdEncoding.DecodeString(parts[1])

        // 3. Split "username:password"
        credentials := strings.SplitN(string(decoded), ":", 2)

        // 4. Validasi
        if storedPassword != password {
            http.Error(w, "Unauthorized", http.StatusUnauthorized)
            return
        }

        // 5. Lanjut ke handler berikutnya
        next(w, r)
    }
}
```

## Cara Menjalankan

```bash
go run ./01-basic-auth/
# Server di: http://localhost:8001
```

## Cara Test

```bash
# Akses halaman publik (tanpa auth)
curl http://localhost:8001/public

# Login dengan credentials yang benar
curl -u alice:password123 http://localhost:8001/protected

# Login dengan credentials salah → 401
curl -u alice:salahpassword http://localhost:8001/protected

# Manual dengan header (sama dengan -u)
curl -H "Authorization: Basic YWxpY2U6cGFzc3dvcmQxMjM=" http://localhost:8001/protected
```

## Kelebihan & Kekurangan

| Kelebihan | Kekurangan |
|-----------|------------|
| Sangat simple, tidak perlu library | Password dikirim **setiap request** |
| Built-in di semua HTTP client & browser | Password hanya di-encode, bukan dienkripsi |
| Cocok untuk internal tools / CLI | Tidak ada mekanisme logout |
| | Tidak cocok untuk aplikasi publik |

## Kapan Digunakan?

- Internal tools / admin panel sederhana
- API yang hanya dipakai via CLI/script
- Development & testing environment
- Basic access control untuk static file server

## Catatan Keamanan

- **Wajib HTTPS** di produksi — Base64 bukan enkripsi
- Di produksi, simpan password dengan hashing (`bcrypt`, bukan plaintext)
- Pertimbangkan metode lain (Token/JWT) untuk aplikasi publik
