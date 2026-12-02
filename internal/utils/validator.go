package utils

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-playground/validator/v10"
)

// validate adalah instance validator tunggal yang dipakai ulang (aman untuk
// dipakai bersama antar-goroutine setelah registrasi selesai).
var validate = newValidator()

func newValidator() *validator.Validate {
	v := validator.New()

	// Gunakan nama field dari tag `json` (fallback `form` untuk request
	// multipart, lalu `uri`) agar key pada envelope error validasi selaras
	// dengan kontrak Android (API_BLUEPRINT_GO.md §3.3).
	v.RegisterTagNameFunc(func(fld reflect.StructField) string {
		for _, tag := range []string{"json", "form", "uri"} {
			name := strings.SplitN(fld.Tag.Get(tag), ",", 2)[0]
			if name != "" && name != "-" {
				return name
			}
		}
		return fld.Name
	})

	return v
}

// Validator mengembalikan instance validator untuk registrasi validasi kustom.
func Validator() *validator.Validate {
	return validate
}

// Validate memvalidasi struct dan mengembalikan map field -> pesan error (Bahasa
// Indonesia). Mengembalikan nil bila valid. Hasilnya siap dipakai langsung pada
// utils.ValidationError.
func Validate(s interface{}) map[string][]string {
	err := validate.Struct(s)
	if err == nil {
		return nil
	}

	var ve validator.ValidationErrors
	if !errors.As(err, &ve) {
		return map[string][]string{"_": {err.Error()}}
	}

	out := make(map[string][]string, len(ve))
	for _, fe := range ve {
		out[fe.Field()] = append(out[fe.Field()], validationMessage(fe))
	}
	return out
}

// ValidateVar memvalidasi satu nilai terhadap sebuah tag.
func ValidateVar(field interface{}, tag string, name ...string) map[string][]string {
	if err := validate.Var(field, tag); err != nil {
		key := "value"
		if len(name) > 0 && name[0] != "" {
			key = name[0]
		}
		return map[string][]string{key: {validationMessageFromError(err, key)}}
	}
	return nil
}

// validationMessage menyusun pesan Bahasa Indonesia dari FieldError.
func validationMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return fmt.Sprintf("%s wajib diisi.", fe.Field())
	case "email":
		return fmt.Sprintf("%s harus berupa alamat email yang valid.", fe.Field())
	case "min":
		return fmt.Sprintf("%s minimal %s karakter.", fe.Field(), fe.Param())
	case "max":
		return fmt.Sprintf("%s maksimal %s karakter.", fe.Field(), fe.Param())
	case "len":
		return fmt.Sprintf("%s harus %s karakter.", fe.Field(), fe.Param())
	case "gte":
		return fmt.Sprintf("%s minimal %s.", fe.Field(), fe.Param())
	case "lte":
		return fmt.Sprintf("%s maksimal %s.", fe.Field(), fe.Param())
	case "gt":
		return fmt.Sprintf("%s harus lebih dari %s.", fe.Field(), fe.Param())
	case "lt":
		return fmt.Sprintf("%s harus kurang dari %s.", fe.Field(), fe.Param())
	case "eqfield", "eqcsfield":
		return fmt.Sprintf("%s harus sama dengan %s.", fe.Field(), humanizeFieldName(fe.Param()))
	case "oneof":
		return fmt.Sprintf("%s harus salah satu dari: %s.", fe.Field(), fe.Param())
	case "boolean":
		return fmt.Sprintf("%s harus berupa boolean.", fe.Field())
	case "numeric", "number":
		return fmt.Sprintf("%s harus berupa angka.", fe.Field())
	case "url":
		return fmt.Sprintf("%s harus berupa URL yang valid.", fe.Field())
	case "datetime":
		return fmt.Sprintf("%s harus berformat %s.", fe.Field(), fe.Param())
	case "required_if", "required_with", "required_without":
		return fmt.Sprintf("%s wajib diisi.", fe.Field())
	default:
		return fmt.Sprintf("%s tidak valid.", fe.Field())
	}
}

// humanizeFieldName mengubah nama field Go (CamelCase) menjadi frasa huruf kecil
// yang enak dibaca, mis. "PasswordConfirmation" -> "password confirmation".
func humanizeFieldName(name string) string {
	var out []rune
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			out = append(out, ' ')
		}
		out = append(out, r)
	}
	return strings.ToLower(string(out))
}

// validationMessageFromError menyusun pesan dari error tag tunggal (ValidateVar).
func validationMessageFromError(err error, field string) string {
	if ve, ok := err.(validator.ValidationErrors); ok && len(ve) > 0 {
		return validationMessage(ve[0])
	}
	if ve, ok := err.(*validator.InvalidValidationError); ok {
		return ve.Error()
	}
	return fmt.Sprintf("%s tidak valid.", field)
}
