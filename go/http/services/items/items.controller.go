package items

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/vinnedev/boilerplates/go/http/contracts"
	"github.com/vinnedev/boilerplates/go/http/helpers"
)

const (
	defaultPageSize = 20
	maxPageSize     = 100
	maxNameLength   = 120
)

var failures = []helpers.Failure{
	{Cause: ErrNotFound, Status: http.StatusNotFound, Message: "item not found"},
	{Cause: ErrNameTaken, Status: http.StatusConflict, Message: "item name already exists"},
}

func handleCreate(writer http.ResponseWriter, request *http.Request) {
	item, err := createFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	writer.Header().Set("Location", itemLocation(request, item.ID))
	helpers.RespondJSON(writer, request, http.StatusCreated, item)
}

func handleCreateV2(writer http.ResponseWriter, request *http.Request) {
	item, err := createFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	writer.Header().Set("Location", itemLocation(request, item.ID))
	helpers.RespondJSON(writer, request, http.StatusCreated, contracts.ItemV2Response{Data: *item})
}

func handleList(writer http.ResponseWriter, request *http.Request) {
	page, err := listFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	helpers.RespondJSON(writer, request, http.StatusOK, page)
}

func handleListV2(writer http.ResponseWriter, request *http.Request) {
	page, err := listFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	helpers.RespondJSON(writer, request, http.StatusOK, contracts.ItemListV2Response{
		Data: page.Items,
		Page: contracts.PageV2Response{NextAfter: page.NextAfter},
	})
}

func handleGetByID(writer http.ResponseWriter, request *http.Request) {
	item, err := getFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	helpers.RespondJSON(writer, request, http.StatusOK, item)
}

func handleGetByIDV2(writer http.ResponseWriter, request *http.Request) {
	item, err := getFromRequest(request)
	if err != nil {
		helpers.RespondFailure(writer, request, err, failures...)

		return
	}

	helpers.RespondJSON(writer, request, http.StatusOK, contracts.ItemV2Response{Data: *item})
}

func createFromRequest(request *http.Request) (*contracts.ItemResponse, error) {
	var input contracts.CreateItemRequest

	if err := helpers.DecodeJSON(request, &input); err != nil {
		return nil, err
	}

	input.Name = strings.TrimSpace(input.Name)

	if err := helpers.RequireText("name", input.Name, maxNameLength); err != nil {
		return nil, err
	}

	return Create(request.Context(), input)
}

func listFromRequest(request *http.Request) (*contracts.ItemListResponse, error) {
	query := request.URL.Query()

	limit, err := helpers.ParseLimit(query.Get("limit"), defaultPageSize, maxPageSize)
	if err != nil {
		return nil, err
	}

	var after int64

	if cursor := query.Get("after"); cursor != "" {
		after, err = helpers.ParseID("after", cursor)
		if err != nil {
			return nil, err
		}
	}

	return List(request.Context(), after, limit)
}

func getFromRequest(request *http.Request) (*contracts.ItemResponse, error) {
	id, err := helpers.ParseID("item ID", request.PathValue("id"))
	if err != nil {
		return nil, err
	}

	return GetByID(request.Context(), id)
}

func itemLocation(request *http.Request, id int64) string {
	return request.URL.Path + "/" + strconv.FormatInt(id, 10)
}
