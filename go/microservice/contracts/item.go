package contracts

type ItemResponse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type ItemV2Response struct {
	Data ItemResponse `json:"data"`
}
