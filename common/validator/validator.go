// Package validator binds JSON request bodies and turns binding failures into field level
// VALIDATION_ERROR responses. Format rules live in DTO tags; business rules live in usecases.
package validator

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"

	"inventory-order-api/common/apperror"
)

var once sync.Once

// skuPattern matches the products.sku CHECK constraint: uppercase letters, digits and '-', 3–32 chars.
var skuPattern = regexp.MustCompile(`^[A-Z0-9][A-Z0-9-]{2,31}$`)

// phonePattern: digits with an optional leading '+', 8–20 characters (fits customers.phone VARCHAR(20)).
var phonePattern = regexp.MustCompile(`^\+?[0-9]{8,19}$`)

// Setup configures gin's validator once: json field names in errors, custom tags,
// and rejection of unknown JSON fields (prevents silently ignored mass assignment like "role":"admin").
func Setup() {
	once.Do(func() {
		binding.EnableDecoderDisallowUnknownFields = true
		v, ok := binding.Validator.Engine().(*validator.Validate)
		if !ok {
			panic("gin validator engine is not go-playground/validator")
		}
		v.RegisterTagNameFunc(func(f reflect.StructField) string {
			name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
			if name == "-" {
				return ""
			}
			return name
		})
		must(v.RegisterValidation("notblank", func(fl validator.FieldLevel) bool {
			return strings.TrimSpace(fl.Field().String()) != ""
		}))
		must(v.RegisterValidation("sku", func(fl validator.FieldLevel) bool {
			return skuPattern.MatchString(fl.Field().String())
		}))
		must(v.RegisterValidation("phone", func(fl validator.FieldLevel) bool {
			return phonePattern.MatchString(fl.Field().String())
		}))
	})
}

func must(err error) {
	if err != nil {
		panic(err)
	}
}

// BindJSON decodes and validates the body into dst, returning *apperror.Error on failure.
func BindJSON(c *gin.Context, dst any) error {
	err := c.ShouldBindJSON(dst)
	if err == nil {
		return nil
	}
	return Translate(err)
}

func Translate(err error) error {
	var verrs validator.ValidationErrors
	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	var tooLarge *http.MaxBytesError

	switch {
	case errors.As(err, &verrs):
		details := make([]apperror.FieldError, 0, len(verrs))
		for _, fe := range verrs {
			details = append(details, apperror.FieldError{Field: fieldPath(fe), Message: message(fe)})
		}
		return apperror.Validation("validation failed", details...)
	case errors.Is(err, io.EOF):
		return apperror.Validation("request body is required")
	case errors.As(err, &tooLarge):
		return apperror.Validation("request body is too large")
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return apperror.Validation("request body is not valid JSON")
	case errors.As(err, &typeErr):
		return apperror.Validation("validation failed",
			apperror.FieldError{Field: typeErr.Field, Message: "must be a " + typeErr.Type.String()})
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		field := strings.Trim(strings.TrimPrefix(err.Error(), "json: unknown field "), `"`)
		return apperror.Validation("validation failed", apperror.FieldError{Field: field, Message: "is not allowed"})
	default:
		return apperror.Validation("request body is invalid")
	}
}

// fieldPath drops the top level struct name: "CreateOrderRequest.items[0].quantity" -> "items[0].quantity".
func fieldPath(fe validator.FieldError) string {
	ns := fe.Namespace()
	if _, rest, ok := strings.Cut(ns, "."); ok {
		return rest
	}
	return fe.Field()
}

func message(fe validator.FieldError) string {
	p := fe.Param()
	switch fe.Tag() {
	case "required":
		return "is required"
	case "notblank":
		return "must not be blank"
	case "phone":
		return "must be 8-20 digits with an optional leading '+'"
	case "sku":
		return "must be 3-32 characters of A-Z, 0-9 or '-', starting with a letter or digit"
	case "email":
		return "must be a valid email address"
	case "min":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("must be at least %s characters", p)
		}
		if fe.Kind() == reflect.Slice {
			return fmt.Sprintf("must contain at least %s items", p)
		}
		return "must be at least " + p
	case "max":
		if fe.Kind() == reflect.String {
			return fmt.Sprintf("must be at most %s characters", p)
		}
		if fe.Kind() == reflect.Slice {
			return fmt.Sprintf("must contain at most %s items", p)
		}
		return "must be at most " + p
	case "gt":
		return "must be greater than " + p
	case "gte":
		return "must be greater than or equal to " + p
	case "lte":
		return "must be less than or equal to " + p
	case "oneof":
		return "must be one of: " + p
	case "unique":
		return "must not contain duplicates"
	default:
		return "is invalid (" + fe.Tag() + ")"
	}
}
