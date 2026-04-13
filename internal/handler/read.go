package handler

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"go-picpay-simplified/internal/service"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgtype"
)

const msgInternalError = "internal server error"

type WalletResponse struct {
	UserID       int64  `json:"user_id"`
	BalanceCents int64  `json:"balance_cents"`
	UserType     string `json:"user_type"`
}

type TransferItem struct {
	ID          int64  `json:"id"`
	PayerID     int64  `json:"payer_id"`
	PayeeID     int64  `json:"payee_id"`
	AmountCents int64  `json:"amount_cents"`
	CreatedAt   string `json:"created_at"`
}

type TransferListResponse struct {
	Items  []TransferItem `json:"items"`
	Limit  int            `json:"limit"`
	Offset int            `json:"offset"`
}

type Read struct {
	svc *service.ReadService
}

func NewRead(svc *service.ReadService) *Read {
	return &Read{svc: svc}
}

// GetWallet godoc
// @Summary      Get wallet balance for a user
// @Description  Returns balance_cents and user_type for the user's wallet.
// @Tags         read
// @Produce      json
// @Param        userId  path      int64  true  "User id"
// @Success      200     {object}  WalletResponse
// @Failure      404     {object}  APIError
// @Failure      500     {object}  APIError
// @Router       /users/{userId}/wallet [get]
func (h *Read) GetWallet(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || userID < 1 {
		c.JSON(http.StatusBadRequest, APIError{Error: "invalid user id"})
		return
	}
	row, err := h.svc.GetWallet(c.Request.Context(), userID)
	if err != nil {
		if errors.Is(err, service.ErrWalletNotFound) {
			c.JSON(http.StatusNotFound, APIError{Error: err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, APIError{Error: msgInternalError})
		return
	}
	c.JSON(http.StatusOK, WalletResponse{
		UserID:       row.UserID,
		BalanceCents: row.BalanceCents,
		UserType:     row.UserType,
	})
}

// ListTransfers godoc
// @Summary      List transfers for a user
// @Description  Returns transfers where the user is payer or payee, newest first. limit defaults to 20, max 100.
// @Tags         read
// @Produce      json
// @Param        userId  path      int64  true   "User id"
// @Param        limit   query     int    false  "Page size (default 20, max 100)"
// @Param        offset  query     int    false  "Offset"
// @Success      200     {object}  TransferListResponse
// @Failure      400     {object}  APIError
// @Failure      500     {object}  APIError
// @Router       /users/{userId}/transfers [get]
func (h *Read) ListTransfers(c *gin.Context) {
	userID, err := strconv.ParseInt(c.Param("userId"), 10, 64)
	if err != nil || userID < 1 {
		c.JSON(http.StatusBadRequest, APIError{Error: "invalid user id"})
		return
	}
	limit := parseQueryInt(c, "limit", service.DefaultTransferListLimit)
	offset := parseQueryInt(c, "offset", 0)
	if limit < 1 {
		limit = service.DefaultTransferListLimit
	}
	if limit > service.MaxTransferListLimit {
		limit = service.MaxTransferListLimit
	}
	if offset < 0 {
		offset = 0
	}
	items, err := h.svc.ListTransfersForUser(c.Request.Context(), userID, limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, APIError{Error: msgInternalError})
		return
	}
	out := make([]TransferItem, 0, len(items))
	for _, t := range items {
		out = append(out, TransferItem{
			ID:          t.ID,
			PayerID:     t.PayerID,
			PayeeID:     t.PayeeID,
			AmountCents: t.AmountCents,
			CreatedAt:   formatTimestamptz(t.CreatedAt),
		})
	}
	c.JSON(http.StatusOK, TransferListResponse{Items: out, Limit: limit, Offset: offset})
}

// GetTransfer godoc
// @Summary      Get a transfer by id
// @Description  Returns transfer metadata including amount and participants.
// @Tags         read
// @Produce      json
// @Param        id   path      int64  true  "Transfer id"
// @Success      200  {object}  TransferItem
// @Failure      400  {object}  APIError
// @Failure      404  {object}  APIError
// @Failure      500  {object}  APIError
// @Router       /transfers/{id} [get]
func (h *Read) GetTransfer(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		c.JSON(http.StatusBadRequest, APIError{Error: "invalid transfer id"})
		return
	}
	t, err := h.svc.GetTransfer(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrTransferNotFound) {
			c.JSON(http.StatusNotFound, APIError{Error: err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, APIError{Error: msgInternalError})
		return
	}
	c.JSON(http.StatusOK, TransferItem{
		ID:          t.ID,
		PayerID:     t.PayerID,
		PayeeID:     t.PayeeID,
		AmountCents: t.AmountCents,
		CreatedAt:   formatTimestamptz(t.CreatedAt),
	})
}

func parseQueryInt(c *gin.Context, key string, defaultVal int) int {
	s := c.Query(key)
	if s == "" {
		return defaultVal
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return defaultVal
	}
	return n
}

func formatTimestamptz(t pgtype.Timestamptz) string {
	if !t.Valid {
		return ""
	}
	return t.Time.UTC().Format(time.RFC3339Nano)
}
