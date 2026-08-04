# Config release manifestleri

Bu dizindeki manifestler config artefaktının teknik kimliğini, insan onay durumunu ve rollback hedefini ayrı ve makine-okunabilir biçimde kaydeder. Manifest config’in içine gömülmez; config’in exact byte SHA-256 kimliğine referans verir.

## Durumlar

- `candidate`: Teknik doğrulama yapılabilir; muhasebe veya hukuk onayı eksik olabilir. Üretim onayı anlamına gelmez.
- `released`: Hem `approvals.accounting` hem `approvals.legal` `approved` olmalı; `approved_by` ve RFC3339 `approved_at` alanları zorunludur.

Onay veren kimlik rol, ekip veya kurumsal kullanıcı kimliği olmalıdır. İmza/parola, kişisel belge veya serbest metin hukuki görüş manifest içine yazılmaz.

## Doğrulama

Aday manifestin dosya sınırı, config kimliği, exact SHA ve rollback artefaktını doğrula:

```bash
go run ./cmd/bordro-api \
  -verify-release-manifest config/releases/tr-2026.12.release.json
```

Üretim kapısı olarak iki insan onayını da zorunlu tut:

```bash
go run ./cmd/bordro-api \
  -verify-release-manifest config/releases/tr-2026.12.release.json \
  -require-released
```

Çalışan servis belirli bir manifest ve config eşleşmesine bağlanabilir:

```bash
BORDRO_API_KEY='en-az-32-karakter-secret' \
go run ./cmd/bordro-api \
  -config config/tr-2026.12.json \
  -release-manifest config/releases/tr-2026.12.release.json \
  -require-released
```

## Yayın akışı

İlk SGDP aday manifesti `tr-2026-sgdp.01.release.json` rollback hedefi taşımaz; önceki onaylı SGDP artefaktı oluştuğunda sonraki manifeste eklenir.

1. Yeni config dosyasını yeni `rule_set_version` ile oluştur.
2. Exact dosya SHA-256 değerini manifestteki `artifact` alanına yaz.
3. Önce `candidate` ve iki `pending` onayla commit et; teknik test/benchmarkları çalıştır.
4. Muhasebe ve hukuk onaylarından sonra ilgili kimlik/zaman alanlarını doldurup durumu `released` yap.
5. `-require-released` kontrolünü deployment kapısında çalıştır.
6. Sorunda manifestteki doğrulanmış `rollback` config sürümüne ayrı deployment değişikliğiyle dön; geçmiş manifest veya config dosyasının byte içeriğini değiştirme.

SHA-256 yalnız artefakt bütünlüğü kimliğidir; kriptografik imza veya hukuki onayın kendisi değildir.
