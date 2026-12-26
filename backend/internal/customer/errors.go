package customer

import (
	"errors"
	"net/http"

	"github.com/Mirac61/VentoryGo/backend/internal/httperror"
)

var (
	ErrNotFound = &httperror.Error{
		Status:  http.StatusNotFound,
		Code:    "CUSTOMER_NOT_FOUND",
		Message: "customer not found",
	}
	ErrInvalidInput = &httperror.Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    "CUSTOMER_INVALID",
		Message: "invalid customer data",
	}
	ErrInvalidQuery = &httperror.Error{
		Status:  http.StatusBadRequest,
		Code:    "INVALID_QUERY",
		Message: "invalid query parameter",
	}
)

var (
	errMissingTenant = errors.New("tenant id missing from context")
	errMissingUser   = errors.New("user id missing from context")
)
