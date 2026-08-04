# Gerçek bordro pilotu

Bu harness, üç ila beş anonim gerçek bordrodaki muhasebeci sonuçlarını yerel Bordro Agent hesabıyla kuruş bazında karşılaştırır. Hesap istekleri ve sonuçları diske yazılmaz; yalnız fark tablosu terminale basılır.

## Veri güvenliği

- Ad, TCKN, e-posta, telefon, adres, IBAN, belge/emir numarası veya serbest metin açıklama eklemeyin.
- `employee.opaque_id` ve `case_id` geri döndürülemez pilot kodları olmalıdır.
- Gerçek vakaları yalnız `pilot/cases.local/*.json` altında tutun. Bu dizindeki JSON dosyaları git tarafından dışlanır.
- Pilot mümkün olduğunca yerel çalıştırılmalıdır; gerçek bordro vakalarını internet üzerindeki demo servisine göndermeyin.

## Hazırlık

```bash
mkdir -p pilot/cases.local
cp pilot/example-case.json pilot/cases.local/pilot-01.local.json
```

Kopyadaki `calculation` alanını anonim bordro girdisiyle, `expected` alanını muhasebecinin bordro sonucu ile güncelleyin. Alan yolları iç içe sonuç alanlarını destekler. Kodlu satırlar doğrudan kodla seçilir:

```json
"expected": {
  "gross_total": "100000.00",
  "bases.sgk": "100000.00",
  "employee_deductions.employee_sgk": "14000.00",
  "bases.income_tax": "8538.67",
  "bases.stamp_tax": "508.30",
  "net_pay": "75953.03"
}
```

Varsayılan `max_difference_kurus` değeri `0` kabul edilir. Muhasebeci sisteminin belgelenmiş yuvarlama farkı varsa tolerans vaka bazında açıkça yazılmalı; açıklanamayan fark tolerans artırılarak kapatılmamalıdır.

## Çalıştırma

Gerçek yerel vakaların tamamı:

```bash
./pilot/run.sh
```

Yalnız örnek harness kontrolü:

```bash
./pilot/run.sh pilot/example-case.json
```

Komut sıfırdan farklı çıkarsa en az bir alan tolerans dışıdır veya vaka/API girdisi geçersizdir.

## Pilot kabul kriteri

1. En az üç, tercihen beş anonim vaka: asgari ücret, normal ücret, vergi dilimi geçişi; varsa yan hak/teşvikli vaka.
2. Her vakada brüt, SGK matrahı, çalışan SGK ve işsizlik, gelir vergisi matrahı/vergisi, damga vergisi, net ücret ve sonraki kümülatif matrah karşılaştırılır.
3. Açıklanamayan fark `0` kuruştur. Belgelenmiş dış sistem yuvarlamaları vaka notu ve açık toleransla kaydedilir.
4. Kullanılan config SHA ve muhasebeci/hukuk onayı pilot tutanağında ayrıca kaydedilir; kişisel veri repoya veya tutanağa konmaz.
5. Tüm vakalar geçmeden config üretim adayı olarak işaretlenmez.
