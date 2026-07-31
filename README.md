# Bordro Agent

Stateless, config-driven Türkiye bordro hesaplama servisi.

İlk sürüm yalnızca özel sektör `4/a` çalışanı için aylık brüt ücret hesabını destekler:

- çalışan SGK ve işsizlik sigortası primleri;
- işveren yasal prim maliyetleri;
- 2026 ücret gelir vergisi tarifesi ve asgari ücret gelir vergisi istisnası;
- damga vergisi ve asgari ücret damga vergisi istisnası;
- prime esas kazanç alt/üst sınırları;
- dışarıdan alınan kümülatif gelir vergisi ve asgari ücret istisnası durumu (`prior_state`);
- çağıranın uygunluğunu doğruladığı 2026 işveren SGK 2/5 puan indirimleri;
- açıklamalı sonuç, uyarılar ve kural izi.

Asgari ücret desteği, diğer istihdam teşvikleri, icra/nafaka, emekli/SGDP, çoklu işveren, geriye dönük ödeme, PDF ve MUPHB çıktısı bu sürümde uygulanmaz. Desteklenen işveren indirimleri ve muhasebeci config kullanım kuralları [`config/README.md`](config/README.md) içindedir.

## Çalıştırma

Önce config’i doğrula:

```bash
go run ./cmd/bordro-api -config config/tr-2026.01.json -validate-config
```

API’yi başlat:

```bash
go run ./cmd/bordro-api -config config/tr-2026.01.json -addr :8080
```

Servis `POST /v1/calculate` ve `GET /healthz` endpoint’lerini açar.

## Render deploy

Kök dizindeki `Dockerfile` ve `render.yaml`, Render Blueprint ile Docker tabanlı web servisi oluşturmak için hazırdır. GitHub repo bağlandıktan sonra Render’da **New > Blueprint** seçip repo’yu göstererek `render.yaml` dosyasını uygula. `healthCheckPath` `/healthz` olarak ayarlıdır ve kalıcı disk kullanılmaz.

Render’ın verdiği `PORT` değişkeni servis tarafından otomatik kullanılır.

## Örnek istek

```bash
curl -sS http://localhost:8080/v1/calculate \
  -H 'Content-Type: application/json' \
  -d '{
    "profile_id": "tr-private-4a",
    "rule_set_version": "tr-2026.01",
    "period": "2026-07",
    "payment_date": "2026-07-31",
    "company": {
      "sector": "other"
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
        "amount": "33030.00",
        "quantity": 1
      }
    ],
    "prior_state": {
      "year": 2026,
      "as_of_period": "",
      "cumulative_income_tax_base_before_period": "0.00",
      "cumulative_minimum_wage_tax_base_before_period": "0.00"
    }
  }'
```

`earnings` içinde vergi veya SGK bayrağı gönderilmez. Bu sınıflandırmayı muhasebecinin yönettiği config içindeki `earning_types` belirler. Kullanıcı yalnızca tutar ve miktar gibi dönem verisini gönderir. `amount`, ilgili bordro dönemi için brüt tutardır; `quantity` ile çarpılır. Örneğin 40.000 TL temel ücret ve iki adet 5.000 TL brüt prim, dönem brütünü 50.000 TL yapar.

İlk profilde `employee.days`, çağıran sistemin hesaplayıp gönderdiği kesin SGK gün sayısıdır. Servis bu sayıyı SGK alt/üst sınırı ve asgari ücret istisnası için kullanır; aylık sözleşme ücretinden otomatik gün hesabı veya işe giriş/çıkış tarihinden otomatik bordro tutarı üretmez. `employment_start`, `employment_end` ve `hours` alanları biçim/tutarlılık kontrolünden geçer; puantajdan gün türetme ayrı bir kapsamdır.

İşveren indirimi kullanılacaksa request’e yalnızca uygunluğu dış süreçte doğrulanmış claim gönderilir:

```json
"incentives": [
  {
    "code": "sgk_employer_2_points",
    "eligibility_confirmed": true
  }
]
```

İndirim uygulanırsa sonuçta ayrı bir `employer_incentives` listesi oluşur. İndirimli gerçek işveren MYÖ primi `employer_costs` içindeki `employer_long_term` kalemidir. Claim gönderilmezse işveren teşviki uygulanmaz ve sonuç uyarı döndürür.

## Stateless sınırı

Servis config’i bellekte okur; çalışan verisini, istek gövdesini veya `prior_state` değerini kalıcı olarak yazmaz. Kümülatif gelir vergisi matrahını ve asgari ücret istisnası matrahını saklama, sonraki çağrıda `prior_state` olarak geri gönderme görevi çağıran sisteme aittir. `as_of_period` dolu olan sonraki dönem isteklerinde iki kümülatif alan da gönderilmelidir.

Config sürümleri değiştirilemez release artefaktları gibi ele alınmalıdır. Geçmiş bordroyu yeniden üretmek için çağıran sistem kullanılan config sürümünü, input’u ve sonucu kendi tarafında saklamalıdır.

## Test

```bash
go test ./...
go vet ./...
```

İnternetten alınan 2026 resmi ve bağımsız hesap örneklerinin kalem bazlı karşılaştırmaları [`BENCHMARKS_2026.md`](BENCHMARKS_2026.md) ve `internal/engine/testdata/benchmarks_2026.json` içindedir. Testler çalışma sırasında dış sitelere bağlanmaz; bağımsız hesaplayıcıların 0,01 TL’ye kadar bilinen yuvarlama farkı yalnızca fixture’da belirtilen gözlemlerde kabul edilir.
