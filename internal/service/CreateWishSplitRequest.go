package service

import (
	"backend/internal/middlewares"
	"backend/internal/store"
	"backend/internal/subcodeErrors"
	"backend/internal/subcodeErrors/codes"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

// CreateWishSplitRequest godoc
// @Summary creates a wishlist item split requests
// @Tags Friend's Wish
// @Router /api/user/friend/wishlist/wish/split-request [post]
// @Security ApiKeyAuth
// @Accept json
// @Produce json
// @Param wish_id query int true "wish id"
// @Failure 400 {object} subcodeErrors.Response
// @Failure 401 {object} subcodeErrors.Response
// @Failure 404 {object} subcodeErrors.Response
// @Failure 409 {object} subcodeErrors.Response
// @Failure 500 {object} subcodeErrors.Response
// @Success 204
func (s *Service) CreateWishSplitRequest(c *gin.Context) {
	authData, authorized := middlewares.GetInitDataFromContext(c)
	if !authorized {
		subcodeErrors.SendResponse(c, http.StatusInternalServerError, codes.InternalErrCode, noInitDataErr)
		return
	}

	// Get wishlist ID from URL parameter
	wishIDStr := c.Query("wish_id")
	wishID, err := strconv.ParseInt(wishIDStr, 10, 64)
	if err != nil {
		subcodeErrors.SendResponse(c, http.StatusBadRequest, codes.UnauthorizedErrCode, fmt.Errorf("invalid wish_id: %w", err))
		return
	}

	changed, err := s.changeWishParticipation(c, authData.User.ID, wishID, func(q *store.Queries) (bool, error) {
		return q.CreateWishSplitRequest(c, store.CreateWishSplitRequestParams{WishID: wishID, ActorID: authData.User.ID})
	})
	sendChangeResult(c, changed, err, codes.WishNotFoundErrCode)
}
