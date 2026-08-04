# Güvenlik sınırı

Bu servis çalışan verisini kalıcı olarak saklamayan bir hesap motorudur; ancak istek gövdesi bordro ve çalışan bilgisi içerdiği için ağ üzerinde hassas veri işleyen bir servis olarak ele alınmalıdır.

## Mevcut durum

- Uygulama `/healthz` dışındaki tüm yolları `Authorization: Bearer` başlığındaki `BORDRO_API_KEY` ile korur.
- Sunucu anahtar eksikse, 32 karakterden kısaysa veya boşluk içeriyorsa başlamaz. Anahtar karşılaştırması SHA-256 özetleri üzerinde sabit zamanda yapılır.
- `/healthz` platform sağlık kontrolü için anonimdir ve çalışan/config verisi döndürmez; yalnız aktif profil, kural sürümü ve artefakt SHA kimliğini açıklar.
- İstek/yanıt gövdeleri uygulama tarafından loglanmaz.
- Yanıtlarda `Cache-Control: no-store` ve `Pragma: no-cache` kullanılır.
- JSON gövdesi 1 MiB ile sınırlıdır ve bilinmeyen alanlar reddedilir. Batch endpoint ayrıca istek başına 500 çalışan sınırı uygular.
- HTTP sunucusunda header, okuma, yazma ve idle timeout'ları vardır.
- Config dosyası ve hesap sonucu `rule_set_sha256` ile ilişkilendirilir; bu bütünlük kimliğidir, kriptografik yayın imzası değildir.
- Release manifesti exact config SHA’sını, ayrı muhasebe/hukuk onay durumlarını ve doğrulanmış rollback artefaktını taşır. `released` durumu iki onay olmadan teknik olarak reddedilir.
- Caller-supplied config endpoint’leri config’i yalnız istek süresince kullanır, 512 KiB config/1 MiB toplam gövde sınırı uygular ve sonucu `caller_supplied_unverified` olarak işaretler. Teknik validation hukuki onay değildir.

## Üretim zorunlulukları

Yerleşik ortak API anahtarı asgari servis kimliği sınırıdır; tenant veya kullanıcı yetkilendirmesi değildir. Üretim ortamında en az şu ek kontroller dış gateway veya servis katmanında bulunmalıdır:

1. TLS ve çağıran servis kimliği doğrulaması.
2. İşyeri/tenant bazlı yetkilendirme ve oran sınırlama.
3. İstek/yanıt gövdelerini kaydetmeyen, yalnız teknik metadata içeren erişim logları.
4. Secret'ların environment/secret manager üzerinden sağlanması.
5. Config artefaktı için muhasebeci-hukuk onayı, değiştirilemez yayın ve rollback kaydı.
6. Girdi ve sonuç saklanacaksa bunun hesap motorunda değil, çağıran sistemin yetkili ve şifreli kayıt katmanında yapılması.
7. Batch çağrılarında `workplace_id` yalnız opaque bir ilişkilendirme anahtarıdır; tüm çalışanların bu yetkili işyeri/tenant kapsamına ait olduğunun gateway veya çağıran servis tarafından doğrulanması.
8. Dış config endpoint’lerinde tenant’ın yalnız kendi onaylı config’ini kullanabildiğinin gateway tarafından doğrulanması; gerekiyorsa config artefaktının müşteri anahtarıyla imzalanması ve imza doğrulamasının hesap öncesinde yapılması.

## Kimlik doğrulama katmanları

Mevcut ortak Bearer anahtarı küçük pilot ve tek çağıran servis için başlangıç kontrolüdür. Entegrasyon büyüdüğünde aşağıdaki kimlik katmanlarından biriyle değiştirilmesi veya gateway arkasında tamamlanması gerekir:

- API gateway tarafından doğrulanan kısa ömürlü JWT.
- Yalnız özel ağda, secret manager'dan gelen servis API anahtarı.
- Servisler arası mTLS.

Render’da `BORDRO_API_KEY` secret olarak tutulmalı, kaynak koduna veya config paketine yazılmamalı ve kontrollü biçimde döndürülmelidir. Anonymous bir hesap çağrısı `401` almadan deployment üretim trafiğine açılmış sayılmaz.
