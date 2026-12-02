package handler

import (
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"mbahris-api/internal/dto"
	"mbahris-api/internal/middleware"
	"mbahris-api/internal/models"
	"mbahris-api/internal/service/leave"
	"mbahris-api/internal/utils"
)

// LeaveHandler menangani seluruh endpoint modul cuti (API_BLUEPRINT_GO.md §5.8).
type LeaveHandler struct {
	leaves leave.LeaveService
}

// NewLeaveHandler membuat LeaveHandler.
func NewLeaveHandler(leaves leave.LeaveService) *LeaveHandler {
	return &LeaveHandler{leaves: leaves}
}

// Types menangani GET /api/v1/leaves/types.
func (h *LeaveHandler) Types(c *gin.Context) {
	items, err := h.leaves.Types(c.Request.Context())
	if err != nil {
		respondError(c, err)
		return
	}
	utils.OK(c, utils.MessageOK, items)
}

// Balance menangani GET /api/v1/leaves/balance?year=YYYY.
func (h *LeaveHandler) Balance(c *gin.Context) {
	if _, ok := currentUserID(c); !ok {
		return
	}

	var query dto.BalanceQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}

	userID, _ := currentUserID(c)
	response, err := h.leaves.Balance(c.Request.Context(), userID, query.Year)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, utils.MessageOK, response)
}

// Colleagues menangani GET /api/v1/leaves/colleagues.
func (h *LeaveHandler) Colleagues(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	items, err := h.leaves.Colleagues(c.Request.Context(), userID)
	if err != nil {
		respondError(c, err)
		return
	}
	utils.OK(c, utils.MessageOK, items)
}

// Index menangani GET /api/v1/leaves (riwayat pengajuan milik sendiri).
func (h *LeaveHandler) Index(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var query dto.MyLeavesQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}

	items, total, err := h.leaves.Mine(c.Request.Context(), userID, query)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OKList(c, utils.MessageOK, items, utils.NewMeta(query.Page, query.PerPage, total))
}

// Show menangani GET /api/v1/leaves/{id}.
func (h *LeaveHandler) Show(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}

	response, err := h.leaves.Detail(c.Request.Context(), userID, id)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, utils.MessageOK, response)
}

// Approvals menangani GET /api/v1/leaves/approvals (atasan).
func (h *LeaveHandler) Approvals(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var query dto.ApprovalsQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}

	items, total, err := h.leaves.Approvals(c.Request.Context(), userID, query)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OKList(c, utils.MessageOK, items, utils.NewMeta(query.Page, query.PerPage, total))
}

// All menangani GET /api/v1/leaves/all (Super Admin & Admin).
func (h *LeaveHandler) All(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var query dto.AllLeavesQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}

	items, total, err := h.leaves.All(c.Request.Context(), userID, query)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OKList(c, utils.MessageOK, items, utils.NewMeta(query.Page, query.PerPage, total))
}

// currentUserID mengambil user id terautentikasi dari context middleware.
func currentUserID(c *gin.Context) (uint64, bool) {
	userID, ok := middleware.GetUserID(c)
	if !ok {
		utils.Unauthorized(c, utils.MessageUnauthenticated, utils.CodeUnauthenticated)
		return 0, false
	}
	return userID, true
}

// parseIDParam mengubah parameter path `:id` menjadi uint64 (404 bila tidak valid).
func parseIDParam(c *gin.Context) (uint64, bool) {
	id, err := strconv.ParseUint(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id == 0 {
		utils.NotFound(c, utils.MessageNotFound, utils.CodeNotFound)
		return 0, false
	}
	return id, true
}

// submitAttachment mengambil lampiran multipart bernama `attachment` (opsional).
func submitAttachment(c *gin.Context) (*multipart.FileHeader, error) {
	file, err := c.FormFile("attachment")
	if err == nil {
		return file, nil
	}
	if errors.Is(err, http.ErrMissingFile) {
		return nil, nil
	}
	return nil, err
}

// leaveCreatedMessage menyusun pesan sukses pembuatan pengajuan.
func leaveCreatedMessage(response *dto.LeaveRequestResponse) string {
	approverName := "atasan langsung"
	if response != nil && response.CurrentApprover != nil && response.CurrentApprover.Name != "" {
		approverName = response.CurrentApprover.Name
	}
	return fmt.Sprintf("Pengajuan cuti berhasil dikirim dan menunggu persetujuan %s.", approverName)
}

// leaveDecidedMessage menyusun pesan sukses keputusan approval.
func leaveDecidedMessage(response *dto.LeaveRequestResponse) string {
	if response == nil {
		return utils.MessageOK
	}
	if response.Status.Value == models.LeaveRequestStatusPending {
		nextName := "atasan berikutnya"
		if response.CurrentApprover != nil && response.CurrentApprover.Name != "" {
			nextName = response.CurrentApprover.Name
		}
		return fmt.Sprintf("Pengajuan disetujui dan diteruskan ke %s.", nextName)
	}
	return fmt.Sprintf("Pengajuan cuti %s.", strings.ToLower(response.Status.Label))
}

// Store menangani POST /api/v1/leaves (multipart/form-data, lampiran opsional).
func (h *LeaveHandler) Store(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}

	var req dto.SubmitLeaveRequest
	if err := c.ShouldBind(&req); err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
		return
	}
	if errs := utils.Validate(req); errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	attachment, err := submitAttachment(c)
	if err != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, map[string][]string{
			"attachment": {"lampiran tidak dapat dibaca."},
		})
		return
	}

	response, err := h.leaves.Submit(c.Request.Context(), userID, req, attachment)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.Created(c, leaveCreatedMessage(response), response)
}

// Decide menangani PATCH /api/v1/leaves/{id}/decide (atasan pada tahap aktif).
func (h *LeaveHandler) Decide(c *gin.Context) {
	userID, ok := currentUserID(c)
	if !ok {
		return
	}
	id, ok := parseIDParam(c)
	if !ok {
		return
	}

	var payload struct {
		Status string `json:"status"`
		Action string `json:"action"`
		Notes  string `json:"notes"`
	}
	if c.Request.Body != nil && c.Request.ContentLength != 0 {
		if err := c.ShouldBindJSON(&payload); err != nil {
			utils.ValidationError(c, utils.MessageValidationFailed, bindErrorMap(err))
			return
		}
	}

	req, errs := dto.NewDecideLeaveRequest(payload.Status, payload.Action, payload.Notes)
	if errs != nil {
		utils.ValidationError(c, utils.MessageValidationFailed, errs)
		return
	}

	response, err := h.leaves.Decide(c.Request.Context(), userID, id, req.Status, req.Notes)
	if err != nil {
		respondError(c, err)
		return
	}

	utils.OK(c, leaveDecidedMessage(response), response)
}
