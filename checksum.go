package ksef

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"strings"
)

var nipWeights = [9]int{6, 5, 7, 2, 3, 4, 5, 6, 7}

// CleanDigits strips spaces, hyphens, and optional country prefix ("PL") to extract digits.
func CleanDigits(raw string) string {
	s := strings.TrimSpace(strings.ToUpper(raw))
	s = strings.TrimPrefix(s, "PL")
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

// ValidateNIP checks whether raw is a valid 10-digit Polish NIP using the mod-11 checksum.
func ValidateNIP(raw string) bool {
	digits := CleanDigits(raw)
	if len(digits) != 10 {
		return false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += int(digits[i]-'0') * nipWeights[i]
	}
	check := sum % 11
	if check == 10 {
		return false
	}
	return check == int(digits[9]-'0')
}

// ValidateNRB checks whether raw is a valid 26-digit Polish NRB / PL IBAN using ISO 7064 mod-97.
func ValidateNRB(raw string) bool {
	digits := CleanDigits(raw)
	if len(digits) != 26 {
		return false
	}
	// Move checksum digits to the end with "PL" numeric expansion ("2521").
	rearranged := digits[2:] + "2521" + digits[:2]
	rem := 0
	for i := 0; i < len(rearranged); i++ {
		rem = (rem*10 + int(rearranged[i]-'0')) % 97
	}
	return rem == 1
}

// ComputeVerificationURL computes the SHA-256 Base64URL digest of rawXML and constructs
// the official Polish Ministry of Finance KSeF 2.0 QR/invoice verification URL:
// https://qr.ksef.mf.gov.pl/invoice/{NIP}/{DD-MM-YYYY}/{base64url-sha256}
func ComputeVerificationURL(rawXML []byte, sellerNIP, issueDateYYYYMMDD string) (hashB64URL string, verifyURL string, err error) {
	nip := CleanDigits(sellerNIP)
	if len(nip) != 10 {
		return "", "", fmt.Errorf("invalid seller NIP length: %d", len(nip))
	}
	parts := strings.Split(strings.TrimSpace(issueDateYYYYMMDD), "-")
	if len(parts) != 3 || len(parts[0]) != 4 || len(parts[1]) != 2 || len(parts[2]) != 2 {
		return "", "", fmt.Errorf("invalid issue date format (expected YYYY-MM-DD): %q", issueDateYYYYMMDD)
	}
	sum := sha256.Sum256(rawXML)
	hashB64URL = base64.RawURLEncoding.EncodeToString(sum[:])
	ddmmyyyy := parts[2] + "-" + parts[1] + "-" + parts[0]
	verifyURL = fmt.Sprintf("https://qr.ksef.mf.gov.pl/invoice/%s/%s/%s", nip, ddmmyyyy, hashB64URL)
	return hashB64URL, verifyURL, nil
}
