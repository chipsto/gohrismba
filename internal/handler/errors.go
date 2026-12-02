package handler

import (
	"encoding/json"
	"errors"
	"io"
	"strings"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/utils"
	"mbahris-api/pkg/apperror"
)

// respondError memetakan error dari lapisan service ke envelope JSON standar.
//
//   - *apperror.Error dengan FieldErrors -> 422 + `errors` per-field
//   - *apperror.Error lainnya           -> status & kode domain sesuai error
//   - error tak dikenal                 -> 500 INTERNAL_SERVER_ERROR
func respondError(c *gin.Context, err error) {
	var appErr *apperror.Error
	if errors.As(err, &appErr) {
		if len(appErr.FieldErrors) > 0 {
			utils.ValidationError(c, appErr.Message, appErr.FieldErrors)
			return
		}
		utils.Error(c, appErr.Status, appErr.Message, appErr.Code)
		return
	}

	utils.InternalServerError(c, utils.MessageInternalServerError, utils.CodeInternalServerError)
}

// bindErrorMap mengubah error binding JSON menjadi pesan terstruktur per-field
// (mis. `{"body": ["Format JSON tidak valid."]}` atau `{"is_active": [...]}`).
func bindErrorMap(err error) map[string][]string {
	var typeErr *json.UnmarshalTypeError
	if errors.As(err, &typeErr) {
		field := strings.ToLower(strings.TrimSpace(typeErr.Field))
		if field == "" {
			field = "body"
		}
		return map[string][]string{field: {"Nilai field tidak sesuai tipe data yang diharapkan."}}
	}

	var syntaxErr *json.SyntaxError
	if errors.As(err, &syntaxErr) {
		return map[string][]string{"body": {"Format JSON tidak valid."}}
	}

	if errors.Is(err, io.EOF) {
		return map[string][]string{"body": {"Body request tidak boleh kosong."}}
	}

	return map[string][]string{"body": {"Body request tidak valid."}}
}
