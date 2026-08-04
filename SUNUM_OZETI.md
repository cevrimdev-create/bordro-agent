# Bordro Agent — sunum özeti

## Tek cümlelik anlatım

Bordro Agent; çalışan verisini saklamadan, muhasebecinin seçtiği sürümlü mevzuat config’iyle SGK, vergi, istisna, teşvik, net ücret ve işveren maliyeti hesaplayan deterministik bir Go servisidir.

## Bugün ne çalışıyor?

- Özel sektör 4/a için temel brüt-net bordro, SGK alt/üst sınırları ve 2026 gelir/damga vergisi.
- Asgari ücret gelir ve damga vergisi istisnası.
- Nakit/ayni yemek ve ulaşım; 17 Nisan yemek limiti geçişi dahil günlük istisnalar.
- 2/5 puan SGK indirimleri, 06111, 2026 asgari ücret desteği.
- 4691 teknokent ve 5746 Ar-Ge/TÜBİTAK vergi rejimleri ile 5746/15746 SGK desteği.
- Çalışanın ödediği özel sağlık/hayat/şahıs sigortası gelir vergisi indirimi.
- İşveren özel sağlık+BES ortak SGK tavanı, vergi tahsisi ve net menfaat brütleştirmesi.
- Nafaka, adi ücret haczi, avans ve yetkili özel kesintilerde doğrulanmış sıra ve net ücret tavanı.
- Doğrulanmış puantajdan eksik günlü ücret, fazla çalışma ve fazla sürelerle çalışma türetimi.
- Geriye dönük ücret/ücret dışı ödemelerde açık dönem SGK kapasitesi tahsisi.
- Tek çalışan ve işyeri-dönem batch API’si, capabilities, kural/kaynak izi ve stateless yıllık durum.
- Dışarıdan gönderilen config’i saklamadan doğrulayan ve tekil/batch/geriye dönük hesapta kullanan caller-config API’si.

## Elle tutulur kanıt

- 12 sürümlü 2026 kural paketi.
- 254 otomatik test; 4 Ağustos 2026 kontrolünde 254’ü de geçti.
- 9 HTTP endpoint’i.
- `.12` paketinde 11 kazanç, 3 çalışan sigorta indirimi, 2 işveren menfaati, 4 net kesinti, puantaj ve geriye dönük SGK politikaları, 4 SGK teşviki, 2 ücret vergisi teşviki ve 1 işveren desteği.
- `./demo/run.sh` ile gerçek API üzerinden çalışan karşılaştırmalı demo.

## “Bu agent olacak mı?” sorusunun cevabı

Evet. En riskli temel kararlar çalışıyor: para hesabı kuruş bazında deterministik, kurallar sürümlü, servis stateless ve sonuç izlenebilir. Bugünkü doğru tanım “tamamlanmış bordro ürünü” değil; “çalışan ve pilotlanabilir bordro hesap çekirdeği”dir.

## Faz durumu

Faz 3’ün planlanan çekirdek kapsamı tamamlandı. Sıradaki ana çalışma Faz 4’te emekli/SGDP ve diğer özel hukuk/sigortalılık profillerini birbirine karıştırmadan ayrı kural paketleri olarak açmaktır.

## Dürüst riskler

- Mevzuat config’leri üretime alınmadan önce muhasebeci/hukuk onayı gerektirir.
- Serviste fail-closed ortak Bearer API anahtarı vardır; tenant yetkilendirmesi ve rate limiting için üretimde güvenilir gateway hâlâ gereklidir.
- 4/b, 4/c, emekli/SGDP ve diğer özel profiller henüz ayrı kural paketleri olarak geliştirilmemiştir.
- MUPHB, banka, muhasebe ve PDF çıktıları sonraki adapter fazındadır.

## Önerilen karar

Üç ila beş anonim gerçek bordroyu mevcut muhasebeci hesabıyla paralel çalıştırıp kalemleri kuruş bazında karşılaştıralım. Pilot sonucu hem hesap doğruluğunu hem de config onay/yayın sürecini netleştirir.
