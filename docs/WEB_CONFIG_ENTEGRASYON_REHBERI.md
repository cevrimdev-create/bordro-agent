# Web Config Entegrasyon Rehberi

Bu doküman web/HRM tarafının Bordro Agent config paketleriyle nasıl çalışacağını anlatır.

Temel kural:

> Config seçimi global servis durumundan değil, her bordro isteğindeki `profile_id` ve `rule_set_version` alanlarından yapılır.

Böylece aynı servis üzerinde bir şirket `tr-2026.12`, başka bir şirket `tr-2026.01` ile aynı anda hesaplanabilir.

## 1. Web tarafının sorumluluğu

Web uygulaması:

1. Kullanıcının şirketi için config referansını seçer veya backend’den okur.
2. Seçilen config’in `profile_id` ve `rule_set_version` değerlerini şirket/bordro dönemi bağlamında taşır.
3. Form alanlarını seçilen config’e göre `/v1/capabilities` yanıtından üretir.
4. Bordro hesabı isteğine aynı config kimliğini ekler.
5. Sonuçtaki `rule_set_version` ve `rule_set_sha256` değerlerini audit kaydına alır.

Web frontend’ine ham config JSON dosyalarını gömmek gerekmez. API yalnızca config metadata’sını ve capabilities sözleşmesini döndürür.

## 2. API erişimi

API anahtarı browser koduna koyulmamalıdır. Önerilen akış:

```text
Browser → Web backend/BFF → Bordro Agent API
```

Web backend ortam değişkenleri:

```text
BORDRO_API_URL=https://bordro-agent.example.com
BORDRO_API_KEY=secret-manager-value
```

`GET /healthz` dışındaki endpoint’lerde şu header bulunmalıdır:

```http
Authorization: Bearer <BORDRO_API_KEY>
```

## 3. Config kataloğunu listeleme

Servis başlangıçta config klasöründeki tüm üst seviye `*.json` paketleri yükler. Web bu paketleri metadata olarak listeler:

```http
GET /v1/configs
Authorization: Bearer <BORDRO_API_KEY>
```

Örnek yanıt:

```json
{
  "active": {
    "profile_id": "tr-private-4a",
    "insurance_regime": "standard_4a",
    "rule_set_version": "tr-2026.12",
    "rule_set_sha256": "...64 karakter...",
    "valid_from": "2026-01-01",
    "valid_to": "2026-12-31",
    "currency": "TRY",
    "active": true
  },
  "configs": [
    {
      "profile_id": "tr-private-4a",
      "insurance_regime": "standard_4a",
      "rule_set_version": "tr-2026.01",
      "rule_set_sha256": "...64 karakter...",
      "valid_from": "2026-01-01",
      "valid_to": "2026-12-31",
      "currency": "TRY",
      "active": false
    },
    {
      "profile_id": "tr-private-4a",
      "insurance_regime": "standard_4a",
      "rule_set_version": "tr-2026.12",
      "rule_set_sha256": "...64 karakter...",
      "valid_from": "2026-01-01",
      "valid_to": "2026-12-31",
      "currency": "TRY",
      "active": true
    },
    {
      "profile_id": "tr-private-4a-sgdp",
      "insurance_regime": "sgdp_4a",
      "rule_set_version": "tr-2026-sgdp.01",
      "rule_set_sha256": "...64 karakter...",
      "valid_from": "2026-01-01",
      "valid_to": "2026-12-31",
      "currency": "TRY",
      "active": false
    }
  ]
}
```

Web tarafında config’i yalnız `rule_set_version` ile saklamayın. Kimlik çifti şudur:

```text
(profile_id, rule_set_version)
```

Örnek frontend state:

```ts
type ConfigRef = {
  profile_id: string;
  rule_set_version: string;
};

const selectedConfig: ConfigRef = {
  profile_id: "tr-private-4a",
  rule_set_version: "tr-2026.12",
};
```

## 4. Seçilen config’in capabilities bilgisini alma

Seçilen config’in form sözleşmesini query parametreleriyle keşfedin:

```http
GET /v1/capabilities?profile_id=tr-private-4a&rule_set_version=tr-2026.12
Authorization: Bearer <BORDRO_API_KEY>
```

TypeScript yardımcı fonksiyonu:

```ts
async function getCapabilities(config: ConfigRef) {
  const query = new URLSearchParams({
    profile_id: config.profile_id,
    rule_set_version: config.rule_set_version,
  });

  const response = await fetch(
    `${process.env.BORDRO_API_URL}/v1/capabilities?${query}`,
    {
      headers: {
        Authorization: `Bearer ${process.env.BORDRO_API_KEY}`,
      },
      cache: "no-store",
    },
  );

  if (!response.ok) {
    throw new Error(`Capabilities alınamadı: ${response.status}`);
  }

  return response.json();
}
```

Capabilities içinden özellikle şu alanlar okunur:

| Alan | Web’deki kullanım |
|---|---|
| `earning_types` | Kazanç/yan hak seçimleri ve birim tutar formu |
| `income_tax_deductions` | Çalışan sigorta primi indirim formu |
| `employer_benefits` | Özel sağlık/BES işveren menfaati formu |
| `post_tax_deductions` | Nafaka, haciz, avans ve özel kesinti formu |
| `timekeeping_policy` | Puantaj/fazla mesai alanları |
| `retroactive_sgk_policy` | Geriye dönük SGK tahsis ekranı |
| `incentives` | SGK işveren teşvikleri |
| `wage_tax_incentives` | 4691/5746 ücret teşvikleri |
| `employer_supports` | İşyeri destekleri |
| `rule_set_sha256` | Audit ve tekrar üretilebilirlik |

Config’te bulunmayan kodları web sabit olarak göstermemelidir. Gerekli `required_claim_facts` değerleri capabilities yanıtından okunmalı ve dış doğrulama tamamlandıktan sonra request’e eklenmelidir.

## 5. Tek çalışan bordro hesabı

Hesap isteği config kimliğini kendi gövdesinde taşır:

```http
POST /v1/calculate
Authorization: Bearer <BORDRO_API_KEY>
Content-Type: application/json
```

```json
{
  "profile_id": "tr-private-4a",
  "rule_set_version": "tr-2026.12",
  "period": "2026-07",
  "payment_date": "2026-07-31",
  "company": {
    "sector": "other",
    "manufacturing": false,
    "technology_development_zone": false,
    "research_design_center": false
  },
  "employee": {
    "opaque_id": "employee-123",
    "insurance_profile": "4a",
    "days": 30,
    "hours": 225,
    "retired_or_sgdp": false
  },
  "earnings": [
    {
      "code": "base_salary",
      "amount": "100000.00",
      "quantity": 1
    }
  ],
  "income_tax_deductions": [],
  "employer_benefits": [],
  "post_tax_deductions": [],
  "incentives": [],
  "wage_tax_incentives": [],
  "employer_supports": [],
  "prior_state": {
    "year": 2026,
    "as_of_period": "",
    "cumulative_income_tax_base_before_period": "0.00",
    "cumulative_minimum_wage_tax_base_before_period": "0.00",
    "cumulative_insurance_pension_deduction_before_period": "0.00"
  }
}
```

Başka şirket için yalnızca config kimliği değiştirilir; aynı servis üzerinde global aktivasyon yapılmaz:

```json
{
  "profile_id": "tr-private-4a",
  "rule_set_version": "tr-2026.01"
}
```

Sonuçta mutlaka şu kimlikler kontrol edilmelidir:

```json
{
  "profile_id": "tr-private-4a",
  "rule_set_version": "tr-2026.12",
  "rule_set_sha256": "...64 karakter..."
}
```

Web backend, sonucu kaydederken request ile response config kimliklerinin aynı olduğunu doğrulamalıdır.

## 6. Batch bordro

`POST /v1/calculate-batch` isteğinde config kimliği ilk `calculations[0]` elemanından çözülür.

Batch içindeki bütün çalışanlar aynı:

```text
profile_id
rule_set_version
period
payment_date
company
```

değerlerine sahip olmalıdır. Farklı şirket veya farklı config kullanan çalışanlar aynı batch’e konulmamalıdır. Her şirket/config grubu ayrı batch isteği olarak gönderilmelidir.

## 7. Geriye dönük SGK tahsisi

`POST /v1/allocate-retroactive-sgk` isteği de kendi kimliğini taşır:

```json
{
  "profile_id": "tr-private-4a",
  "rule_set_version": "tr-2026.12",
  "payment_kind": "wage",
  "amount": "20000.00",
  "earning_period": "2026-06",
  "payment_period": "2026-08",
  "eligibility_confirmed": true,
  "periods": [
    {
      "period": "2026-06",
      "premium_days": 30,
      "existing_sgk_base": "250000.00"
    }
  ]
}
```

## 8. `activate` endpoint’i ne zaman kullanılmalı?

```http
POST /v1/configs/activate
```

Bu endpoint config’i bellekte operasyonel aktif olarak değiştirir. `GET /healthz` ve query’siz `GET /v1/capabilities` bu aktif paketi gösterir.

Şirket bazlı bordro hesabında `activate` çağırmayın. Çünkü aktivasyon global bir servis görünümüdür. Şirketler için config seçimi doğrudan hesap request’inin `profile_id` ve `rule_set_version` alanlarıyla yapılmalıdır.

Aktivasyon:

- kalıcı değildir;
- servis restart edince başlangıç `-config` değerine dönülür;
- config dosyası deploy edilmeden yeni bir paket oluşturmaz;
- hesap isteklerinin request-scoped config çözümlemesini değiştirmez.

## 9. Hata yönetimi

| HTTP | Kod | Web davranışı |
|---:|---|---|
| `401` | `unauthorized` | API anahtarını browser’a koymadan web backend üzerinden yeniden dene |
| `404` | `config_not_found` | Katalogdaki config listesini yenile |
| `422` | `config_not_available` | Seçilen config bu deployment’ta yok; kullanıcıya geçerli paketleri göster |
| `422` | `validation_error` | `details` içindeki `field` ve `message` değerlerini ilgili forma bağla |
| `500` | `calculation_error` | Request’i otomatik tekrar etmek yerine log/correlation id ile incele |

Örnek config hatası:

```json
{
  "error": {
    "code": "config_not_available",
    "message": "istenen profile_id ve rule_set_version runtime config kataloğunda yok",
    "details": [
      {
        "code": "config_not_available",
        "field": "rule_set_version",
        "message": "servis başlangıcında yüklenmiş bir config seçilmelidir"
      }
    ]
  }
}
```

## 10. Web entegrasyon kontrol listesi

- [ ] API anahtarı yalnız web backend/BFF’te tutuluyor.
- [ ] Config seçiminde `profile_id + rule_set_version` birlikte saklanıyor.
- [ ] Şirket ve bordro dönemi config referansı taşıyor.
- [ ] Form alanları seçilen config’in capabilities yanıtından üretiliyor.
- [ ] `/v1/calculate` isteği config kimliğini gövdesinde taşıyor.
- [ ] Farklı config kullanan çalışanlar aynı batch’e konulmuyor.
- [ ] Sonuçtaki `rule_set_sha256` audit kaydına yazılıyor.
- [ ] Şirket bazlı hesap öncesinde `/v1/configs/activate` çağrılmıyor.
- [ ] Yeni config’in deployment’a dahil edilmesi gerektiği biliniyor.

Makine-okunabilir tam sözleşme: [`api/openapi.json`](../api/openapi.json). Hesap motorunun genel request örnekleri: [`README.md`](../README.md).
