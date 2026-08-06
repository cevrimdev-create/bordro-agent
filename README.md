# Bordro Agent

Stateless, config-driven Türkiye bordro hesaplama servisi.

## Ürün sözleşmesi

- Servis bir bordro kayıt sistemi değil, deterministik bir hesaplama motorudur.
- Çalışan, işyeri ve dönem verileri çağıran sistemden gelir; servis bunları veritabanında veya kalıcı dosyada saklamaz.
- Mevzuata bağlı oran, sınır, kazanç sınıflandırması ve desteklenen teşvikler muhasebecinin yönettiği, sürümlü config paketlerinde tanımlanır. Bunlar mümkün olduğunca uygulama koduna gömülmez.
- Çağıran sistem dönem verisini ve gerekiyorsa önceki kümülatif durumu gönderir. Motor hesap sonucunu, matrah ve kesinti kırılımlarını, açıklamaları, uyarıları, kural izini ve bir sonraki dönem durumunu döndürür.
- Teşvik uygunluğu veya bordro dışı hukuki gerçekler motor tarafından tahmin edilmez; yalnızca dış süreçte doğrulanmış girdiler hesaplanır.

Ana `tr-private-4a` profili özel sektör `4/a` çalışanı için aylık brüt ücret hesabını destekler; `salary_input_mode: "net"` seçildiğinde aynı sözleşme net ücret hedefinden brütü kuruş bazında çözer. Alan gönderilmezse geriye dönük uyumluluk için `gross` kullanılır:

- çalışan SGK ve işsizlik sigortası primleri;
- işveren yasal prim maliyetleri;
- 2026 ücret gelir vergisi tarifesi ve asgari ücret gelir vergisi istisnası;
- damga vergisi ve asgari ücret damga vergisi istisnası;
- prime esas kazanç alt/üst sınırları;
- dışarıdan alınan kümülatif gelir vergisi ve asgari ücret istisnası durumu (`prior_state`);
- çalışanın ödediği özel sağlık/şahıs sigortası primlerinin doğrulanmış claim üzerinden gelir vergisi matrahından indirimi, ortak aylık ve yıllık sınır durumu;
- işveren özel sağlık ve BES ödemelerinde ortak `%30` SGK istisnası, seçilebilir `%15` vergi tahsisi ve net menfaat brütleştirmesi;
- nafaka, adi ücret haczi, avans ve yazılı yetkili özel kesintilerin doğrulanmış talimat ve yasal öncelikle net ücrete uygulanması;
- doğrulanmış puantaj özetinden eksik günlü aylık ücret, fazla çalışma ve fazla sürelerle çalışma kazançlarının config oranlarıyla türetilmesi;
- geriye dönük ücret ve ücret dışı ödemelerin açık dönem SGK kapasitelerine stateless olarak tahsis edilmesi;
- çağıranın uygunluğunu doğruladığı 2026 işveren SGK 2/5 puan indirimleri ve 4447 Geçici 10 kapsamındaki 06111 desteği;
- 4691 teknokent ve 5746/TÜBİTAK Ar-Ge ücretlerinde 40 asgari ücret sınırı, gelir vergisi stopaj terkini, damga vergisi istisnası ve 5746/15746 SGK işveren payı desteği;
- çağıranın işyeri toplamıyla uzlaştırıp personele tahsis ettiği uygun prim günleri üzerinden 2026 asgari ücret desteği;
- config kaynaklı nakit/ayni kazanç ayrımı, çalışılan gün veya saat miktarı, tarih dilimli günlük limitler ve kazanç satırı bazında SGK/GV/damga matrah istisnaları;
- temel ücret, brüt prim/ikramiye, brüt fazla çalışma, nakit/işyerinde/kartla yemek ve nakit/ayni ulaşım kodları;
- `base_salary` için brüt veya net giriş modu; net modda hedef, post-tax kesintilerinden önceki çalışan netidir;
- açıklamalı sonuç, uyarılar ve kural izi.

`tr-private-4a-sgdp` için ayrıca teknik bir 2026 aday profili vardır. Bu dar profil yalnız `base_salary`, `%7,5` çalışan SGDP, `%22,5` işveren SGDP, `%2,25` kısa vadeli sigorta kolu, gelir/damga vergisi ve asgari ücret istisnalarını hesaplar. SGDP teşvikleri, işveren destekleri, geniş kazanç kataloğu, yan haklar, puantaj ve geriye dönük tahsis; ayrı kaynak ve onay tamamlanana kadar kapalıdır. Gerçek vaka pilotu ile muhasebe/hukuk onayı tamamlanmadığı için [`config/releases/tr-2026-sgdp.01.release.json`](config/releases/tr-2026-sgdp.01.release.json) `candidate` durumundadır ve üretim onayı değildir.

06111 ve 5746/15746 dışındaki standart profil istihdam teşvikleri, çoklu işveren, PDF ve MUPHB çıktısı uygulanmaz. Desteklenen işveren indirim/destekleri ve muhasebeci config kullanım kuralları [`config/README.md`](config/README.md) içindedir.

## Çalıştırma

Önce config’i doğrula:

```bash
go run ./cmd/bordro-api -config config/tr-2026.12.json -validate-config
```

API’yi başlat:

```bash
export BORDRO_API_KEY='yerel-gelistirme-icin-en-az-32-karakter'
go run ./cmd/bordro-api -config config/tr-2026.12.json -addr :8080
```

Sunucu `BORDRO_API_KEY` olmadan veya anahtar 32 karakterden kısaysa başlamaz. `GET /healthz` platform sağlık kontrolü için anonimdir; diğer tüm endpoint’ler `Authorization: Bearer` başlığı ister.

Servis aktif runtime config’i için `POST /v1/calculate`, `POST /v1/calculate-batch` ve `POST /v1/allocate-retroactive-sgk` endpoint’lerini açar. Dışarıdan sağlanan config’ler `POST /v1/configs/validate`, `POST /v1/calculate-with-config`, `POST /v1/calculate-batch-with-config` ve `POST /v1/allocate-retroactive-sgk-with-config` üzerinden hiçbir veri saklanmadan kullanılabilir. `GET /v1/configs` katalogu ve aktif paketi, `GET /v1/capabilities` ile `GET /healthz` ise aktif runtime config’i açıklar.

Makine-okunabilir HTTP sözleşmesi [`api/openapi.json`](api/openapi.json) içindedir. OpenAPI dosyası tek çalışan, işyeri-dönem batch ve geriye dönük SGK tahsis endpoint’lerini; capabilities/health yanıtlarını, strict request alanlarını ve hata modellerini tanımlar.

## Aktif kural paketini keşfetme

Capabilities yanıtı aktif profilin `insurance_regime` değerini de açıkça taşır (`standard_4a` veya `sgdp_4a`).

```bash
curl -sS http://localhost:8080/v1/capabilities \
  -H "Authorization: Bearer $BORDRO_API_KEY"
```

Belirli bir şirketin kullanacağı paketin form sözleşmesini keşfetmek için config kimliğini query ile ver:

```bash
curl -sS 'http://localhost:8080/v1/capabilities?profile_id=tr-private-4a&rule_set_version=tr-2026.12' \
  -H "Authorization: Bearer $BORDRO_API_KEY"
```

Bu endpoint aktif profil ve kural sürümünü, config artefaktının `rule_set_sha256` kimliğini, yürürlük aralığını, para birimini, `salary_input_modes` (`gross`, `net`) ve desteklenen kazanç/teşvik/destek kodlarını döndürür. Her kazanç için miktar birimi, varsa kabul edilen azami birim tutar, nakit ödenip ödenmediği, işveren maliyetine girip girmediği, SGK/GV/damga matrah davranışları, tarihli istisna `periods` dizileri ve gerekli doğrulanmış `required_claim_facts` ilan edilir. Çalışan sigorta primi indirimleri `income_tax_deductions`, işveren özel sağlık/BES kuralları `employer_benefits`, net kesintiler `post_tax_deductions`, puantaj aritmetiği `timekeeping_policy`, geriye dönük tahsis davranışı `retroactive_sgk_policy`, SGK teşvikleri `incentives`, 4691/5746 ücret rejimleri `wage_tax_incentives` ve işyeri bazlı krediler `employer_supports` altında gösterilir. Çağıran sistem böylece bu listeleri kendi kodunda tekrar hardcode etmek zorunda kalmaz.

## Canlı serviste config seçimi

Servis tek kez başlatıldıktan sonra aynı instance içindeki paketler arasında geçiş yapılabilir. Başlangıçta `-config` ile seçilen paket aktif olur; `-config` dosyasının bulunduğu klasördeki üst seviye `*.json` paketler runtime config kataloğuna alınır. Release manifestleri veya `config/releases/` altındaki dosyalar kataloğa dahil edilmez.

Katalogu listele:

```bash
curl -sS http://localhost:8080/v1/configs \
  -H "Authorization: Bearer $BORDRO_API_KEY"
```

Config’i canlı olarak değiştir:

```bash
curl -sS -X POST http://localhost:8080/v1/configs/activate \
  -H "Authorization: Bearer $BORDRO_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "profile_id": "tr-private-4a-sgdp",
    "rule_set_version": "tr-2026-sgdp.01"
  }'
```

Bu seçim bellekte tutulur ve `GET /v1/capabilities` ile `GET /healthz` için aktif paketi değiştirir. Asıl hesap endpoint’lerinde (`/v1/calculate`, batch ve geriye dönük SGK) `profile_id` ve `rule_set_version` istekten okunur; servis ilgili paketi katalogdan request-scoped olarak çözer. Böylece aynı anda `.12` isteyen bir şirket ile `.01` isteyen başka bir şirket birbirini etkilemez. Devam eden hesap kendi engine snapshot’ıyla tamamlanır. `persisted: false` olduğu için servis yeniden başlarsa başlangıçtaki `-config` paketi aktif görünür; hesap istekleri yine kendi `profile_id`/`rule_set_version` çiftine göre çözülür. `POST /v1/configs/activate` daha çok varsayılan görünümü/operasyonel aktif paketi değiştirmek içindir; farklı şirketler için bunu çağırmak gerekmez.

## Dışarıdan config kullanımı

Caller-supplied config akışı upload-once/config-id modeli değildir. Config, ilgili hesap isteğinde JSON nesnesi olarak taşınır; servis config’i strict şemayla doğrular, nesnenin dışındaki boşluk hariç exact byte içeriğinden SHA-256 üretir, yalnız o çağrı için geçici engine oluşturur ve config’i saklamaz. Tek config en fazla 512 KiB, toplam HTTP gövdesi en fazla 1 MiB olabilir.

Önce config’i tek başına doğrula:

```bash
curl -sS http://localhost:8080/v1/configs/validate \
  -H "Authorization: Bearer $BORDRO_API_KEY" \
  -H 'Content-Type: application/json' \
  --data-binary @config/tr-2026.12.json
```

Ardından config ile hesap girdisini tek envelope içinde gönder:

```json
{
  "config": { "...": "tam kural paketi" },
  "calculation": { "...": "CalculationInput" }
}
```

Çalıştırılabilir örnek:

```bash
./demo/run-custom-config.sh
```

Başarılı yanıt `config.trust = "caller_supplied_unverified"`, `config.stored = false` ve `config.legal_approval_verified = false` alanlarını açıkça taşır. `valid: true` yalnız teknik şema/engine uyumluluğudur; mevzuat veya muhasebe onayı değildir. Ayrıntılı sözleşme ve curl örnekleri [`docs/CUSTOM_CONFIG_API.md`](docs/CUSTOM_CONFIG_API.md) içindedir.

## Render deploy

Kök dizindeki `Dockerfile` ve `render.yaml`, Render Blueprint ile Docker tabanlı web servisi oluşturmak için hazırdır. GitHub repo bağlandıktan sonra Render’da **New > Blueprint** seçip repo’yu göstererek `render.yaml` dosyasını uygula. `healthCheckPath` `/healthz` olarak ayarlıdır ve kalıcı disk kullanılmaz.

Render’ın verdiği `PORT` değişkeni servis tarafından otomatik kullanılır. Blueprint, `BORDRO_API_KEY` değerini `sync: false` secret olarak ister; deploy’dan önce en az 32 karakterlik rastgele bir değer tanımlanmalıdır. Secret eksikse servis güvenli şekilde başlamaz.

Yerleşik Bearer API anahtarı yalnız asgari servis kimliği sınırıdır. Tenant bazlı yetkilendirme, anahtar rotasyonu, rate limiting ve erişim logları üretimde yine gateway/özel ağ katmanında sağlanmalıdır. Güvenlik sınırı [`SECURITY.md`](SECURITY.md) içinde açıklanmıştır.

## Örnek istek

```bash
curl -sS http://localhost:8080/v1/calculate \
  -H "Authorization: Bearer $BORDRO_API_KEY" \
  -H 'Content-Type: application/json' \
  -d '{
    "profile_id": "tr-private-4a",
    "rule_set_version": "tr-2026.12",
    "period": "2026-07",
    "payment_date": "2026-07-31",
    "company": {
      "sector": "other",
      "manufacturing": false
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
    "income_tax_deductions": [],
    "prior_state": {
      "year": 2026,
      "as_of_period": "",
      "cumulative_income_tax_base_before_period": "0.00",
      "cumulative_minimum_wage_tax_base_before_period": "0.00",
      "cumulative_insurance_pension_deduction_before_period": "0.00"
    }
  }'
```

`earnings` içinde vergi veya SGK bayrağı gönderilmez. Bu sınıflandırmayı muhasebecinin yönettiği config içindeki `earning_types` belirler. Kullanıcı yalnızca kod, birim tutar ve miktarı gönderir; motor `amount × quantity` hesaplar. Miktarın `payment`, `worked_day` veya `hour` olduğu `/v1/capabilities` yanıtındaki `quantity_unit` alanından keşfedilir. `worked_day` miktarı `employee.days` değerini aşamaz.

### Brüt veya net ücret girişi

Varsayılan `salary_input_mode` değeri `gross`’tur. Net ücret girmek için `base_salary.amount` alanına hedef neti yazıp modu `net` seç:

```json
{
  "salary_input_mode": "net",
  "earnings": [
    { "code": "base_salary", "amount": "75953.03", "quantity": 1 }
  ]
}
```

Motor `base_salary` brütünü; SGK, gelir vergisi, damga vergisi, kümülatif `prior_state`, istisna ve varsa yan hakları hesaba katarak çözer. Hedef, post-tax kesintilerinden (`post_tax_deductions`) önceki net ücrettir. Sonuçta `salary_input_mode`, `net_salary_target`, çözülen brüt `gross_total` ve net ödeme birlikte döner. Kuruş yuvarlaması nedeniyle hedefin tam karşılığı mümkün değilse motor uygulanabilir ilk üst tutarı seçip `net_salary_target_rounded` uyarısı verir.

Puantaj kullanılıyorsa net hedef `timekeeping.monthly_net_salary` alanına yazılır; `monthly_gross_salary` alanını net modda gönderme. Motor sonucu `timekeeping.monthly_gross_salary` içinde çözülen aylık brütle döndürür. Puantajlı net hedef, ilgili dönemin ücreti ve puantajdan türeyen zamlı çalışmaların toplam netini hedefler.

Aktif `tr-2026.12` paketi önceki dokuz kazanca ek olarak yalnız puantaj katmanının ürettiği `derived_overtime_pay` ve `derived_extra_hours_pay` kodlarını destekler. Hazır hesaplanmış çalışma ücreti hâlâ `overtime_pay` ile gönderilebilir; aynı istekte `timekeeping` kullanılırsa motorun üreteceği `base_salary` ve türetilmiş zamlı çalışma kodları ayrıca gönderilemez.

Nakit yemek ve yemek kartı yardımında SGK istisnası 1 Ocak–16 Nisan 2026 çalışılan günleri için 158 TL, 17 Nisan 2026 ve sonrası için 300 TL’dir. Gelir ve damga vergisi istisnası günlük 300 TL’dir; aşan kısımlar ilgili matraha girer. İşyerinde veya müştemilatında işverenin kendi imkânıyla ya da dışarıdan hizmet alarak sağladığı yemek, `workplace_or_annex_meal_service_provided=true` doğrulandığında SGK matrahından tamamen hariçtir. İşveren servisinin tutarı da net ödemeyi ve vergi/prim matrahlarını artırmaz, fakat işveren maliyetine eklenir. Nakit yol yardımı mevcut pakette tüm matrahlara dahildir. Sonuçtaki `gross_total` yalnız nakit ödenecek kazançların toplamıdır; her satırın nakit tutarı, işveren maliyeti, matraha giren ve istisna edilen bölümleri `earnings` kırılımında ayrı gösterilir. Satırdaki SGK matrahı dönem alt/üst sınırından, gelir/damga tutarları ise dönem düzeyindeki çalışan primi ve asgari ücret istisnalarından önceki sınıflandırma tutarlarıdır; nihai değerler `bases` altında yer alır.

Ocak–Mart ve Mayıs–Aralık aylarında motor doğru SGK dilimini `period` üzerinden kendisi seçer. Nisan 2026 iki kural dilimine bölündüğü için çağıran sistem fiilî çalışma günlerini çakışmasız `segments` dizisiyle tahsis etmelidir; segment miktarları toplamı kazanç `quantity` değerine eşit olmalıdır:

```json
{
  "code": "meal_allowance_cash",
  "amount": "350.00",
  "quantity": 20,
  "facts": {
    "workplace_meal_not_provided": true
  },
  "segments": [
    { "valid_from": "2026-04-01", "valid_to": "2026-04-16", "quantity": 10 },
    { "valid_from": "2026-04-17", "valid_to": "2026-04-30", "quantity": 10 }
  ]
}
```

Yemek kartı/çeki/kuponu `meal_card_in_kind` koduyla nakit dışı menfaat olarak gönderilir. İşyeri yemeği verilmediği, kullanımın yemekle sınırlı olduğu ve giderin belgelendirildiği `facts` içinde doğrulanır. Sonuç, Nisan geçişinde her segmentin SGK/GV/damga matrah ve istisna tutarlarını `earnings[].segments` altında ayrıca döndürür.

Toplu taşıma kartı/bileti için KDV hariç günlük tutar en fazla 158 TL olabilir. İşveren servis sağlamadığını, kullanımın toplu taşımayla sınırlandığını, harcamanın belgelendirildiğini ve tutarın indirilebilir KDV’yi içermediğini `facts` içinde doğrular:

```json
{
  "code": "transport_card_in_kind",
  "amount": "158.00",
  "quantity": 20,
  "facts": {
    "employer_transport_service_not_provided": true,
    "public_transport_use_restricted": true,
    "expense_documented": true,
    "amount_excludes_deductible_vat": true
  }
}
```

Kart/bilet menfaati bu sınırlar içinde nakit ve vergi/prim matrahı değildir, ancak işveren maliyetine girer. Günlük 158 TL üzeri GİB uygulamasında net ücret ve brütleştirme gerektirdiğinden mevcut motor `earning_unit_amount_exceeds_limit` ile reddeder. İşverenin ödediği özel sağlık primi ile işveren BES katkısı `.09` paketinde ayrı `employer_benefits` claim sözleşmesiyle desteklenir; çalışanın kendi ödediği sigorta priminin gelir vergisi indirimi aşağıdaki ayrı claim sözleşmesini kullanır.

Çalışanın kendisi, eşi veya küçük çocuğu için ödediği doğrulanmış prim `income_tax_deductions` dizisinde gönderilir. Özel sağlık ve diğer uygun şahıs sigortalarında primin %100’ü, birikim primli hayat sigortasında %50’si değerlendirilir. Tüm claim’ler birlikte aylık vergiye tabi brüt ücretin %15’i, yıllık brüt asgari ücret ve mevcut gelir vergisi matrahıyla sınırlandırılır:

```json
"income_tax_deductions": [
  {
    "code": "employee_private_health_insurance",
    "eligibility_confirmed": true,
    "premium_amount": "10000.00",
    "facts": {
      "insured_relation": "self",
      "turkey_resident_insurer_verified": true,
      "premium_period_matches_payroll_month": true,
      "premium_paid_by_period_end": true,
      "payment_document_verified": true,
      "payment_document_submitted_in_period": true,
      "no_duplicate_deduction": true
    }
  }
]
```

Motor primi net ücretten tahsil etmez; yalnız vergi matrahı indirimini hesaplar. Uygulanan ve limite takılan tutarlar `income_tax_deductions` kırılımında, toplam indirim `bases.income_tax_deductions` alanında döner. Yıllık ortak tüketim sonucu `next_state.cumulative_insurance_pension_deduction_before_period` içindedir. `.08` ve sonraki paketleri kullanan JSON istekleri bu durum alanını başlangıçta `"0.00"` olsa bile açıkça göndermelidir. Çalışan sigorta indirimi ile 4691/5746 ücret rejiminin aynı bordroda koordinasyonu henüz desteklenmediği için bu iki claim ailesi birlikte gönderilirse istek reddedilir.

İşveren özel sağlık ve BES ödemeleri `.09` paketinde sağlayıcıya ödenen gerçek net tutarla gönderilir. İki menfaat aylık brüt asgari ücretin `%30`u olan SGK istisna tavanını birlikte tüketir. Özel sağlık primi net ücret sayılarak bordroda brütleştirilir ve şartları sağlanan prim ortak `%15`/yıllık havuz içinde ücret matrahından indirilebilir. BES ücret matrahından indirilmez; aynı havuz içinde işverenin ticari kazanç indirimine ayrılan bölüm ücretle ilişkilendirilmez, sınır dışında kalan bölüm ise net menfaat olarak brütleştirilip ücret vergisine tabi tutulur.

GİB, çalışan sigorta indirimi ile işveren BES ticari kazanç indirimi arasında önceliği taraflara bıraktığı için çağıran sistem `tax_deduction_allocation_priority` alanında `wage_deductions_first` veya `employer_pension_first` seçimini açıkça gönderir. Motor mükerrer indirim üretmez:

```json
"tax_deduction_allocation_priority": "wage_deductions_first",
"employer_benefits": [
  {
    "code": "employer_private_health_insurance",
    "eligibility_confirmed": true,
    "amount": "10000.00",
    "facts": {
      "insured_relation": "self",
      "employer_payment_verified": true,
      "turkey_resident_insurer_verified": true,
      "premium_period_matches_payroll_month": true,
      "payment_document_verified": true,
      "no_duplicate_deduction": true
    }
  }
]
```

Sonuçtaki `employer_benefits` satırları sağlayıcı ödemesini, vergilendirilen net menfaati, brütleştirilmiş bordro ücretini, SGK istisna/matrahını ve ücret/ticari kazanç indirim tahsislerini ayrı ayrı gösterir. `gross_total` ve `net_pay` çalışana yapılacak nakit ödemeyi ifade etmeye devam eder; brütleştirme çalışanın mevcut nakit netini düşürmez.

`.10` paketi vergi ve primlerden sonraki net ücrete uygulanan talimatları `post_tax_deductions` altında destekler. Nafaka önce, adi ücret hacizleri sonra, avans ve yazılı yetkili özel kesintiler en son uygulanır. Aynı gruptaki birden fazla emir `priority` ile sıralanır. Adi ücret hacizlerinin toplamı 4857 m.35 uyarınca kesinti öncesi net ücretin `%25`ini aşamaz; nafaka bu tavana dahil edilmez. `amount` veya `rate` alanlarından yalnız biri gönderilir ve gerekli emir/onay fact’leri capabilities sözleşmesinden keşfedilir. Motor emir numarası veya kişisel belge saklamaz.

```json
"post_tax_deductions": [
  {
    "code": "ordinary_wage_garnishment",
    "eligibility_confirmed": true,
    "priority": 1,
    "rate": "0.25",
    "facts": {
      "active_order_verified": true,
      "amount_or_rate_verified": true,
      "priority_verified": true,
      "employee_subject_to_labor_law_4857": true
    }
  }
]
```

Sonuç `net_pay_before_post_tax_deductions`, ayrıntılı `post_tax_deductions` satırları ve kesintiler sonrası `net_pay` alanlarını ayrı döndürür.

`.11` ve sonraki paketlerde `timekeeping`, aylık sözleşme ücretini config’teki 30 günlük maaş dönemi ve 225 saatlik hesap konvansiyonuyla kıst eder. Çağıran sistem `worked_days`, ücretli/ücretsiz gün toplamını, haftalık kayıtlardan sınıflandırılmış dakika değerlerini ve önceki yıllık fazla çalışma toplamını doğrular. Motor fazla çalışma için `1,50`, fazla sürelerle çalışma için `1,25` çarpanını config’ten alır; yıllık 270 saat sınırını denetler ve oluşan kazançları normal `earnings` akışına sokar. Aylık gün ve saat bölenleri hukuki keşif değil, muhasebeci onaylı paket konvansiyonudur.

```json
"timekeeping": {
  "monthly_gross_salary": "60000.00",
  "worked_days": 20,
  "paid_days": 25,
  "unpaid_days": 5,
  "overtime_minutes": 600,
  "extra_hours_minutes": 120,
  "prior_annual_overtime_minutes": 1200,
  "attendance_confirmed": true,
  "overtime_classification_confirmed": true
}
```

Sonuçtaki `timekeeping` alanı çalışılan, ücretli çalışılmayan (`paid_non_work_days`) ve ücretsiz günleri; günlük/saatlik ücreti, kıst temel ücreti, iki zamlı çalışma tutarını, üretilen kazanç kodlarını ve sonraki yıllık fazla çalışma dakika toplamını ayrı döndürür. `employee.days`, bu akışta `paid_days` ile eşleşen doğrulanmış SGK günüdür; işe giriş/çıkış tarihlerinden otomatik gün keşfi yapılmaz.

Geriye dönük SGK tahsisi bordro hesabından ayrı `POST /v1/allocate-retroactive-sgk` endpoint’indedir. Ücret `earning_period` kapasitesine; ücret dışı ödeme, ödeme ayı ile takip eden iki ayın kapasitesine sırayla tahsis edilir. Her dönem için gerçek `premium_days` ve mevcut SGK matrahı çağırandan gelir. Servis geçmiş bordro veya beyanname saklamaz, beyanname düzeltmez ve verilmeyen kapasiteyi tahmin etmez.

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
    {"period": "2026-06", "premium_days": 30, "existing_sgk_base": "250000.00"}
  ]
}
```

Yanıt dönem üst sınırını, mevcut matrahı, kalan kapasiteyi, tahsis edilen ve tahsis edilemeyen tutarı gösterir. Ücret hak ediş ayı üst sınırı artığı sonraki aya taşınmaz; ücret dışı ödeme için ödeme ayı ve iki takip ayı sınırı uygulanır.

Tüm tahsis dönemleri yüklü kural paketinin yürürlük aralığında olmalıdır. Örneğin Aralık 2026 ücret dışı ödemesinin 2027’ye taşan kapasitesi, 2027 SGK sınırlarını içeren yeni paket yayımlanmadan hesaplanmaz; servis 2026 tutarını geleceğe kopyalamak yerine isteği reddeder.

JSON çağrılarında hukuki veya hesap durumunu belirleyen sıfır değerli alanlar açıkça gönderilmelidir. Örneğin `company.manufacturing: false`, `employee.retired_or_sgdp: false`, `prior_state.as_of_period: ""` ve başlangıç kümülatif matrahları istekten çıkarılırsa motor bunları varsaymaz; `missing_required_fact` hatası döndürür. Aynı şekilde sıfır tutarlı bir kazanç gönderilecekse `amount: "0.00"` açıkça bulunmalıdır.

İlk profilde `employee.days`, çağıran sistemin hesaplayıp gönderdiği kesin SGK gün sayısıdır. Servis bu sayıyı SGK alt/üst sınırı ve asgari ücret istisnası için kullanır. `timekeeping` gönderilmezse kazançlar hazır tutarla gelir; gönderilirse yalnız açık ücretli/ücretsiz gün özetinden kıst ücret üretilir. `employment_start` ve `employment_end` biçim/tutarlılık kontrolünden geçer fakat bu tarihlerden otomatik SGK günü keşfedilmez.

İşveren indirimi kullanılacaksa request’e yalnızca uygunluğu dış süreçte doğrulanmış claim gönderilir:

```json
"incentives": [
  {
    "code": "sgk_employer_2_points",
    "eligibility_confirmed": true
  }
]
```

Teşvik uygulanırsa sonuçta her fayda ayrı bir `employer_incentives` kalemi olur; indirim sonrası gerçek primler `employer_costs` kırılımında görünür. `sgk_06111` seçilecekse config’in capabilities yanıtında ilan ettiği on bir doğrulanmış fact de claim içinde gönderilmelidir. Motor uygunluğu araştırmaz ve ham belge saklamaz. Claim gönderilmezse işveren teşviki uygulanmaz ve sonuç uyarı döndürür.

4691/5746 ücret rejimi, SGK teşvik claim’inden ayrı `wage_tax_incentives` dizisiyle istenir. Bir çalışan-dönem hesabında yalnız bir ücret rejimi seçilebilir. `eligible_gross_amount`, çağıranın zaman kaydı ve proje/bölge belgelerinden doğruladığı brüt ücrettir; motor bunu 2026 brüt asgari ücretinin 40 katıyla sınırlar:

```json
"wage_tax_incentives": [
  {
    "code": "rd_5746",
    "eligibility_confirmed": true,
    "eligible_gross_amount": "100000.00",
    "facts": {
      "eligibility_basis": "tubitak_supported_project",
      "personnel_type": "research",
      "qualification_band": "doctoral_or_supported_masters",
      "project_or_center_approval_active": true,
      "eligible_work_allocation_verified": true,
      "support_personnel_limit_satisfied": true,
      "public_employee_excluded": true,
      "no_double_benefit": true
    }
  }
]
```

5746 gelir vergisi oranı `qualification_band` fact’ine göre %95, %90 veya %80’dir; `technopark_4691` rejiminde oran %100’dür ve `company.technology_development_zone=true` gerekir. Gelir vergisi çalışandan normal şekilde kesilir; işverenin vergi dairesine yatırmayacağı terkin `bases.income_tax_withholding_relief` ve `employer_tax_incentives` altında, kalan ödeme `bases.income_tax_payable` altında ayrı gösterilir. Damga vergisi istisnası ise çalışan kesintisini ve net ücreti doğrudan etkiler.

5746/15746 SGK desteği ayrıca `incentives` içinde `sgk_5746_15746` koduyla ve dış süreçte doğrulanmış `eligible_premium_base` ile gönderilir. Motor önce normal 2/5 puan indirimini, sonra yalnız bu uygun PEK’e ait kalan MYÖ, GSS ve KVSK işveren payının %50’sini uygular. Uygun PEK hesaplanan SGK matrahını aşamaz; 06111 ile aynı prim bileşenlerinde birlikte kullanılamaz.

2026 asgari ücret desteği işyeri düzeyinde belirlenen toplam uygun prim gününden bu personel hesabına tahsis edilen günlerle istenir:

```json
"employer_supports": [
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
]
```

Motor `allocated_eligible_premium_days × 42,33 TL` hesaplar, desteği `employer_supports` kırılımında gösterir ve işveren toplam maliyetinden düşer. Tahsis edilen gün 1 ile `employee.days` arasında olmalıdır. Motor 2025 aynı ay eşiğini, işyeri çalışan tabanını veya işyeri toplam uygun gününü personel maaşından türetmez; bunların uzlaştırılması çağıran sistemin sorumluluğudur.

## Toplu hesaplama ve işyeri mutabakatı

`POST /v1/calculate-batch`, aynı işyerinin aynı bordro dönemindeki en fazla 500 çalışanını tek stateless istekte hesaplar. İstek, çağıranın verdiği ve servisin yalnızca yanıtta geri yansıttığı opaque bir `workplace_id` taşır. `calculations` dizisinin her elemanı `/v1/calculate` ile aynı `CalculationInput` sözleşmesini kullanır. Tüm elemanların `profile_id`, `rule_set_version`, `period`, `payment_date` ve `company` değerleri aynı, `employee.opaque_id` değerleri benzersiz olmalıdır.

Çalışanlardan en az birine işyeri düzeyinde destek tahsis edildiğinde tam batch isteği, `calculations` dizisine ek olarak destek kodu başına şu mutabakat bölümünü de gönderir:

```json
{
  "workplace_id": "workplace-opaque-123",
  "employer_support_reconciliations": [
    {
      "code": "minimum_wage_support_2026",
      "workplace_eligible_premium_days": 45,
      "complete_allocation_confirmed": true
    }
  ]
}
```

Yukarıdaki `45`, işyeri uygunluk sürecinin dışarıda belirlediği kesin toplamdır. Batch içindeki çalışan claim’lerinde tahsis edilen günlerin toplamı da tam `45` olmalıdır. Motor eşleşmeyi doğrular ve yanıtta `unit_amount`, toplam `amount`, kural/kaynak kimliği ve `reconciled: true` içeren `employer_support_reconciliations` kırılımını döndürür. Yanıtın `totals` alanı ayrıca işyeri düzeyinde nakit brüt, çalışan kesintisi, vergi, net, nihai işveren maliyeti, SGK teşviki, işveren stopaj terkini ve destek toplamlarını verir; `employer_cost_total` bunlar düşüldükten sonraki maliyettir.

Mutabakat eksikse, onaylanmamışsa veya toplamlar farklıysa endpoint `422 validation_error` döndürür; kısmi çalışan sonuçları dönmez. Destek kullanılmayan batch istekleri `employer_support_reconciliations: []` gönderebilir. Servis batch’i veya sonuçlarını saklamaz.

## Stateless sınırı

Servis deployment config’ini bellekte okur; caller-supplied config’i ise yalnız ilgili çağrı süresince kullanır. Config’i, çalışan verisini, batch içeriğini, istek gövdesini veya `prior_state` değerini kalıcı olarak yazmaz. Kümülatif gelir vergisi matrahını, asgari ücret istisnası matrahını ve sigorta/BES ortak yıllık limit tüketimini saklama, sonraki çağrıda `prior_state` olarak geri gönderme görevi çağıran sisteme aittir. `.08` ve sonraki paketlerde üç kümülatif alan da açıkça gönderilmelidir.

Config sürümleri değiştirilemez release artefaktları gibi ele alınmalıdır. Servis yüklenen dosyanın tam byte içeriğinden SHA-256 üretir ve bunu `rule_set_sha256` olarak health, capabilities ve hesap sonucunda döndürür. Geçmiş bordroyu yeniden üretmek için çağıran sistem kullanılan config sürümünü, `rule_set_sha256` değerini, input’u ve sonucu kendi tarafında saklamalıdır.

`config/releases/` manifestleri config exact SHA’sını, `candidate`/`released` durumunu, ayrı muhasebe-hukuk onaylarını ve rollback artefaktını taşır. Mevcut `.12` manifesti onaylar tamamlanmadığı için dürüstçe `candidate` durumundadır. Teknik doğrulama ve üretim kapısı komutları [`config/releases/README.md`](config/releases/README.md) içindedir.

## Anonim gerçek bordro pilotu

`pilot/run.sh`, git tarafından dışlanan yerel vaka dosyalarını geçici bir API üzerinde çalıştırır ve muhasebecinin beklenen kalemleriyle kuruş bazında karşılaştırır. Kişisel veri kullanılmadan vaka hazırlama, alan sözleşmesi ve kabul kriterleri [`pilot/README.md`](pilot/README.md) içindedir.

```bash
./pilot/run.sh pilot/example-case.json
```

## Test

```bash
go test ./...
go vet ./...
```

`.github/workflows/ci.yml`, push ve pull request'lerde format, vet, normal test, race detector ve tüm `config/tr-*.json` paketlerinin doğrulamasını çalıştırır.

İnternetten alınan 2026 resmi ve bağımsız hesap örneklerinin kalem bazlı karşılaştırmaları [`BENCHMARKS_2026.md`](BENCHMARKS_2026.md) ve `internal/engine/testdata/benchmarks_2026.json` içindedir. Testler çalışma sırasında dış sitelere bağlanmaz; bağımsız hesaplayıcıların 0,01 TL’ye kadar bilinen yuvarlama farkı yalnızca fixture’da belirtilen gözlemlerde kabul edilir.
