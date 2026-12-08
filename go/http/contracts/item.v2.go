package contracts

type ItemV2Response struct {
	Data ItemResponse `json:"data"`
}

type ItemListV2Response struct {
	Data []ItemResponse `json:"data"`
	Page PageV2Response `json:"page"`
}

type PageV2Response struct {
	NextAfter *int64 `json:"next_after"`
}
