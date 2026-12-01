package mapper

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/rdhmuhammad/apitester/pkg/localerror"
	payload "github.com/rdhmuhammad/apitester/shared/payload"
)

func (m Mapper) NewResponse(c *gin.Context, res *payload.Response, err error) {
	if err != nil {
		var invalidErr localerror.InvalidDataError
		if errors.As(err, &invalidErr) {
			c.JSON(http.StatusBadRequest, payload.DefaultErrorInvalidDataWithMessage(invalidErr.Error()))
			return
		}
		if m.logger != nil {
			m.logger.Error(err)
		}
		c.JSON(
			http.StatusInternalServerError,
			payload.DefaultErrorResponseWithMessage(err.Error(), err),
		)
		return
	}
	if res != nil {
		res.Message = "Success"
		c.JSON(http.StatusOK, res)
		return
	}

	c.Status(http.StatusOK)
}

func (m Mapper) IsInvalidDataError(err error) (bool, localerror.InvalidDataError) {
	var invalidDataError localerror.InvalidDataError
	if errors.As(err, &invalidDataError) {
		return true, invalidDataError
	}
	return false, invalidDataError
}
