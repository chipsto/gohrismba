// Package hash menampung helper bcrypt untuk hash & verifikasi password.
//
// Kompatibel dengan hash Laravel: PHP memakai `password_hash()` yang menghasilkan
// prefix `$2y$`, dan bcrypt.CompareHashAndPassword milik Go menerima varian
// `$2a$`, `$2b$`, maupun `$2y$`.
package hash

import "golang.org/x/crypto/bcrypt"

// DefaultCost adalah cost bcrypt default (10), sama dengan default Laravel.
const DefaultCost = bcrypt.DefaultCost

// Hash menghasilkan hash bcrypt dari password plain-text.
func Hash(plain string) (string, error) {
	return HashWithCost(plain, DefaultCost)
}

// HashWithCost menghasilkan hash bcrypt dengan cost tertentu.
func HashWithCost(plain string, cost int) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(plain), cost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

// Compare mengembalikan true bila password cocok dengan hash.
// Cocok untuk hash Laravel (`$2y$`).
func Compare(hash, plain string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

// Verify mengembalikan error (bila ada) saat memverifikasi password.
func Verify(hash, plain string) error {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain))
}

// NeedsRehash menandakan hash perlu di-hash ulang karena cost-nya berbeda.
func NeedsRehash(hash string, cost int) bool {
	got, err := bcrypt.Cost([]byte(hash))
	if err != nil {
		return true
	}
	return got != cost
}
