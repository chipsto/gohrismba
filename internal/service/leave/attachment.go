package leave

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"

	"mbahris-api/pkg/apperror"
)

// attachmentSubdir adalah subdirektori lampiran pada disk `public`
// (Laravel: Storage::disk('public')->store('leave-attachments')).
const attachmentSubdir = "leave-attachments"

// attachmentFilenameLength meniru panjang nama acak Laravel (40 karakter).
const attachmentFilenameLength = 40

// validateAttachment memvalidasi ekstensi & ukuran lampiran (meniru rule `mimes:`
// dan `max:` pada StoreLeaveRequestRequest Laravel).
func (s *leaveService) validateAttachment(file *multipart.FileHeader) error {
	extension := strings.ToLower(strings.TrimPrefix(filepath.Ext(file.Filename), "."))

	if !s.cfg.AllowsExtension(extension) {
		return validationError("attachment", fmt.Sprintf(
			"lampiran harus berupa file bertipe: %s.", strings.Join(s.cfg.LeaveAllowedMimes, ", ")))
	}

	maxBytes := int64(s.cfg.LeaveMaxAttachmentKB) * 1024
	if maxBytes > 0 && file.Size > maxBytes {
		return validationError("attachment", fmt.Sprintf(
			"lampiran maksimal %d KB.", s.cfg.LeaveMaxAttachmentKB))
	}

	return nil
}

// storeAttachment menulis lampiran ke disk public dan mengembalikan path relatif
// (mis. "leave-attachments/ab12....pdf"). Mengembalikan string kosong bila tidak
// ada lampiran yang diunggah.
func (s *leaveService) storeAttachment(file *multipart.FileHeader) (string, error) {
	if file == nil {
		return "", nil
	}

	directory := s.attachmentDirectory()
	if err := os.MkdirAll(directory, 0o755); err != nil {
		return "", apperror.Internal(err)
	}

	filename, err := randomHex(attachmentFilenameLength)
	if err != nil {
		return "", apperror.Internal(err)
	}
	filename += strings.ToLower(filepath.Ext(file.Filename))

	source, err := file.Open()
	if err != nil {
		return "", apperror.Internal(err)
	}
	defer source.Close()

	destination := filepath.Join(directory, filename)
	target, err := os.Create(destination)
	if err != nil {
		return "", apperror.Internal(err)
	}

	if _, err := io.Copy(target, source); err != nil {
		target.Close()
		_ = os.Remove(destination)
		return "", apperror.Internal(err)
	}
	if err := target.Close(); err != nil {
		return "", apperror.Internal(err)
	}

	return attachmentSubdir + "/" + filename, nil
}

// removeAttachment menghapus lampiran (dipakai bila transaksi gagal agar tidak
// ada file yatim).
func (s *leaveService) removeAttachment(relativePath string) {
	if relativePath == "" {
		return
	}
	_ = os.Remove(filepath.Join(s.attachmentDirectory(), filepath.Base(relativePath)))
}

// attachmentDirectory mengembalikan direktori fisik penyimpanan lampiran.
func (s *leaveService) attachmentDirectory() string {
	return filepath.Join(s.cfg.LeaveAttachmentPath, attachmentSubdir)
}

// randomHex menghasilkan string heksadesimal acak sepanjang n karakter.
func randomHex(n int) (string, error) {
	if n < 1 {
		n = attachmentFilenameLength
	}
	buffer := make([]byte, (n+1)/2)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}
	return hex.EncodeToString(buffer)[:n], nil
}

// stringPtr mengembalikan pointer string, atau nil bila nilainya kosong.
func stringPtr(value string) *string {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return &value
}

// uint64Ptr mengembalikan pointer uint64, atau nil bila bernilai nol.
func uint64Ptr(value uint64) *uint64 {
	if value == 0 {
		return nil
	}
	return &value
}
