# Takım yönergesi (CENG413 Grup 13)

Bu dosya, projeyi yeni bir bilgisayarda (laptop) ve arkadaşların kendi makinesinde
çalıştırmak ve katkı vermek içindir. Proje: gereksinim, sprint ve test takip uygulaması
(Go, Postgres). Canlı adres: https://ceng413-220218034-sqs-group13.okan-uni.atptech.services

## 0. Kim ne yapar

| Kim | Ne yapabilir |
|-----|--------------|
| Herkes (GitHub'a eklenenler) | Kodu çekmek, yerelde çalıştırmak, test etmek, branch açıp push etmek |
| Proje sahibi (VibeHub hesabı) | Build ve deploy (VibeHub'da yalnızca sahip yetkili), ortam değişkenleri, token'lar |

Canlıya almak için sahibin hesabı gerekir. Başkasının hesabı ya da parolası **asla** paylaşılmaz.

## 1. Bir kerelik kurulum

1. **GitHub daveti:** Repo özel. Proje sahibi sizin GitHub kullanıcı adınızı Collaborators'a ekler,
   e-postadaki daveti kabul edin. (Kabul etmeden repoyu göremezsiniz, 404 alırsınız.)
2. **Git** kurun: https://git-scm.com/download/win
3. **Go** kurun (en az 1.26.12): https://go.dev/dl/ ya da `winget install GoLang.Go`.
   Kontrol: `go version`
4. **İsteğe bağlı:** Docker Desktop (yalnızca Postgres ile test için), GitHub CLI (`winget install GitHub.cli`).
5. Kodu çekin:
   ```powershell
   git clone https://github.com/BHNLY/ceng413-sqs-group13.git
   cd ceng413-sqs-group13
   ```
   Parola istenirse GitHub hesabınızla tarayıcıdan giriş yapın. Parolayı sohbete ya da dosyaya yazmayın.

## 2. Yerelde çalıştırmak (en kolay yol)

```powershell
go run .
```
Sonra http://localhost:8080 adresini açın. Veritabanı ve token tanımlı değilse uygulama
**bellek modunda** açılır (veri kapanınca silinir) ve giriş yoktur, herkes manager gibidir.
Demo ve geliştirme için bu yeterlidir.

Roller ve token'larla denemek isterseniz **sahte** token'larla açın (gerçek canlı token'ları kullanmayın):
```powershell
$env:AUTH_USERS = "pm:manager:yerel-pm-token-12345;ba:analyst:yerel-ba-token-12345;qa:qa:yerel-qa-token-12345"
go run .
```
Sayfada `yerel-pm-token-12345` ile giriş yapabilirsiniz. Token'lar en az 16 karakter olmalı.

## 3. Postgres ile çalıştırmak (isteğe bağlı)

```powershell
docker run -d --rm --name sqs-pg -e POSTGRES_PASSWORD=test -e POSTGRES_DB=sqs -p 55432:5432 postgres:17-alpine
$env:DATABASE_URL = "postgres://postgres:test@localhost:55432/sqs?sslmode=disable"
go run .
```
İşiniz bitince: `docker stop sqs-pg`

## 4. Testler (push'tan önce mutlaka)

```powershell
gofmt -l internal main.go      # çıktı boş olmalı; doluysa: gofmt -w internal main.go
go vet ./...
go test ./...
```
Postgres testleri de çalışsın istiyorsanız 3. adımdaki konteyner açıkken:
```powershell
$env:TEST_DATABASE_URL = "postgres://postgres:test@localhost:55432/sqs?sslmode=disable"
go test ./...
```
GitHub'daki CI aynı kontrolleri (gofmt, vet, test, govulncheck, gosec, gitleaks, docker build) yapar.
CI kırmızıysa merge/deploy etmeyin.

## 5. Katkı akışı

1. Yeni branch açın (main'e doğrudan push yapmayın):
   ```powershell
   git checkout -b ozellik/kisa-ad
   ```
2. Değişikliği yapın, 4. adımdaki testleri çalıştırın.
3. Commit ve push:
   ```powershell
   git add -A
   git commit -m "feat: kısa açıklama"
   git push -u origin ozellik/kisa-ad
   ```
4. GitHub'da Pull Request açın, CI yeşil olunca proje sahibine haber verin.
5. AI kullandıysanız README'deki **AI kullanım günlüğüne** bir satır ekleyin
   (hangi araç, ne için, ne değiştirdiniz, yaptığı bir hata).

## 6. Canlıya alma (yalnızca proje sahibi)

1. Değişiklik `main`'e girmiş ve CI yeşil olmalı.
2. VibeHub'da servis sayfasından **Sürüm başlat** ile build edilir, güvenlik taramaları geçerse deploy edilir.
3. Kontrol: `/healthz` 200, `/api/projects` token olmadan 401.

## 7. Yapılmayacaklar

- Token, parola, API anahtarı: sohbete, repoya, ekran görüntüsüne **yazılmaz**. `.env*` dosyaları git'e girmez.
- Canlı token'lar (`AUTH_USERS`) yalnızca proje sahibinde ve VibeHub'da durur. İhtiyacınız olursa sahipten isteyin.
- `main`'e doğrudan push, CI kırmızıyken deploy, başkasının hesabıyla VibeHub'a giriş yapılmaz.

## 8. Sorun giderme

| Belirti | Çözüm |
|---------|-------|
| Repo 404 veriyor | Daveti kabul etmediniz ya da yanlış GitHub hesabındasınız |
| `go: go.mod requires go >= 1.26.12` | Go'yu güncelleyin (`winget upgrade GoLang.Go`) |
| `PORT must be a number` | `$env:PORT` değerini silin ya da 1–65535 arası bir sayı verin |
| Sayfada "Please sign in" | `AUTH_USERS` tanımlı; token ile giriş yapın ya da değişkeni silip yeniden çalıştırın |
| CI'da gofmt hatası | `gofmt -w internal main.go` ve yeniden commit |
| Satır sonu (CRLF) uyarısı | Zararsız, `.gitattributes` LF'ye çevirir |

## 9. Demo akışı (sunum için)

1. Overview: boş durumu göster. 2. Requirements: epik, iki gereksinim, birine iki adımlı test.
3. Sprints & board: sprint oluştur, active yap, iki gereksinimi ekle (hepsi "waiting for tests").
4. Requirements: testin bir adımını `failed` yap, sprint ekranında **Open board**'a basınca gereksinim "failed" sütununa geçer.
5. Adımı `passed` yap, board'da "verified" olur. History'yi göster.
6. İsteğe bağlı: QA ile gir (düğmeler kısıtlı), kanıt eki yükle. AI canlıda çalışmaz (kiracıda model yok).
