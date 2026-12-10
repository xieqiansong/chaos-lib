package svcregistry

// ServiceRegistryResponse 是返回给前端的扁平 DTO。
type ServiceRegistryResponse struct {
	ID           int    `json:"ID"`
	ServiceKey   string `json:"ServiceKey"`
	ServiceName  string `json:"ServiceName"`
	UnifiedPort  int    `json:"UnifiedPort"`
	ProviderNode string `json:"ProviderNode"`
	InternalPort int    `json:"InternalPort"`
	ExposeMode   string `json:"ExposeMode"`
	ExposureNode string `json:"ExposureNode"`
	Category     string `json:"Category"`
	SecureLevel  string `json:"SecureLevel"`
	Status       int    `json:"Status"`
	GatewayHint  string `json:"GatewayHint"`
	Remarks      string `json:"Remarks"`
	CreatedAt    string `json:"CreatedAt"`
	UpdatedAt    string `json:"UpdatedAt"`
}

func toResponse(row *ServiceRegistry) ServiceRegistryResponse {
	return ServiceRegistryResponse{
		ID:           row.ID,
		ServiceKey:   row.ServiceKey,
		ServiceName:  row.ServiceName,
		UnifiedPort:  row.UnifiedPort,
		ProviderNode: row.ProviderNode,
		InternalPort: row.InternalPort,
		ExposeMode:   row.ExposeMode,
		ExposureNode: row.ExposureNode,
		Category:     row.Category,
		SecureLevel:  row.SecureLevel,
		Status:       row.Status,
		GatewayHint:  row.GatewayHint,
		Remarks:      row.Remarks,
		CreatedAt:    row.CreatedAt.Format("2006-01-02 15:04:05"),
		UpdatedAt:    row.UpdatedAt.Format("2006-01-02 15:04:05"),
	}
}

func listToResponse(rows []*ServiceRegistry) any {
	out := make([]ServiceRegistryResponse, 0, len(rows))
	for _, r := range rows {
		out = append(out, toResponse(r))
	}
	return out
}
