# Config paketi

Bu klasördeki JSON, çalışan kaydı değil; belirli bir dönem için değiştirilemez kural paketidir. Muhasebeci yeni dönem veya mevzuat değişikliği için mevcut dosyayı yerinde değiştirmek yerine yeni `rule_set_version` ile yeni bir dosya hazırlamalıdır.

## Alanların sorumluluğu

| Alan | İçerik | Hazırlayan |
|---|---|---|
| `parameters` | Asgari ücret, SGK alt/üst sınırı, çalışan/işveren oranları, damga vergisi | Muhasebeci + resmi kaynak kontrolü |
| `rule_refs` | Motorun ürettiği ana hesap kalemlerinin kural ve kaynak kimlikleri | Muhasebeci/uyum |
| `earning_types` | Kullanıcının gönderebileceği kazanç kodları ve SGK/GV/damga/işveren bayrakları | Muhasebeci |
| `incentives` | Açıkça talep edilebilen, dönem ve işyeri koşulu tanımlı indirimler | Muhasebeci/uyum |
| `income_tax_brackets` | Dönem ücret gelir vergisi dilimleri | Muhasebeci + GİB |
| `sources` | Kuralın dayandığı resmi kaynak URL’si ve alınma tarihi | Muhasebeci/uyum |

## 2026 desteklenen işveren SGK indirimleri

`tr-2026.01.json` içinde şu iki indirim tanımlıdır:

| Kod | Koşul | İndirim matrahı | Oran |
|---|---|---|---:|
| `sgk_employer_2_points` | İmalat dışı özel sektör | İşveren MYÖ primi | %2 |
| `sgk_employer_5_points_manufacturing` | `company.manufacturing=true` olan imalat işyeri | İşveren MYÖ primi | %5 |

Bu indirimler işverenin malullük, yaşlılık ve ölüm sigortası payına uygulanır; GSS, kısa vadeli sigorta kolları ve işveren işsizlik primi azaltılmaz. 2026’da imalat dışı oranının 2 puana düşürüldüğü ve imalat için 5 puanın sürdüğü resmi SGK açıklamasında belirtilmiştir. [SGK güncel teşvik/indirim sayfası](https://www.sgk.gov.tr/Content/Post/c52f99f0-da6c-4029-9b9a-a0d6f96a6a42/Guncel-Sigorta-Primi-Tesvik-Destek-ve-Indirimleri-2026-01-12-03-04-11) ve [ÇSGB 2026 işveren maliyet tablosu](https://www.csgb.gov.tr/poco-pages/asgari-ucret/) kaynak olarak config’e işlenmiştir.

Motor uygunluğu kendisi araştırmaz. Çağıran sistem, muhasebeci/uyum sürecinde doğrulanmış bir teşvik için isteğe şu claim’i eklemelidir:

```json
{
  "incentives": [
    {
      "code": "sgk_employer_2_points",
      "eligibility_confirmed": true
    }
  ]
}
```

`eligibility_confirmed` gönderilmez veya `false` olursa hesap reddedilir. İmalat teşviki seçilip `company.manufacturing` alanı `true` değilse veya iki karşılıklı dışlanan teşvik birlikte gönderilirse hesap reddedilir. Teşvik uygulandığında sonuçta indirim tutarı `employer_incentives` altında ayrı kalem olarak, indirimli prim ise `employer_costs.employer_long_term` içinde görünür.

## Kazanç kodu hazırlama

Kullanıcı request içinde yalnızca config’te tanımlı `code`, dönem `amount` ve `quantity` gönderir. Vergiye veya prime tabi olup olmadığı request’ten değil, `earning_types` bayraklarından okunur. Yeni bir kazanç türü eklemeden önce şu dört bayrak resmi kaynağa göre ayrı ayrı değerlendirilmelidir:

- `sgk_base`
- `income_tax_base`
- `stamp_tax_base`
- `employer_cost`

Bir kodun tüm bayraklarını varsayılan olarak `true` yapmak güvenli değildir; ücret, prim, yemek/yan hak, masraf karşılığı ve özel ödemeler ayrı mevzuat değerlendirmesi gerektirebilir.

## Yayına alma kontrol listesi

1. Yeni dosyanın `schema_version`, `valid_from`, `valid_to` ve `rule_set_version` değerlerini güncelle.
2. Her yeni oran, eşik, kazanç veya teşvik için `rule_id`, `source_id`, URL ve `retrieved_at` ekle.
3. `go run ./cmd/bordro-api -config <dosya> -validate-config` çalıştır.
4. İlgili benchmark/edge-case testlerini ekle; dış hesaplayıcı farkı varsa toleransı test fixture’ında açıkça belirt.
5. Config’i mevcut dosyanın üzerine yazma; yeni commit ve yeni sürüm olarak yayınla.
