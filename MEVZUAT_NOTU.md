# Türkiye Bordro Mevzuat Notu

**Durum:** Yaşayan tasarım ve mevzuat notu

**Son gözden geçirme:** 01.08.2026

**Kapsam varsayımı:** Türkiye’de özel sektör 4/a çalışanı için, dışarıdan verilen çalışan ve işyeri bilgileri ile çalışan, stateless ve config-driven bordro hesaplama servisi.

> Bu belge hukuki görüş veya mali müşavir onayı değildir. Üretime alınmadan önce her kural paketi, ilgili dönemin Resmî Gazete/GİB/SGK kaynakları ve bordro uzmanı tarafından doğrulanmalıdır.

## 1. Ana sonuç

Bu servis bir **kayıt sistemi değil, saf hesaplama motoru** olarak tasarlanmalı:

```text
profil + yürürlük tarihli kural/config + çalışan verisi + dönem durumu
                    ↓
             deterministik bordro hesabı
                    ↓
       bordro sonucu + açıklama + bir sonraki dönem durumu
```

- Motor veritabanına, kalıcı cache’e veya dosyaya çalışan verisi yazmamalı.
- Mevzuata bağlı oran, sınır, kazanç sınıflandırması ve teşvik tanımları mümkün olduğunca Go koduna gömülmemeli; muhasebecinin yönettiği, doğrulanan ve sürümlenen config paketlerinde bulunmalı.
- Kümülatif gelir vergisi matrahı ve asgari ücret gelir vergisi istisnası matrahı gibi hesap için zorunlu geçmiş durum motorun içinde tutulmamalı; çağıran sistem `prior_state` olarak vermeli, motor iki alanı da `next_state` içinde döndürmeli.
- Kurallar kanun numarasıyla değil; **profil + yürürlük tarihi + kural sürümü + teşvik kodu + uygunluk şartları** birlikte tanımlanmalı.
- Config içinde sınırlı ve doğrulanabilir bir ifade dili kullanılmalı; keyfî Go/JavaScript/Python çalıştırma desteği verilmemeli.
- Vergi/SGK hesabı ile işe giriş-çıkış, beyanname gönderimi, ödeme ve kanıt/arşiv yükümlülükleri ayrılmalı.

## 2. Kullanıcının verdiği listenin doğrulanmış sınıflaması

| No | Mevzuat | Durum | Servisteki yeri |
|---:|---|---|---|
| 1 | **4857 İş Kanunu** | Çekirdek | Ücret, çalışma süresi, fazla çalışma, izin ve ücret hesap pusulası çıktısı. Zaman/izin verisi verilirse hesaplanır; mevzuata uygun puantaj üretimi ayrı kapsamdır. |
| 2 | **5510 Sosyal Sigortalar ve GSS Kanunu** | Çekirdek | Prime esas kazanç, sigortalılık profili, çalışan/işveren primleri, teşvik/indirim katmanları. İlk profil 4/a olmalı; 4/b ve 4/c aynı formül gibi ele alınmamalı. |
| 3 | **193 GVK** | Çekirdek | Ücret gelir vergisi, kümülatif matrah, dilimler, istisna ve birden fazla işveren durumları. |
| 4 | **213 VUK** | Çekirdek çıktı/uyum | VUK m.238 bordroda bulunması gereken alanları etkiler; hesap motorunun hesaplamasından ziyade bordro/hesap pusulası çıktı sözleşmesini etkiler. |
| 5 | **4447 İşsizlik Sigortası Kanunu** | Çekirdek + teşvik kataloğu | İşsizlik sigortası primi ve geçici maddelere dayalı istihdam teşvikleri. |
| 6 | **488 Damga Vergisi Kanunu** | Çekirdek | Ücret ve bordro kalemlerinin damga vergisi matrahı, oranı ve istisnaları. |
| 7 | **2004 İcra ve İflas Kanunu** | Ayrı kesinti modülü | Maaş haczi ve nafaka kesintileri. Kesinti, motor tarafından çalışanın genel bilgisine bakılarak tahmin edilmemeli; icra/nafaka emri, sıra ve tutar girdisi olmalı. |
| 8 | **7349 sayılı Kanun** | Çekirdek parametre kaynağı | GVK m.23/1(18) ve damga vergisi istisnası üzerinden asgari ücret kısmının istisnası. Kanun bağımsız bir “net ücret formülü” değil, ilgili vergi kurallarının değişiklik kaynağıdır. |
| 9 | **Yıllık Asgari Ücret Tespit Komisyonu kararı** | Zorunlu dönem parametresi | Brüt/net asgari ücret, günlük tutar, vergi/SGK alt sınırı gibi parametrelerin yürürlük tarihli kaynağı. 2026 için brüt 33.030 TL, net 28.075,50 TL olarak duyurulmuştur. |
| 10 | **5746 Ar-Ge/Tasarım Kanunu** | Modüler teşvik | Ar-Ge/tasarım/destek personeli için gelir vergisi, damga vergisi ve ilgili SGK desteklerinin uygunluk ve hesap katmanları. |
| 11 | **4691 Teknoloji Geliştirme Bölgeleri Kanunu** | Modüler teşvik | Teknopark personeli, görev/çalışma oranı ve gelir/damga vergisi teşvikleri. 7555 sonrası 40 kat sınırı ayrıca uygulanır. |
| 12 | **7555 sayılı Kanun** | Güncel değişiklik | 4691 ve 5746 kapsamındaki ilgili teşviklerde, brüt asgari ücretin 40 katı sınırını getiren değişiklik. 24.07.2025 tarihli ve 32965 sayılı Resmî Gazete’de yayımlanmış, uygulama ayrıntıları 01.08.2025 ve sonrası ödemeler için açıklanmıştır. Bu sınır genel ücret tavanı değildir. |
| 13 | **5746 Seri No: 10 ve 11 Genel Tebliğleri** | Güncel uygulama | Seri No: 10, 5746 Seri No: 4’teki gelir vergisi uygulamasını; Seri No: 11, Seri No: 5’teki damga vergisi uygulamasını 7555 doğrultusunda değiştirir. İkisi aynı kural gibi modellenmemeli. |
| 14 | **GVK 331 Seri No’lu Genel Tebliğ** | Güncel uygulama | 4691/6550 kapsamındaki personelin 7555 sonrası gelir ve damga vergisi teşvik uygulamasını açıklar. 2026 gelir vergisi tarifesiyle karıştırılmamalı; yıllık tarife ayrıca sürümlenmelidir. |
| 15 | **5510 m.81/1(ı)** | Güncel indirim katmanı | SGK işveren payı indirimi. İndirim oranı sektör, dönem ve diğer koşullara göre katmanlı/parametrik tutulmalı; “her zaman 5 puan” şeklinde hardcode edilmemeli. 2026 SGK kaynaklarında temel ve sektörsel uygulamalar ayrı gösterilmektedir. |
| 16 | **278 TÜBİTAK Kuruluş Kanunu** | Dolaylı/provenance | TÜBİTAK’ın destek mekanizmasının kurumsal dayanağıdır; tek başına bordro matrahı veya oranı hesaplamaz. Proje/destek uygunluk kanıtı için dış referans olabilir. |
| 17 | **5510 Geçici m.21 / 4447 Geçici m.19-21** | Etkinlik tarihli teşvik kataloğu | Teşvik kodu, başlangıç/bitiş tarihi, başvuru şartı ve SGK bildirge davranışıyla birlikte modellenmeli. Her geçici madde güncel dönemde aktif varsayılmamalı. |
| 18 | **6111 sayılı Kanun** | Kod/teşvik dayanağı | Güncel SGK uygulamasında 4447 Geçici m.10 ile ilişkilendirilen 06111 kodu üzerinden görülür. 2026 SGK kaynağında 01.03.2011–31.12.2026 işe alımları için koşullu uygulama olarak yer alır; bağımsız ve süresiz formül değildir. |
| 19 | **6111, 7103, 7252, 7256 gibi torba kanunlar** | Tarihsel/koşullu referans | Kanun numarası ile SGK belge/teşvik kodu aynı şey değildir. 6111’in güncel karşılığı ve 7103/7252/7256’nın ilgili dönemleri için yürürlük tarihli bir kod kataloğu tutulmalı; 2026’da aktif oldukları varsayılan bir default açılmamalı. |
| 20 | **5378 Engelliler Hakkında Kanun** | Dolaylı uygunluk | Ayrımcılık yasağı, istihdam ve makul uyum çerçevesi sağlar. Bordro formülündeki doğrudan etki çoğunlukla 4857 m.30 ve SGK engelli istihdam teşvikleri üzerinden gelir. |
| 21 | **4691/5746 uygulama yönetmelikleri** | Uygunluk/kanıt katmanı | Personel kategorisi, proje/görev niteliği, çalışma oranı, zaman takibi ve belge gereklilikleri için önemlidir. Vergi/SGK formülü ile “uygunluk kanıtı var mı?” kontrolü ayrılmalı. |
| 22 | **5326 Kabahatler Kanunu** | Dış uyum | İdari yaptırım çerçevesidir; normal bordro net ücret hesabının girdisi değildir. Hata/eksik bildirim raporu ve ceza kataloğu ayrı servis olabilir. |
| 23 | **6098 Türk Borçlar Kanunu** | Genel sözleşme/veri bağlamı | Hizmet sözleşmesi, ücret ve yan hakların hukuki çerçevesi ile çalışan verisinin kullanımına ilişkin genel hükümler için referanstır; vergi/SGK hesabının tek kaynağı değildir. |

## 3. Araştırma notları ve önemli düzeltmeler

### 3.1 7555 ve 40 kat sınırı

7555 sayılı Kanun 20.07.2025’te kabul edilmiş, 24.07.2025 tarihli ve 32965 sayılı Resmî Gazete’de yayımlanmıştır. 4691 ve 5746/ilgili uygulamalarda teşvikten yararlanacak ücretin **brüt aylık asgari ücretin 40 katını aşmayan kısmı** dikkate alınır.

Motorda şu ayrım açık olmalı:

- `gross_salary_cap_for_incentive`: 40 × dönemin aylık brüt asgari ücreti
- `income_tax_incentive_base`: uygun ücretin kap ile sınırlandırılmış kısmı
- `stamp_tax_exempt_base`: damga vergisi yönünden ayrıca sınırlandırılmış kısım
- `ordinary_taxable_excess`: kap üzerindeki, normal kurala dönen kısım

40 kat, çalışanın ödenebilecek ücretinin veya genel SGK matrahının tavanı değildir. Ayrıca 4691/5746 kapsamına girmeyen ücretlere otomatik uygulanmamalıdır.

### 3.2 5746 Seri No: 10 ve 11

Bu iki tebliğ tek bir “5746 teşvik oranı” değildir:

- Seri No: 10: 5746 Seri No: 4’teki gelir vergisi uygulamasını 7555 sonrasında açıklar.
- Seri No: 11: 5746 Seri No: 5’teki damga vergisi istisnasını 7555 sonrasında açıklar.

Her vergi türü için ayrı matrah ve açıklama satırı üretmek gerekir.

### 3.3 GVK 331 ile 2026 tarife ayrımı

GVK Seri No: 331, 7555 sonrası 4691/5746/6550 kapsamındaki Ar-Ge ve teknoloji bölgesi personeli teşviklerini açıklar. 2026 ücret gelir vergisi dilimleri ise ayrıca yıllık tarife parametresi olarak yönetilmelidir. Dolayısıyla config’te `communique_331` ile `income_tax_tariff_2026` aynı nesne olmamalıdır.

### 3.4 Teşviklerde kanun numarası yetmez

Güncel SGK kaynakları teşvikleri belge/kanun kodları ve şartlarla yürütür. Örneğin 06111, 17103/27103, 37103 ve 05510 gibi kodlar farklı uygunluk kümelerine işaret eder. En az şu alanlar gerekir:

```json
{
  "incentive_code": "06111",
  "legal_basis": "4447_gecici_10",
  "valid_from": "2011-03-01",
  "valid_to": "2026-12-31",
  "requires": ["new_hire", "average_headcount_addition", "timely_declaration"],
  "benefit": { "kind": "employer_premium_reduction" },
  "evidence_required": ["employment_history", "workplace_debt_status"]
}
```

Buradaki `evidence_required` alanları motorun belge sakladığı anlamına gelmez. Çağıran sistem yalnızca doğrulanmış boolean/enum sonuçlarını gönderir.

`tr-2026.01` ilk teşvik katmanında yalnızca 5510 kapsamındaki işveren MYÖ primi indirimlerini açmıştır: imalat dışı özel sektör için 2 puan, imalat sektörü için 5 puan. `tr-2026.02`, uygunluk ve kaynak modeli tamamlanan 4447 Geçici 10 / 06111 desteğini ayrıca açar. Motor uygunluk belgesi veya şartlarını kendisi üretmez; çağıran sistem `eligibility_confirmed: true` ile config’in ilan ettiği on bir boolean/enum fact’i birlikte gönderir. Diğer teşvik kodları ayrı kural ve kanıt modelleri tamamlanmadan config’e eklenmemelidir.

Motorun teknik teşvik modeli işveren prim faydasını tek bir toplam oran olarak değil, hedef bileşenler üzerinden uygular: `employer_long_term`, `employer_health`, `employer_short_term` ve `employer_unemployment`. 2/5 puan kuralları yalnız ilk bileşeni hedefler. 06111 ise SGK 2011/45 Genelgesi uyarınca önce bu puan indiriminin uygulanmasını, ardından kalan MYÖ, GSS ve KVSK işveren bakiyesinin karşılanmasını gerektirir. Bu nedenle sabit oran indirimleri ile `employer_premium_remaining_balance_coverage` ayrı hesap aşamalarıdır; aynı aşamadaki çakışma reddedilir, bu iki aşamanın mevzuata dayalı koordinasyonuna izin verilir. İşveren işsizlik primi 06111 hedeflerine dahil değildir.

`tr-2026.03`, 5510 Geçici 112 kapsamındaki 2026 asgari ücret desteğini teşvik oranlarından ayrı `employer_supports` katmanı olarak ekler. Hukuki formül uygun prim ödeme günü × 42,33 TL’dir. Uygun gün sayısı mevcut işyerlerinde 2025 aynı ay eşiği/gün üst sınırına, yeni işyerlerinde cari bildirimlere ve her iki durumda işyeri düzeyindeki diğer koşullara bağlıdır. Tek personel bordrosu bu toplamı keşfedemez; çağıran sistem işyeri toplamını belirler ve personele tahsis ettiği günü doğrulanmış claim olarak gönderir. Tekil hesapta motor yalnız tahsis edilen günün personelin `employee.days` değerini aşmamasını kontrol eder. İşyeri-dönem batch hesabında ise çağıranın doğruladığı işyeri uygun gün toplamının tüm çalışan tahsisleriyle birebir eşleşmesini zorunlu tutar; uyuşmazlıkta kısmi hesap sonucu üretmez. Destek kredisi her iki akışta da prim teşviklerinden sonra işveren toplam maliyetinden düşer.

`tr-2026.04`, önceki paketleri değiştirmeden config şema sürümü 2 ile kazanç sınıflandırmasını genişletir. `quantity_unit`, `cash_payable`, `employer_cost` ve SGK/GV/damga için ayrı `base_treatments` alanları config’te ilan edilir. Her matrah davranışı `included`, `excluded` veya birim başına limitli `per_unit_exemption` olabilir. Böylece nakit ödenecek brüt, ayni menfaat değeri, işveren maliyeti ve üç ayrı matrah aynı boolean’a indirgenmez. Şema sürümü 1’deki eski matrah bayrakları yalnız geçmiş paketlerin yeniden üretimi için geriye uyumlu kalır.

`tr-2026.05`, kazanç kodlarına `maximum_unit_amount` ve `required_claim_facts` sözleşmesini ekler. Toplu taşıma kartı/bileti, KDV hariç günlük 158 TL’ye kadar; işverenin ayrıca servis sağlamaması, kullanımın toplu taşımayla sınırlandırılması, harcamanın belgelendirilmesi ve girilen tutarın indirilebilir KDV’yi içermemesi dış süreçte doğrulandığında hesaplanır. Bu koşullar istek içindeki boolean fact’lerle taşınır; eksik, sağlanmamış veya config dışı fact hesabı reddettirir.

`tr-2026.06`, 7577 sayılı Kanun ve SGK 2026/12 Genelgesi doğrultusunda yemek bedelinin SGK günlük istisnasını tarih dilimli hale getirir: 1 Ocak–16 Nisan 2026 için 158 TL, 17 Nisan 2026 ve sonrası için 300 TL. `dated_per_unit_exemption` tutar ve tarihleri config’te taşır; motor bu mevzuat değerlerini hardcode etmez. Kural ay içinde değişmiyorsa payroll ayından otomatik seçilir. Nisan 2026 gibi geçiş aylarında çağıran sistem çalışılan günleri her biri tek kural diliminde kalan `segments` ile tahsis eder. Paket ayrıca nakit olmayan `meal_card_in_kind` kodunu açar ve işyerinde sağlanan yemek açıklamasını dışarıdan alınıp işyerinde servis edilen hizmeti de kapsayacak biçimde netleştirir.

`tr-2026.07`, 4691 ve 5746 ücret teşviklerini kazanç matrah istisnası gibi modellemek yerine ayrı `wage_tax_incentives` katmanına alır. Çalışandan hesaplanan gelir vergisi kesintisi korunur; işverende kalan stopaj terkini ve vergi dairesine ödenecek bakiye ayrı döner. Dış süreçte doğrulanmış uygun brüt ücret, aylık brüt asgari ücretin 40 katıyla sınırlandırılır; 4691 için %100, 5746 için nitelik fact’ine göre %95/%90/%80 terkin uygulanır. Damga vergisi istisnası aynı sınır içinde fakat çalışan kesintisini etkileyen ayrı hesap aşamasıdır. Paket ayrıca `sgk_5746_15746` ile normal puan indirimi sonrasında yalnız doğrulanmış uygun PEK’e ait kalan işveren sigorta primi payının %50’sini karşılar.

`tr-2026.08`, GVK 63/3 kapsamındaki çalışan tarafından ödenen hayat/şahıs sigortası primlerini ayrı `income_tax_deductions` katmanında açar. Özel sağlık ile ölüm, kaza, hastalık, engellilik, işsizlik, analık, doğum ve tahsil sigortalarında uygun primin %100’ü; birikim primli hayat sigortasında %50’si değerlendirilir. Tüm claim’ler ücretin %15’i aylık sınırını ve yıllık brüt asgari ücret sınırını paylaşır. Yıllık tüketim stateless sözleşmede `prior_state.cumulative_insurance_pension_deduction_before_period` ile çağırandan alınır ve `next_state` içinde döndürülür. İşveren özel sağlık/BES ödemeleri aynı havuzun SGK ve brütleştirme koordinasyonu tamamlanmadığı için bu ilk `.08` artımında açılmaz.

`tr-2026.09`, işveren özel sağlık ve BES ödemelerini ayrı `employer_benefits` katmanında açar. Sağlayıcıya ödenen gerçek tutarlar aylık brüt asgari ücretin %30’u SGK istisnasını birlikte tüketir. Özel sağlık primi net menfaat olarak brütleştirilir ve şartları sağlandığında GVK 63/3 indirimine girer. BES ücret matrahından indirilemez; GVK 40/9 kapsamında ticari kazanç indirimine ayrılan bölüm ortak %15/yıllık havuzu tüketir, sınır üstü bölüm ücret olarak brütleştirilir. GİB’in taraflara bıraktığı öncelik `tax_deduction_allocation_priority` ile açıkça seçilir. Motor bordro vergilerini kuruş bazında yineleyerek en düşük yeterli brüt tutarı bulur; sağlayıcı ödemesini ayırdıktan sonra çalışanın mevcut nakit neti korunur.

`tr-2026.10`, doğrulanmış nafaka, adi ücret haczi, avans ve özel kesinti talimatlarını ayrı `post_tax_deductions` katmanında açar. Kural config’i hukuki grupların önceliğini belirler; request aynı gruptaki sıra numarasını taşır. 4857 m.35 kapsamındaki adi hacizlerin tamamı kesinti öncesi net ücretin %25 tavanını paylaşır, nafaka bu tavandan ayrı ve önce uygulanır. Avans/özel kesinti için yazılı yetki ve dönem onayı fact’leri zorunludur. Uygulanamayan bakiye otomatik state’e taşınmaz; emir bakiyesi dış sistemin sorumluluğudur.

`tr-2026.11`, doğrulanmış puantaj özetinden aylık sözleşme ücretini ücretli/ücretsiz günlere göre kıst eder; fazla çalışma ve fazla sürelerle çalışma dakikalarını config’teki `1,50`/`1,25` çarpanlarıyla kazanca dönüştürür. Yıllık 270 saat sınırı, çağıranın açıkça verdiği önceki dakika toplamıyla stateless olarak denetlenir. Motor haftalık kayıtlardan çalışma türünü keşfetmez; `attendance_confirmed` ve `overtime_classification_confirmed` sorumluluğu dış süreçtedir.

`tr-2026.12`, geriye dönük SGK tahsisini bordro hesabından ayrı ve açık dönem kapasiteleriyle açar. Ücret, doğrulanmış hak ediş ayına; ücret dışı ödeme, ödeme ayı ve takip eden iki aya sırayla tahsis edilir. Çağıran her dönem için prim günü ve mevcut SGK matrahını gönderir. Sonuç dönem üst sınırını, kullanılabilir kapasiteyi, tahsis edilen ve tahsis edilemeyen tutarı gösterir; servis geçmiş bordro saklamaz veya beyanname düzeltmez.

Teşvik uygunluğu tek bir genel boolean ile sınırlı kalmamalıdır. Config, dış süreçte doğrulanması gereken normalize fact’leri `required_claim_facts` olarak boolean veya sınırlı enum türünde ilan edebilir. Çağıran sistem yalnız bu sonuçları claim içinde göndermeli; motor eksik, yanlış tipli, beklenen koşulu sağlamayan veya config dışı fact’i reddetmelidir. Uygunluğu kanıtlayan ham belgeler, kişi bilgileri ve serbest metin açıklamalar hesap motoruna taşınmamalıdır.

### 3.5 Nakit/ayni kazanç ve günlük istisna modeli

Aktif katalog temel ücret, brüt prim/ikramiye, çağıranın hesapladığı brüt fazla çalışma, nakit/işyerinde/kartla yemek ve nakit/ayni ulaşım kodlarını içerir. Nakit yemek ve yemek kartı yardımında 2026 SGK istisnası çalışılan gün başına 16 Nisan dahil 158 TL, 17 Nisan ve sonrasında 300 TL’dir. Gelir vergisi istisnası gün başına 300 TL’dir; gelir vergisinden istisna edilen kısım damga vergisi matrahına da alınmaz. Her limit kazanç satırının veya tarih segmentinin `quantity` değeriyle çarpılır ve ilgili tutarla sınırlandırılır; aşan kısım matraha girer.

İşyerinde veya müştemilatında işverenin kendi imkânıyla ya da hazır yemek hizmeti satın alarak sağladığı yemeğin tamamı SGK prime esas kazancından hariçtir. Bu menfaat ve işveren servisinin değeri çalışana ödenecek nakit brüte eklenmez; fakat işverenin katlandığı maliyet olarak sonuçta görünür. Nakit yol yardımı mevcut pakette SGK, gelir ve damga vergisi matrahlarına tam dahil edilir.

Toplu taşıma kartı/bileti menfaati nakit yol veya servisle aynı varsayılmaz. GVK 23/10 ve 311 Seri No.lu Tebliğ koşulları sağlandığında 2026 için KDV hariç günlük 158 TL’ye kadar gelir vergisinden; buna karşılık gelen bordro kısmı damga vergisinden istisnadır. SGK yönünden yalnız toplu taşımaya özgülenmiş kart/bilet, nakit yol ödemesi değil ayni menfaat olarak modellenir. Günlük sınırı aşan kısım GİB açıklamasında net ücret kabul edilip brütleştirildiğinden mevcut brüt-girdi motoru bu kısmı yanlış varsaymak yerine reddeder.

Özel sağlık ve BES için işveren ödemelerindeki SGK istisnası iki ödemenin aylık toplamına uygulanan brüt asgari ücretin %30’udur. Gelir vergisinde işverenin ödediği özel sağlık primi önce net menfaat olarak brütleştirilir, şartları varsa ücret matrahından %15 aylık ve yıllık asgari ücret sınırıyla indirilebilir; BES katkısı ücret matrahından indirilemez ve işverenin ticari kazanç indirimiyle koordinasyon gerektirir. `.09` bu ödemeleri ortak SGK tavanı, seçilebilir vergi tahsis önceliği, stateless yıllık durum ve netten-brüte çözümle destekler.

Fazla çalışma kodu, 4857 m.41’deki %50 veya fazla sürelerle çalışmadaki %25 zam oranını motorun kendisinin seçtiği anlamına gelmez. Çağıran sistem çalışma türünü ve normal saat ücretini belirleyip zamlı saatlik brüt tutarı `amount`, saat sayısını `quantity` olarak gönderir. Puantajdan ücret türetme sonraki modüldür.

### 3.6 Maaş haczi ve nafaka

İİK m.83 uygulaması, “net ücretin daima dörtte biri” gibi basit bir fonksiyon olarak ele alınmamalı. İcra/nafaka emrinin tarihi, kesinti sırası, emrin türü, birden fazla dosya ve ilgili istisnalar hesaplamayı etkileyebilir. Motorun girdisi örneğin şöyle olmalı:

```json
{
  "orders": [
    {
      "kind": "ordinary_garnishment",
      "priority": 1,
      "amount_or_rate": { "kind": "rate", "value": "0.25" },
      "source": "execution_order"
    }
  ]
}
```

Kaynak emir/karar numarası gibi kişisel veya hassas bilgiler mümkünse motorun dışında tutulmalı; motor yalnızca hesap için gereken normalize edilmiş veriyi almalı.

## 4. Motorun hesap kapsamı

### 4.1 İlk profil: standart özel sektör 4/a

İlk sürümde önerilen kapsam:

1. Aylık brüt ücret, gün/saat/eksik gün ve standart yan haklar.
2. SGK prime esas kazanç: alt/üst sınır, kazanç türleri, çalışan ve işveren payları.
3. İşsizlik sigortası çalışan/işveren payı.
4. Kümülatif gelir vergisi matrahı ve dönem tarifesi.
5. 7349 kapsamındaki asgari ücret gelir/damga vergisi istisnası.
6. Damga vergisi matrahı ve istisnalar.
7. İşveren toplam maliyeti.
8. Açıklamalı bordro satırları ve yuvarlama/audit bilgisi.
9. Çağıranın uygunluğu doğruladığı işveren SGK MYÖ primi indirimleri ve 06111 desteği.
10. İşyeri toplamıyla dışarıda uzlaştırılıp personele tahsis edilen 2026 asgari ücret desteği.
11. 4691/5746 ücret stopaj terkini, damga vergisi istisnası ve 5746/15746 SGK desteği.
12. Çalışanın ödediği hayat/şahıs sigortası primlerinin doğrulanmış gelir vergisi matrah indirimi.
13. İşveren özel sağlık/BES ödemelerinde ortak SGK tavanı, vergi tahsisi ve net menfaat brütleştirmesi.
14. İsteğe bağlı kesinti modülü: icra/nafaka/avans/özel kesintiler.
15. Doğrulanmış puantajdan eksik günlü aylık ücret ve zamlı çalışma kazancı türetimi.
16. Ücret ve ücret dışı geriye dönük ödemelerin açık dönem SGK kapasitelerine tahsisi.

4/b, 4/c/657, ev hizmetleri, denizcilik, basın, yabancı çalışan, emekli/SGDP ve toplu iş sözleşmesi profilleri ilk profilin içine gizlenmemeli; ayrı kural setleri olmalı.

### 4.2 Girdi sözleşmesi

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
    "retired_or_sgdp": false,
    "employment_start": "2026-02-10",
    "days": 30,
    "hours": 225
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
    "as_of_period": "",
    "cumulative_income_tax_base_before_period": "0.00",
    "cumulative_minimum_wage_tax_base_before_period": "0.00",
    "cumulative_insurance_pension_deduction_before_period": "0.00",
    "year": 2026
  },
  "incentives": [],
  "employer_supports": []
}
```

Kimlik numarası, ad-soyad ve banka bilgisi hesap için zorunlu değilse alınmamalı. Servis çalışanı `opaque_id` ile tanımalı ve çıktıda yalnızca gerekiyorsa geri döndürmeli.

`earnings` girdisi vergi veya SGK bayrakları taşımaz. Kazancın nakit ödemeye, işveren maliyetine, SGK, gelir vergisi ve damga vergisi matrahlarına girip girmediğini muhasebecinin yönettiği config içindeki `earning_types` belirler. Çağıran sistem yalnızca kazanç kodunu ve birim tutar/miktar bilgisini gönderir. Miktarın ödeme, çalışılan gün veya saat anlamına geldiği capabilities sözleşmesinden keşfedilir.

JSON sözleşmesinde `false`, boş string veya `"0.00"` hukuken ve hesap bakımından anlamlı bir değer olabilir. Bu nedenle `company.manufacturing`, `employee.retired_or_sgdp`, `prior_state` kümülatif alanları ve `earnings[].amount` gibi alanlar sessizce sıfır varsayılmaz; başlangıç değeri sıfır olsa bile çağıran tarafından açıkça gönderilmelidir.

İlk profilin dönem sözleşmesi açıkça şu şekilde yorumlanır: `earnings[].amount` birim brüt/değer tutarıdır ve `quantity` ile çarpılır. `employee.days` çağıran sistem tarafından verilmiş kesin SGK gün sayısıdır; `worked_day` kazanç miktarı bu değeri aşamaz. `.11` öncesinde ve `timekeeping` gönderilmeyen isteklerde motor aylık sözleşme ücretinden eksik gün hesabı yapmaz. `.11` ve sonrasında doğrulanmış `timekeeping` özeti verilirse ücretli/ücretsiz gün, normal saat ücreti ve zamlı çalışma tutarı config politikasıyla türetilir; işe giriş/çıkış tarihlerinden otomatik gün keşfi yine yapılmaz.

### 4.3 Çıktı sözleşmesi

Çıktı yalnızca net ücret değil, izlenebilir açıklama da vermeli:

```json
{
  "rule_set_version": "tr-2026.12",
  "rule_set_sha256": "<config artefakt SHA-256>",
  "gross_total": "33030.00",
  "earnings": [
    {
      "code": "base_salary",
      "quantity_unit": "payment",
      "total_amount": "33030.00",
      "cash_payable_amount": "33030.00",
      "employer_cost_amount": "33030.00",
      "sgk_base_amount": "33030.00",
      "sgk_exempt_amount": "0.00"
    }
  ],
  "bases": {
    "sgk": "33030.00",
    "income_tax_before_exemptions": "33030.00",
    "stamp_tax": "33030.00"
  },
  "employee_deductions": [],
  "employer_costs": [],
  "employer_incentives": [],
  "employer_supports": [],
  "taxes": [],
  "net_pay": "28075.50",
  "next_state": {
    "year": 2026,
    "as_of_period": "2026-07",
    "cumulative_income_tax_base_before_period": "28075.50",
    "cumulative_minimum_wage_tax_base_before_period": "28075.50"
  },
  "explanations": [],
  "warnings": [],
  "rule_trace": [
    { "rule_id": "tr-2026.minimum_wage.income_tax_exemption", "source": "7349" }
  ]
}
```

### 4.4 Para, yuvarlama ve determinism

- `float64` kullanılmamalı; para için kuruş bazlı integer veya güvenilir decimal tip kullanılmalı.
- Her adımın yuvarlama kuralı config’te açık olmalı: satır, matrah, vergi ve toplam yuvarlaması ayrı tanımlanabilir.
- Aynı input, config ve `prior_state` her zaman aynı çıktıyı üretmeli.
- Sonuçtaki her tutar, uygulanan kural kimliği ve kaynakla ilişkilendirilmeli.

## 5. Config tasarımı

Önerilen config iskeleti:

```yaml
schema_version: "1"
profile_id: "tr-private-4a"
valid_from: "2026-01-01"
valid_to: "2026-12-31"
currency: "TRY"
rounding:
  money: "0.01"
  mode: "half_up"
parameters:
  monthly_gross_minimum_wage: "33030.00"
  sgk_employee_rate: "0.14"
  unemployment_employee_rate: "0.01"
  income_tax_brackets: []
rules: []
incentives: []
required_facts: []
sources:
  - id: "sgk-2026-rates"
    url: "https://www.sgk.gov.tr/Content/Post/c7812ea8-5087-413f-aeb5-d3c1d153e11a/Isveren-Prim-Oranlari-2026-01-13-04-52-38"
    retrieved_at: "2026-07-31"
```

Config kuralları şu yeteneklerle sınırlanmalı:

- aritmetik, karşılaştırma, koşul, sıralı matrah ve limit;
- veri alanı var/yok kontrolü;
- yürürlük tarihi ve profil seçimi;
- kaynağa ve `rule_id`’ye bağlanmış açıklama;
- zorunlu girdi yoksa sessiz varsayım yerine hata.

Config’e doğrudan kod koymak yerine, hesaplaması çok prosedürel olan istisnalar Go modülü olarak versioned plugin/interface şeklinde eklenebilir. Ancak bu modül de saf fonksiyon olmalı.

## 6. Go servis mimarisi

```text
cmd/bordro-api
internal/
  domain/          # Input, Output, State, Money, Earnings
  engine/          # Calculate() orchestration
  rules/           # Config schema, validation, effective-date selection
  money/           # Decimal/kuruş ve rounding
  modules/
    labor/         # 4857 kaynaklı zaman/ücret kuralları
    sgk/           # 5510, 4447, prime esas kazanç
    income_tax/    # 193, 7349, 7555/331
    stamp_tax/     # 488, 7349, 7555/5746 Series 11
    incentives/    # SGK kodları, 4691, 5746
    garnishment/   # 2004 ve verilen emirler
  adapters/
    muphb/         # ayrı; hesap motorunun zorunlu parçası değil
    outputs/       # bordro, muhasebe, banka formatları
  api/             # HTTP/JSON veya gRPC
```

Temel arayüz:

```go
type Calculator interface {
    Calculate(ctx context.Context, in CalculationInput) (CalculationResult, error)
    CalculateBatch(ctx context.Context, in BatchCalculationInput) (BatchCalculationResult, error)
}
```

İşlevsel olarak `Calculate(config, facts, period, priorState) -> result, nextState` olmalı. Batch fonksiyonu aynı saf hesapları bir işyeri-dönem kohortunda çalıştırıp işveren desteği tahsislerini istek içindeki işyeri toplamıyla atomik olarak uzlaştırır. `ctx` iptal/deadline için kullanılabilir; hesap sonucu dışındaki durum serviste tutulmamalı.

Çalışan verisi log’lanmamalı. Hata loglarında TCKN, ad-soyad, ücret ve kümülatif matrah maskelenmeli. Container için read-only filesystem, persistent volume olmaması, request/response body logging’in kapalı olması ve düşük TTL’li transient memory kullanımı tercih edilmeli.

## 7. Hesaplama ile beyan/uyum ayrımı

GİB’in Muhtasar ve Prim Hizmet Beyannamesi akışı ücret stopajı ile SGK bildirim alanlarını birlikte ele alır. Buna rağmen ilk servis şunları birbirine karıştırmamalı:

- **Hesap motoru:** matrah, prim, vergi, teşvik ve net ücret.
- **Bordro çıktısı:** VUK m.238/4857 m.37 için gereken satır ve açıklamalar.
- **Beyanname adapter’ı:** MUPHB/SGK formatı, bildirge kodu ve gönderim süreçleri.
- **Uyum/kanıt sistemi:** işe giriş-çıkış bildirimi, teşvik şartlarını doğrulayan belgeler, icra emri ve denetim kayıtları.

Kullanıcı yalnızca “verilenlerle hesapla” dediği için motor eksik veri varsa varsayım yapmamalı; `missing_required_fact` veya `unsupported_profile` döndürmeli.

## 8. Test ve doğrulama planı

Her config sürümü için golden test seti tutulmalı. Testlerde kişisel veri yerine sentetik çalışanlar kullanılmalı.

### Minimum test başlıkları

- 2026 asgari ücret: brüt 33.030 TL, çalışan SGK ve işsizlik kesintileri, 28.075,50 TL net referansı.
- Gelir vergisi diliminin ay içinde/aylar arasında aşılması.
- Kümülatif matrahın yeni dönemden taşınması ve `next_state` üretimi.
- Asgari ücret vergi istisnasının tam ve kısmi ayda uygulanması.
- SGK prime esas kazanç alt/üst sınırı.
- Ücret, ikramiye, prim, yemek, nakit yol, servis ve limitli toplu taşıma kartı/bileti için ayni/nakdi ayrım ile günlük istisna sınırları (tamamlandı); özel sağlık ve BES ortak limit davranışı.
- 4691/5746 uygun personel, 40 kat sınırı ve sınır üstü normal vergi (tamamlandı).
- 5746 Seri 10 gelir vergisi ile Seri 11 damga vergisinin birbirinden ayrı çalışması (tamamlandı).
- 2 puan/5 puan gibi dönem ve sektör katmanları.
- Engelli, emekli/SGDP, eksik gün, işe giriş/çıkış, ücretsiz izin ve fazla mesai profilleri.
- Birden fazla icra emri, nafaka emri ve kesinti önceliği.
- Config yürürlük başlangıç/bitiş tarihinin tam sınırları.
- Eksik/çelişkili input, bilinmeyen teşvik kodu ve desteklenmeyen sigortalılık profili.
- Idempotence: aynı input her zaman aynı sonuç.

Her kural testinde şunlar bulunmalı: kural kimliği, yürürlük dönemi, resmi kaynak URL’si, beklenen ara matrahlar ve beklenen final tutarlar.

## 9. Uygulama planı

### Faz 0 — Mevzuat ve veri sözleşmesi (temel kararlar tamamlandı)

- 4/a standart profilinin sınırlarını kesinleştir.
- Kazanç kodları için miktar, nakit/ayni, işveren maliyeti ve SGK/GVK/damga matrah modelini tanımla (tamamlandı).
- Para ve yuvarlama politikasını kesinleştir.
- Config şemasını, yürürlük tarihini, kaynak ve `rule_id` zorunluluklarını yaz.
- Hukuk/bordro uzmanı onay akışını belirle.

### Faz 1 — Standart 2026 4/a çekirdeği (tamamlandı)

- Brüt-net hesap.
- 5510 SGK ve 4447 işsizlik primleri.
- 193 gelir vergisi, 7349 asgari ücret istisnası ve 2026 tarife.
- 488 damga vergisi.
- Kümülatif durumun dışarıdan alınıp geri verilmesi.
- Açıklamalı sonuç ve golden testler.

### Faz 2 — Güncel teşvikler (çekirdek kapsam tamamlandı)

- 5510 m.81 indirim katmanları (tamamlandı).
- 5510 Geçici 112 / 2026 asgari ücret desteği (tamamlandı).
- Seçilmiş güncel SGK teşvik kodu kataloğu: 2/5 puan, 06111 ve 5746/15746 (tamamlandı; yeni kodlar ayrı sürümle eklenir).
- 4447 Geçici m.10/6111 ve yalnızca güncel olarak doğrulanmış diğer kodlar (06111 tamamlandı).
- 4691/5746, 7555 40 kat sınırı, GVK 331, 5746 Seri 10/11 (tamamlandı).
- Uygunluk sonucu dış sistemden gelen normalize teşvik kanıtları (tamamlandı).

### Faz 3 — Bordro istisnaları ve kesintiler (çekirdek kapsam tamamlandı)

- Nakit/ayni yemek ve ulaşım ile günlük matrah istisnaları (toplu taşıma kartı/bileti dahil temel katalog tamamlandı).
- Kazanç kodu bazlı doğrulanmış fact ve azami birim tutar sözleşmesi (tamamlandı).
- Çalışanın ödediği özel sağlık/hayat/şahıs sigortası primlerinin GV indirimi, %100/%50 uygun oranları ve ortak %15/yıllık sınır durumu (tamamlandı).
- İşveren özel sağlık ve BES ödemelerinde ortak %30 SGK tavanı, gelir vergisi/BES tahsisi ve net menfaat brütleştirmesi (tamamlandı).
- Fazla çalışma brüt kazanç kodu ile doğrulanmış puantajdan zamlı ücret, eksik gün ve aylık/saatlik ücret türetme (tamamlandı).
- İkramiye/prim kodu ile ücret/ücret dışı geriye dönük SGK dönem tahsisi (tamamlandı).
- İcra/nafaka/avans/özel kesintiler (tamamlandı).

### Faz 4 — Ayrı hukuk profilleri

- 4/c ve 657.
- Emekli/SGDP ve diğer özel sigortalılık profilleri.
- Ev hizmetleri ve farklı 5510 sigortalılık türleri.
- Deniz işçileri, basın işçileri, yabancı çalışan ve toplu sözleşme profilleri.

### Faz 5 — Dış adapter’lar

- MUPHB/SGK bildirim çıktısı.
- Muhasebe ve banka dosyaları.
- Denetim için kural izi ve kaynak raporu.

## 10. Resmî kaynak dizini

### Vergi ve bordro

- [GİB — 193 sayılı Gelir Vergisi Kanunu](https://www.gib.gov.tr/mevzuat/kanun/433)
- [GİB — 213 sayılı Vergi Usul Kanunu](https://www.gib.gov.tr/mevzuat/kanun/434)
- [GİB — 7349 uygulamasına ilişkin açıklama](https://www.gib.gov.tr/mevzuat/kanun/433/ozelge/21336)
- [GİB — 2026 ücret gelirleri ve yemek/yol istisnaları](https://www.gib.gov.tr/vergi-konulari/1_bireysel/11_ucret_geliri/11)
- [GİB — yemek bedeli gelir ve damga vergisi özelgesi](https://gib.gov.tr/mevzuat/kanun/438/ozelge/38543)
- [GİB — 311 Seri No.lu Tebliğ, ulaşım bedeli istisnası](https://www.gib.gov.tr/mevzuat/kanun/433/teblig/6679)
- [GİB — ulaşım kartı damga vergisi özelgesi](https://gib.gov.tr/mevzuat/kanun/438/ozelge/34273)
- [GİB — hayat/şahıs sigorta primleri rehberi](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Ffileadmin%2Fbeyannamerehberi%2F2026%2F2026_hayatsahis_sigortaprim.pdf)
- [GİB — 2026 gelir vergisi tarifesi](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Fyardim-kaynaklar%2Fyararli-bilgiler%2Fgelir-vergisi-tarifeleri%2Fgelir-vergisi-tarifesi-2026.pdf)
- [GİB — GVK Seri No: 331](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=DUYURU%2FUNIVERSAL%2F2025%2F331_serno_gelverteb_abn.pdf)
- [GİB — 5746 Seri No: 10](https://gib.gov.tr/mevzuat/kanun/485/teblig/11822)
- [GİB — 5746 Seri No: 11 duyurusu](https://www.gib.gov.tr/duyuru-arsivi/guncel/14248_5746_sayili_arastirma%2C_gelistirme_ve_tasarim_faaliyetlerinin_desteklenmesi_hakkinda_kanun_genel_tebligi_seri_no%3A_5nde__degisiklik_yapilmasina_dair_teblig_seri__no%3A_11_492025_tarihli_ve_33007_sayili_resmi_gazetede_yayimlandi)
- [GİB — 5746 Seri No: 11 açıklama PDF’i](https://cdn.gib.gov.tr/api/gibportal-file/file/getFile?objectKey=DUYURU%2FUNIVERSAL%2F2025%2F5746Serno11Teb_abn.pdf)
- [GİB — 4691 güncel mevzuat/uygulama sayfası](https://www.gib.gov.tr/mevzuat/kanun/476)
- [GİB — Muhtasar ve Prim Hizmet Beyannamesi](https://ebeyanname.gib.gov.tr/mphb.html)
- [TBMM — 7555 sayılı Kanun](https://www.tbmm.gov.tr/Yasama/Kanun/5a14c1d6-1b51-4d39-91a5-019778a4aa23)
- [GİB — 7555 sayılı Kanun metni](https://cdn.gib.gov.tr/api/gibportal-file/file/getFile?objectKey=MEVZUAT_MADDE%2F2025%2F7555.pdf)

### SGK, asgari ücret ve teşvikler

- [TBMM — 7577 sayılı Kanun metni, 5510 m.80 yemek bedeli değişikliği](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/b462ed83-523b-4301-a0ba-e50b92580ea7.htm)
- [Resmî Gazete — 18.04.2026 Sosyal Sigorta İşlemleri Yönetmeliği değişikliği](https://www.resmigazete.gov.tr/eskiler/2026/04/20260418.pdf)
- [SGK 2026/12 — Yemek Bedeli Genelgesi metni](https://www.lexpera.com.tr/resmi-gazete/metin/yemek-bedeli-konulu-07-05-2026-tarihli-ve-2026-12-sayili-genelge)
- [SGK — 2026 güncel sigorta primi teşvik, destek ve indirimleri](https://www.sgk.gov.tr/Content/Post/c52f99f0-da6c-4029-9b9a-a0d6f96a6a42/Guncel-Sigorta-Primi-Tesvik-Destek-ve-Indirimleri-2026-01-12-03-04-11)
- [TBMM — 7573 sayılı Kanun metni, 5510 Geçici 112 ve 2026 asgari ücret desteği](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/bdf52380-b42e-40d5-b616-97b8bdbeaccd.htm)
- [SGK — 2026 güncel teşvik/destek genel bilgisi](https://www.sgk.gov.tr/Content/Post/0b871410-6c9f-4912-a744-b9742c34618b/Genel-Bilgi-2026-01-12-02-58-11)
- [SGK — 2011/45 Genelgesi (4447 Geçici 10 / 06111 uygulaması ve 5510 indirimiyle koordinasyon)](https://destekal.sgk.gov.tr/dokumanlar/2011-45.pdf)
- [SGK — 2026 işveren prim oranları](https://www.sgk.gov.tr/Content/Post/c7812ea8-5087-413f-aeb5-d3c1d153e11a/Isveren-Prim-Oranlari-2026-01-13-04-52-38)
- [SGK — 2026 prime esas kazanç miktarları](https://www.sgk.gov.tr/Content/Post/2e0c9e1a-2cfe-4456-af10-49d3de0c58ba/Prime-Esas-Kazanc-Miktarlari-2026-01-14-10-35-39)
- [SGK — Potansiyel teşvik sorgulama ve kodlar](https://www.sgk.gov.tr/Duyuru/Detay/Sosyal-Guvenlik-Kurumu-Potansiyel-Tesvik-Sorgulama-Ekrani-Isleme-Alindi-2022-11-16-09-11-54)
- [Çalışma ve Sosyal Güvenlik Bakanlığı — 2026 asgari ücret](https://www.csgb.gov.tr/tr/haberler/2026-yilinda-gecerli-olacak-yeni-asgari-ucret-28-bin-75-lira-olarak-belirlendi/)

### Çalışma, icra ve genel dayanaklar

- [ÇSGB — 4857 sayılı İş Kanunu PDF’i](https://www.csgb.gov.tr/Media/crldhi51/4857-say%C4%B1l%C4%B1-i%C5%9F-kanunu.pdf)
- [ÇSGB — İş Kanunu sıkça sorulan sorular](https://www.csgb.gov.tr/sikca-sorulan-sorular/calisma-genel-mudurlugu/%C4%B1s-kanunu/)
- [ÇSGB — 6098 sayılı Türk Borçlar Kanunu PDF’i](https://www.csgb.gov.tr/Media/xgjbrxit/6098-say%C4%B1l%C4%B1-borçlar-kanunu.pdf)
- [Adalet Bakanlığı — 2004 sayılı İcra ve İflas Kanunu PDF’i](https://iidb.adalet.gov.tr/Resimler/SayfaDokuman/2112020101941icra_kanun.pdf)
- [Adalet Bakanlığı — 5326 sayılı Kabahatler Kanunu PDF’i](https://mgm.adalet.gov.tr/Resimler/SayfaDokuman/171020191504315326%20KABAHATLER%20KANUNU.pdf)
- [Aile ve Sosyal Hizmetler Bakanlığı — 5378 sayılı Kanun](https://aile.gov.tr/eyhgm/mevzuat/ulusal-mevzuat/kanunlar/engelliler-hakkinda-kanun/)
- [TÜBİTAK — 278 sayılı Kanun PDF’i](https://www.tubitak.gov.tr/tubitak_content_files/mevzuat/yonetmelik/Kanun_278_eylul_2011.pdf)

## 11. Verilmiş kararlar ve açık konular

Verilmiş ürün kararları:

1. İlk profil yalnızca özel sektör 4/a çalışanıdır; diğer sigortalılık türleri ayrı profil ve kural paketleri olacaktır.
2. İlk profil brüt dönem kazancı alır; netten brüte dönüşüm mevcut kapsamda değildir.
3. Kazancın matrah davranışını request değil, muhasebecinin yönettiği config belirler.
4. Teşvik uygunluğu dış süreçte doğrulanır ve motora açık bir claim olarak gönderilir.
5. `prior_state`, input ve sonuç çağıran sistem tarafından saklanır; hesap motoru veritabanı kullanmaz.
6. Mevcut servis JSON API sonucu üretir; PDF/CSV, MUPHB, muhasebe ve banka çıktıları sonraki adapter fazındadır.
7. Config dosyaları geçmiş hesapları yeniden üretmek için değiştirilemez, sürümlü release artefaktları olarak ele alınır.

Açık konular:

1. İşveren özel sağlık ve BES ödemeleri için ortak SGK tavanı, gelir vergisi/BES tahsisi ve net menfaat brütleştirmesinin veri sözleşmesi; çalışan primi yıllık durum alanı `.08` ile tamamlandı.
2. Yeni config sürümleri için muhasebeci/hukuk onayı, yayınlama ve rollback süreci.
3. Çekirdek Faz 2 kataloğu dışında sıradaki SGK teşvik kodunun iş ihtiyacına göre seçilmesi.
4. JSON hesap sonucundan sonra önceliklendirilecek ilk dış çıktı/adapter.

Yeni profil veya teşvik, gerekli veri sözleşmesi ve uzman onayı tamamlanmadan varsayılan olarak etkinleştirilmemelidir.
