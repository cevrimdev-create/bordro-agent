# Config paketi

Bu klasördeki JSON, çalışan kaydı değil; belirli bir dönem için değiştirilemez kural paketidir. Muhasebeci yeni dönem veya mevzuat değişikliği için mevcut dosyayı yerinde değiştirmek yerine yeni `rule_set_version` ile yeni bir dosya hazırlamalıdır.

Paketler deployment sırasında `-config` ile yüklenebildiği gibi dış entegrasyonlarda `POST /v1/configs/validate` ve `*-with-config` endpoint’lerine de gönderilebilir. Dış config kalıcı kaydedilmez; strict doğrulanır, JSON nesnesinin dışındaki boşluk hariç exact byte’larından hash üretilir ve yalnız ilgili hesap çağrısında kullanılır. Bu teknik kabul muhasebeci/hukuk onayı anlamına gelmez.

Servis config yüklenirken dosyanın tam byte içeriğinden SHA-256 üretir. Bu kimlik JSON içine elle yazılmaz; `rule_set_sha256` olarak health, capabilities ve hesap sonucunda döndürülür. Aynı `rule_set_version` altında dosya içeriğinin değiştirilmesi hash’i değiştirir ve artefakt bütünlüğü farkını görünür kılar.

Çalışan servis, başlangıç `-config` dosyasına ek olarak aynı klasördeki üst seviye JSON paketlerini runtime kataloğuna yükler. Yetkili çağıran `GET /v1/configs` ile paket kimliklerini listeleyip `POST /v1/configs/activate` ile operasyonel aktif paketi değiştirebilir. Tekil, batch ve geriye dönük SGK hesaplarında ise `profile_id` ve `rule_set_version` istekten alınır; her istek kendi config engine’iyle çözülür ve farklı şirketlerin paketleri birbirine karışmaz. Aktivasyon yalnız bellekte tutulur, restart sonrasında başlangıç config’ine döner; `config/releases/` manifestleri kataloğa alınmaz.

## Alanların sorumluluğu

Şema 3 paketlerinde `insurance_regime`, `standard_4a` veya `sgdp_4a` olarak açıkça yazılır; profil doğrulamasını ve prim çıktı kalemlerini belirler.

| Alan | İçerik | Hazırlayan |
|---|---|---|
| `parameters` | Asgari ücret, SGK alt/üst sınırı, çalışan/işveren oranları, damga vergisi | Muhasebeci + resmi kaynak kontrolü |
| `rule_refs` | Motorun ürettiği ana hesap kalemlerinin kural ve kaynak kimlikleri | Muhasebeci/uyum |
| `earning_types` | Kazanç kodu, miktar birimi, nakit/ayni niteliği, SGK/GV/damga matrah davranışı ve işveren maliyeti | Muhasebeci/uyum |
| `income_tax_deduction_limits` | Çalışan sigorta primi ve ileride işveren BES tarafından paylaşılacak aylık/yıllık gelir vergisi indirim sınırları | Muhasebeci + GİB |
| `income_tax_deductions` | Çalışanın ödediği sigorta primi türleri, uygun oranları ve zorunlu doğrulama fact’leri | Muhasebeci/uyum |
| `employer_benefit_limits` | İşveren özel sağlık+BES ortak SGK tavanı ve kabul edilen vergi tahsis öncelikleri | Muhasebeci + SGK/GİB |
| `employer_benefits` | İşveren özel sağlık/BES türleri ve zorunlu doğrulanmış fact’ler | Muhasebeci/uyum |
| `post_tax_deduction_limits` | Adi ücret haczi toplam tavanı ve kaynak kimliği | Hukuk/bordro |
| `post_tax_deductions` | Nafaka, haciz, avans ve yetkili özel kesinti kodları, öncelikleri ve fact’leri | Hukuk/bordro |
| `timekeeping_policy` | Maaş gün/saat bölenleri, zamlı çalışma çarpanları, yıllık sınır ve üretilecek kazanç kodları | Muhasebeci/uyum |
| `retroactive_sgk_policy` | Ücret hak ediş dönemi ve ücret dışı ödeme takip ayı tahsis davranışı | Muhasebeci/uyum + SGK |
| `incentives` | Açıkça talep edilebilen, dönem ve işyeri koşulu tanımlı indirimler | Muhasebeci/uyum |
| `wage_tax_incentives` | 4691/5746 ücret stopaj terkini, damga vergisi istisnası, 40 kat sınırı ve nitelik oranları | Muhasebeci/uyum |
| `employer_supports` | İşyeri düzeyinde doğrulanıp personel hesabına tahsis edilen destek kredileri | Muhasebeci/uyum |
| `income_tax_brackets` | Dönem ücret gelir vergisi dilimleri | Muhasebeci + GİB |
| `sources` | Kuralın dayandığı resmi kaynak URL’si ve alınma tarihi | Muhasebeci/uyum |

## Aktif 2026 paketi

`tr-2026-sgdp.01.json`, şema 3 ile `insurance_regime=sgdp_4a` kullanan ayrı ve dar kapsamlı aday pakettir. Çalışan girdisinde `insurance_profile=4a-sgdp` ve `retired_or_sgdp=true` birlikte zorunludur. SGK’nın 4/a SGDP tablosuna göre çalışan payı `%7,5`, işveren SGDP payı `%22,5` ve işveren kısa vadeli sigorta kolu `%2,25` olarak ayrı satırlarda gösterilir; işsizlik primi üretilmez. İlk aday yalnız `base_salary` kabul eder ve teşvik/destek katalogları boştur. Dayanaklar [SGK işveren prim oranları](https://www.sgk.gov.tr/Content/Post/c7812ea8-5087-413f-aeb5-d3c1d153e11a/Isveren-Prim-Oranlari-2026-01-13-04-52-38) ile [SGK 2026 prime esas kazanç açıklamasıdır](https://www.sgk.gov.tr/Content/Post/2e0c9e1a-2cfe-4456-af10-49d3de0c58ba/Prime-Esas-Kazanc-Miktarlari-2026-01-14-10-35-39).

SGDP çalışan payı gerçek ücret gelir vergisi matrahından `%7,5` olarak düşülür. Ancak GİB’in 2026 ücret rehberi bu farklı oranın asgari ücret gelir vergisi istisnası tutarını değiştirmeyeceğini açıklar; bu nedenle paket istisna referansını `%14` SGK + `%1` işsizlik oranlarıyla ayrıca config’ler. Bu iki oran [`GİB 2026 Ücret Geliri Rehberi`](https://cdn.gib.gov.tr/api/gibportal-file/file/getFile?objectKey=DUYURU%2FUNIVERSAL%2F2026%2F2026_Ucret_Geliri.pdf) kaynaklıdır ve motor içine gömülmez.

`tr-2026.01.json` değiştirilmeyen ilk pakettir ve iki MYÖ indirimini içerir. `.02` 06111’i, `.03` 2026 asgari ücret desteğini, `.04` günlük/saatlik kazanç ve matrah istisnası modelini, `.05` kazanç fact sözleşmesi ile toplu taşıma kartını, `.06` tarih dilimli yemek istisnasını, `.07` 4691/5746 ücret vergi rejimleri ile 5746/15746 SGK desteğini, `.08` çalışan sigorta primi indirimini, `.09` işveren özel sağlık/BES koordinasyonunu ve `.10` net ücret sonrası kesintileri açar. `.11` doğrulanmış puantajdan ücret türetmeyi ekler. Aktif `tr-2026.12.json`, geriye dönük SGK dönem tahsisini ayrıca açar.

### Kazanç kataloğu

| Kod | Miktar | Nakit | SGK | Gelir/damga vergisi |
|---|---|---:|---|---|
| `base_salary` | ödeme | Evet | Tamamı dahil | Tamamı dahil |
| `gross_bonus` | ödeme | Evet | Tamamı dahil | Tamamı dahil |
| `overtime_pay` | saat | Evet | Tamamı dahil | Tamamı dahil |
| `derived_overtime_pay` | puantaj üretimi | Evet | Tamamı dahil | Tamamı dahil |
| `derived_extra_hours_pay` | puantaj üretimi | Evet | Tamamı dahil | Tamamı dahil |
| `meal_allowance_cash` | çalışılan gün | Evet | 01.01–16.04: 158 TL; 17.04 sonrası: 300 TL | Günlük 300 TL istisna |
| `meal_benefit_in_kind` | çalışılan gün | Hayır | Hariç | Hariç |
| `meal_card_in_kind` | çalışılan gün | Hayır | 01.01–16.04: 158 TL; 17.04 sonrası: 300 TL | Günlük 300 TL istisna |
| `transport_allowance_cash` | çalışılan gün | Evet | Tamamı dahil | Tamamı dahil |
| `transport_service_in_kind` | çalışılan gün | Hayır | Hariç | Hariç |
| `transport_card_in_kind` | çalışılan gün | Hayır | Hariç | Günlük 158 TL istisna; aşan tutar bu kodda reddedilir |

### Brüt/net maaş girişi

Hesap isteği `salary_input_mode` alanını göndermezse `gross` kabul edilir ve `earnings[].amount` içindeki `base_salary` tutarı brüttür. `salary_input_mode: "net"` seçildiğinde tek ve `quantity: 1` olan `base_salary.amount` net hedef olur; motor brüt tutarı SGK, vergi, istisna, kümülatif `prior_state` ve varsa işveren menfaatleriyle birlikte kuruş bazında çözer. Hedef, `post_tax_deductions` uygulanmadan önceki çalışanın net ücretidir.

`timekeeping` kullanılan istekte net mod için `timekeeping.monthly_net_salary`, brüt mod için `timekeeping.monthly_gross_salary` gönderilir. İki maaş alanı aynı istekte birlikte gönderilmez. Çözülen puantaj aylık brütü sonuçtaki `timekeeping.monthly_gross_salary` alanında görünür.

Nakit yemek ve yemek kartı istisnası, satır toplamı ile günlük sınır × `quantity` değerinden küçük olanına uygulanır; aşan kısım ilgili matraha girer. SGK günlük sınırı 1 Ocak–16 Nisan 2026 için 158 TL, 17 Nisan 2026 ve sonrası için 300 TL’dir. GVK kapsamındaki gelir ve buna bağlı damga vergisi istisnası günlük 300 TL’dir. Dayanaklar [7577 sayılı Kanun](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/b462ed83-523b-4301-a0ba-e50b92580ea7.htm), [18 Nisan 2026 Sosyal Sigorta İşlemleri Yönetmeliği değişikliği](https://www.resmigazete.gov.tr/eskiler/2026/04/20260418.pdf), [SGK 2026/12 Genelge metni](https://www.lexpera.com.tr/resmi-gazete/metin/yemek-bedeli-konulu-07-05-2026-tarihli-ve-2026-12-sayili-genelge), [GİB 2026 ücret geliri sayfası](https://www.gib.gov.tr/vergi-konulari/1_bireysel/11_ucret_geliri/11) ve [GİB yemek bedeli damga vergisi özelgesi](https://gib.gov.tr/mevzuat/kanun/438/ozelge/38543) olarak config’te tutulur.

Config’te `dated_per_unit_exemption`, config yürürlük aralığını boşluk ve çakışma olmadan tamamen kaplayan `periods` dizisiyle tanımlanır. Payroll ayı tek dilime düşüyorsa motor günlük sınırı kendisi seçer. Nisan 2026 gibi ay içinde kural değişiyorsa ilgili `worked_day` kazancı, her biri tek bir kural diliminde kalan kronolojik `segments` ile gönderilmelidir. Segment `quantity` toplamı kazanç miktarıyla eşleşmeli; sonuç aynı segmentlerin matrah/istisna kırılımlarını geri döndürür.

`overtime_pay` hazır hesaplanmış saatlik brüt tutarı `amount × quantity` ile bordroya eklemeye devam eder. `.11` ile açılan `timekeeping_policy`, bunun alternatifinde doğrulanmış puantaj özetinden `derived_overtime_pay` ve `derived_extra_hours_pay` kazançlarını kendisi üretir; bu kodlar çağıran tarafından doğrudan gönderilemez. [ÇSGB fazla çalışma yönetmeliği](https://www.csgb.gov.tr/Media/gekgpqcm/i%C5%9F-kanununa-ili%C5%9Fkin-fazla-%C3%A7al%C4%B1%C5%9Fma-ve-fazla-s%C3%BCrelerle-%C3%A7al%C4%B1%C5%9Fma-y%C3%B6netmeli%C4%9Fi.pdf) %50/%25 zamları ve 270 saat sınırını destekler.

İşyerinde ayni sağlanan yemek ve işveren servisinin hesaplanan değeri çalışana nakit ödeme değildir; `gross_total` ve `net_pay` değerini artırmaz, ancak işveren maliyetine girer. `meal_benefit_in_kind` tam SGK istisnasını yalnız `workplace_or_annex_meal_service_provided=true` fact’i doğrulandığında uygular. Nakit yol yardımı mevcut pakette SGK, gelir ve damga vergisi matrahlarına tam dahil edilir.

`transport_card_in_kind`, işveren servis sağlamıyorsa, fiilen çalışılan günlerde yalnız toplu taşıma kullanımına sınırlandırılmış ve belgelendirilmiş kart/bilet menfaatini kabul eder. `amount` indirilebilir KDV hariç günlük değerdir ve 158 TL’yi aşamaz; gerekli dört boolean fact `/v1/capabilities` üzerinden keşfedilir. Gelir vergisinden istisna edilen kısım damga vergisinden de istisnadır. Dayanaklar [GİB 311 Seri No.lu Tebliğ](https://www.gib.gov.tr/mevzuat/kanun/433/teblig/6679), [GİB ulaşım kartı damga vergisi özelgesi](https://gib.gov.tr/mevzuat/kanun/438/ozelge/34273), [GİB 2026 ücret geliri sayfası](https://www.gib.gov.tr/vergi-konulari/1_bireysel/11_ucret_geliri/11) ve SGK’nın ayni yardım açıklamasıdır.

Günlük sınırı aşan kart/bilet kısmı net ücret kabul edilip brütleştirme gerektirdiğinden bu kod sınır üstü tutarı reddeder. İşverenin ödediği özel sağlık primi ve BES katkısı kazanç kodu değil, sağlayıcıya yapılan net ödeme niteliğindeki `employer_benefits` claim’leridir; motor bordro brütünü ve ayrı matrahlarını bu net tutardan üretir.

### Çalışan sigorta primi gelir vergisi indirimi

`.08` paketi çalışanın ödediği primler için üç config kodu ilan eder:

| Kod | Gelir vergisi indirimine uygun prim oranı |
|---|---:|
| `employee_private_health_insurance` | %100 |
| `employee_life_insurance_savings` | %50 |
| `employee_personal_insurance_other` | %100 |

Uygun tutarların toplamı aynı bordroda vergiye tabi brüt ücretin %15’iyle, yıl genelinde `33.030 × 12 = 396.360 TL` ile ve kalan gelir vergisi matrahıyla sınırlıdır. Aylık ve yıllık sınırlar `income_tax_deduction_limits` içinde sürümlenir; kod oranları motor içine gömülmez. Çağıran sistem sigortalının ilişkisinin uygunluğunu, sigortacının Türkiye’de yerleşik olduğunu, primin ilgili bordro ayına ait ve dönem sonuna kadar ödenmiş olduğunu, ödeme belgesinin doğrulanıp ilgili dönemde ibraz edildiğini ve mükerrer indirim bulunmadığını `facts` üzerinden doğrular.

`prior_state.cumulative_insurance_pension_deduction_before_period`, çalışan sigorta primi ve işveren BES ticari kazanç indiriminin paylaştığı yıllık tüketim alanıdır. `.08` ve sonraki JSON çağrılarında başlangıçta sıfır olsa bile zorunludur; motor sonucu `next_state` içinde geri döndürür. İstek sırasındaki claim’ler kalan ortak sınırı sırayla tüketir, her satırda uygulanan/uygulanamayan tutar görünür ve sınır aşımı uyarı üretir. Dayanak [GİB 2026 hayat/şahıs sigortası primleri rehberidir](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Ffileadmin%2Fbeyannamerehberi%2F2026%2F2026_hayatsahis_sigortaprim.pdf).

### İşveren özel sağlık ve BES menfaatleri

`.09` paketinde `employer_private_health_insurance` ve `employer_pension_contribution` kodları bulunur. İstek tutarı sağlayıcıya yapılan gerçek net ödemedir. Motor:

1. İki ödemenin toplamına `33.030 × %30 = 9.909 TL` ortak SGK istisnası uygular.
2. Özel sağlık primini GVK kapsamında net menfaat kabul edip vergi ve prim etkileriyle kuruş bazında brütleştirir.
3. BES katkısını ücret matrahından indirmez; seçilen tahsis önceliğine göre ortak `%15`/yıllık havuzdan ticari kazanç indirimine ayırır.
4. BES’in bu sınıra sığmayan bölümünü ücret sayıp brütleştirir.
5. Sağlayıcı ödemesini çalışanın nakit netinden ayırır; sonuçta nakit net korunurken işveren maliyeti artar.

GİB rehberine göre çalışan sigorta primi ile işveren BES katkısı ortak sınırı aştığında önceliği taraflar belirleyebilir. Bu nedenle seçim request’te zorunludur; config kabul edilen `wage_deductions_first` ve `employer_pension_first` değerlerini capabilities üzerinden ilan eder. SGK `%30` tavanının dayanağı [SGK 2026 prime esas kazanç sayfası](https://www.sgk.gov.tr/Content/Post/2e0c9e1a-2cfe-4456-af10-49d3de0c58ba/Prime-Esas-Kazanc-Miktarlari-2026-01-14-10-35-39), brütleştirme ve vergi tahsisinin dayanağı [GİB hayat/şahıs sigortası rehberidir](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Ffileadmin%2Fbeyannamerehberi%2F2026%2F2026_hayatsahis_sigortaprim.pdf).

### Net ücret sonrası kesintiler

`.10` paketi nafakayı `priority_group=0`, adi ücret haczini `1`, avans geri ödemesini `2`, yazılı yetkili özel kesintiyi `3` olarak sıralar. Aynı grupta request’in `priority` değeri kullanılır. `ordinary_wage_garnishment` satırlarının toplamı kesinti öncesi net ücretin config’teki `%25` tavanını paylaşır; nafaka bu tavanın dışında tutulur. Her talimat tutar veya oran olabilir, fakat ikisi birlikte gönderilemez. Avans ve özel kesinti yalnız sabit tutar kabul eder. Kesilemeyen bölüm sonuçta ayrıca gösterilir ve sonraki aya otomatik taşınmaz; kalan emir bakiyesini stateless servise sonraki çağrıda tekrar göndermek çağıranın sorumluluğudur. Dayanak [4857 sayılı İş Kanunu m.35](https://www.csgb.gov.tr/Media/crldhi51/4857-say%C4%B1l%C4%B1-i%C5%9F-kanunu.pdf) ve ÇSGB’nin aynı maddedeki nafaka istisnası açıklamasıdır.

### Puantajdan ücret türetme

`.11` paketi 30 günlük maaş dönemi ve 225 saatlik aylık normal saat konvansiyonunu, `1,50` fazla çalışma ve `1,25` fazla sürelerle çalışma çarpanlarını ve yıllık `16.200` dakika sınırını `timekeeping_policy` içinde ilan eder. `paid_days + unpaid_days` config maaş gününe, `paid_days` ise `employee.days` değerine eşit olmalıdır. `worked_days`, ücretli izin ve diğer ücretli günlerden ayrılabilsin diye ayrıca taşınır fakat otomatik SGK günü keşfi yapılmaz. Bu bölenler paket konvansiyonudur ve üretim öncesi muhasebeci onayı gerektirir; kanundan türetilmiş gizli sabit değildir.

### Geriye dönük SGK tahsisi

`.12` paketi `retroactive_sgk_policy` ile ücretin doğrulanmış hak ediş ayına, ücret dışı ödemenin ise ödeme ayı ve en fazla takip eden iki aya tahsisini ilan eder. `POST /v1/allocate-retroactive-sgk` isteği her ay için prim günü ile daha önce oluşmuş SGK matrahını açıkça taşır; motor `daily_sgk_base_maximum × premium_days` kapasitesini hesaplayıp tutarı sırayla böler. Ücret hak ediş ayı tavan artığı sonraki aya taşınmaz. Ücret dışı ödemede 0 prim günlü ay kapasitesi sıfırdır ve tahsis sonraki açık döneme ilerler. Dayanak [SGK 2026 prime esas kazanç açıklamasıdır](https://www.sgk.gov.tr/Content/Post/2e0c9e1a-2cfe-4456-af10-49d3de0c58ba/Prime-Esas-Kazanc-Miktarlari-2026-01-14-10-35-39).

Tahsis listesindeki bütün aylar yüklü config’in yürürlük aralığında olmalıdır. Yıl sonundan sonraya taşan ücret dışı ödeme, yeni yılın günlük SGK üst sınırını içeren paket olmadan hesaplanmaz; eski yıl parametresi geleceğe uygulanmaz.

### Desteklenen işveren SGK indirim ve destekleri

| Kod | Koşul | Fayda | Oran |
|---|---|---|---:|
| `sgk_employer_2_points` | İmalat dışı özel sektör | İşveren MYÖ priminden 2 puan | %2 |
| `sgk_employer_5_points_manufacturing` | `company.manufacturing=true` olan imalat işyeri | İşveren MYÖ priminden 5 puan | %5 |
| `sgk_06111` | 4447 Geçici 10 koşulları dış süreçte doğrulanmış çalışan | 2/5 puan indirimi sonrasında kalan MYÖ, GSS ve KVSK işveren payı | Kalan bakiye |
| `sgk_5746_15746` | 4691/5746 kapsamında dışarıda doğrulanmış personel ve uygun PEK | 2/5 puan indirimi sonrasında uygun PEK’e ait kalan MYÖ, GSS ve KVSK işveren payının yarısı | Kalan bakiyenin %50’si |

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

### 4691/5746 ücret ve SGK teşvik sözleşmesi

`wage_tax_incentives` içinde `technopark_4691` veya `rd_5746` seçilir; ikisi aynı çalışan-dönem hesabında birlikte kullanılamaz. Çağıran sistem zaman kaydı, bölge/proje onayı, personel türü ve diğer uygunluk belgelerini dışarıda doğrular; motora yalnız `eligible_gross_amount` ile capabilities yanıtında ilan edilen boolean/enum fact’leri gönderir. 2026 paketinde motor uygun brütü `33.030 × 40 = 1.321.200 TL` ile sınırlar.

4691 için stopaj terkin oranı %100’dür. 5746 için `qualification_band`; `doctoral_or_supported_masters` olduğunda %95, `masters_or_supported_bachelors` olduğunda %90, `other` olduğunda %80 oranını seçer. Bu oran çalışanın gelir vergisi kesintisini azaltmaz: kesinti `bases.income_tax`, işverende kalan terkin `bases.income_tax_withholding_relief`, vergi dairesine ödenecek bakiye `bases.income_tax_payable` olarak ayrılır. GİB 311 Seri No.lu Tebliğ stopaj teşvikinin işverene kaldığını; GVK 331 ve 5746 Seri No:10 ise 40 kat hesabını açıklar. Damga vergisi istisnası ayrı hesaplanır ve çalışan netini etkiler; 5746 Seri No:11 ile aynı 40 kat sınırına tabidir.

5746/15746 SGK desteği, ücret vergi rejiminden bağımsız `sgk_5746_15746` claim’idir. `eligible_premium_base`, dış süreçte doğrulanmış uygun PEK olmalı ve motorun hesapladığı SGK matrahını aşmamalıdır. Motor önce normal puan indirimini, sonra bu PEK’e isabet eden kalan `employer_long_term`, `employer_health` ve `employer_short_term` tutarlarının %50’sini uygular. İşveren işsizlik primi kapsam dışıdır. Aynı prim bileşenlerini kapatan 06111 ile birlikte seçim reddedilir.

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

Desteklenen hedefler `employer_long_term`, `employer_health`, `employer_short_term` ve `employer_unemployment` değerleridir. Oran, hedeflenen her bileşenin config’teki temel oranını aşamaz. Aynı hesap aşamasında aynı prim bileşenini hedefleyen iki sabit indirim veya iki kalan-bakiye desteği reddedilir. `employer_premium_remaining_balance_coverage` sabit indirimlerden sonra kalan bakiyenin tamamını kapatır ve `rate` içermez. 5746 için eklenen `employer_premium_remaining_balance_rate_coverage` ise claim’deki `eligible_premium_base` üzerinde kalan bakiyenin config `rate` oranını karşılar. İki kalan-bakiye türü de sabit puan indirimiyle bilinçli olarak koordine edilebilir.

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

Kullanıcı request içinde yalnızca config’te tanımlı `code`, birim `amount` ve `quantity` gönderir. Nakit ödeme, vergi/prim matrahı ve işveren maliyeti request’ten değil `earning_types` kuralından okunur. Şema sürümü 2’de her kazanç için şu alanlar zorunludur:

- `quantity_unit`: `payment`, `worked_day` veya `hour`;
- `maximum_unit_amount`: varsa motorun kabul edeceği azami birim tutar;
- `cash_payable`: tutarın çalışanın nakit brütüne ve net ödemesine girip girmediği;
- `employer_cost`: tutarın işveren brüt maliyetine girip girmediği;
- `base_treatments.sgk`, `.income_tax`, `.stamp_tax`: her matrah için `included`, `excluded`, `per_unit_exemption` veya `dated_per_unit_exemption`;
- `exemption_per_unit`: yalnız `per_unit_exemption` kullanıldığında pozitif günlük/saatlik istisna tutarı;
- `periods`: `dated_per_unit_exemption` için config tarih aralığını kesintisiz kaplayan `valid_from`, `valid_to` ve `exemption_per_unit` dilimleri;
- `required_claim_facts`: motorun türetmediği hukuki koşullar için boolean veya sınırlı enum doğrulamaları.

`worked_day` kodlarının miktarı çalışanın `employee.days` değerini aşamaz. Tarih segmentleri yalnız bu miktar biriminde kullanılabilir; payroll ayı içinde kalmalı, çakışmamalı, her biri tek bir config diliminde bulunmalı ve miktar toplamları kazanç miktarıyla eşleşmelidir. Birim tutar `maximum_unit_amount` değerini aşarsa ve gerekli fact eksik, yanlış tipli, sağlanmamış veya config dışıysa hesap reddedilir. `gross_total`, yalnız `cash_payable=true` kazançların toplamıdır. Hesap sonucu her kazanç için `total_amount`, `cash_payable_amount`, `employer_cost_amount`, üç matraha giren/istisna edilen tutar, varsa segment kırılımı ve kaynak kimliklerini ayrı döndürür.

Şema sürümü 1 paketlerindeki `sgk_base`, `income_tax_base` ve `stamp_tax_base` bayrakları yalnız geçmiş paketleri yeniden üretmek için geriye uyumlu okunur. Yeni kazançlar şema sürümü 2 modeliyle yayınlanmalıdır. Bir kodun tüm matrahlarını varsayılan olarak `included` yapmak güvenli değildir; ücret, prim, yemek/yan hak, masraf karşılığı ve özel ödemeler ayrı mevzuat değerlendirmesi gerektirir.

## Yayına alma kontrol listesi

Şema 2 yapılandırılmış kazanç modelini açar. Şema 3 aynı kazanç modelini kullanır ve ayrıca açık `insurance_regime` ister; yeni sigorta profilleri şema 3 ile yayınlanmalıdır.

1. Yeni dosyanın `schema_version`, `valid_from`, `valid_to` ve `rule_set_version` değerlerini güncelle.
2. Her yeni oran, eşik, kazanç, teşvik veya destek için `rule_id`, birincil `source_id`, gerekiyorsa `additional_source_ids`, URL ve `retrieved_at` ekle.
3. `go run ./cmd/bordro-api -config <dosya> -validate-config` çalıştır.
4. İlgili benchmark/edge-case testlerini ekle; dış hesaplayıcı farkı varsa toleransı test fixture’ında açıkça belirt.
5. Config’i mevcut dosyanın üzerine yazma; yeni commit ve yeni sürüm olarak yayınla.
6. Yayınlanan artefaktın `rule_set_version` ve `rule_set_sha256` değerlerini birlikte kaydet.
7. `config/releases/` altında config exact SHA’sını ve rollback hedefini taşıyan `candidate` manifest oluştur.
8. Muhasebe ve hukuk onaylarını ayrı kimlik/zaman alanlarıyla kaydetmeden manifesti `released` yapma.
9. Deployment öncesinde manifesti `-require-released` ile doğrula; ayrıntılı akış [`releases/README.md`](releases/README.md) içindedir.
