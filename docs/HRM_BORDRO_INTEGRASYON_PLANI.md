# HRM ↔ Bordro Agent Entegrasyon ve Arayüz Planı

**Durum:** Uygulama brief'i

**Tarih:** 04.08.2026

**Hedef:** Muhasebecinin JSON doldurmasına gerek kalmadan, HRM arayüzünden şirket kural paketi/config, çalışan bilgisi, kazançlar, yan haklar ve bordro dönemi verilerini toplamak; arka planda Bordro Agent servisine doğru sözleşmeyle göndermek; sonuçları ve çalışan bazlı kümülatif durumu güvenli şekilde saklamak.

Bu doküman frontend, HRM backend ve Supabase/Postgres geliştirmesini yapacak ekibe verilecek teknik/ürün kapsamıdır.

---

## 1. Kısa karar

Bu entegrasyon yapılabilir ve mevcut Bordro Agent API'si buna uygundur.

- Config HRM/Supabase tarafında tutulur.
- Bordro Agent config'i kalıcı olarak saklamaz; config yalnız ilgili hesap çağrısında kullanılır.
- Muhasebeci form ve sihirbaz üzerinden bilgi girer; frontend ham JSON göstermez.
- HRM backend config'i doğrulatır, versiyonlar ve hesap çağrısında servise taşır.
- Bordro Agent çağrısı frontend'den yapılmaz.
- Her hesapta çalışan için `prior_state` gönderilir; dönen `next_state` sonraki dönemde kullanılmak üzere HRM'de saklanır.
- Aynı işyeri/dönem için çok çalışan varsa `calculate-batch-with-config` tercih edilir. Config batch isteğinde bir kez taşınır.

Mevcut API'de `config_id` gönderip Bordro Agent'ın kendi veritabanından config çekmesi yoktur. İlk versiyonda HRM config'i DB'den okuyup isteğe eklemelidir. Daha sonra istenirse HRM backend içinde bu işi yapan bir adapter/servis katmanı eklenebilir.

İlgili mevcut sözleşmeler:

- [`docs/CUSTOM_CONFIG_API.md`](./CUSTOM_CONFIG_API.md)
- [`api/openapi.json`](../api/openapi.json)
- [`config/README.md`](../config/README.md)
- [`SECURITY.md`](../SECURITY.md)

---

## 2. Sistem sınırları

### 2.1 Config nedir?

Config, belirli bir dönem için kullanılacak kural paketidir. İçinde örneğin şunlar bulunur:

- SGK, işsizlik ve işveren prim oranları;
- SGK taban/tavan tutarları;
- gelir vergisi dilimleri;
- kazanç katalogları ve nakit/ayni sınıflandırmaları;
- yemek, ulaşım, BES ve özel sağlık istisnaları;
- net ücret sonrası kesinti türleri ve öncelikleri;
- puantaj/fazla çalışma politikası;
- teşvik ve işveren desteği tanımları;
- kural kaynakları, yürürlük tarihleri ve kural kimlikleri.

Config çalışan kaydı değildir. Config'in hangi şirkette ve hangi dönemde aktif olduğu HRM'de tutulur.

### 2.2 Calculation input nedir?

Her bordro çağrısında çalışana ve döneme ait değişken girdiler gönderilir:

- bordro dönemi ve ödeme tarihi;
- şirketin ilgili dönem gerçekleri;
- çalışan sigorta profili, gün/saat ve SGDP durumu;
- ücret ve diğer kazanç satırları;
- doğrulanmış yan hak/indirim/teşvik iddiaları;
- çalışanın önceki kümülatif `prior_state` durumu.

### 2.3 Calculation result nedir?

Servis aşağıdakileri döndürür:

- brüt toplam ve nakit ödenecek net ücret;
- SGK, gelir vergisi ve damga vergisi matrahları;
- çalışan kesintileri;
- işveren primleri, teşvikleri ve toplam maliyeti;
- kazanç/yan hak kırılımları;
- uyarılar ve kural izi;
- kullanılan config versiyonu ve SHA-256 kimliği;
- sonraki dönem için `next_state`.

---

## 3. Önerilen kullanıcı rolleri

İlk sürümde şirket üyeliği üzerinden en az şu roller tanımlanmalıdır:

| Rol | Yetki |
|---|---|
| `owner` | Şirket, üyelik, config ve bordro üzerinde tam yetki |
| `accountant` | Config hazırlama, doğrulama, bordro girdisi ve sonuç inceleme |
| `payroll_manager` | Çalışan/dönem bilgisi, bordro çalıştırma ve sonuç inceleme |
| `viewer` | Sonuçları ve aktif config özetini salt okunur görme |
| `employee` | Yalnız kendi izin verilen çalışan ekranlarını görme; bordro config'i değiştiremez |

Yetkilendirme `user_metadata` alanına dayandırılmamalıdır. Şirket üyeliği ve rolü ayrı bir `company_members` tablosunda tutulmalı; RLS politikaları `auth.uid()` ile bu üyelik tablosunu kontrol etmelidir.

---

## 4. Frontend ekranları

### 4.1 Şirketler / çalışma alanı seçimi

Kullanıcı giriş yaptıktan sonra yalnız üyesi olduğu şirketleri görmelidir.

Gösterilecek bilgiler:

- şirket adı ve kısa kodu;
- aktif config versiyonu;
- aktif config yürürlük aralığı;
- son bordro dönemi;
- bekleyen config veya bordro onayları.

Şirket değiştirme işlemi bütün sorgu ve mutation'larda `company_id` filtresini değiştirmelidir. Frontend'den gelen `company_id` tek başına yetki kanıtı değildir; backend ve RLS tekrar kontrol etmelidir.

### 4.2 Config listesi

Ekran, şirketin erişebildiği config artefact'larını listelemelidir.

Kolonlar:

- sürüm: ör. `tr-2026.12-company-a.01`;
- profil: `tr-private-4a` veya `tr-private-4a-sgdp`;
- geçerlilik başlangıç/bitiş tarihi;
- durum: Taslak, Teknik Doğrulandı, Onay Bekliyor, Aktif, Emekli;
- SHA-256 kısa gösterimi;
- oluşturan kullanıcı;
- muhasebe/hukuk onayı;
- oluşturulma ve son değişiklik tarihi.

Aksiyonlar:

- Yeni config oluştur;
- mevcut config'ten kopyala;
- detayları görüntüle;
- teknik olarak doğrula;
- onaya gönder;
- aktif yap;
- yeni versiyona kopyala;
- emekliye ayır.

Aktif veya geçmişte kullanılmış bir config yerinde güncellenmemelidir. Değişiklik her zaman yeni artefact/versiyon üretmelidir.

### 4.3 Yeni config sihirbazı

Muhasebeciden ham JSON istenmeyecek. Form alanları insan okunur etiketlerle gösterilecek, backend bu alanlardan Bordro Agent config nesnesini üretecek.

### Adım A — Kimlik ve dönem

- config adı;
- şirket;
- profil: standart özel sektör 4/a veya SGDP aday profili;
- config sürümü;
- yürürlük başlangıç tarihi;
- yürürlük bitiş tarihi;
- para birimi: `TRY`;
- açıklama/not;
- değişiklik nedeni.

Sürüm ve tarih alanları backend tarafından tekrar kontrol edilmelidir. Aynı şirket ve çakışan yürürlük aralığı için iki aktif config oluşturulmamalıdır.

### Adım B — Genel bordro parametreleri

Form alanları:

- aylık/günlük asgari ücret;
- SGK taban ve tavanı;
- çalışan SGK oranı;
- çalışan işsizlik oranı;
- işveren uzun vadeli prim oranı;
- işveren sağlık primi oranı;
- işveren kısa vadeli sigorta oranı;
- işveren işsizlik oranı;
- damga vergisi oranı;
- gelir vergisi dilimleri.

Bu alanlar mümkünse global doğrulanmış bir dönem paketinden otomatik doldurulmalı ve muhasebeciye yalnız değişiklik/istisna varsa düzenleme izni verilmelidir.

### Adım C — Şirket ve çalışma politikası

- sektör;
- imalat mı;
- teknoloji geliştirme bölgesi mi;
- araştırma/geliştirme veya tasarım merkezi mi;
- aylık maaş gün konvansiyonu;
- aylık normal saat konvansiyonu;
- fazla çalışma çarpanı;
- fazla sürelerle çalışma çarpanı;
- yıllık fazla çalışma dakikası sınırı.

Not: Hesap çağrısındaki `company` gerçekleri ayrıca gönderilecektir. Config'teki politika ile dönem içindeki şirket durumu birbirine karıştırılmamalıdır.

### Adım D — Kazanç katalogu

Her kazanç satırı için frontend'de şu alanlar gösterilmelidir:

- kullanıcıya görünen ad;
- Bordro Agent kodu;
- miktar birimi: ödeme, çalışılan gün veya saat;
- birim tutar üst sınırı varsa üst sınır;
- nakit ödeniyor mu;
- işveren maliyetine giriyor mu;
- SGK matrah davranışı;
- gelir vergisi matrah davranışı;
- damga vergisi matrah davranışı;
- tarihli istisna limitleri;
- gerekli doğrulama soruları/fact'leri;
- kural ve kaynak bilgisi.

İlk hazır katalog:

- temel ücret: `base_salary`;
- brüt prim/ikramiye: `gross_bonus`;
- hazır fazla çalışma: `overtime_pay`;
- puantajdan türetilen fazla çalışma;
- puantajdan türetilen fazla sürelerle çalışma;
- nakit yemek: `meal_allowance_cash`;
- ayni yemek: `meal_benefit_in_kind`;
- yemek kartı: `meal_card_in_kind`;
- nakit ulaşım: `transport_allowance_cash`;
- işveren servisi: `transport_service_in_kind`;
- toplu taşıma kartı: `transport_card_in_kind`.

Muhasebeci mümkün olan yerde serbest kod yazmamalı; kodlar katalogdan seçilmelidir.

### Adım E — Çalışan sigorta indirimi ve işveren yan hakları

Çalışan tarafından ödenen sigorta primi için:

- sigorta türü;
- prim tutarı;
- sigortalı ilişkisi;
- sigortacının Türkiye'de yerleşik olduğu doğrulaması;
- prim döneminin bordro ayına ait olduğu;
- ödeme ve belge doğrulamaları;
- mükerrer indirim olmadığı.

İşveren tarafından ödenen özel sağlık/BES için:

- ödeme türü;
- sağlayıcıya ödenen gerçek net tutar;
- yararlanıcı ilişkisi;
- işveren ödeme doğrulaması;
- sağlayıcı doğrulaması;
- dönem ve belge doğrulamaları;
- ortak vergi tahsis önceliği.

Belge dosyaları Bordro Agent'a gönderilmez. Dosyalar private Supabase Storage bucket'ında tutulur; servise yalnız doğrulanmış boolean/enum fact'leri gönderilir.

### Adım F — Net ücret sonrası kesintiler

Katalogtan seçilebilir:

- nafaka;
- adi ücret haczi;
- avans geri ödemesi;
- yazılı yetkili özel kesinti.

Her kesinti için:

- tutar veya oran;
- öncelik;
- dönem;
- emir/talimatın doğrulandığı;
- gerekli yetki fact'leri;
- kesilemeyen kısmın kullanıcıya gösterimi.

Belge numarası veya kişisel hukuki belge metni bordro hesap servisine gönderilmez; HRM'de güvenli belge referansı olarak tutulur.

### Adım G — Teşvikler ve destekler

Teşvik ekranı varsayılan olarak kapalı veya muhasebeci yetkisine açık olmalıdır.

Kullanıcı:

- destek/teşvik kodunu katalogdan seçer;
- uygunluk onayını verir;
- gerekli fact sorularını cevaplar;
- belge referanslarını ilişkilendirir;
- geçerlilik dönemini belirtir.

Motor uygunluğu kendi başına araştırmaz. `eligibility_confirmed=true` ve gerekli fact'ler yalnız dış süreçte doğrulandıktan sonra gönderilmelidir.

### Adım H — Kaynak ve onay

Her config değişikliği için:

- kaynak URL'si veya resmi belge referansı;
- alınma tarihi;
- açıklama;
- hazırlayan;
- muhasebeci onayı;
- gerekiyorsa hukuk onayı;
- onay tarihi;
- değişiklik geçmişi.

Teknik `valid=true` sonucu hukuki/muhasebe onayı yerine geçmez.

### 4.4 Çalışan bilgi ekranı

HRM'nin mevcut çalışan kartı Bordro Agent'a doğrudan gönderilecek kişisel veri modeline dönüştürülmemelidir. Entegrasyon katmanı aşağıdaki alanları üretmelidir:

- HRM çalışan ID'sinden türetilen geri döndürülemez `opaque_id`;
- sigorta profili: `4a` veya ilgili desteklenen profil;
- işe giriş tarihi;
- işten çıkış tarihi varsa;
- bordro gün sayısı;
- bordro saat sayısı;
- `retired_or_sgdp` durumu;
- şirket/dönem gerçekleri.

Servise ad, TCKN, e-posta, telefon, adres, IBAN ve serbest metin gönderilmemelidir.

### 4.5 Bordro dönemi ekranı

Dönem formu:

- dönem: `YYYY-MM`;
- ödeme tarihi;
- çalışan seçimi veya işyeri batch seçimi;
- gün/saat;
- temel ücret ve giriş türü (`gross`/`net`);
- prim/ikramiye;
- fazla çalışma;
- yemek/ulaşım;
- yan haklar;
- indirimler;
- teşvik ve destekler;
- puantaj özeti;
- önceki kümülatif durumun salt okunur özeti.

`salary_input_mode` gönderilmezse `gross` kabul edilir. `net` seçildiğinde `base_salary.amount` net hedefidir; motor brütü SGK/vergi ve `prior_state` ile çözer. Puantaj formunda net mod için `timekeeping.monthly_net_salary`, brüt mod için `timekeeping.monthly_gross_salary` kullanılır. Hedef, `post_tax_deductions` öncesi net ücrettir.

Kullanıcı bir çalışanı seçtiğinde o çalışanın aktif döneme ait `prior_state` kaydı otomatik yüklenmelidir. Kullanıcı kümülatif state'i rastgele değiştirememeli; düzeltme yetkisi ve audit kaydı olmalıdır.

### 4.6 Sonuç ve onay ekranı

Sonuçta gösterilecek ana kartlar:

- brüt toplam;
- SGK matrahı;
- çalışan SGK ve işsizlik kesintisi;
- gelir vergisi matrahı ve kesintisi;
- damga vergisi matrahı ve kesintisi;
- net ödeme;
- işveren primleri;
- teşvik/destek tutarları;
- işveren toplam maliyeti.

Detay sekmeleri:

- kazanç satırları;
- istisna ve matrah kırılımı;
- çalışan/işveren kesintileri;
- uyarılar;
- kural izi;
- kullanılan config sürümü ve SHA;
- request/response audit bilgisi.

Uyarılar kullanıcıya açık gösterilmelidir. Uyarı varsa bordronun otomatik kesinleşip kesinleşmeyeceği şirket workflow'unda ayrıca belirlenmelidir.

---

## 5. HRM backend → Bordro Agent veri akışı

### 5.1 Config doğrulama

İlk oluşturma veya yeni versiyon hazırlama sırasında:

```http
POST /v1/configs/validate
Authorization: Bearer <server-to-server-secret>
Content-Type: application/json
```

Body doğrudan config nesnesidir. Başarılı yanıt metadata'sı HRM'de saklanır:

```json
{
  "valid": true,
  "config": {
    "schema_version": "3",
    "profile_id": "tr-private-4a",
    "insurance_regime": "standard_4a",
    "rule_set_version": "tr-2026.12-company-a.01",
    "rule_set_sha256": "64-karakter-sha256",
    "valid_from": "2026-01-01",
    "valid_to": "2026-12-31",
    "currency": "TRY",
    "trust": "caller_supplied_unverified",
    "stored": false,
    "legal_approval_verified": false
  }
}
```

`valid=true` yalnız teknik config doğrulamasıdır. HRM status'u ayrıca muhasebe/hukuk onayı gerektirmelidir.

### 5.2 Tek çalışan hesabı

```http
POST /v1/calculate-with-config
Authorization: Bearer <server-to-server-secret>
Content-Type: application/json
```

Body şekli:

```json
{
  "config": {
    "schema_version": "3",
    "profile_id": "tr-private-4a",
    "rule_set_version": "tr-2026.12-company-a.01",
    "valid_from": "2026-01-01",
    "valid_to": "2026-12-31",
    "currency": "TRY"
  },
  "calculation": {
    "profile_id": "tr-private-4a",
    "rule_set_version": "tr-2026.12-company-a.01",
    "period": "2026-07",
    "payment_date": "2026-07-31",
    "company": {
      "sector": "other",
      "manufacturing": false,
      "technology_development_zone": false,
      "research_design_center": false
    },
    "employee": {
      "opaque_id": "employee-opaque-123",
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
      "as_of_period": "2026-06",
      "cumulative_income_tax_base_before_period": "255000.00",
      "cumulative_minimum_wage_tax_base_before_period": "168453.00",
      "cumulative_insurance_pension_deduction_before_period": "0.00"
    }
  }
}
```

Yukarıdaki `config` bölümü yalnız şekli göstermek içindir; gerçek istekte HRM DB'deki tam config nesnesi gönderilmelidir.

Kontroller:

- `calculation.profile_id` config ile eşleşmeli;
- `calculation.rule_set_version` config ile eşleşmeli;
- dönem, config'in yürürlük aralığında olmalı;
- çalışan ve kazanç alanları strict sözleşmeye uymalı;
- `prior_state` ilgili çalışanın önceki kesinleşmiş döneminden gelmeli.

### 5.3 İş yeri batch hesabı

```http
POST /v1/calculate-batch-with-config
```

Body şekli:

```json
{
  "config": { "...": "tam aktif config" },
  "batch": {
    "workplace_id": "workplace-opaque-123",
    "calculations": [
      { "...": "çalışan 1 CalculationInput" },
      { "...": "çalışan 2 CalculationInput" }
    ],
    "employer_support_reconciliations": []
  }
}
```

Aynı şirket ve dönem için mümkünse çalışan başına tek tek istek yerine batch kullanılmalıdır. Mevcut sözleşmede batch çalışan sayısı sınırı vardır; backend bu sınırı dikkate alarak gerektiğinde parçalı batch oluşturmalıdır.

### 5.4 Capabilities

Frontend'deki kazanç/claim form alanlarını hardcode etmek yerine aktif config için capabilities verisi okunabilir:

```http
GET /v1/capabilities
```

Caller-supplied config için doğrudan ayrı capabilities endpoint'i yoksa HRM, config oluşturma ekranında kendi katalog/şema bilgisini kullanmalı ve config doğrulamasını backend'de yaptırmalıdır. Kullanılabilir kodlar, gerekli fact'ler ve limitler mevcut config/package sözleşmesiyle uyumlu olmalıdır.

---

## 6. HRM'de saklanması gereken kümülatif bilgiler

Config'ten ayrı olarak, her çalışan ve yıl/dönem için aşağıdaki state saklanmalıdır.

### 6.1 Zorunlu state alanları

```text
year
as_of_period
cumulative_income_tax_base_before_period
cumulative_minimum_wage_tax_base_before_period
cumulative_insurance_pension_deduction_before_period
```

Bu değerler Bordro Agent'ın `next_state` yanıtından alınır. Bir sonraki bordroda `prior_state` olarak kullanılır.

### 6.2 State kuralları

- State çalışan + şirket + yıl kapsamındadır.
- Bir sonraki dönemin state'i önceki kesinleşmiş hesap sonucundan gelir.
- Aynı dönem yeniden hesaplanırsa eski kayıt silinmemeli; revision/audit oluşturulmalıdır.
- Bordro iptali veya düzeltmesinde hangi state'in geçerli olduğu açıkça işaretlenmelidir.
- Yıl değişiminde state sıfırdan başlar; gerekiyorsa önceki yıl devri ayrı iş kuralı olarak modellenmelidir.
- Çalışanın işveren/şirket değişikliğinde kümülatif verginin nasıl taşınacağı HRM workflow'u ve muhasebeci onayıyla belirlenmelidir.
- Çalışan sigorta primi ve işveren BES gibi ortak yıllık limit kullanan alanların tüketimi mutlaka state içinde izlenmelidir.

### 6.3 State ile birlikte saklanması önerilen audit verisi

- kullanılan config artefact ID;
- kullanılan `rule_set_version`;
- kullanılan `rule_set_sha256`;
- bordro dönemi ve ödeme tarihi;
- hesap request ID/correlation ID;
- hesaplama sonucu revision numarası;
- hesap sonucu oluşturulma zamanı;
- sonucu oluşturan kullanıcı veya job;
- önceki state snapshot'ı;
- sonraki state snapshot'ı;
- düzeltme/iptal nedeni.

---

## 7. Önerilen Supabase veri modeli

İsimler mevcut HRM şemasına göre uyarlanabilir. Her tenant/company bağlı tabloda `company_id` bulunması önerilir.

### 7.1 `company_members`

```text
id uuid primary key
company_id uuid not null
user_id uuid not null references auth.users(id)
role text not null
status text not null default 'active'
created_at timestamptz not null default now()
updated_at timestamptz not null default now()
```

Önerilen unique: `(company_id, user_id)`.

### 7.2 `payroll_config_artifacts`

Config'in yeniden üretilebilir exact artefact'ı burada tutulur.

```text
id uuid primary key
profile_id text not null
insurance_regime text not null
schema_version text not null
rule_set_version text not null
valid_from date not null
valid_to date not null
payload_text text not null
payload_json jsonb null
rule_set_sha256 text not null
status text not null
source_summary text null
created_by uuid not null references auth.users(id)
approved_by uuid null references auth.users(id)
approved_at timestamptz null
created_at timestamptz not null default now()
updated_at timestamptz not null default now()
```

`payload_text`, config'in exact gönderilebilir halidir. `payload_json` arama/ekran için kolaylık sağlayan yardımcı kopyadır. Config hash'i `payload_text` gönderilmeden önceki exact JSON byte'larından üretilip saklanmalıdır.

Önerilen status değerleri:

```text
draft
validated
pending_approval
approved
active
retired
rejected
```

Önerilen unique/index:

- `unique(rule_set_sha256)`;
- `(profile_id, rule_set_version)` index;
- `valid_from, valid_to` index;
- `status` index.

### 7.3 `company_payroll_config_assignments`

Aynı global config'in birden fazla şirkette kullanılabilmesi için artefact ile şirket atamasını ayırmak daha sağlıklıdır.

```text
id uuid primary key
company_id uuid not null
config_artifact_id uuid not null references payroll_config_artifacts(id)
valid_from date not null
valid_to date not null
status text not null default 'active'
assigned_by uuid not null references auth.users(id)
created_at timestamptz not null default now()
```

Aynı şirket ve aynı dönem için birden fazla aktif atamayı engelleyen backend ve DB kontrolü olmalıdır.

### 7.4 `payroll_runs`

Bir şirket/dönem batch çalıştırmasını temsil eder.

```text
id uuid primary key
company_id uuid not null
config_artifact_id uuid not null references payroll_config_artifacts(id)
period text not null
payment_date date not null
status text not null
employee_count integer not null default 0
request_id text null
started_at timestamptz null
completed_at timestamptz null
created_by uuid null references auth.users(id)
created_at timestamptz not null default now()
```

Önerilen status değerleri:

```text
draft
ready
calculating
calculated
review_required
approved
cancelled
failed
```

### 7.5 `payroll_results`

Çalışan-dönem hesap sonucunu tutar.

```text
id uuid primary key
payroll_run_id uuid not null references payroll_runs(id)
company_id uuid not null
employee_id uuid not null
period text not null
revision integer not null default 1
status text not null
config_artifact_id uuid not null references payroll_config_artifacts(id)
rule_set_version text not null
rule_set_sha256 text not null
input_json jsonb not null
result_json jsonb not null
gross_total numeric(18,2) null
net_pay numeric(18,2) null
sgk_base numeric(18,2) null
income_tax numeric(18,2) null
stamp_tax numeric(18,2) null
employer_cost numeric(18,2) null
warnings_json jsonb null
created_by uuid null references auth.users(id)
created_at timestamptz not null default now()
```

`input_json` ve `result_json` audit/yeniden inceleme için saklanabilir. Ekran sorgularını hızlandırmak için ana parasal alanlar ayrı kolonlarda da tutulmalıdır.

Önerilen unique: `(employee_id, period, revision)`.

### 7.6 `employee_payroll_states`

```text
id uuid primary key
company_id uuid not null
employee_id uuid not null
year integer not null
as_of_period text not null
cumulative_income_tax_base_before_period numeric(18,2) not null default 0
cumulative_minimum_wage_tax_base_before_period numeric(18,2) not null default 0
cumulative_insurance_pension_deduction_before_period numeric(18,2) not null default 0
source_result_id uuid null references payroll_results(id)
is_current boolean not null default true
created_at timestamptz not null default now()
```

Önerilen unique: `(employee_id, year, as_of_period)`.

State güncellemesi bordro sonucuyla aynı transaction/workflow içinde yapılmalı; hesaplandı ama onaylanmadı durumunda `is_current` davranışı açıkça belirlenmelidir. Öneri: yalnız `approved` veya şirketin kesinleştirme kabul ettiği sonuç state'i current yapar.

### 7.7 `payroll_audit_events`

```text
id uuid primary key
company_id uuid not null
actor_user_id uuid null references auth.users(id)
entity_type text not null
entity_id uuid not null
action text not null
before_json jsonb null
after_json jsonb null
metadata_json jsonb null
created_at timestamptz not null default now()
```

Audit içine TCKN, belge içeriği veya gereksiz kişisel veri kopyalanmamalıdır.

---

## 8. Supabase RLS ve güvenlik gereksinimleri

Supabase'te exposed schema içindeki bütün tablolar için RLS açık olmalıdır. RLS yetkilendirme için yeterli değildir; Data API erişim grant'leri ayrıca kontrol edilmelidir.

### 8.1 Temel RLS mantığı

Bir kullanıcının şirket verisine erişimi şu mantıkla sınırlandırılmalıdır:

```sql
exists (
  select 1
  from public.company_members m
  where m.company_id = <row>.company_id
    and m.user_id = (select auth.uid())
    and m.status = 'active'
)
```

Yazma işlemlerinde role de kontrol edilmelidir:

```text
owner / accountant / payroll_manager: yazabilir
viewer: okuyabilir
employee: yalnız izin verilen kişisel sonuçlarını okuyabilir
```

`UPDATE` politikalarında hem `USING` hem `WITH CHECK` yazılmalıdır. `company_id` başka bir şirkete taşınabilecek şekilde açık bırakılmamalıdır.

### 8.2 Config RLS

- Kullanıcı yalnız üyesi olduğu şirketin config atamalarını görebilir.
- `draft` config'i yalnız hazırlayan ve yetkili muhasebeci görebilir.
- `approved`/`active` config'i şirket üyeleri okuyabilir.
- Config artefact payload'ı viewer veya employee rolüne açılmayabilir; UI için metadata/projection kullanılabilir.
- Aktif config'in payload'ı frontend'den doğrudan update edilemez.
- Yeni config oluşturma ve activate işlemleri role + audit kontrolünden geçmelidir.

### 8.3 Bordro sonucu RLS

- Çalışan sonuçları yalnız kendi şirket üyeliği veya yetkili rol ile okunabilir.
- Employee rolü yalnız kendi `employee_id` eşlemesine bağlı sonuçları görebilir.
- `input_json`, `result_json` ve state alanları hassas kabul edilmelidir.
- Sonuç revision'ları silinmemeli; iptal veya superseded status kullanılmalıdır.

### 8.4 Anahtarlar

- Supabase `service_role`/secret key frontend'e, mobil uygulamaya veya `NEXT_PUBLIC_*` değişkenine konulmaz.
- Bordro Agent Bearer anahtarı yalnız HRM backend/worker secret manager'da tutulur.
- Frontend yalnız HRM backend endpoint'lerini çağırır.
- Sunucu tarafı job'ları gerektiğinde service key kullanabilir; yine de uygulama seviyesinde `company_id` ve role kontrolü yapılmalıdır.

### 8.5 Data API grant'leri

Yeni Supabase projelerinde `public` tablolarının Data API'ye otomatik açılmaması yönündeki değişiklik nedeniyle migration'larda gerekli `GRANT`'ler açıkça yönetilmelidir. RLS açık olsa bile role hiç grant verilmemişse Data API erişemez; grant verilmiş olsa bile RLS satır erişimini kısıtlamalıdır.

Kaynaklar:

- [Supabase Row Level Security](https://supabase.com/docs/guides/database/postgres/row-level-security)
- [Supabase API güvenliği](https://supabase.com/docs/guides/api/securing-your-api)
- [Data API tablolarının otomatik expose edilmemesi değişikliği](https://supabase.com/changelog/45329-breaking-change-tables-not-exposed-to-data-and-graphql-api-automatically)

---

## 9. HRM backend adapter sözleşmesi

Frontend'in doğrudan Bordro Agent'a bağlanması yerine HRM backend'de şu servis katmanı önerilir:

```text
ConfigService
- listCompanyConfigs(companyId)
- createDraftConfig(companyId, formModel)
- validateConfig(configId)
- submitConfigForApproval(configId)
- activateConfig(configId)
- getActiveConfig(companyId, period)

PayrollService
- prepareCalculationInput(companyId, employeeId, period)
- calculateEmployee(companyId, employeeId, period)
- calculateWorkplaceBatch(companyId, period)
- persistResultAndNextState(result)
- recalculateWithRevision(resultId)
```

Örnek backend akışı:

```text
1. Kullanıcı şirket ve dönemi seçer.
2. Backend üyelik/rol kontrolü yapar.
3. Dönem için aktif config assignment bulunur.
4. Config status=active ve valid_from/valid_to uygunluğu kontrol edilir.
5. Çalışanın önceki kesinleşmiş next_state'i bulunur.
6. HRM form verisi strict CalculationInput'a çevrilir.
7. Backend /v1/calculate-with-config veya batch endpoint'ini çağırır.
8. Dönen config.rule_set_sha256, HRM'deki SHA ile karşılaştırılır.
9. Result, warnings, request metadata ve next_state saklanır.
10. Şirket workflow'una göre sonuç inceleme/onayına alınır.
```

Servis hata kodları frontend'e doğrudan teknik JSON olarak bırakılmamalı; kullanıcıya anlaşılır mesaja çevrilmeli. Ancak orijinal error code ve field bilgisi audit/debug için saklanabilir.

---

## 10. Config yaşam döngüsü

```text
draft
  ↓
validated
  ↓
pending_approval
  ↓
approved
  ↓
active
  ↓
retired / superseded
```

Kurallar:

- `draft` değiştirilebilir.
- `validated` teknik olarak motor tarafından kabul edilmiştir; hukuki onay değildir.
- `approved` muhasebe/hukuk workflow'undan geçmiştir.
- `active` belirli tarih aralığı için hesaplamada kullanılabilir.
- `retired` yeni bordrolarda seçilemez; geçmiş sonuçların referansı olarak kalır.
- Kullanılmış config'in payload'ı değiştirilemez.
- Yeni kural için yeni `rule_set_version` oluşturulur.
- Aynı versiyon adı altında payload değişirse yeni SHA oluşur; bu durum sistem tarafından reddedilmeli veya yeni versiyon zorunlu tutulmalıdır.

---

## 11. Validasyonlar

### Config validasyonları

- schema version destekleniyor mu;
- profile ve insurance regime uyumlu mu;
- geçerlilik tarihleri doğru mu;
- dönem aralıklarında boşluk/çakışma var mı;
- kazanç kodları unique mi;
- quantity unit ve exemption periods uyumlu mu;
- rate ve tutarlar para/decimal formatında mı;
- required claim fact kodları unique mi;
- karşılıklı dışlanan teşvikler doğru tanımlı mı;
- kaynak/kural ID'leri mevcut mu.

### Calculation validasyonları

- config versiyonu ve profil eşleşiyor mu;
- period config tarih aralığında mı;
- çalışan gün/saat değerleri geçerli mi;
- kazanç code config katalogunda var mı;
- `amount × quantity` doğru mu;
- segment toplamı quantity ile eşleşiyor mu;
- required facts tamam mı;
- prior state yılı ve as-of period doğru mu;
- aynı bordroda mutually exclusive teşvikler birlikte gönderilmiş mi;
- batch çalışanları aynı işyeri/döneme ait mi.

### UI validasyonları

UI kullanıcıya erken hata gösterebilir, ancak güvenlik ve doğruluk açısından backend validasyonunun yerine geçemez.

---

## 12. Veri gizliliği ve belge yaklaşımı

Bordro Agent bir hesap motorudur; HRM kişisel verinin ana sistemidir.

Servise gönderilmemesi gerekenler:

- ad soyad;
- TCKN veya pasaport numarası;
- e-posta, telefon ve adres;
- IBAN;
- sağlık belgesinin içeriği;
- nafaka/haciz emirlerinin tam metni;
- serbest metin açıklamalar;
- belge PDF/image içeriği.

Servise gönderilebilecek normalize bilgiler:

- geri döndürülemez `opaque_id`;
- çalışan sigorta profili;
- gün/saat ve ücret tutarları;
- doğrulanmış boolean/enum fact'leri;
- bordro dönem bilgisi;
- HRM'de saklanan belge referansının doğrulanmış sonucu.

Supabase Storage kullanılacaksa belge bucket'ları private olmalı ve path şirket/çalışan kapsamını içermelidir. Storage RLS, tablo RLS ve uygulama yetkisi birlikte değerlendirilmelidir.

---

## 13. İlk sürüm kapsamı

İlk uygulanabilir sürüm için önerilen kapsam:

1. Supabase Auth + şirket üyeliği/rolleri.
2. Şirket ve çalışan erişim ekranı.
3. Config listesi ve yeni config sihirbazı.
4. Config teknik doğrulama ve immutable versiyonlama.
5. Temel ücret, bonus, yemek, ulaşım ve puantaj girdileri.
6. Çalışan `prior_state`/`next_state` saklama.
7. Tek çalışan hesaplama.
8. İş yeri batch hesaplama.
9. Sonuç, uyarı, kural izi ve config SHA görüntüleme.
10. RLS ve audit event'leri.

İkinci aşamaya bırakılabilecekler:

- gelişmiş teşvik workflow'u;
- çalışan sigorta primi ve işveren BES ortak limit arayüzü;
- belge upload/onay akışı;
- geriye dönük SGK tahsisi;
- çoklu revision/iptal ekranları;
- bordro PDF veya resmi beyan çıktıları.

---

## 14. Kabul kriterleri

Bu brief'in tamamlanmış sayılması için:

- Muhasebeci config oluşturmak için JSON yazmıyor.
- Config ekranındaki form kaydı Bordro Agent config'ine dönüşüyor.
- Geçersiz config aktif edilemiyor.
- Aktif config değiştirilemiyor; yeni versiyon oluşturuluyor.
- Şirket kullanıcısı başka şirketin config/personel/bordro sonucunu göremiyor.
- `service_role` ve Bordro Agent secret'ı frontend'e çıkmıyor.
- Bordro hesabı yalnız HRM backend üzerinden servise gidiyor.
- Her sonuç kullanılan config SHA'sını taşıyor ve HRM bunu doğruluyor.
- Çalışanın önceki `prior_state`'i otomatik yükleniyor.
- Sonuçtan dönen `next_state` sonraki döneme hazır şekilde saklanıyor.
- Aynı şirket/dönem için batch hesaplama yapılabiliyor.
- Config, calculation input, result ve state revision/audit ile izlenebiliyor.
- RLS, grant ve storage politikaları test ediliyor.

---

## 15. Geliştirme sırası

### Aşama 1 — Veri ve yetki temeli

- şirket üyeliği ve roller;
- config artefact/assignment tabloları;
- çalışan/dönem state tabloları;
- payroll run/result tabloları;
- RLS, grant ve index'ler.

### Aşama 2 — Config arayüzü

- config listesi;
- sihirbaz formu;
- draft kaydı;
- backend config üretimi;
- `/v1/configs/validate` entegrasyonu;
- onay/aktivasyon workflow'u.

### Aşama 3 — Bordro girdisi

- çalışan/dönem formu;
- kazanç ve fact form bileşenleri;
- prior state yükleme;
- calculation input oluşturma.

### Aşama 4 — Hesap ve sonuç

- tek çalışan hesaplama;
- batch hesaplama;
- result/next_state kaydı;
- uyarı ve kural izi ekranı;
- SHA doğrulaması.

### Aşama 5 — Pilot ve güvenlik testi

- üç/beş anonim bordro vakası;
- 2026 benchmark'ları;
- şirketler arası erişim testi;
- RLS policy testi;
- secret exposure testi;
- düzeltme/revision testi;
- config rollback testi.

---

## 16. Uygulama notu

Mevcut Bordro Agent caller-supplied config sözleşmesinde config en fazla 512 KiB, config + hesap girdisi toplam istek gövdesi en fazla 1 MiB'dir. Config her `calculate-with-config` çağrısında teknik olarak yeniden parse/doğrulanır; “bir kere validate ettik” HRM workflow'udur, servis tarafında kalıcı registry oluşturmaz. Yüksek çalışan sayısında config'i her çalışan isteğinde tekrar taşımamak için batch endpoint kullanılmalıdır.

Bu dokümandaki config alanları muhasebe/hukuk onayının yerine geçmez. Üretim aktivasyonu öncesinde ilgili dönem kuralları ve şirket uygulaması yetkili muhasebeci/uyum sorumlusu tarafından onaylanmalıdır.
