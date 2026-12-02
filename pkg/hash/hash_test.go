package hash

import "testing"

func TestHashAndCompare(t *testing.T) {
	hashed, err := Hash("rahasia123")
	if err != nil {
		t.Fatalf("Hash() error: %v", err)
	}
	if hashed == "rahasia123" {
		t.Fatal("hash tidak boleh sama dengan plain-text")
	}
	if !Compare(hashed, "rahasia123") {
		t.Fatal("Compare() harus true untuk password yang benar")
	}
	if Compare(hashed, "salah") {
		t.Fatal("Compare() harus false untuk password yang salah")
	}
}

// Memastikan hash bcrypt buatan PHP/Laravel (prefix `$2y$`) tetap terverifikasi.
func TestCompareLaravelBcryptHash(t *testing.T) {
	// bcrypt("password", cost=10) yang dihasilkan password_hash() PHP.
	const laravelHash = "$2y$10$92IXUNpkjO0rOQ5byMi.Ye4oKoEa3Ro9llC/.og/at2.uheWG/igi"

	if !Compare(laravelHash, "password") {
		t.Fatal("hash $2y$ dari Laravel harus terverifikasi oleh Compare()")
	}
	if Compare(laravelHash, "bukan-password") {
		t.Fatal("password salah seharusnya tidak cocok")
	}
}

func TestNeedsRehash(t *testing.T) {
	hashed, err := HashWithCost("abcd", 6)
	if err != nil {
		t.Fatalf("HashWithCost() error: %v", err)
	}
	if !NeedsRehash(hashed, DefaultCost) {
		t.Fatal("hash dengan cost 6 seharusnya butuh rehash untuk cost default")
	}
	if NeedsRehash(hashed, 6) {
		t.Fatal("hash dengan cost sesuai seharusnya tidak butuh rehash")
	}
}
