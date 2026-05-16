# 🔐 Panduan Lengkap Authentication

> Kapan harus pakai yang mana? Semua dijawab di sini.

---

## 🗺️ Mindmap Global

```
Authentication
├── 01. Basic Auth          → Credentials dikirim setiap request (Base64)
├── 02. Token Auth          → Server simpan token acak (Stateful)
├── 03. Cookie Auth         → Browser auto-kirim session ID (Stateful)
├── 04. JWT Auth            → Token self-contained, server tidak simpan apa-apa (Stateless)
└── 05. OAuth2              → Login pakai akun pihak ketiga (GitHub, Google, dll)
```

---

## 1️⃣ Basic Auth

### Cara Kerja
```
Client                                    Server
  │                                          │
  │── GET /protected ──────────────────────► │
  │   Authorization: Basic YWxpY2U6cGFzcw==  │  ← base64("alice:password")
  │                                          │── decode → cek DB → ✅
  │◄─────────────────────────── 200 OK ──── │
```

### Karakteristik
| | |
|---|---|
| **Simpan di server** | Tidak (hanya cek credentials di DB) |
| **Simpan di client** | Tidak (dikirim ulang setiap request) |
| **Bisa logout** | ❌ Tidak bisa |
| **Stateful/Stateless** | Stateless |

### ✅ Kapan Pakai
- **Komunikasi antar service (internal)** — misalnya service A memanggil service B di jaringan private
- **Webhook endpoint** — validasi cepat tanpa setup rumit
- **Internal tools / admin script** — yang cuma dipakai developer
- **Proteksi endpoint sederhana** saat development/staging

### ❌ Jangan Pakai Kalau
- Aplikasi yang diakses user langsung (browser/mobile)
- Tidak pakai HTTPS — password terekspos walau di-encode Base64 (Base64 ≠ enkripsi!)
- Butuh fitur logout

### ⚠️ Catatan Penting
> Base64 **bukan enkripsi**. `YWxpY2U6cGFzc3dvcmQxMjM=` bisa langsung di-decode siapapun.
> **Wajib pakai HTTPS** kalau dipakai di production.

---

## 2️⃣ Token Auth (API Key / Bearer Token)

### Cara Kerja
```
Client                                    Server                   DB/Redis
  │                                          │                        │
  │── POST /login {user, pass} ────────────► │                        │
  │                                          │── generate token ──── │
  │                                          │── SIMPAN token ──────► │
  │◄─────────── { token: "abc123" } ──────── │                        │
  │                                          │                        │
  │  (client simpan token di localStorage)   │                        │
  │                                          │                        │
  │── GET /profile ────────────────────────► │                        │
  │   Authorization: Bearer abc123           │── LOOKUP token ──────► │
  │                                          │◄─────── found ──────── │
  │◄─────────────────────────── 200 OK ──── │                        │
```

### Karakteristik
| | |
|---|---|
| **Simpan di server** | ✅ Ya — semua token aktif disimpan (memory/Redis/DB) |
| **Simpan di client** | localStorage / memory (manual) |
| **Bisa logout** | ✅ Ya — hapus token dari server |
| **Bisa revoke** | ✅ Ya — hapus token kapan saja |
| **Stateful/Stateless** | **Stateful** |

### ✅ Kapan Pakai
- **REST API yang butuh logout / revoke** aktif
- **API dengan banyak device** — setiap device punya token berbeda, bisa revoke per-device
- **API Key untuk third-party** — developer punya key permanen yang bisa dicabut

### ❌ Jangan Pakai Kalau
- Scale besar dengan banyak server (semua server harus akses storage yang sama)
- Microservice dengan banyak node — jadi bottleneck di Redis/DB

---

## 3️⃣ Cookie Auth (Session Auth)

### Cara Kerja
```
Client (Browser)                          Server                   DB/Redis
  │                                          │                        │
  │── POST /login {user, pass} ────────────► │                        │
  │                                          │── generate session ID ─│
  │                                          │── SIMPAN session ─────►│
  │◄── Set-Cookie: session_id=xyz ────────── │                        │
  │                                          │                        │
  │  (browser auto simpan & kirim cookie)    │                        │
  │                                          │                        │
  │── GET /dashboard ──────────────────────► │                        │
  │   Cookie: session_id=xyz  ← otomatis!    │── LOOKUP session ─────►│
  │                                          │◄────── found ──────────│
  │◄─────────────────────────── 200 OK ──── │                        │
```

### Karakteristik
| | |
|---|---|
| **Simpan di server** | ✅ Ya — data session (username, dll) |
| **Simpan di client** | Session ID saja (di cookie browser) |
| **Browser otomatis kirim** | ✅ Ya — tanpa kode tambahan |
| **Bisa logout** | ✅ Ya — hapus session dari server + clear cookie |
| **Stateful/Stateless** | **Stateful** |
| **Rentan CSRF** | ⚠️ Ya — karena browser auto-kirim cookie |

### ✅ Kapan Pakai
- **Web app berbasis browser** — login form, dashboard, e-commerce
- **Aplikasi yang butuh UX mulus** — browser sudah handle semuanya otomatis
- **Multi-tab session** — semua tab ikut login/logout secara konsisten

### ❌ Jangan Pakai Kalau
- Mobile app atau REST API (cookie tidak natural di luar browser)
- Cross-domain request — cookie ada same-origin restriction
- Tanpa CSRF token protection

### ⚠️ Perbedaan dengan Token Auth
> Keduanya **sama-sama menyimpan data di server**.
> Yang beda adalah **cara client menyimpan dan mengirim ID-nya**:
> - Token Auth: client simpan manual, kirim via header `Authorization`
> - Cookie Auth: browser simpan & kirim otomatis via `Cookie` header

---

## 4️⃣ JWT Auth (JSON Web Token)

### Cara Kerja
```
Client                                    Server
  │                                          │
  │── POST /login {user, pass} ────────────► │
  │                                          │── buat JWT (sign dengan secret key)
  │                                          │   Header.Payload.Signature
  │                                          │   TIDAK DISIMPAN di server!
  │◄─── { token: "eyJ..." } ──────────────── │
  │                                          │
  │── GET /profile ────────────────────────► │
  │   Authorization: Bearer eyJ...           │── VERIFIKASI signature saja
  │                                          │   (tidak perlu lookup DB!)
  │◄─────────────────────────── 200 OK ──── │
```

### Anatomi JWT
```
eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9   ← Header  (algo + type)
.
eyJ1c2VybmFtZSI6ImFsaWNlIiwicm9sZSI6ImFkbWluIiwiZXhwIjoxNzE2MDAwMDAwfQ
                                          ← Payload (data user + expiry) ⚠️ bisa dibaca siapapun!
.
SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c
                                          ← Signature (HMAC dari header+payload+secret)
```

### Karakteristik
| | |
|---|---|
| **Simpan di server** | ❌ Tidak — server hanya pegang secret key |
| **Simpan di client** | JWT token (localStorage / cookie / memory) |
| **Bisa logout paksa** | ⚠️ Sulit — token tetap valid sampai expired |
| **Bisa revoke** | ❌ Tidak (kecuali pakai blacklist, tapi jadi stateful lagi) |
| **Scalable** | ✅ Sangat — tidak ada shared storage antar server |
| **Stateful/Stateless** | **Stateless** |

### ✅ Kapan Pakai
- **Microservice / distributed system** — setiap service bisa verifikasi token sendiri tanpa harus koneksi ke central storage
- **API yang diakses banyak platform** — web, mobile, CLI, semua pakai cara yang sama
- **Short-lived token** (15 menit) dikombinasikan dengan **refresh token**
- **RBAC (Role-Based Access Control)** — role bisa disimpan langsung di dalam token

### ❌ Jangan Pakai Kalau
- Butuh revoke instan (misal: user lapor akunnya dibobol)
- Payload berisi data sensitif — payload JWT **tidak dienkripsi**, hanya di-encode Base64

### ⚠️ Best Practice
- Expiry pendek: **15 menit** untuk access token
- Pakai **refresh token** (simpan di server) untuk perpanjang sesi
- Jangan simpan password, kartu kredit, atau data sensitif di payload

---

## 5️⃣ OAuth2

### Cara Kerja (Authorization Code Flow)
```
User          App Server              GitHub
  │               │                     │
  │─ klik Login ►│                     │
  │               │── redirect ────────►│
  │               │   ?client_id=...    │
  │◄──────────────────── redirect ──────│
  │                                     │
  │───── login & setuju di GitHub ─────►│
  │                                     │
  │◄──────── redirect ke callback ──────│
  │          ?code=AUTH_CODE            │
  │               │                     │
  │               │── POST /token ─────►│  ← server-to-server, aman
  │               │   code=AUTH_CODE    │
  │               │◄── access_token ────│
  │               │                     │
  │               │── GET /user ───────►│  ← pakai access token
  │               │◄── data user ───────│
  │               │                     │
  │◄── session / JWT ─│                 │
```

### Karakteristik
| | |
|---|---|
| **Kelola password** | ❌ Tidak — diserahkan ke provider (GitHub, Google, dll) |
| **User harus punya akun app** | ❌ Tidak — pakai akun existing |
| **Kompleksitas** | ⚠️ Lebih kompleks dari yang lain |
| **Keamanan** | ✅ Tinggi — password tidak pernah menyentuh server kamu |

### ✅ Kapan Pakai
- **"Login with Google/GitHub/Facebook"** — user tidak mau buat akun baru
- **Aplikasi yang butuh akses resource pihak ketiga** — misal baca kalender Google user, post ke Twitter atas nama user
- **B2B SaaS** — login pakai akun perusahaan (SSO dengan Google Workspace)
- Ingin **outsource keamanan autentikasi** ke provider terpercaya

### ❌ Jangan Pakai Kalau
- Aplikasi internal yang tidak butuh akun pihak ketiga
- Environment offline / tanpa internet
- Terlalu overkill untuk use case sederhana

---

## 🔍 Perbandingan Lengkap

| | Basic Auth | Token Auth | Cookie Auth | JWT | OAuth2 |
|---|:---:|:---:|:---:|:---:|:---:|
| Simpan di server | ❌ | ✅ | ✅ | ❌ | ❌* |
| Simpan di client | ❌** | Token | Session ID | JWT | - |
| Bisa logout / revoke | ❌ | ✅ | ✅ | ⚠️ | ✅ |
| Cocok untuk browser | ⚠️ | ⚠️ | ✅ | ✅ | ✅ |
| Cocok untuk API/mobile | ✅ | ✅ | ❌ | ✅ | ⚠️ |
| Cocok untuk microservice | ✅ | ⚠️ | ❌ | ✅ | ⚠️ |
| Butuh HTTPS | **WAJIB** | ✅ | ✅ | ✅ | WAJIB |
| Rentan CSRF | ❌ | ❌ | ⚠️ | ❌ | ❌ |
| Kompleksitas | ⭐ | ⭐⭐ | ⭐⭐ | ⭐⭐⭐ | ⭐⭐⭐⭐ |

> \* OAuth2 menyimpan authorization code sementara, bukan session permanen
> \*\* Credentials dikirim ulang setiap request, bukan disimpan di client

---

## 🧭 Decision Tree — Pilih yang Mana?

```
Butuh autentikasi untuk apa?
│
├── Komunikasi antar service (internal/private network)?
│   └── ✅ Basic Auth  (simple, efektif untuk M2M)
│
├── Web app yang dibuka di browser?
│   ├── Mau "Login with Google/GitHub"?
│   │   └── ✅ OAuth2
│   └── Login form sendiri (username/password)?
│       └── ✅ Cookie Auth  (browser handle otomatis)
│
└── REST API / Mobile App?
    ├── Butuh revoke token instan?
    │   └── ✅ Token Auth  (stateful, bisa hapus kapan saja)
    └── Scalable / microservice / tidak butuh revoke instan?
        └── ✅ JWT  (stateless, tidak perlu shared storage)
```

---

## 💡 Kombinasi yang Umum di Production

| Stack | Auth yang Dipakai |
|---|---|
| Monolith web app (Next.js, Laravel, Rails) | Cookie Auth + CSRF Token |
| REST API (mobile + web) | JWT (access token 15 menit) + Refresh Token |
| Microservice | JWT antar service, OAuth2 untuk user-facing |
| Internal tools / CLI | Basic Auth atau API Key (Token Auth) |
| SaaS modern | OAuth2 (Login with Google) + JWT untuk session |

