package items

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"example.com/microservice/contracts"
	"example.com/microservice/helpers"

	"github.com/gorilla/mux"
)

func handleGetByID(w http.ResponseWriter, r *http.Request) {
	item, err := getItemFromRequest(r)
	if err != nil {
		respondGetByIDError(w, err)
		return
	}

	helpers.RespondJSON(w, http.StatusOK, item)
}

func getItemFromRequest(r *http.Request) (*contracts.ItemResponse, error) {
	id, err := strconv.ParseInt(mux.Vars(r)["id"], 10, 64)
	if err != nil || id < 1 {
		return nil, errInvalidItemID
	}

	return GetByID(r.Context(), id)
}

func respondGetByIDError(w http.ResponseWriter, err error) {
	if errors.Is(err, errInvalidItemID) {
		helpers.RespondError(w, http.StatusBadRequest, "invalid item ID", "invalid_request")
		return
	}

	if errors.Is(err, sql.ErrNoRows) {
		helpers.RespondError(w, http.StatusNotFound, "item not found", "not_found")
		return
	}

	if errors.Is(err, context.DeadlineExceeded) {
		helpers.RespondError(w, http.StatusGatewayTimeout, "request timed out", "timeout")
		return
	}

	helpers.RespondError(w, http.StatusInternalServerError, "internal server error", "internal_error")
}
