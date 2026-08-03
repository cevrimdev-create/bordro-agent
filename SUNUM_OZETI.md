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
- Tek çalışan ve işyeri-dönem batch API’si, capabilities, kural/kaynak izi ve stateless yıllık durum.

## Elle tutulur kanıt

- 8 sürümlü 2026 kural paketi.
- 199 otomatik test; 3 Ağustos 2026 kontrolünde 199’u da geçti.
- 4 HTTP endpoint’i.
- `.08` paketinde 9 kazanç, 3 çalışan sigorta indirimi, 4 SGK teşviki, 2 ücret vergisi teşviki ve 1 işveren desteği.
- `./demo/run.sh` ile gerçek API üzerinden çalışan karşılaştırmalı demo.

## “Bu agent olacak mı?” sorusunun cevabı

Evet. En riskli temel kararlar çalışıyor: para hesabı kuruş bazında deterministik, kurallar sürümlü, servis stateless ve sonuç izlenebilir. Bugünkü doğru tanım “tamamlanmış bordro ürünü” değil; “çalışan ve pilotlanabilir bordro hesap çekirdeği”dir.

## Faz 3’te kalanlar

1. İşveren tarafından ödenen özel sağlık priminin net menfaat brütleştirmesi.
2. İşveren özel sağlık + BES için ortak %30 SGK istisna tavanı.
3. BES’in ücret matrahı ve ticari kazanç indirimi koordinasyonu.
4. Geriye dönük ödeme ve ilgili dönem davranışı.
5. Eksik gün, izin ve puantajdan ücret türetme.
6. İcra, nafaka, avans ve özel kesintiler.

## Dürüst riskler

- Mevzuat config’leri üretime alınmadan önce muhasebeci/hukuk onayı gerektirir.
- Serviste yerleşik kimlik doğrulama yoktur; üretimde güvenilir gateway arkasında çalışmalıdır.
- 4/b, 4/c, emekli/SGDP ve diğer özel profiller henüz ayrı kural paketleri olarak geliştirilmemiştir.
- MUPHB, banka, muhasebe ve PDF çıktıları sonraki adapter fazındadır.

## Önerilen karar

Üç ila beş anonim gerçek bordroyu mevcut muhasebeci hesabıyla paralel çalıştırıp kalemleri kuruş bazında karşılaştıralım. Pilot sonucu hem hesap doğruluğunu hem de config onay/yayın sürecini netleştirir.
