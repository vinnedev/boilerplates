package contracts

const (
	LivenessPath  = "/live"
	ReadinessPath = "/ready"
)

type HealthResponse struct {
	Status string `json:"status"`
}

type ReadinessResponse struct {
	Ready    bool `json:"ready"`
	Database bool `json:"database"`
	Draining bool `json:"draining"`
}

type VersionResponse struct {
	Service string `json:"service"`
	Version string `json:"version"`
	API     string `json:"api"`
}
