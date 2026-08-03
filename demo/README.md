# Bordro Agent canlı demo

Bu demo aynı 100.000 TL brüt ücret için standart bordro ile çalışanın ödediği 10.000 TL özel sağlık priminin gelir vergisi matrahından indirildiği bordroyu gerçek HTTP API üzerinden karşılaştırır.

Kök dizinden çalıştır:

```bash
./demo/run.sh
```

Script `.08` config’iyle servisi geçici bir portta başlatır, capabilities sözleşmesini okur, iki hesabı yapar ve sunumda kullanılabilecek karşılaştırma tablosunu terminale basar. Kalıcı veri veya demo sonucu yazmaz.

Beklenen ana sonuç:

- Gelir vergisi matrahı: 85.000 TL → 75.000 TL
- Gelir vergisi: 8.538,67 TL → 7.038,67 TL
- Net ücret: 75.953,03 TL → 77.453,03 TL
- SGK ve damga vergisi değişmez
- Yıllık ortak limit tüketimi 10.000 TL olur

Port çakışırsa:

```bash
BORDRO_DEMO_PORT=18081 ./demo/run.sh
```
