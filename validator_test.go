package ksef

import (
	"strings"
	"testing"
)

const sampleFA3Valid = `<?xml version="1.0" encoding="UTF-8"?>
<Faktura xmlns="http://crd.gov.pl/wzor/2025/06/25/13775/">
  <Naglowek>
    <KodFormularza kodSystemowy="FA (3)" wersjaSchemy="1-0E">FA</KodFormularza>
    <WariantFormularza>3</WariantFormularza>
    <DataWytworzeniaFa>2026-12-06T10:00:00Z</DataWytworzeniaFa>
  </Naglowek>
  <Podmiot1>
    <DaneIdentyfikacyjne>
      <NIP>5261040828</NIP>
      <Nazwa>Example Sp. z o.o.</Nazwa>
    </DaneIdentyfikacyjne>
  </Podmiot1>
  <Podmiot2>
    <DaneIdentyfikacyjne>
      <NIP>7791011327</NIP>
      <Nazwa>Klient B2B Sp. z o.o.</Nazwa>
    </DaneIdentyfikacyjne>
  </Podmiot2>
  <Fa>
    <KodWaluty>PLN</KodWaluty>
    <P_1>2026-12-06</P_1>
    <P_2>FV/2026/12/001</P_2>
    <P_13_1>10000.00</P_13_1>
    <P_14_1>2300.00</P_14_1>
    <P_15>12300.00</P_15>
    <RodzajFaktury>VAT</RodzajFaktury>
    <Platnosc>
      <RachunekBankowy>
        <NrRB>61109010140000071219812874</NrRB>
      </RachunekBankowy>
    </Platnosc>
  </Fa>
</Faktura>`

func TestValidateNIP(t *testing.T) {
	if !ValidateNIP("5261040828") {
		t.Fatal("expected valid NIP 5261040828")
	}
	if !ValidateNIP("PL 779-101-13-27") {
		t.Fatal("expected formatted NIP with PL prefix to be valid")
	}
	if ValidateNIP("5261040829") {
		t.Fatal("expected invalid NIP checksum to fail")
	}
	if ValidateNIP("12345") {
		t.Fatal("expected short NIP to fail")
	}
}

func TestValidateNRB(t *testing.T) {
	if !ValidateNRB("61 1090 1014 0000 0712 1981 2874") {
		t.Fatal("expected valid Polish NRB")
	}
	if !ValidateNRB("PL61109010140000071219812874") {
		t.Fatal("expected valid PL IBAN")
	}
	if ValidateNRB("62109010140000071219812874") {
		t.Fatal("expected invalid NRB checksum to fail")
	}
}

func TestValidateValidFA3(t *testing.T) {
	rep := Validate([]byte(sampleFA3Valid))
	if !rep.Valid {
		t.Fatalf("expected valid report, got checks: %+v", rep.Checks)
	}
	if rep.Schema != "FA (3)" {
		t.Fatalf("expected FA (3), got %q", rep.Schema)
	}
	if rep.GrossTotal != 12300.00 {
		t.Fatalf("expected 12300.00, got %.2f", rep.GrossTotal)
	}
	if !strings.HasPrefix(rep.MFVerifyURL, "https://qr.ksef.mf.gov.pl/invoice/5261040828/06-12-2026/") {
		t.Fatalf("unexpected MF verify URL: %s", rep.MFVerifyURL)
	}
}

func TestValidateDetectsTotalsMismatchAndBadNIP(t *testing.T) {
	bad := strings.Replace(sampleFA3Valid, "12300.00", "12350.00", 1)
	bad = strings.Replace(bad, "5261040828", "5261040829", 1)
	rep := Validate([]byte(bad))
	if rep.Valid {
		t.Fatal("expected invalid report on totals mismatch and bad NIP")
	}
	found := map[string]bool{}
	for _, c := range rep.Checks {
		if c.Severity == SeverityErr {
			found[c.Code] = true
		}
	}
	if !found["TOTALS_MATCH"] || !found["SELLER_NIP"] {
		t.Fatalf("expected TOTALS_MATCH and SELLER_NIP errors, got %+v", rep.Checks)
	}
}

func BenchmarkValidateFA3(b *testing.B) {
	payload := []byte(sampleFA3Valid)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rep := Validate(payload)
		if !rep.Valid {
			b.Fatal("unexpected invalid invoice")
		}
	}
}
