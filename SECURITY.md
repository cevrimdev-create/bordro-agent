# Güvenlik sınırı

Bu servis çalışan verisini kalıcı olarak saklamayan bir hesap motorudur; ancak istek gövdesi bordro ve çalışan bilgisi içerdiği için ağ üzerinde hassas veri işleyen bir servis olarak ele alınmalıdır.

## Mevcut durum

- Uygulama içinde kimlik doğrulama veya yetkilendirme middleware'i yoktur.
- İstek/yanıt gövdeleri uygulama tarafından loglanmaz.
- Yanıtlarda `Cache-Control: no-store` ve `Pragma: no-cache` kullanılır.
- JSON gövdesi 1 MiB ile sınırlıdır ve bilinmeyen alanlar reddedilir. Batch endpoint ayrıca istek başına 500 çalışan sınırı uygular.
- HTTP sunucusunda header, okuma, yazma ve idle timeout'ları vardır.
- Config dosyası ve hesap sonucu `rule_set_sha256` ile ilişkilendirilir; bu bütünlük kimliğidir, kriptografik yayın imzası değildir.
- Caller-supplied config endpoint’leri config’i yalnız istek süresince kullanır, 512 KiB config/1 MiB toplam gövde sınırı uygular ve sonucu `caller_supplied_unverified` olarak işaretler. Teknik validation hukuki onay değildir.

## Üretim zorunlulukları

Servis doğrudan internete açık ve kimlik doğrulamasız yayınlanmamalıdır. Üretim ortamında en az şu kontroller dış gateway veya servis katmanında bulunmalıdır:

1. TLS ve çağıran servis kimliği doğrulaması.
2. İşyeri/tenant bazlı yetkilendirme ve oran sınırlama.
3. İstek/yanıt gövdelerini kaydetmeyen, yalnız teknik metadata içeren erişim logları.
4. Secret'ların environment/secret manager üzerinden sağlanması.
5. Config artefaktı için muhasebeci-hukuk onayı, değiştirilemez yayın ve rollback kaydı.
6. Girdi ve sonuç saklanacaksa bunun hesap motorunda değil, çağıran sistemin yetkili ve şifreli kayıt katmanında yapılması.
7. Batch çağrılarında `workplace_id` yalnız opaque bir ilişkilendirme anahtarıdır; tüm çalışanların bu yetkili işyeri/tenant kapsamına ait olduğunun gateway veya çağıran servis tarafından doğrulanması.
8. Dış config endpoint’lerinde tenant’ın yalnız kendi onaylı config’ini kullanabildiğinin gateway tarafından doğrulanması; gerekiyorsa config artefaktının müşteri anahtarıyla imzalanması ve imza doğrulamasının hesap öncesinde yapılması.

## Kimlik doğrulama kararı

Entegrasyon topolojisine göre üç güvenli seçenek vardır:

- API gateway tarafından doğrulanan kısa ömürlü JWT.
- Yalnız özel ağda, secret manager'dan gelen servis API anahtarı.
- Servisler arası mTLS.

Tercih edilen yöntem netleşmeden uygulama içine geçici veya varsayılan bir authentication davranışı eklenmemelidir. Render gibi internetten erişilebilen bir ortama çıkılacaksa deployment, gateway veya platform erişim katmanı tamamlanana kadar üretim trafiğine açılmamalıdır.
