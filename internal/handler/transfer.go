package handler

import (
	"errors"
	"math"
	"net/http"
	"strings"

	"go-picpay-simplified/internal/service"

	"github.com/gin-gonic/gin"
)

const maxIdempotencyKeyLen = 255

type TransferRequest struct {
	Value float64 `json:"value" binding:"required,gt=0"`
	Payer int64   `json:"payer" binding:"required"`
	Payee int64   `json:"payee" binding:"required"`
}

type TransferResponse struct {
	ID int64 `json:"id"`
}

type APIError struct {
	Error string `json:"error"`
}

type Transfer struct {
	svc *service.TransferService
}

func NewTransfer(svc *service.TransferService) *Transfer {
	return &Transfer{svc: svc}
}

// PostTransfer godoc
// @Summary      Transfer money between users
// @Description  Debits the payer wallet and credits the payee. Common users may send; merchants may only receive. Send a unique Idempotency-Key per logical transfer (UUID recommended). Reusing the key with the same JSON body returns 200 and the original transfer id without moving money again; reusing the key with different payer, payee, or amount returns 409.
// @Tags         transfer
// @Accept       json
// @Produce      json
// @Param        Idempotency-Key  header    string  true  "Required; max 255 chars; same key + same body replays as 200"
// @Param        body             body      TransferRequest  true  "Transfer payload"
// @Success      200   {object}  TransferResponse "Replay (same idempotency key and body as a prior success)"
// @Success      201   {object}  TransferResponse "Created (first successful completion for this key and body)"
// @Failure      400   {object}  APIError         "Bad request (validation, missing idempotency key, or key too long)"
// @Failure      403   {object}  APIError         "Not authorized by external service"
// @Failure      404   {object}  APIError         "User not found"
// @Failure      409   {object}  APIError         "Insufficient funds or idempotency key conflict"
// @Failure      422   {object}  APIError         "Merchant cannot pay"
// @Failure      502   {object}  APIError         "Authorizer unavailable"
// @Failure      500   {object}  APIError         "Internal error"
// @Router       /transfer [post]
func (h *Transfer) PostTransfer(c *gin.Context) {
	var req TransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, APIError{Error: err.Error()})
		return
	}

	if req.Value > 9e15 {
		c.JSON(http.StatusBadRequest, APIError{Error: "value too large"})
		return
	}

	amountCents := int64(math.Round(req.Value * 100))
	if amountCents < 1 {
		c.JSON(http.StatusBadRequest, APIError{Error: "invalid amount"})
		return
	}

	idem := strings.TrimSpace(c.GetHeader("Idempotency-Key"))
	if idem == "" {
		c.JSON(http.StatusBadRequest, APIError{Error: "Idempotency-Key header is required"})
		return
	}
	if len(idem) > maxIdempotencyKeyLen {
		c.JSON(http.StatusBadRequest, APIError{Error: "idempotency key too long"})
		return
	}

	res, replay, err := h.svc.Transfer(c.Request.Context(), req.Payer, req.Payee, amountCents, idem)
	if err != nil {
		writeTransferError(c, err)
		return
	}

	status := http.StatusCreated
	if replay {
		status = http.StatusOK
	}
	c.JSON(status, TransferResponse{ID: res.TransferID})
}

func writeTransferError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, service.ErrInvalidAmount):
		c.JSON(http.StatusBadRequest, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrSelfTransfer):
		c.JSON(http.StatusBadRequest, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrUserNotFound):
		c.JSON(http.StatusNotFound, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrMerchantCannotPay):
		c.JSON(http.StatusUnprocessableEntity, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrInsufficientFunds):
		c.JSON(http.StatusConflict, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrIdempotencyConflict):
		c.JSON(http.StatusConflict, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrNotAuthorized):
		c.JSON(http.StatusForbidden, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrAuthorizeUnavailable):
		c.JSON(http.StatusBadGateway, APIError{Error: err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, APIError{Error: "internal server error"})
	}
}
