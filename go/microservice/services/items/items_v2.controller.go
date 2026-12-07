package items

import (
	"net/http"

	"example.com/microservice/contracts"
	"example.com/microservice/helpers"
)

func handleGetByIDV2(w http.ResponseWriter, r *http.Request) {
	item, err := getItemFromRequest(r)
	if err != nil {
		respondGetByIDError(w, err)
		return
	}

	helpers.RespondJSON(w, http.StatusOK, contracts.ItemV2Response{Data: *item})
}
