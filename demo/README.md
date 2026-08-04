# Bordro Agent canlı demo

Bu demo gerçek HTTP API üzerinden üç Faz 3 davranışını gösterir: 100.000 TL brütte çalışan özel sağlık indirimi karşılaştırması, doğrulanmış puantajdan eksik gün/zamlı çalışma kazancı ve ücret dışı ödemenin üç aylık SGK kapasite tahsisi.

Kök dizinden çalıştır:

```bash
./demo/run.sh
```

Script `.12` config’iyle servisi yerel kullanıma özel geçici API anahtarı ve portla başlatır; önce anonim capabilities çağrısının `401` aldığını doğrular, ardından dört kimlikli API çağrısı yapar ve sunumda kullanılabilecek kırılımları terminale basar. Kalıcı veri veya demo sonucu yazmaz.

Beklenen ana sonuç:

- Gelir vergisi matrahı: 85.000 TL → 75.000 TL
- Gelir vergisi: 8.538,67 TL → 7.038,67 TL
- Net ücret: 75.953,03 TL → 77.453,03 TL
- SGK ve damga vergisi değişmez
- Yıllık ortak limit tüketimi 10.000 TL olur
- 60.000 TL aylık ücret, 5 ücretsiz gün ve zamlı çalışmalarla 54.666,78 TL brüte dönüşür
- 50.000 TL ücret dışı ödemenin 30.000 TL’si açık SGK kapasitesine tahsis edilir; 20.000 TL ayrı kalır

Port çakışırsa:

```bash
BORDRO_DEMO_PORT=18081 ./demo/run.sh
```

## Dış config demosu

Çalışan bir API’ye config’i kalıcı yüklemeden doğrulatıp aynı config’le hesap yapmak için:

```bash
BORDRO_BASE_URL=https://bordro-agent.onrender.com \
BORDRO_API_KEY='secret-manager-degeri-en-az-32-karakter' \
./demo/run-custom-config.sh
```

Varsayılan config `config/tr-2026.12.json`, hesap girdisi `demo/request-standard.json` olur. Farklı dosyalar ilk iki argümanla verilebilir:

```bash
./demo/run-custom-config.sh config/firma-abc-2026-v1.json demo/firma-abc-request.json
```

Script yalnız geçici bir envelope dosyası oluşturur ve çıkışta siler. Servis config’i veya bordro girdisini saklamaz.
