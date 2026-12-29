package handler

import (
	"log/slog"
	"reflect"
	"time"

	api "mahasigma/backend/internal/dto/oapi"
	"mahasigma/backend/internal/timezone"
)

func float32Pointer(value *float64) *float32 {
	if value == nil {
		return nil
	}
	result := float32(*value)
	return &result
}

func intPointer(value int) *int { return &value }

func timePointerGMT7(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}
	result := timezone.InGMT7(*value)
	return &result
}

func pageMeta(page, perPage, total, totalPages int) api.PageMeta {
	return api.PageMeta{Page: page, PerPage: perPage, Total: total, TotalPages: totalPages}
}

func tryoutEngineValidation[T any](message string) T {
	slog.Debug("tryout engine validation failed", "message", message)
	return anyValidationResponse[T](message)
}

func tryoutEngineInternal[T any](message string) T {
	slog.Error(message)
	return anyInternalResponse[T]()
}

func anyValidationResponse[T any](message string) T {
	var response T
	field := reflect.ValueOf(&response).Elem().FieldByName("ValidationErrorJSONResponse")
	if field.IsValid() && field.CanSet() {
		field.Set(reflect.ValueOf(api.ValidationErrorJSONResponse{Error: validationResponse("body", message).Error}))
	}
	return response
}

func anyInternalResponse[T any]() T {
	var response T
	field := reflect.ValueOf(&response).Elem().FieldByName("InternalErrorJSONResponse")
	if field.IsValid() && field.CanSet() {
		field.Set(reflect.ValueOf(api.InternalErrorJSONResponse{Error: internalErrorResponse().Error}))
	}
	return response
}
