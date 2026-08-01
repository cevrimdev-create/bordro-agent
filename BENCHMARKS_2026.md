# 2026 Bordro Benchmarkları

**Araştırma tarihi:** 01.08.2026  
**Kapsam:** `tr-private-4a`, özel sektör 4/a, 2026, 30 gün, teşvik ve asgari ücret desteği uygulanmayan standart hesap.

Bu dosya ve [`internal/engine/testdata/benchmarks_2026.json`](internal/engine/testdata/benchmarks_2026.json) internette yayımlanan 2026 hesap örneklerinin sabitlenmiş test kopyasıdır. Testler çalışma sırasında internete bağlanmaz; kaynak sitelerin daha sonra değişmesi test sonucunu değiştirmez.

## Test metodolojisi

- Resmî GİB, SGK ve ÇSGB kaynakları parametre ve kesin doğrulama kaynağıdır.
- Bağımsız maaş hesaplayıcıları karşılaştırma gözlemidir; kaynakta görülen sonuçlar kalem kalem fixture’a eklenmiştir.
- Motor kuruş bazlı integer para ve `half_up` yuvarlama kullanır. `expected` alanları motorun deterministik sonucunu tam eşitlikle doğrular.
- Bazı siteler ara değerleri kuruşun altında taşıyıp yalnızca son aşamada yuvarlıyor. Bu nedenle bağımsız gözlemlerde açıkça `max_difference_kurus: 1` kullanılır; daha büyük fark testte başarısızdır.
- Hesaplayıcı güncel görünse bile resmi SGK tavanı, 2026 vergi tarifesi veya asgari ücretle çelişen sonuçlar doğrulama kaynağı olarak kullanılmaz.

## Resmî kaynak kontrolü

| Kaynak | Kontrol edilen değerler |
|---|---|
| [GİB – 2026 asgari ücretten yapılan kesintiler](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Fyardim-kaynaklar%2Fyararli-bilgiler%2FAsgariUcrettenYapilanKesintiler.pdf) | Brüt 33.030,00 TL; çalışan SGK 4.624,20 TL; işsizlik 330,30 TL; net 28.075,50 TL |
| [ÇSGB – 2026 asgari ücret ve işveren maliyeti](https://www.csgb.gov.tr/Media/gm2fekds/asgari-%C3%BCcret-2026.pdf) | Teşviksiz/indirimsiz işveren toplam maliyeti 40.874,63 TL |
| [SGK – 2026 prime esas kazanç sınırları](https://www.sgk.gov.tr/Content/Post/2e0c9e1a-2cfe-4456-af10-49d3de0c58ba/Prime-Esas-Kazanc-Miktarlari-2026-01-14-10-35-39) | Aylık alt sınır 33.030,00 TL; aylık üst sınır 297.270,00 TL |
| [SGK – 2026 işveren prim oranları](https://www.sgk.gov.tr/Content/Post/c7812ea8-5087-413f-aeb5-d3c1d153e11a/Isveren-Prim-Oranlari-2026-01-13-04-52-38) | Çalışan SGK %14, çalışan işsizlik %1; işveren toplamı teşviksiz %23,75 |
| [TBMM – 7573 sayılı Kanun](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/bdf52380-b42e-40d5-b616-97b8bdbeaccd.htm) | 5510 Geçici 112; 2026 asgari ücret desteği günlük 42,33 TL ve uygun gün formülü |
| [GİB – 2026 ücret gelir vergisi tarifesi](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Fyardim-kaynaklar%2Fyararli-bilgiler%2Fgelir-vergisi-tarifeleri%2Fgelir-vergisi-tarifesi-2026.pdf) | Ücret tarifesi eşikleri ve %15/%20/%27/%35/%40 oranları |
| [GİB – 2026 hayat ve şahıs sigortası primleri rehberi](https://cdn.gib.gov.tr/api/gibportal-file/file/getFileResources?objectKey=arsiv%2Ffileadmin%2Fbeyannamerehberi%2F2026%2F2026_hayatsahis_sigortaprim.pdf) | Birikim primli hayat sigortasında %50, diğer uygun şahıs sigortalarında %100; ücretin %15’i aylık ve yıllık brüt asgari ücret ortak sınırı |

## Tek dönem karşılaştırmaları

Aşağıdaki motor sonuçları, `prior_state` kümülatif matrahları sıfır olan ocak ayı içindir.

| Brüt | Motor net | Dış gözlem | Fark | Karşılaştırma kaynakları |
|---:|---:|---:|---:|---|
| 33.030,00 | 28.075,50 | 28.075,50 | 0,00 | GİB |
| 40.000,00 | 33.058,43 | 33.058,42 | 0,01 | [Bilgimetre](https://bilgimetre.com/hesaplayiciler/maas-hesaplama/) |
| 50.000,00 | 40.207,53 | 40.207,52–40.207,53 | 0,00–0,01 | [Kaya Karataş](https://www.kayakaratas.com.tr/araclar/maas-hesaplama), [MCT Hukuk](https://mcthukuk.com/tr/hesaplamalar/brutten-nete-cevirme-araci), [Haklarım Ne](https://www.haklarimne.com/brut-maas-hesaplama) |
| 75.000,00 | 58.080,28 | 58.080,27 | 0,01 | [Kaya Karataş](https://www.kayakaratas.com.tr/araclar/maas-hesaplama), [Bilgimetre](https://bilgimetre.com/hesaplayiciler/maas-hesaplama/) |
| 100.000,00 | 75.953,03 | 75.953,02 | 0,01 | [Kaya Karataş](https://www.kayakaratas.com.tr/araclar/maas-hesaplama), [Bilgimetre](https://bilgimetre.com/hesaplayiciler/maas-hesaplama/) |
| 300.000,00 | 216.012,63 | 216.012,62 | 0,01 | [Omnvert](https://omnvert.com/tr/hesaplama/net-maas-hesaplama) |

50.000 TL vakasının motor kalemleri:

| Kalem | Motor sonucu |
|---|---:|
| Brüt ücret | 50.000,00 |
| SGK matrahı | 50.000,00 |
| Çalışan SGK | 7.000,00 |
| Çalışan işsizlik | 500,00 |
| Gelir vergisi matrahı | 42.500,00 |
| İstisna öncesi gelir vergisi | 6.375,00 |
| Asgari ücret gelir vergisi istisnası | 4.211,33 |
| Ödenecek gelir vergisi | 2.163,67 |
| Damga vergisi matrahı | 16.970,00 |
| Ödenecek damga vergisi | 128,80 |
| Net ücret | 40.207,53 |
| İşveren toplam maliyeti | 61.875,00 |

MCT Hukuk ve Haklarım Ne gibi siteler bu kalemlerin çoğunu aynı değerlerle yayımlıyor. Kaya Karataş, Bilgimetre ve Omnvert bazı vergi/net kalemlerinde 0,01 TL farklı sonuç veriyor. Bu, testlerde kabul edilen tek fark türüdür.

300.000 TL vakasında özellikle şu kontrol yapılır: brüt ücret 300.000 TL olmasına rağmen SGK matrahı resmi aylık tavan olan 297.270 TL’de kalır. [Omnvert’in SGK tavanı görünümü](https://omnvert.com/tr/hesaplama/net-maas-hesaplama) çalışan SGK’sını 41.617,80 TL ve çalışan işsizlik primini 2.972,70 TL göstererek bu davranışı doğrular. Kaynağın 250,70 TL olarak gösterdiği damga vergisi istisnası vergi tutarıdır; motorun `bases.stamp_tax_exempt` alanı ise istisna edilen brüt matrahı (33.030,00 TL) temsil eder.

## İşveren SGK indirim benchmarkları

2026 resmi asgari ücret tablosundaki işveren maliyetleri ayrıca test edilir:

| İşyeri durumu | İşveren MYÖ | İşveren GSS | İşveren KVSK | İşveren işsizlik | Toplam maliyet |
|---|---:|---:|---:|---:|---:|
| İndirim yok | 3.963,60 | 2.477,25 | 743,18 | 660,60 | 40.874,63 |
| İmalat dışı, 2 puan | 3.303,00 | 2.477,25 | 743,18 | 660,60 | 40.214,03 |
| İmalat, 5 puan | 2.312,10 | 2.477,25 | 743,18 | 660,60 | 39.223,13 |

Bu satırlar [ÇSGB’nin 2026 tablosunda](https://www.csgb.gov.tr/poco-pages/asgari-ucret/) yayımlanan 40.874,63 TL, 40.214,03 TL ve 39.223,13 TL toplamlarıyla uyumludur. İndirim yalnızca işveren malullük, yaşlılık ve ölüm sigortası payını azaltır; GSS, kısa vadeli sigorta kolları ve işveren işsizlik primi aynı kalır. Kod/uygunluk sözleşmesi [`config/README.md`](config/README.md) içindedir.

`tr-2026.02` için ayrıca 50.000 TL brüt ücrette 2 puan indirimi ile 06111’in koordinasyonu sabit benchmark olarak test edilir:

| Kalem | Tutar |
|---|---:|
| 2 puan MYÖ indirimi | 1.000,00 |
| 06111 kalan işveren SGK payı desteği | 9.875,00 |
| İndirim sonrası MYÖ + GSS + KVSK | 0,00 |
| Kapsam dışı işveren işsizlik primi | 1.000,00 |
| İşveren toplam maliyeti | 51.000,00 |

Bu sıra [SGK 2011/45 Genelgesi](https://destekal.sgk.gov.tr/dokumanlar/2011-45.pdf) içindeki “önce 5510 indirimi, sonra kalan işveren hissesi” koordinasyonuna dayanır. 2026 oranlarıyla 06111 kapsamındaki temel işveren SGK payı %21,75; 2 puan indirimi sonrasında kalan pay %19,75’tir. İşveren işsizlik primi bu desteğin parçası değildir.

## 2026 asgari ücret desteği benchmarkı

`tr-2026.03` için 30 gün tahsisli destek, kanundaki günlük tutarla tam kuruş üzerinden test edilir:

| Kalem | Tutar |
|---|---:|
| Tahsis edilen uygun prim günü | 30 gün |
| Günlük destek | 42,33 |
| Motor destek tutarı | 1.269,90 |
| Teşviksiz asgari ücret işveren maliyeti | 40.874,63 |
| Destek sonrası toplam işveren maliyeti | 39.604,73 |

[7573 sayılı Kanun](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/bdf52380-b42e-40d5-b616-97b8bdbeaccd.htm) formülü doğrudan `uygun gün × 42,33 TL` olarak kurar. SGK sayfasındaki aylık `1.270 TL` özeti tam liraya yuvarlatılmış gösterimdir; 30 günlük kanuni çarpım `1.269,90 TL` olduğu için benchmark bu kesin tutarı kullanır. Ayrıca 2 puan MYÖ indirimiyle birlikte uygulama testinde önce 660,60 TL teşvik, sonra 1.269,90 TL destek düşülerek toplam maliyet 38.944,13 TL olarak doğrulanır.

## 2026 yemek bedeli geçiş benchmarkı

`tr-2026.06` için günlük 350 TL nakit yemek yardımının 20 çalışılan güne uygulandığı üç SGK senaryosu sabit test edilir:

| Dönem | Gün dağılımı | SGK’dan istisna | SGK matrahına giren yemek |
|---|---|---:|---:|
| Ocak 2026 | 20 × 158 TL sınır | 3.160,00 | 3.840,00 |
| Nisan 2026 | 10 gün × 158 TL + 10 gün × 300 TL | 4.580,00 | 2.420,00 |
| Mayıs 2026 | 20 × 300 TL sınır | 6.000,00 | 1.000,00 |

Nisan vakası iki tarih segmentiyle hesaplanır ve segment matrahlarının toplamı satır sonucuyla tam eşleşir. Aynı tarihli SGK limiti `meal_card_in_kind` için de test edilir; kart değeri işveren maliyetine girerken `gross_total` içindeki nakit brütü artırmaz. Dayanak [7577 sayılı Kanun m.10](https://cdn.tbmm.gov.tr/KKBSPublicFile/D28/Y4/KanunMetni/b462ed83-523b-4301-a0ba-e50b92580ea7.htm) ve 17 Nisan 2026’dan itibaren nakit/kart/kupon uygulamasını açıklayan [SGK 2026/12 Genelgesidir](https://www.lexpera.com.tr/resmi-gazete/metin/yemek-bedeli-konulu-07-05-2026-tarihli-ve-2026-12-sayili-genelge).

## 4691/5746 araştırma personeli benchmarkı

`tr-2026.07` için GİB 331 ve 5746 Seri No:10 örneklerindeki hesap sırası 2026 parametrelerine taşınır. Aylık brüt asgari ücretin 40 katı `33.030 × 40 = 1.321.200 TL`’dir. 1.600.000 TL brüt ücretli, önceki kümülatif matrahı sıfır ve %95 nitelik grubundaki 5746 personeli için:

| Kalem | Tutar |
|---|---:|
| Vergiye tabi ücret matrahı | 1.555.409,50 |
| İstisna öncesi gelir vergisi | 386.893,33 |
| Asgari ücret gelir vergisi istisnası | 4.211,33 |
| Çalışandan kesilen gelir vergisi | 382.682,00 |
| 40 kat sınıra isabet eden vergi | 319.224,00 |
| Asgari ücret istisnası sonrası teşvik tabanı | 315.012,67 |
| İşveren stopaj terkini (%95) | 299.262,04 |
| Vergi dairesine ödenecek gelir vergisi | 83.419,96 |
| 40 kat üstünde kalan damga vergisi | 2.116,09 |

Çalışan gelir vergisi kesintisi ile işveren terkini birbirine karıştırılmaz. [GİB 311 Seri No.lu Tebliğ](https://www.gib.gov.tr/mevzuat/kanun/433/teblig/6679) terkin edilen tutarın işverene kaldığını, [GİB 331 Seri No.lu Tebliğ](https://gib.gov.tr/mevzuat/kanun/433/teblig/11821) ve [5746 Seri No:10 Tebliği](https://gib.gov.tr/mevzuat/kanun/485/teblig/11822) 40 kat hesabını, [5746 Seri No:11](https://www.gib.gov.tr/duyuru-arsivi/guncel/14248_5746_sayili_arastirma%2C_gelistirme_ve_tasarim_faaliyetlerinin_desteklenmesi_hakkinda_kanun_genel_tebligi_seri_no%3A_5nde__degisiklik_yapilmasina_dair_teblig_seri__no%3A_11_492025_tarihli_ve_33007_sayili_resmi_gazetede_yayimlandi) ise ücret damga vergisi istisnasındaki aynı sınırı doğrular.

Aynı testte 297.270 TL uygun PEK için önce 5.945,40 TL iki puan indirimi, sonra kalan MYÖ/GSS/KVSK işveren payının yarısı olan 29.355,42 TL 5746/15746 desteği uygulanır. 50.000 TL kısmi uygun PEK senaryosunda ikinci destek yalnız 4.937,50 TL olur; motor teşviki tüm SGK matrahına yaymaz.

## Çalışan sigorta primi gelir vergisi indirimi benchmarkı

`tr-2026.08` için Ocak ayında 100.000 TL brüt ücret ve sıfır kümülatif durumla iki doğrulanmış prim senaryosu sabit test edilir. Çalışan SGK ve işsizlik toplamı 15.000 TL olduğundan indirim öncesi gelir vergisi matrahı 85.000 TL, aylık ortak sınır `100.000 × %15 = 15.000 TL`, yıllık sınır `33.030 × 12 = 396.360 TL`’dir.

| Kalem | 10.000 TL özel sağlık | 10.000 TL birikim primli hayat |
|---|---:|---:|
| Uygun oran | %100 | %50 |
| Uygun ve uygulanan indirim | 10.000,00 | 5.000,00 |
| İndirim sonrası GV matrahı | 75.000,00 | 80.000,00 |
| Ödenecek gelir vergisi | 7.038,67 | 7.788,67 |
| Net ücret | 77.453,03 | 76.703,03 |

Prim bordroda çalışanın nakit ücretinden ayrıca kesilmez; benchmark yalnız gelir vergisi matrah etkisini ölçer. SGK ve damga vergisi değişmeden kalır. Ortak aylık sınır testinde 10.000 TL özel sağlık ile 20.000 TL birikim primli hayat priminin uygun toplamı 20.000 TL olsa da yalnız 15.000 TL uygulanır. Yıllık tüketim 392.000 TL olduğunda son 10.000 TL özel sağlık priminin yalnız 4.360 TL’si uygulanır ve sonraki durum tam 396.360 TL’ye ulaşır. Sınıra takılan 5.640 TL sonuç kırılımında ve uyarıda görünür.

## 50.000 TL için 12 aylık kümülatif seri

Bu seri, yalnızca tek aylık net ücreti değil, kümülatif gelir vergisi ve asgari ücret istisnasının yıl içinde nasıl değiştiğini kontrol eder. Temmuzda asgari ücret istisnasının 4.537,75 TL’ye, ağustostan itibaren 5.615,10 TL’ye çıkması ayrı bir asgari ücret istisnası kümülatif matrahı tutulmasının kritik olduğunu gösterir.

| Ay | İstisna öncesi GV | Asgari ücret GV istisnası | Ödenecek GV | Motor net |
|---|---:|---:|---:|---:|
| Ocak | 6.375,00 | 4.211,33 | 2.163,67 | 40.207,53 |
| Şubat | 6.375,00 | 4.211,32 | 2.163,68 | 40.207,52 |
| Mart | 6.375,00 | 4.211,33 | 2.163,67 | 40.207,53 |
| Nisan | 6.375,00 | 4.211,32 | 2.163,68 | 40.207,52 |
| Mayıs | 7.500,00 | 4.211,33 | 3.288,67 | 39.082,53 |
| Haziran | 8.500,00 | 4.211,32 | 4.288,68 | 38.082,52 |
| Temmuz | 8.500,00 | 4.537,75 | 3.962,25 | 38.408,95 |
| Ağustos | 8.500,00 | 5.615,10 | 2.884,90 | 39.486,30 |
| Eylül | 8.500,00 | 5.615,10 | 2.884,90 | 39.486,30 |
| Ekim | 10.250,00 | 5.615,10 | 4.634,90 | 37.736,30 |
| Kasım | 11.475,00 | 5.615,10 | 5.859,90 | 36.511,30 |
| Aralık | 11.475,00 | 5.615,10 | 5.859,90 | 36.511,30 |

Seri; [FinansalHayatım](https://finansalhayatim.com/araclar/maas-hesaplama), [Omnvert](https://omnvert.com/tr/hesaplama/net-maas-hesaplama), [Koray Öner](https://korayoner.github.io/maas-hesaplama/) ve [Vergi.net](https://vergi.net/hesaplamalar/maas) sonuçlarıyla en fazla 1 kuruş toleransla karşılaştırılır.

## Teste alınmayan kaynaklar

Bazı sayfalar arama sonuçlarında görünse de güncel 2026 parametreleriyle çeliştiği için oracle olarak kullanılmadı:

- HesaplaHemen sayfası 2026 başlığı altında 2025 brüt/net asgari ücret değerlerini gösteriyor.
- Hesaplayım sayfası eski vergi dilimleri ve AGİ yaklaşımını kullanıyor.
- Bordrola sayfasında 2026 için eski SGK tavanı ve oranlar görülüyor.
- Bazı basit brütten-nete tabloları 300.000 TL’de SGK tavanını uygulamayıp çalışan primini brütün %15’i kabul ediyor.

Bu kaynaklar yanlış oldukları için değil, mevcut 2026 config’iyle aynı kural setini temsil etmedikleri için test dışıdır. Yeni bir config sürümü hazırlanırken kaynaklar yeniden kontrol edilip fixture’lar ayrıca sürümlenmelidir.

## Testi çalıştırma

```bash
go test ./...
go vet ./...
```

Testler internet erişimine ihtiyaç duymaz. Yeni yıl veya yeni mevzuat config’i geldiğinde web araştırması yeniden yapılmalı, yeni fixture dosyası oluşturulmalı ve eski 2026 fixture’ı geriye dönük referans olarak korunmalıdır.
