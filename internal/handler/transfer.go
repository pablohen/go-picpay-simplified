package handler

import (
	"errors"
	"math"
	"net/http"

	"go-picpay-simplified/internal/service"

	"github.com/gin-gonic/gin"
)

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
// @Description  Debits the payer wallet and credits the payee. Common users may send; merchants may only receive.
// @Tags         transfer
// @Accept       json
// @Produce      json
// @Param        body  body      TransferRequest  true  "Transfer payload"
// @Success      201   {object}  TransferResponse "Created"
// @Failure      400   {object}  APIError         "Bad request"
// @Failure      403   {object}  APIError         "Not authorized by external service"
// @Failure      404   {object}  APIError         "User not found"
// @Failure      409   {object}  APIError         "Insufficient funds"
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

	res, err := h.svc.Transfer(c.Request.Context(), req.Payer, req.Payee, amountCents)
	if err != nil {
		writeTransferError(c, err)
		return
	}

	c.JSON(http.StatusCreated, TransferResponse{ID: res.TransferID})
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
	case errors.Is(err, service.ErrNotAuthorized):
		c.JSON(http.StatusForbidden, APIError{Error: err.Error()})
	case errors.Is(err, service.ErrAuthorizeUnavailable):
		c.JSON(http.StatusBadGateway, APIError{Error: err.Error()})
	default:
		c.JSON(http.StatusInternalServerError, APIError{Error: "internal server error"})
	}
}
