package apperror

import (
	"fmt"
	"net/http"
)

// Kode error domain (lihat API_BLUEPRINT_GO.md §3.5).
const (
	CodeValidationError           = "VALIDATION_ERROR"
	CodeInsufficientLeaveBalance  = "INSUFFICIENT_LEAVE_BALANCE"
	CodeLeavePeriodInvalid        = "LEAVE_PERIOD_INVALID"
	CodeLeaveAlreadyDecided       = "LEAVE_ALREADY_DECIDED"
	CodeUnauthorizedLeaveApproval = "UNAUTHORIZED_LEAVE_APPROVAL"
	CodeApprovalChainUnavailable  = "APPROVAL_CHAIN_UNAVAILABLE"
	CodeUnauthenticated           = "UNAUTHENTICATED"
	CodeForbidden                 = "FORBIDDEN"
	CodeNotFound                  = "NOT_FOUND"
	CodeConflict                  = "CONFLICT"
	CodeTooManyRequests           = "TOO_MANY_REQUESTS"
	CodeServiceUnavailable        = "SERVICE_UNAVAILABLE"
	CodeInternalServerError       = "INTERNAL_SERVER_ERROR"
	CodeAccountInactive           = "ACCOUNT_INACTIVE"
	CodeMethodNotAllowed          = "METHOD_NOT_ALLOWED"
	CodeBadRequest                = "BAD_REQUEST"
)

// Pesan default per jenis error.
const (
	MessageValidationFailed    = "Data yang diberikan tidak valid."
	MessageUnauthenticated     = "Sesi Anda tidak valid atau telah berakhir."
	MessageForbidden           = "Anda tidak memiliki akses untuk aksi ini."
	MessageNotFound            = "Data tidak ditemukan."
	MessageConflict            = "Permintaan bertentangan dengan data yang ada."
	MessageInternalServerError = "Terjadi kesalahan pada server."
)

// Error adalah error domain yang membawa kode, status HTTP, pesan ramah-user,
// serta (opsional) error validasi per-field. Lapisan service mengembalikan tipe
// ini; lapisan handler memetakannya ke envelope JSON standar.
type Error struct {
	Code        string
	Status      int
	Message     string
	FieldErrors map[string][]string
	cause       error
}

// Error mengimplementasikan interface error.
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap mendukung errors.Is / errors.As terhadap penyebab aslinya.
func (e *Error) Unwrap() error { return e.cause }

// New membuat error domain baru.
func New(status int, code, message string) *Error {
	return &Error{Code: code, Status: status, Message: message}
}

// WithFields melampirkan error validasi per-field.
func (e *Error) WithFields(fields map[string][]string) *Error {
	e.FieldErrors = fields
	return e
}

// WithCause melampirkan penyebab internal (tidak diekspos ke klien).
func (e *Error) WithCause(err error) *Error {
	e.cause = err
	return e
}

// WithCode mengganti kode domain (mis. FORBIDDEN -> ACCOUNT_INACTIVE).
func (e *Error) WithCode(code string) *Error {
	if code != "" {
		e.Code = code
	}
	return e
}

// Validation membuat error validasi (HTTP 422).
func Validation(fields map[string][]string) *Error {
	return New(http.StatusUnprocessableEntity, CodeValidationError, MessageValidationFailed).WithFields(fields)
}

// BadRequest membuat error 400.
func BadRequest(message string) *Error {
	if message == "" {
		message = "Permintaan tidak dapat diproses."
	}
	return New(http.StatusBadRequest, CodeBadRequest, message)
}

// Unauthenticated membuat error 401 (kredensial/token tidak valid).
func Unauthenticated(message string) *Error {
	if message == "" {
		message = MessageUnauthenticated
	}
	return New(http.StatusUnauthorized, CodeUnauthenticated, message)
}

// Forbidden membuat error 403.
func Forbidden(message string) *Error {
	if message == "" {
		message = MessageForbidden
	}
	return New(http.StatusForbidden, CodeForbidden, message)
}

// NotFound membuat error 404.
func NotFound(message string) *Error {
	if message == "" {
		message = MessageNotFound
	}
	return New(http.StatusNotFound, CodeNotFound, message)
}

// Conflict membuat error 409 dengan kode domain kustom.
func Conflict(code, message string) *Error {
	if code == "" {
		code = CodeConflict
	}
	return New(http.StatusConflict, code, message)
}

// Unprocessable membuat error 422 dengan kode domain kustom.
func Unprocessable(code, message string) *Error {
	if code == "" {
		code = CodeValidationError
	}
	return New(http.StatusUnprocessableEntity, code, message)
}

// Internal membuat error 500; penyebab asli disimpan untuk logging.
func Internal(cause error) *Error {
	err := New(http.StatusInternalServerError, CodeInternalServerError, MessageInternalServerError)
	if cause != nil {
		err = err.WithCause(cause)
	}
	return err
}
