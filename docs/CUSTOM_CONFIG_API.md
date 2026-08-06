# Dış config API sözleşmesi

Bu akış, çağıranın hazırladığı kural paketini Bordro Agent üzerinde kalıcı kayıt oluşturmadan kullanır. Config her istekte taşınır, strict doğrulanır, JSON nesnesinin exact byte içeriğinden SHA-256 kimliği üretilir ve istek tamamlandığında bırakılır. Nesnenin başındaki/sonundaki boşluk kimliğe dahil edilmez; nesne içindeki formatlama ve alan sırası byte içeriğinin parçasıdır.

## Güven sınırı

- `valid: true`, yalnız JSON şeması ile motor sözleşmesinin geçerli olduğunu gösterir.
- Servis config’in mevzuata, özelgeye veya işyeri uygulamasına uygunluğunu araştırmaz.
- Yanıt bu nedenle `trust: caller_supplied_unverified`, `stored: false` ve `legal_approval_verified: false` döndürür.
- Config en fazla 512 KiB, config ile hesap girdisinin toplamı en fazla 1 MiB olabilir.
- Unknown field, ikinci JSON nesnesi ve desteklenmeyen kural türleri reddedilir.
- Config veya personel girdisi uygulama tarafından kalıcı olarak yazılmaz.
- `/healthz` dışındaki tüm endpoint’ler en az 32 karakterlik `BORDRO_API_KEY` değerini `Authorization: Bearer` başlığında ister.

## 1. Config doğrulama

```bash
BASE_URL="https://bordro-agent.onrender.com"
API_KEY="...secret manager'dan alınan değer..."

curl -sS "$BASE_URL/v1/configs/validate" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @config/tr-2026.12.json
```

Başarılı yanıt:

```json
{
  "valid": true,
  "config": {
    "schema_version": "2",
    "profile_id": "tr-private-4a",
    "rule_set_version": "tr-2026.12",
    "rule_set_sha256": "...64 karakter...",
    "valid_from": "2026-01-01",
    "valid_to": "2026-12-31",
    "currency": "TRY",
    "trust": "caller_supplied_unverified",
    "stored": false,
    "legal_approval_verified": false
  }
}
```

## 2. Tek çalışan hesabı

Config ve normal `CalculationInput` tek envelope’a alınır:

```bash
printf '{"config":' > /tmp/bordro-with-config.json
command cat config/tr-2026.12.json >> /tmp/bordro-with-config.json
printf ',"calculation":' >> /tmp/bordro-with-config.json
command cat demo/request-standard.json >> /tmp/bordro-with-config.json
printf '}' >> /tmp/bordro-with-config.json

curl -sS "$BASE_URL/v1/calculate-with-config" \
  -H "Authorization: Bearer $API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @/tmp/bordro-with-config.json
```

Yanıt normal bordro sonucunu `result` altında taşır:

```json
{
  "config": {
    "rule_set_version": "tr-2026.12",
    "rule_set_sha256": "...",
    "trust": "caller_supplied_unverified",
    "stored": false,
    "legal_approval_verified": false
  },
  "result": {
    "rule_set_version": "tr-2026.12",
    "rule_set_sha256": "...",
    "gross_total": "100000.00",
    "net_pay": "75953.03"
  }
}
```

`calculation.profile_id` ve `calculation.rule_set_version`, envelope içindeki config kimliğiyle birebir eşleşmelidir. SHA alanının config metadata’sı ile sonuçta aynı olması, hesabın iletilen artefaktla yapıldığını gösterir. Config’i parse edip yeniden serialize etmek iç formatlamayı veya alan sırasını değiştirebileceğinden farklı SHA üretebilir; yukarıdaki örnek exact JSON nesnesini korur.

### Net ücret girdisi

`calculation.salary_input_mode` gönderilmezse `gross` kabul edilir. Net ücret hedefiyle hesaplamak için `calculation.salary_input_mode: "net"` seçilir ve tek `base_salary` satırının `amount` alanına net hedef yazılır. Motor bu hedefi, caller-supplied config ve `prior_state` içindeki kümülatif durumla birlikte değerlendirip brüt maaşı çözer. Hedef, `post_tax_deductions` uygulanmadan önceki net ücrettir. Puantajlı hesaplarda net hedef `calculation.timekeeping.monthly_net_salary` alanındadır; brüt modda `monthly_gross_salary` kullanılır.

Yanıtta `result.salary_input_mode`, net modda `result.net_salary_target`, çözülen `gross_total` ve `net_pay` birlikte bulunur. Kuruş bazındaki yuvarlama nedeniyle hedefin tam karşılığı bulunamazsa sonuç uygulanabilir ilk üst net tutarı ve `net_salary_target_rounded` uyarısını taşır.

## 3. Batch hesabı

```http
POST /v1/calculate-batch-with-config
```

```json
{
  "config": { "...": "tam kural paketi" },
  "batch": {
    "workplace_id": "opaque-workplace-1",
    "calculations": [],
    "employer_support_reconciliations": []
  }
}
```

Config batch boyunca yalnız bir kez doğrulanır. Mevcut 500 çalışan sınırı, cohort eşleşmesi ve işveren desteği mutabakat kuralları değişmez.

## 4. Geriye dönük SGK tahsisi

```http
POST /v1/allocate-retroactive-sgk-with-config
```

```json
{
  "config": { "...": "tam kural paketi" },
  "allocation": { "...": "RetroactiveSGKAllocationInput" }
}
```

## Hata sözleşmesi

| HTTP | Kod | Anlam |
|---:|---|---|
| 400 | `invalid_json` | Envelope bozuk, birden fazla JSON nesnesi var veya unknown field gönderildi. |
| 413 | `config_too_large` | Config 512 KiB sınırını aşıyor. |
| 415 | `unsupported_media_type` | `Content-Type: application/json` değil. |
| 422 | `invalid_config` | Config decode veya kural doğrulaması başarısız. |
| 422 | `validation_error` | Hesap girdisi config ile eşleşmiyor veya bordro fact’i geçersiz. |
| 500 | `calculation_error` | Beklenmeyen hesap hatası. |

Envelope endpoint’lerinde doğrulama alanları `calculation.*`, `batch.*` veya `allocation.*` önekiyle döner.

## Config yayın disiplini

Config içeriği değiştiğinde yeni bir `rule_set_version` yayımlanmalıdır. Aynı sürüm adı altında byte değişikliği SHA’yı değiştirse de bu yalnız teknik farkı görünür kılar; doğru yayın sürecinin yerine geçmez. Çağıran sistem tekrar üretilebilirlik için config’in exact artefaktını, `rule_set_sha256`, hesap girdisi ve sonucu kendi güvenli kayıt katmanında saklamalıdır.
