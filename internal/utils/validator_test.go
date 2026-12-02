package utils

import "testing"

type sampleRequest struct {
	Email string `json:"email" validate:"required,email"`
	Name  string `json:"name" validate:"required,min=3"`
	Role  string `json:"role" validate:"required,oneof=admin staff"`
}

func TestValidateSuccess(t *testing.T) {
	errs := Validate(sampleRequest{Email: "user@example.com", Name: "Budi", Role: "admin"})
	if errs != nil {
		t.Fatalf("request valid seharusnya menghasilkan errs=nil, got %v", errs)
	}
}

func TestValidateRequiredFields(t *testing.T) {
	errs := Validate(sampleRequest{})

	if len(errs) != 3 {
		t.Fatalf("harus ada 3 field error, got %d (%v)", len(errs), errs)
	}
	// Key harus memakai nama dari tag `json`, bukan nama field Go.
	for _, key := range []string{"email", "name", "role"} {
		msgs, ok := errs[key]
		if !ok || len(msgs) == 0 {
			t.Fatalf("harus ada error untuk key %q, got %v", key, errs)
		}
	}
	if errs["email"][0] != "email wajib diisi." {
		t.Fatalf("pesan email = %q", errs["email"][0])
	}
}

func TestValidateFormatAndEnum(t *testing.T) {
	errs := Validate(sampleRequest{Email: "bukan-email", Name: "ab", Role: "manager"})

	if _, ok := errs["email"]; !ok {
		t.Fatal("email tidak valid harus menghasilkan error")
	}
	if errs["name"][0] != "name minimal 3 karakter." {
		t.Fatalf("pesan name = %q", errs["name"][0])
	}
	if _, ok := errs["role"]; !ok {
		t.Fatal("role di luar oneof harus menghasilkan error")
	}
}

func TestValidateVar(t *testing.T) {
	if errs := ValidateVar("admin", "required,oneof=admin staff", "role"); errs != nil {
		t.Fatalf("nilai valid harus nil, got %v", errs)
	}
	errs := ValidateVar("", "required", "role")
	if errs == nil || len(errs["role"]) == 0 {
		t.Fatalf("nilai kosong harus error, got %v", errs)
	}
}
