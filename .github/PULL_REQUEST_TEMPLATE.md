## Özet

<!-- 1-3 satır: ne değişti, neden? -->

## Tür

- [ ] feat (yeni özellik)
- [ ] fix (hata düzeltmesi)
- [ ] docs (belge)
- [ ] chore / ci / build
- [ ] mapping (yeni uygulama eşleştirmesi)

## Kontrol Listesi

- [ ] `go test ./...` yeşil
- [ ] `golangci-lint run` temiz
- [ ] Mapping ekledim → CPE'yi [NVD CPE search](https://nvd.nist.gov/products/cpe/search) üzerinden doğruladım ve `go run ./cmd/mr-ducksafe mapping check internal/matcher/data/mappings.yaml --online` temiz
- [ ] Kullanıcıya görünür değişiklik var → README güncellendi

## Notlar

<!-- Reviewer'ın dikkat etmesi gereken bir şey varsa buraya. -->
