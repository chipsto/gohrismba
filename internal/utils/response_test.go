package utils

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func newTestRouter(handler gin.HandlerFunc) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/test", handler)
	return r
}

func doGet(t *testing.T, handler gin.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	newTestRouter(handler).ServeHTTP(w, req)
	return w
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]interface{} {
	t.Helper()
	var body map[string]interface{}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("gagal decode body: %v (%s)", err, w.Body.String())
	}
	return body
}

func TestOKEnvelope(t *testing.T) {
	w := doGet(t, func(c *gin.Context) { OK(c, "OK", gin.H{"id": 1}) })

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", w.Code)
	}
	body := decode(t, w)
	if body["status"] != StatusSuccess {
		t.Fatalf("status envelope = %v, want %q", body["status"], StatusSuccess)
	}
	if body["message"] != "OK" {
		t.Fatalf("message = %v, want OK", body["message"])
	}
	if _, ok := body["data"]; !ok {
		t.Fatal("envelope sukses harus punya field data")
	}
	if _, ok := body["meta"]; ok {
		t.Fatal("envelope sukses tanpa meta tidak boleh punya field meta")
	}
}

func TestOKListEnvelopeHasMeta(t *testing.T) {
	w := doGet(t, func(c *gin.Context) {
		OKList(c, "OK", []int{1, 2, 3}, NewMeta(2, 10, 25))
	})

	body := decode(t, w)
	meta, ok := body["meta"].(map[string]interface{})
	if !ok {
		t.Fatalf("meta harus ada sebagai object, got %T", body["meta"])
	}
	if meta["page"].(float64) != 2 || meta["per_page"].(float64) != 10 {
		t.Fatalf("meta page/per_page salah: %v", meta)
	}
	if meta["total"].(float64) != 25 || meta["last_page"].(float64) != 3 {
		t.Fatalf("meta total/last_page salah: %v", meta)
	}
}

func TestErrorEnvelope(t *testing.T) {
	w := doGet(t, func(c *gin.Context) {
		NotFound(c, MessageNotFound, CodeNotFound)
	})

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want 404", w.Code)
	}
	body := decode(t, w)
	if body["status"] != StatusError {
		t.Fatalf("status = %v, want %q", body["status"], StatusError)
	}
	if body["error_code"] != CodeNotFound {
		t.Fatalf("error_code = %v, want %q", body["error_code"], CodeNotFound)
	}
	if v, ok := body["errors"]; !ok || v != nil {
		t.Fatalf("errors harus ada dan bernilai null, got %v (present=%v)", v, ok)
	}
}

func TestValidationErrorEnvelope(t *testing.T) {
	w := doGet(t, func(c *gin.Context) {
		ValidationError(c, "", map[string][]string{"email": {"Alamat email wajib diisi."}})
	})

	if w.Code != 422 {
		t.Fatalf("status = %d, want 422", w.Code)
	}
	body := decode(t, w)
	if body["message"] != MessageValidationFailed {
		t.Fatalf("message = %v, want %q", body["message"], MessageValidationFailed)
	}
	if body["error_code"] != CodeValidationError {
		t.Fatalf("error_code = %v, want %q", body["error_code"], CodeValidationError)
	}
	errs, ok := body["errors"].(map[string]interface{})
	if !ok {
		t.Fatalf("errors harus object, got %T", body["errors"])
	}
	if _, ok := errs["email"]; !ok {
		t.Fatal("errors harus memuat key email")
	}
}

func TestNewMetaRounding(t *testing.T) {
	meta := NewMeta(0, 0, 0) // dipaksa ke default page=1, per_page=10
	if meta.Page != 1 || meta.PerPage != 10 || meta.LastPage != 1 {
		t.Fatalf("NewMeta default salah: %+v", meta)
	}
}
