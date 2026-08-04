# Bordro Agent — yarın için kullanım senaryosu

## 30 saniyelik ürün anlatımı

Bordro Agent çalışan verisini saklamayan, seçilen mevzuat config’iyle aynı girdiye her zaman aynı bordro sonucunu veren bir Go hesap servisidir. Muhasebeci kural paketini seçer; İK veya bordro sistemi doğrulanmış dönem verisini gönderir. Servis net ücretin yanında SGK, vergi, istisna, teşvik, işveren maliyeti ve kural kaynağı kırılımlarını döndürür.

## Canlı demo

Proje kökünde:

```bash
./demo/run.sh
```

Tek komut üç Faz 3 senaryosunu gerçek HTTP API üzerinden gösterir:

1. Çalışanın ödediği özel sağlık sigortasının gelir vergisi etkisi.
2. Puantajdan eksik gün ve zamlı çalışma kazancı türetimi.
3. Ücret dışı geriye dönük ödemenin SGK dönem kapasitelerine tahsisi.

## Senaryo 1 — özel sağlık indirimi

Çalışanın aylık brüt ücreti 100.000 TL, kendi ödediği doğrulanmış özel sağlık primi 10.000 TL olsun.

Motorun gösterdiği fark:

| Kalem | Standart | Özel sağlık | Fark |
|---|---:|---:|---:|
| Gelir vergisi matrahı | 85.000,00 TL | 75.000,00 TL | -10.000,00 TL |
| Gelir vergisi | 8.538,67 TL | 7.038,67 TL | -1.500,00 TL |
| Net ücret | 75.953,03 TL | 77.453,03 TL | +1.500,00 TL |

Sunum cümlesi: “Motor primi çalışandan ikinci kez kesmiyor; yalnız doğrulanmış ve limit içindeki kısmı vergi matrahından indiriyor. Yıllık limit tüketimini de sonraki çağrı için geri veriyor.”

## Senaryo 2 — eksik gün ve fazla çalışma

Çalışanın sözleşme brüt ücreti 60.000 TL olsun:

- 20 fiilî çalışma günü,
- 5 ücretli çalışılmayan gün,
- 5 ücretsiz gün,
- 600 dakika fazla çalışma,
- 120 dakika fazla sürelerle çalışma.

Config 30 günlük maaş dönemi, 225 saatlik aylık hesap konvansiyonu, `1,50` ve `1,25` zam çarpanlarını ilan eder.

Beklenen sonuç:

| Türetilen kalem | Tutar |
|---|---:|
| Kıst aylık ücret | 50.000,00 TL |
| Fazla çalışma | 4.000,10 TL |
| Fazla sürelerle çalışma | 666,68 TL |
| Bordro brütü | 54.666,78 TL |

Yıllık fazla çalışma durumu 1.200 dakikadan 1.800 dakikaya çıkar. Motor haftalık çalışma türünü tahmin etmez; puantajın ve sınıflandırmanın doğrulandığını çağıran sistem bildirir.

Sunum cümlesi: “Mevzuat oranı config’te, puantaj gerçeği dış sistemde, kuruş hesabı motorda. Böylece kural ile personel verisi birbirine karışmıyor.”

## Senaryo 3 — geriye dönük ücret dışı ödeme

Çalışana Eylül 2026’da SGK’ya dahil 50.000 TL ücret dışı ödeme yapıldığını düşünelim. Çağıran sistem ödeme ayı ve takip eden iki ayın gerçek prim günü ile mevcut SGK matrahını gönderir.

| Dönem | Açık SGK kapasitesi | Tahsis |
|---|---:|---:|
| 2026-09 | 7.270,00 TL | 7.270,00 TL |
| 2026-10 | 0,00 TL | 0,00 TL |
| 2026-11 | 22.730,00 TL | 22.730,00 TL |
| Toplam | 30.000,00 TL | 30.000,00 TL |

Kalan 20.000 TL ayrıca gösterilir. Servis geçmiş bordroyu saklamaz, beyannameyi kendiliğinden düzeltmez ve eksik dönem kapasitesi uydurmaz.

Sunum cümlesi: “Stateless olmak geçmişi yok saymak değil; geçmiş için gereken normalize durumu çağrıda açıkça taşımak demek.”

## Teknik olarak gösterilecek üç kanıt

- `GET /v1/capabilities`: Aktif config’in desteklediği kodları, oranları ve gerekli doğrulama fact’lerini gösterir.
- Sonuçtaki `rule_set_sha256`: Hangi config artefaktıyla hesap yapıldığını kanıtlar.
- Sonuçtaki `rule_trace`: Hesap kalemini kural ve resmi kaynak URL’sine bağlar.

## Dürüst ürün sınırı

Bugünkü sürüm özel sektör 4/a hesap çekirdeğidir. Emekli/SGDP, 4/c ve diğer özel profiller Faz 4’te ayrı kural paketleri olacaktır. MUPHB, banka, muhasebe ve PDF çıktıları sonraki adapter fazındadır. Üretim öncesinde config paketleri muhasebeci/hukuk onayından geçirilmeli; fail-closed ortak Bearer anahtarına ek olarak tenant yetkilendirmesi ve rate limiting sağlayan güvenilir bir gateway kullanılmalıdır.

## Kapanış cümlesi

“Elimizde yalnız net ücret döndüren bir formül değil; mevzuat sürümü, yıllık durum, istisna, teşvik ve kaynak izini birlikte yöneten, pilotlanabilir bir bordro hesap çekirdeği var.”
