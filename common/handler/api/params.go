package api

import (
	"strconv"

	"github.com/gin-gonic/gin"

	"inventory-order-api/common/apperror"
)

// ParamID parses a positive int64 path parameter. Invalid ids are 400, not 404.
func ParamID(c *gin.Context, name string) (int64, error) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	if err != nil || id < 1 {
		return 0, apperror.Validation("invalid path parameter",
			apperror.FieldError{Field: name, Message: "must be a positive integer"})
	}
	return id, nil
}
