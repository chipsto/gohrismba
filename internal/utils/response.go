// Package utils menampung helper lintas-modul. Saat ini berisi envelope JSON
// standar yang WAJIB dipakai seluruh handler (lihat API_BLUEPRINT_GO.md §3).
//
// Konvensi: handler tidak pernah menulis raw JSON; selalu lewat helper di sini
// agar konsumen Android (Retrofit/Ktor) memakai satu model data class.
package utils

import (
	"github.com/gin-gonic/gin"

	"mbahris-api/pkg/apperror"
)

// Status value pada envelope.
const (
	StatusSuccess = "success"
	StatusError   = "error"
)

// Pesan default.
const (
	MessageOK                  = "OK"
	MessageCreated             = "Data berhasil dibuat."
	MessageUpdated             = "Data berhasil diperbarui."
	MessageDeleted             = "Data berhasil dihapus."
	MessageValidationFailed    = "Data yang diberikan tidak valid."
	MessageNotFound            = "Data tidak ditemukan."
	MessageUnauthenticated     = "Sesi Anda tidak valid atau telah berakhir."
	MessageForbidden           = "Anda tidak memiliki akses untuk aksi ini."
	MessageInternalServerError = "Terjadi kesalahan pada server."
)

// Kode error domain (meniru App\Exceptions\Leave\* dan gate RBAC Laravel).
// Nilai aslinya dimiliki pkg/apperror agar satu sumber kebenaran.
const (
	CodeValidationError           = apperror.CodeValidationError
	CodeInsufficientLeaveBalance  = apperror.CodeInsufficientLeaveBalance
	CodeLeavePeriodInvalid        = apperror.CodeLeavePeriodInvalid
	CodeLeaveAlreadyDecided       = apperror.CodeLeaveAlreadyDecided
	CodeUnauthorizedLeaveApproval = apperror.CodeUnauthorizedLeaveApproval
	CodeApprovalChainUnavailable  = apperror.CodeApprovalChainUnavailable
	CodeUnauthenticated           = apperror.CodeUnauthenticated
	CodeForbidden                 = apperror.CodeForbidden
	CodeNotFound                  = apperror.CodeNotFound
	CodeConflict                  = apperror.CodeConflict
	CodeTooManyRequests           = apperror.CodeTooManyRequests
	CodeServiceUnavailable        = apperror.CodeServiceUnavailable
	CodeInternalServerError       = apperror.CodeInternalServerError
	CodeAccountInactive           = apperror.CodeAccountInactive
	CodeMethodNotAllowed          = apperror.CodeMethodNotAllowed
	CodeBadRequest                = apperror.CodeBadRequest
)

// SuccessResponse adalah envelope sukses (§3.1) dan sukses ber-meta (§3.2).
// Field Meta hanya muncul pada endpoint list.
type SuccessResponse struct {
	Status  string      `json:"status"`
	Message string      `json:"message"`
	Data    interface{} `json:"data"`
	Meta    *Meta       `json:"meta,omitempty"`
}

// ErrorResponse adalah envelope error (§3.3 & §3.4).
// Errors bernilai null untuk error umum, dan berisi map untuk error validasi.
type ErrorResponse struct {
	Status    string              `json:"status"`
	Message   string              `json:"message"`
	Data      interface{}         `json:"data,omitempty"`
	Errors    map[string][]string `json:"errors"`
	ErrorCode string              `json:"error_code,omitempty"`
}

// Meta adalah metadata pagination (§3.2).
type Meta struct {
	Page     int   `json:"page"`
	PerPage  int   `json:"per_page"`
	Total    int64 `json:"total"`
	LastPage int   `json:"last_page"`
}

// NewMeta menghitung LastPage dari total & per_page.
func NewMeta(page, perPage int, total int64) *Meta {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = 10
	}
	lastPage := int((total + int64(perPage) - 1) / int64(perPage))
	if lastPage < 1 {
		lastPage = 1
	}
	return &Meta{
		Page:     page,
		PerPage:  perPage,
		Total:    total,
		LastPage: lastPage,
	}
}

// OK mengirim envelope sukses 200 dengan data.
func OK(c *gin.Context, message string, data interface{}) {
	if message == "" {
		message = MessageOK
	}
	c.JSON(200, SuccessResponse{
		Status:  StatusSuccess,
		Message: message,
		Data:    data,
	})
}

// Created mengirim envelope sukses 201 dengan data.
func Created(c *gin.Context, message string, data interface{}) {
	if message == "" {
		message = MessageCreated
	}
	c.JSON(201, SuccessResponse{
		Status:  StatusSuccess,
		Message: message,
		Data:    data,
	})
}

// OKList mengirim envelope sukses 200 beserta meta pagination (§3.2).
func OKList(c *gin.Context, message string, data interface{}, meta *Meta) {
	if message == "" {
		message = MessageOK
	}
	c.JSON(200, SuccessResponse{
		Status:  StatusSuccess,
		Message: message,
		Data:    data,
		Meta:    meta,
	})
}

// Accepted mengirim envelope sukses 202 dengan data.
func Accepted(c *gin.Context, message string, data interface{}) {
	if message == "" {
		message = MessageOK
	}
	c.JSON(202, SuccessResponse{
		Status:  StatusSuccess,
		Message: message,
		Data:    data,
	})
}

// Error mengirim envelope error dengan status HTTP & kode domain (§3.4).
// Nilai Errors selalu null agar field konsisten dengan kontrak.
func Error(c *gin.Context, httpStatus int, message, code string) {
	if message == "" {
		message = MessageInternalServerError
	}
	c.AbortWithStatusJSON(httpStatus, ErrorResponse{
		Status:    StatusError,
		Message:   message,
		Errors:    nil,
		ErrorCode: code,
	})
}

// ErrorWithData sama seperti Error tetapi menyertakan payload data (mis. health check).
func ErrorWithData(c *gin.Context, httpStatus int, message, code string, data interface{}) {
	if message == "" {
		message = MessageInternalServerError
	}
	c.AbortWithStatusJSON(httpStatus, ErrorResponse{
		Status:    StatusError,
		Message:   message,
		Data:      data,
		Errors:    nil,
		ErrorCode: code,
	})
}

// ValidationError mengirim envelope error validasi 422 (§3.3).
func ValidationError(c *gin.Context, message string, errors map[string][]string) {
	if message == "" {
		message = MessageValidationFailed
	}
	if errors == nil {
		errors = map[string][]string{}
	}
	c.AbortWithStatusJSON(422, ErrorResponse{
		Status:    StatusError,
		Message:   message,
		Errors:    errors,
		ErrorCode: CodeValidationError,
	})
}

// BadRequest mengirim error 400.
func BadRequest(c *gin.Context, message, code string) {
	if code == "" {
		code = CodeBadRequest
	}
	Error(c, 400, message, code)
}

// Unauthorized mengirim error 401.
func Unauthorized(c *gin.Context, message, code string) {
	if message == "" {
		message = MessageUnauthenticated
	}
	if code == "" {
		code = CodeUnauthenticated
	}
	Error(c, 401, message, code)
}

// Forbidden mengirim error 403.
func Forbidden(c *gin.Context, message, code string) {
	if message == "" {
		message = MessageForbidden
	}
	if code == "" {
		code = CodeForbidden
	}
	Error(c, 403, message, code)
}

// NotFound mengirim error 404.
func NotFound(c *gin.Context, message, code string) {
	if message == "" {
		message = MessageNotFound
	}
	if code == "" {
		code = CodeNotFound
	}
	Error(c, 404, message, code)
}

// Conflict mengirim error 409.
func Conflict(c *gin.Context, message, code string) {
	if code == "" {
		code = CodeConflict
	}
	Error(c, 409, message, code)
}

// UnprocessableEntity mengirim error 422 dengan kode domain kustom.
func UnprocessableEntity(c *gin.Context, message, code string) {
	Error(c, 422, message, code)
}

// TooManyRequests mengirim error 429.
func TooManyRequests(c *gin.Context, message, code string) {
	if code == "" {
		code = CodeTooManyRequests
	}
	Error(c, 429, message, code)
}

// ServiceUnavailable mengirim error 503.
func ServiceUnavailable(c *gin.Context, message, code string) {
	if code == "" {
		code = CodeServiceUnavailable
	}
	Error(c, 503, message, code)
}

// InternalServerError mengirim error 500.
func InternalServerError(c *gin.Context, message, code string) {
	if message == "" {
		message = MessageInternalServerError
	}
	if code == "" {
		code = CodeInternalServerError
	}
	Error(c, 500, message, code)
}
