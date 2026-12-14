# Demo gereksinimleri (CENG413 Grup 13)

Sunumda ve provada girilecek örnek veri. Bir kişi arayüzden elle girebilir ya da
bir AI aracına "REQUIREMENTS.md dosyasındaki veriyi uygulamaya gir" denebilir.
Alan adları API ile aynıdır: `title`, `description`, `acceptance_criteria`, `priority`
(1 = en yüksek), `action`, `expected`, `result`, `state`.

## 0. Kurulum (bir kerelik, yeni bilgisayarda)

1. Proje sahibi GitHub kullanıcı adınızı repoya ekler, e-postadaki daveti kabul edin (kabul etmeden repo 404 verir).
2. **Git** ve **Go** (en az 1.26.12) kurun: `winget install Git.Git` ve `winget install GoLang.Go`, sonra yeni bir terminal açıp `go version` ile kontrol edin.
3. Repoyu çekin (GitHub girişini tarayıcıdan kendiniz yapın, parolayı hiçbir yere yazmayın):
   ```powershell
   git clone https://github.com/BHNLY/ceng413-sqs-group13.git
   cd ceng413-sqs-group13
   ```
4. Yerelde prova için: `go run .` ve http://localhost:8080. Giriş yoktur, veri bellekte durur.
5. Canlı site için: https://ceng413-220218034-sqs-group13.okan-uni.atptech.services . Giriş için manager token'ı
   proje sahibinden istenir, sohbete ya da dosyaya yazılmaz. Sayfada **Access token** kutusuna yapıştırıp **Sign in**'e basın.
6. Testleri çalıştırmak isterseniz: `gofmt -l internal main.go`, `go vet ./...`, `go test ./...`.

Ayrıntılar için TEAM_GUIDE.md.

## 1. Proje

| Alan | Değer |
|------|-------|
| name | DEMO |

## 2. Epik

| title | priority |
|-------|----------|
| Kullanıcı yönetimi | 1 |

## 3. Gereksinimler (epik: Kullanıcı yönetimi)

| # | title | description | acceptance_criteria | priority | Test |
|---|-------|-------------|---------------------|----------|------|
| R1 | Kullanıcı giriş yapabilir | Kullanıcı e-posta ve parola ile giriş yapar. | Doğru bilgiyle giriş olur, yanlış bilgiyle hata görünür. | 2 | Var (aşağıda) |
| R2 | Rapor dışa aktarılabilir | Kullanıcı proje raporunu dosya olarak indirir. | İndirilen dosyada tüm gereksinimler listelenir. | 2 | **Yok, bilerek** |

R2 testsiz kalır: Overview'da "Requirements without tests" 1 gösterir, durumu "waiting for tests" olur.

## 4. Test (R1 için)

**title:** Giriş testi

| # | action | expected |
|---|--------|----------|
| 1 | Giriş sayfasını aç | Form görünür |
| 2 | Doğru bilgiyle giriş yap | Ana sayfa açılır |

Arayüzde "New test case" kutusuna adımlar şöyle yazılır (her satır bir adım):
```
Giriş sayfasını aç | Form görünür
Doğru bilgiyle giriş yap | Ana sayfa açılır
```

## 5. Sprint

| name | state | İçindeki gereksinimler |
|------|-------|------------------------|
| Sprint 1 | active | R1, R2 |

## 6. Sunumda canlı yapılacak sonuç girişi

Veri girildikten sonra, sunum sırasında elle:

| Sıra | Yapılacak | Board'da beklenen |
|------|-----------|-------------------|
| 1 | Başlangıç | R1 ve R2 "waiting for tests" |
| 2 | Test adım 1 → `passed`, adım 2 → `failed` | R1 "failed", R2 "waiting for tests" |
| 3 | Test adım 2 → `passed` | R1 "verified", R2 "waiting for tests" |
| 4 | R1'de History'yi aç | passed, failed, passed sırasıyla geçmiş |

Not: sprint ekranında sonuç girilmez, sonuçlar Requirements ekranından girilir. Her sonuçtan sonra
Sprints & board'a dönüp **Open board**'a basın.

## 6b. Ekranda adım adım (aynısını yapmak için)

Giriş yaptıktan sonra, bu sırayla. Her adımda hangi ekranda olduğunuz yazıyor.

**Overview**
1. Üstteki proje seçicisinden **DEMO**'yu seçin (yoksa aşağıdaki "Project" kutusuna `DEMO` yazıp **Create project**'e basın).
   Overview'daki kartlar sıfır görünür, bu boş durumu gösterir.

**Requirements**
2. **Epics** kartında kutuya `Kullanıcı yönetimi` yazın, Priority 1, **Add epic**.
3. **New requirement** kartında soldaki kutudan bu epiği seçin ve R1'in title, description, acceptance criteria değerlerini
   yazın (bölüm 3'teki tablo), Priority 2, **Add requirement**.
4. Aynısını R2 için yapın. R2'ye test eklemeyin.
5. Listede R1'in **Tests** düğmesini açın. **New test case** kutusuna `Giriş testi` yazın ve adımlar kutusuna bölüm 4'teki iki satırı
   yazın, **Add test**. (Başlığın sonuna fazladan kelime eklemeyin.)

**Sprints & board**
6. Sprint adı kutusuna `Sprint 1` yazın, **Create sprint**. Açılır kutudan durumu **active** yapın.
7. **Open board**'a basın. Board'daki açılır kutudan R1'i seçip **Add to sprint**, sonra R2'yi seçip **Add to sprint**.
   İkisi de "waiting for tests" sütununda görünür.

**Requirements → Sprints & board (sunum anı)**
8. Requirements'ta R1'in testinde adım 1'i `passed`, adım 2'yi `failed` yapın.
9. Sprints & board'a dönün, **Open board**'a basın: R1 "failed" sütununa geçer.
10. Requirements'a dönün, adım 2'yi `passed` yapın. Sprints & board'da **Open board**: R1 "verified" olur.
11. Requirements'ta R1'in **History**'sine basın, geçmişi gösterin. **Overview**'a geçip kartları ve durum çubuğunu gösterin.

Demoda **Delete requirement** ve **AI** düğmelerine basmayın (AI canlıda çalışmıyor).

## 7. İsteğe bağlı ek veri (vakit varsa)

Daha dolu bir demo için aynı epiğe eklenebilir. Bunlar sprint'e eklenmez, böylece board sade kalır.

| title | description | acceptance_criteria | priority |
|-------|-------------|---------------------|----------|
| Kullanıcı parolasını sıfırlayabilir | Unutulan parola e-posta ile yenilenir. | Bağlantı 1 saat geçerlidir. | 3 |
| Yönetici kullanıcıları listeler | Yönetici tüm kullanıcıları tabloda görür. | Liste ad ve rol gösterir. | 3 |

## 8. Doğrulanan durum kuralları

| Koşul | Sonuç |
|-------|-------|
| Bir testin herhangi bir adımı failed | Test failed |
| Tüm adımlar passed | Test passed |
| Gereksinimin tüm testleri passed | Gereksinim verified |
| Gereksinimin herhangi bir testi failed | Gereksinim failed |
| Aksi halde (henüz çalışmamış test var ya da test yok) | Gereksinim waiting for tests |
