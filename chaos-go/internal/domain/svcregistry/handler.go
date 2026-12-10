package svcregistry

import (
	"chaos-go/internal/framework/crud"
	"chaos-go/internal/framework/web"
)

var registryOpts = crud.Opts[ServiceRegistry]{
	Searchable:   []string{"service_key", "service_name", "provider_node", "category", "remarks"},
	Sortable:     []string{"id", "service_key", "unified_port", "provider_node", "category", "status"},
	DefaultOrder: "provider_node ASC, unified_port ASC",
	ToResponse:   listToResponse,
	BeforeCreate: ValidateForCreate,
	BeforeUpdate: ValidateForUpdate,
	AfterCreate:  AfterCreate,
	AfterUpdate:  AfterUpdate,
	AfterDelete:  AfterDelete,
}

func RegisterV1(rg *web.RouterGroup) {
	crud.RegisterActions[ServiceRegistry](rg, "service-registries", registryOpts, nil)
}
