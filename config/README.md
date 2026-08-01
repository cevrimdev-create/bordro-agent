# Config paketi

Bu klasördeki JSON, çalışan kaydı değil; belirli bir dönem için değiştirilemez kural paketidir. Muhasebeci yeni dönem veya mevzuat değişikliği için mevcut dosyayı yerinde değiştirmek yerine yeni `rule_set_version` ile yeni bir dosya hazırlamalıdır.

Servis config yüklenirken dosyanın tam byte içeriğinden SHA-256 üretir. Bu kimlik JSON içine elle yazılmaz; `rule_set_sha256` olarak health, capabilities ve hesap sonucunda döndürülür. Aynı `rule_set_version` altında dosya içeriğinin değiştirilmesi hash’i değiştirir ve artefakt bütünlüğü farkını görünür kılar.

## Alanların sorumluluğu

| Alan | İçerik | Hazırlayan |
|---|---|---|
| `parameters` | Asgari ücret, SGK alt/üst sınırı, çalışan/işveren oranları, damga vergisi | Muhasebeci + resmi kaynak kontrolü |
| `rule_refs` | Motorun ürettiği ana hesap kalemlerinin kural ve kaynak kimlikleri | Muhasebeci/uyum |
| `earning_types` | Kullanıcının gönderebileceği kazanç kodları ve SGK/GV/damga/işveren bayrakları | Muhasebeci |
| `incentives` | Açıkça talep edilebilen, dönem ve işyeri koşulu tanımlı indirimler | Muhasebeci/uyum |
| `employer_supports` | İşyeri düzeyinde doğrulanıp personel hesabına tahsis edilen destek kredileri | Muhasebeci/uyum |
| `income_tax_brackets` | Dönem ücret gelir vergisi dilimleri | Muhasebeci + GİB |
| `sources` | Kuralın dayandığı resmi kaynak URL’si ve alınma tarihi | Muhasebeci/uyum |

## 2026 desteklenen işveren SGK indirim ve destekleri

`tr-2026.01.json` değiştirilmeyen ilk pakettir ve iki MYÖ indirimini içerir. `tr-2026.02.json` bunları koruyup 06111’i ekler. Aktif `tr-2026.03.json` ayrıca 2026 asgari ücret desteğini açar:

| Kod | Koşul | Fayda | Oran |
|---|---|---|---:|
| `sgk_employer_2_points` | İmalat dışı özel sektör | İşveren MYÖ priminden 2 puan | %2 |
| `sgk_employer_5_points_manufacturing` | `company.manufacturing=true` olan imalat işyeri | İşveren MYÖ priminden 5 puan | %5 |
| `sgk_06111` | 4447 Geçici 10 koşulları dış süreçte doğrulanmış çalışan | 2/5 puan indirimi sonrasında kalan MYÖ, GSS ve KVSK işveren payı | Kalan bakiye |

2/5 puan indirimleri işverenin malullük, yaşlılık ve ölüm sigortası payına uygulanır; GSS, kısa vadeli sigorta kolları ve işveren işsizlik primi azaltılmaz. 2026’da imalat dışı oranının 2 puana düşürüldüğü ve imalat için 5 puanın sürdüğü resmi SGK açıklamasında belirtilmiştir. [SGK güncel teşvik/indirim sayfası](https://www.sgk.gov.tr/Content/Post/c52f99f0-da6c-4029-9b9a-a0d6f96a6a42/Guncel-Sigorta-Primi-Tesvik-Destek-ve-Indirimleri-2026-01-12-03-04-11) ve [ÇSGB 2026 işveren maliyet tablosu](https://www.csgb.gov.tr/poco-pages/asgari-ucret/) kaynak olarak config’e işlenmiştir.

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

`eligibility_confirmed` gönderilmez veya `false` olursa hesap reddedilir. İmalat teşviki seçilip `company.manufacturing` alanı `true` değilse veya iki karşılıklı dışlanan teşvik birlikte gönderilirse hesap reddedilir. Teşvik uygulandığında sonuçta indirim tutarı `employer_incentives` altında ayrı kalem olarak, indirimli primler ise `employer_costs` kırılımında görünür.

### 06111 uygunluk sözleşmesi

Resmî SGK sayfasına göre 06111; 01.03.2011–31.12.2026 arasında işe alınan, 18 yaşından büyük, önceki altı ay işsiz olan, son altı aylık ortalama sigortalı sayısına ilave edilen ve fiilen çalıştırılan sigortalılar için 6–54 ay uygulanabilir. İşyeri tarafında süresinde bildirim/ödeme, borçsuzluk veya geçerli yapılandırma ve kayıt dışı sigortalı tespiti bulunmaması gibi koşullar vardır. Motor bu gerçekleri türetmez; çağıran sistem aşağıdaki normalize sonuçların tamamını doğrular:

```json
{
  "code": "sgk_06111",
  "eligibility_confirmed": true,
  "facts": {
    "hire_date_in_legal_window": true,
    "age_over_18_at_hire": true,
    "unemployed_previous_six_months": true,
    "additional_to_average_headcount": true,
    "actually_worked": true,
    "eligible_insurance_document_type": true,
    "declaration_submitted_on_time": true,
    "premiums_paid_on_time": true,
    "sgk_debt_status": "clear",
    "no_unregistered_employment_finding": true,
    "support_period_active": true
  }
}
```

`sgk_debt_status` için `clear` veya `restructured_current` kabul edilir. SGK teşvik sayfası faydayı prime esas kazanç üzerinden hesaplanan işveren sigorta primi payının tamamı olarak tanımlar. [SGK 2011/45 Genelgesi](https://destekal.sgk.gov.tr/dokumanlar/2011-45.pdf), 5510 kapsamındaki puan indiriminin önce, 06111’in kalan işveren payına sonra uygulanacağını açıklar. Bu nedenle motor 2/5 puan indirimini ayrı bir tasarruf satırı olarak hesaplar; ardından 06111 kalan `employer_long_term`, `employer_health` ve `employer_short_term` bakiyelerini kapatır. İşveren işsizlik primi `employer_unemployment` kapsam dışındadır ve ödenmeye devam eder.

### 2026 asgari ücret desteği

5510 Geçici 112 uyarınca destek, 2026 Ocak–Aralık döneminde uygun prim ödeme gün sayısının günlük 42,33 TL ile çarpılması ve işverenin SGK prim borcundan mahsup edilmesi yoluyla uygulanır. Mevcut işyerlerinde 2025 aynı ayındaki uygun gün üst sınırı ve günlük PEK eşiği; 2026’da ilk kez açılan işyerlerinde ise cari günler esas alınır. Standart, toplu iş sözleşmeli ve linyit/taşkömürü işyerleri için 2025 günlük eşikleri sırasıyla 1.300 TL, 2.600 TL ve 3.467 TL’dir.

Bu kurallar tek personel bordrosundan güvenle türetilemeyecek işyeri toplamlarıdır. Çağıran sistem önce işyeri için toplam uygun günü belirler, günleri personel sonuçlarına en fazla bir kez tahsis eder ve claim içinde uzlaştırmayı doğrular:

```json
{
  "code": "minimum_wage_support_2026",
  "eligibility_confirmed": true,
  "allocated_eligible_premium_days": 30,
  "facts": {
    "eligibility_basis": "existing_standard_1300",
    "allocated_days_reconciled_with_workplace_total": true,
    "not_5335_public_entity": true,
    "declaration_submitted_on_time": true,
    "premiums_paid_on_time": true,
    "sgk_debt_status": "clear",
    "minimum_employee_count_condition_satisfied": true,
    "no_unregistered_employment_finding": true,
    "no_fake_insured_finding": true,
    "earnings_understatement_status": "none"
  }
}
```

`eligibility_basis`; `existing_standard_1300`, `existing_collective_agreement_2600`, `existing_lignite_hard_coal_3467` veya `new_2026_workplace_no_threshold` olabilir. `earnings_understatement_status` için `none` ya da SGK ihtarı sonrasında süresinde tamamlanan durumlarda `corrected_within_notice_period` kabul edilir.

Motor desteği prim teşviklerinden sonra ayrı kredi olarak hesaplar, `employer_supports` listesinde gün/birim/tutar kırılımıyla döndürür ve `employer_costs.total_employer_cost` değerinden düşer. Kanundaki kesin formül nedeniyle 30 gün sonucu `30 × 42,33 = 1.269,90 TL`’dir. SGK özetindeki “aylık 1.270 TL” ifadesi tam liraya yuvarlatılmış gösterimdir; hesap motoru günlük kanun tutarına 10 kuruş eklemez. [SGK güncel destek sayfası](https://www.sgk.gov.tr/Content/Post/c52f99f0-da6c-4029-9b9a-a0d6f96a6a42/Guncel-Sigorta-Primi-Tesvik-Destek-ve-Indirimleri-2026-01-12-03-04-11) ve [7573 sayılı Kanun metni](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/bdf52380-b42e-40d5-b616-97b8bdbeaccd.htm) kural paketinde kaynak olarak tutulur.

Tekil `/v1/calculate` çağrısı, tahsisin işyeri toplamıyla eşleştiğine ilişkin doğrulanmış fact’i kabul eder ancak diğer çalışanları göremediği için toplamı yeniden hesaplayamaz. `/v1/calculate-batch` aynı işyeri ve dönemdeki tüm tahsisleri `employer_support_reconciliations[].workplace_eligible_premium_days` ile birebir karşılaştırır. Config desteği kullanan işyeri entegrasyonlarında mümkün olduğunda batch akışı tercih edilmelidir.

## Genel işveren prim bileşeni teşvik modeli

Mevcut 2/5 puan kuralları geriye uyumlu `employer_long_term_rate_reduction` türünü kullanır ve otomatik olarak yalnız `employer_long_term` bileşenini hedefler. Yeni bir mevzuat kuralı bir veya birden fazla işveren prim bileşenini azaltıyorsa aşağıdaki genel tür kullanılabilir:

```json
{
  "code": "example_component_incentive",
  "description": "Yalnız örnek işveren prim bileşeni indirimi",
  "kind": "employer_premium_component_rate_reduction",
  "applies_to": ["employer_health", "employer_short_term"],
  "rate": "0.01",
  "valid_from": "2026-01-01",
  "valid_to": "2026-12-31",
  "required_claim_facts": [
    {
      "code": "timely_declaration",
      "type": "boolean",
      "expected_boolean": true
    },
    {
      "code": "debt_status",
      "type": "enum",
      "allowed_values": ["clear", "restructured"]
    }
  ],
  "mutually_exclusive_group": "example_component_incentive",
  "rule_id": "example.incentive.component",
  "source_id": "verified-official-source"
}
```

Desteklenen hedefler `employer_long_term`, `employer_health`, `employer_short_term` ve `employer_unemployment` değerleridir. Oran, hedeflenen her bileşenin config’teki temel oranını aşamaz. Aynı hesap aşamasında aynı prim bileşenini hedefleyen iki sabit indirim veya iki kalan-bakiye desteği reddedilir. `employer_premium_remaining_balance_coverage` türü ise sabit puan indirimlerinden sonra çalıştığı için aynı bileşende sabit indirimle bilinçli olarak koordine edilebilir; bu türde `rate` bulunmaz.

Bu teknik desteğin bulunması herhangi bir teşviki kendiliğinden hukuken geçerli yapmaz. Yeni kural ancak resmi kaynak, yürürlük tarihleri, uygunluk sözleşmesi ve benchmark testleri tamamlandıktan sonra dönem config’ine eklenmelidir.

Config `required_claim_facts` tanımlıyorsa çağıran sistem uygunluğu dış süreçte doğruladıktan sonra normalize edilmiş sonuçları claim içinde göndermelidir:

```json
{
  "code": "example_component_incentive",
  "eligibility_confirmed": true,
  "facts": {
    "timely_declaration": true,
    "debt_status": "clear"
  }
}
```

Fact türü yalnız `boolean` veya config’in sınırladığı string `enum` olabilir. Eksik, yanlış tipli, izin verilmeyen değerli veya config’te tanımsız fact hesabı reddettirir. Belge numarası, çalışan adı, TCKN veya serbest açıklama gibi kanıt/kişisel veriler fact olarak motora gönderilmemelidir; motor yalnız doğrulama sürecinin normalize edilmiş sonucunu alır.

## Kazanç kodu hazırlama

Kullanıcı request içinde yalnızca config’te tanımlı `code`, dönem `amount` ve `quantity` gönderir. Vergiye veya prime tabi olup olmadığı request’ten değil, `earning_types` bayraklarından okunur. Yeni bir kazanç türü eklemeden önce şu dört bayrak resmi kaynağa göre ayrı ayrı değerlendirilmelidir:

- `sgk_base`
- `income_tax_base`
- `stamp_tax_base`
- `employer_cost`

Bir kodun tüm bayraklarını varsayılan olarak `true` yapmak güvenli değildir; ücret, prim, yemek/yan hak, masraf karşılığı ve özel ödemeler ayrı mevzuat değerlendirmesi gerektirebilir.

## Yayına alma kontrol listesi

1. Yeni dosyanın `schema_version`, `valid_from`, `valid_to` ve `rule_set_version` değerlerini güncelle.
2. Her yeni oran, eşik, kazanç, teşvik veya destek için `rule_id`, birincil `source_id`, gerekiyorsa `additional_source_ids`, URL ve `retrieved_at` ekle.
3. `go run ./cmd/bordro-api -config <dosya> -validate-config` çalıştır.
4. İlgili benchmark/edge-case testlerini ekle; dış hesaplayıcı farkı varsa toleransı test fixture’ında açıkça belirt.
5. Config’i mevcut dosyanın üzerine yazma; yeni commit ve yeni sürüm olarak yayınla.
6. Yayınlanan artefaktın `rule_set_version` ve `rule_set_sha256` değerlerini birlikte kaydet.
